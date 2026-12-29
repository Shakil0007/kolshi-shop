package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (a *App) firstAdmin(pass string, reset bool) error {
	var n int
	if err := a.store.db.QueryRow(`SELECT count(*) FROM admin`).Scan(&n); err != nil || n > 0 && !reset {
		return err
	}
	if len(pass) < 12 {
		return errors.New("set ADMIN_PASSWORD (12+ characters) in the .env file")
	}
	if _, err := a.store.db.Exec(`INSERT INTO admin(id,pass) VALUES(1,$1) ON CONFLICT(id) DO UPDATE SET pass=$1,totp='',totp_on=false`, hashPassword(pass)); err != nil {
		return err
	}
	_, err := a.store.db.Exec(`DELETE FROM sessions`)
	return err
}

func (a *App) audit(r *http.Request, action, detail string) {
	if _, err := a.store.db.Exec(`INSERT INTO audit(action,detail,ip) VALUES($1,$2,$3)`, action, detail, a.ip(r)); err != nil {
		log.Print("audit: ", err)
	}
}

func (a *App) admin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("admin")
		n := 0
		if err == nil {
			err = a.store.db.QueryRowContext(r.Context(), `SELECT count(*) FROM sessions WHERE hash=$1 AND expires>now()`, hash(c.Value)).Scan(&n)
		}
		if err != nil || n != 1 {
			reply(w, 401, map[string]string{"error": "login"})
			return
		}
		h(w, r)
	}
}
func (a *App) cookie(w http.ResponseWriter, v string, age int) {
	http.SetCookie(w, &http.Cookie{Name: "admin", Value: v, Path: "/admin", MaxAge: age, HttpOnly: true, Secure: a.https, SameSite: http.SameSiteStrictMode})
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password, Code string }
	if !read(w, r, &in) {
		return
	}
	if !a.limits.ok("login-all", 40) || len(in.Password) > 200 {
		reply(w, 429, map[string]string{"error": "slow"})
		return
	}
	var pass, secret string
	var on bool
	var last int64
	if err := a.store.db.QueryRow(`SELECT pass,totp,totp_on,totp_last FROM admin`).Scan(&pass, &secret, &on, &last); err != nil {
		fail(w, err)
		return
	}
	if !checkPassword(in.Password, pass) {
		a.audit(r, "login failed", "wrong password")
		reply(w, 401, map[string]string{"error": "password"})
		return
	}
	if on {
		if in.Code == "" {
			reply(w, 401, map[string]string{"error": "code"})
			return
		}
		key, err := unseal(a.secret, secret)
		if err != nil {
			fail(w, err)
			return
		}
		step := checkTOTP(key, in.Code, last, time.Now())
		used, err := a.store.db.Exec(`UPDATE admin SET totp_last=$1 WHERE totp_last<$1`, step)
		if err != nil {
			fail(w, err)
			return
		}
		if n, _ := used.RowsAffected(); step == 0 || n == 0 {
			a.audit(r, "login failed", "wrong code")
			reply(w, 401, map[string]string{"error": "badcode"})
			return
		}
	}
	v := token(32)
	if _, err := a.store.db.Exec(`INSERT INTO sessions(hash,ip,expires) VALUES($1,$2,now()+interval '10 hours')`, hash(v), a.ip(r)); err != nil {
		fail(w, err)
		return
	}
	a.store.db.Exec(`DELETE FROM sessions WHERE expires<now()`)
	a.audit(r, "login", "")
	a.cookie(w, v, 36000)
	reply(w, 200, true)
}

var slugRE = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
var hexRE = regexp.MustCompile(`^#[0-9a-f]{6}$`)
var codeRE = regexp.MustCompile(`^[A-Z0-9]{3,20}$`)

func (p *Product) check() error {
	for _, s := range []*string{&p.En, &p.Bn, &p.Desc, &p.DescBn, &p.Fabric, &p.FabricBn} {
		*s = strings.TrimSpace(*s)
	}
	_, cat := catByID[p.Cat]
	_, origin := originBn[p.Origin]
	switch {
	case !slugRE.MatchString(p.ID) || len(p.ID) > 80:
		return UserError{"id"}
	case !between(p.En, 3, 120) || !between(p.Bn, 2, 120):
		return UserError{"name"}
	case !cat || !origin || !between(p.Desc, 0, 1000) || !between(p.DescBn, 0, 1000) || !between(p.Fabric, 0, 300) || !between(p.FabricBn, 0, 300):
		return UserError{"text"}
	case !slices.Contains(artKinds, p.Art.Kind) || !slices.Contains(motifs, p.Art.Motif) || !hexRE.MatchString(p.Art.A) || !hexRE.MatchString(p.Art.B) || !hexRE.MatchString(p.Art.C):
		return UserError{"art"}
	case p.Lead < 0 || p.Lead > 90 || len(p.Sizes) < 1 || len(p.Sizes) > 12:
		return UserError{"sizes"}
	}
	p.Flags = slices.DeleteFunc(p.Flags, func(f string) bool { return f != "new" && f != "bridal" && f != "festive" })
	if p.Flags == nil {
		p.Flags = []string{}
	}
	for i := range p.Sizes {
		z := &p.Sizes[i]
		z.Label = strings.TrimSpace(z.Label)
		if !between(z.Label, 1, 40) || z.Price < 1 || z.Price > 10_000_000 || z.Was < 0 || z.Was > 10_000_000 || z.Stock < 0 || z.Stock > 1_000_000 {
			return UserError{"sizes"}
		}
	}
	return nil
}

// shrink averages pixels down to the wanted width, onto white
func shrink(src image.Image, width int) *image.RGBA {
	b := src.Bounds()
	full := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(full, full.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(full, full.Bounds(), src, b.Min, draw.Over)
	if b.Dx() <= width {
		return full
	}
	h := max(1, b.Dy()*width/b.Dx())
	out := image.NewRGBA(image.Rect(0, 0, width, h))
	for y := 0; y < h; y++ {
		y0, y1 := y*b.Dy()/h, max(y*b.Dy()/h+1, (y+1)*b.Dy()/h)
		for x := 0; x < width; x++ {
			x0, x1 := x*b.Dx()/width, max(x*b.Dx()/width+1, (x+1)*b.Dx()/width)
			var r, g, bl, n int
			for j := y0; j < y1; j++ {
				for i := x0; i < x1; i++ {
					o := full.PixOffset(i, j)
					r, g, bl, n = r+int(full.Pix[o]), g+int(full.Pix[o+1]), bl+int(full.Pix[o+2]), n+1
				}
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r / n), uint8(g / n), uint8(bl / n), 255})
		}
	}
	return out
}

// savePhoto redraws the picture pixel by pixel. Hidden code, location data and fake file types do not survive that.
func savePhoto(dir string, body []byte) (string, error) {
	c, kind, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil || kind != "jpeg" && kind != "png" || c.Width < 200 || c.Height < 200 || c.Width*c.Height > 40_000_000 {
		return "", UserError{"photo"}
	}
	img, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return "", UserError{"photo"}
	}
	b := make([]byte, 16)
	rand.Read(b)
	id := hex.EncodeToString(b)
	for _, w := range []int{1200, 400} {
		var out bytes.Buffer
		if err := jpeg.Encode(&out, shrink(img, w), &jpeg.Options{Quality: 82}); err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, id+"-"+strconv.Itoa(w)+".jpg"), out.Bytes(), 0o640); err != nil {
			return "", err
		}
	}
	return id, nil
}

func (a *App) adminRoutes(m *http.ServeMux) {
	dist, _ := fs.Sub(files, "admin-dist")
	ui := http.StripPrefix("/admin/", http.FileServerFS(dist))
	m.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/admin/", 302) })
	m.HandleFunc("GET /admin/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex")
		w.Header().Set("Cache-Control", "no-cache")
		ui.ServeHTTP(w, r)
	})
	api := func(route string, h http.HandlerFunc) {
		method, path, _ := strings.Cut(route, " ")
		m.HandleFunc(method+" /admin/api"+path, a.admin(h))
	}
	m.HandleFunc("POST /admin/api/login", a.limit("login", 5, a.login))
	api("POST /logout", func(w http.ResponseWriter, r *http.Request) {
		c, _ := r.Cookie("admin")
		_, err := a.store.db.Exec(`DELETE FROM sessions WHERE hash=$1`, hash(c.Value))
		a.cookie(w, "", -1)
		send(w, true, err)
	})
	api("GET /me", func(w http.ResponseWriter, r *http.Request) {
		var on bool
		err := a.store.db.QueryRow(`SELECT totp_on FROM admin`).Scan(&on)
		cs := []map[string]any{}
		for _, c := range a.couriers {
			cs = append(cs, map[string]any{"name": c.Name(), "auto": c.Auto()})
		}
		send(w, map[string]any{"twoStep": on, "couriers": cs, "kinds": artKinds, "motifs": motifs, "https": a.https, "sms": a.sms != nil, "local": a.local}, err)
	})

	// ---- sign-in safety ----
	api("POST /2fa/start", a.limit("2fa", 10, func(w http.ResponseWriter, r *http.Request) {
		var on bool
		if err := a.store.db.QueryRow(`SELECT totp_on FROM admin`).Scan(&on); err != nil || on {
			fail(w, errors.Join(err, UserError{"on"}))
			return
		}
		key := make([]byte, 20)
		rand.Read(key)
		_, err := a.store.db.Exec(`UPDATE admin SET totp=$1,totp_last=0 WHERE NOT totp_on`, seal(a.secret, key))
		s := b32.EncodeToString(key)
		send(w, map[string]string{"key": s, "uri": "otpauth://totp/Shajmaya:admin?secret=" + s + "&issuer=Shajmaya"}, err)
	}))
	api("POST /2fa/on", a.limit("2fa", 10, func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Code string }
		if !read(w, r, &in) {
			return
		}
		var s string
		err := a.store.db.QueryRow(`SELECT totp FROM admin`).Scan(&s)
		if err != nil {
			fail(w, err)
			return
		}
		key, err := unseal(a.secret, s)
		if err != nil {
			fail(w, UserError{"badcode"})
			return
		}
		step := checkTOTP(key, in.Code, 0, time.Now())
		if step == 0 {
			fail(w, UserError{"badcode"})
			return
		}
		_, err = a.store.db.Exec(`UPDATE admin SET totp_on=true,totp_last=$1`, step)
		a.audit(r, "two-step on", "")
		send(w, true, err)
	}))
	api("POST /password", a.limit("password", 5, func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Old, New string }
		if !read(w, r, &in) {
			return
		}
		var pass string
		if err := a.store.db.QueryRow(`SELECT pass FROM admin`).Scan(&pass); err != nil {
			fail(w, err)
			return
		}
		if len(in.Old) > 200 || !checkPassword(in.Old, pass) {
			fail(w, UserError{"password"})
			return
		}
		if len(in.New) < 12 || len(in.New) > 200 {
			fail(w, UserError{"short"})
			return
		}
		c, _ := r.Cookie("admin")
		_, err := a.store.db.Exec(`UPDATE admin SET pass=$1`, hashPassword(in.New))
		if err == nil { // everyone else is signed out
			_, err = a.store.db.Exec(`DELETE FROM sessions WHERE hash<>$1`, hash(c.Value))
		}
		a.audit(r, "password changed", "")
		send(w, true, err)
	}))
	api("GET /audit", func(w http.ResponseWriter, r *http.Request) {
		rows, err := a.store.db.Query(`SELECT at,action,detail,ip FROM audit ORDER BY id DESC LIMIT 100`)
		if err != nil {
			fail(w, err)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var at time.Time
			var x, d, ip string
			if err = rows.Scan(&at, &x, &d, &ip); err != nil {
				break
			}
			out = append(out, map[string]any{"at": at, "action": x, "detail": d, "ip": ip})
		}
		send(w, out, errors.Join(err, rows.Err()))
	})

	// ---- products and photos ----
	api("GET /products", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, a.store.snap.Load().All) })
	api("PUT /products/{id}", func(w http.ResponseWriter, r *http.Request) {
		var p Product
		if !read(w, r, &p) {
			return
		}
		p.ID = r.PathValue("id")
		err := p.check()
		if err == nil && r.URL.Query().Get("new") == "1" {
			for _, x := range a.store.snap.Load().All {
				if x.ID == p.ID {
					err = UserError{"taken"}
				}
			}
		}
		if err == nil {
			err = a.store.saveProduct(r.Context(), p)
		}
		if err == nil {
			a.audit(r, "product saved", p.ID)
			err = a.store.reload()
		}
		send(w, true, err)
	})
	api("POST /images/{id}", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			fail(w, UserError{"big"})
			return
		}
		pid := r.PathValue("id")
		var n int
		if err := a.store.db.QueryRow(`SELECT (SELECT count(*) FROM images WHERE product_id=p.id) FROM products p WHERE id=$1`, pid).Scan(&n); err != nil || n >= 8 {
			fail(w, UserError{"photos"})
			return
		}
		id, err := savePhoto(a.data, body)
		if err == nil {
			_, err = a.store.db.Exec(`WITH u AS(UPDATE products SET updated=now() WHERE id=$2) INSERT INTO images(id,product_id) VALUES($1,$2)`, id, pid)
		}
		if err == nil {
			a.audit(r, "photo added", pid)
			err = a.store.reload()
		}
		send(w, id, err)
	})
	api("DELETE /images/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		res, err := a.store.db.Exec(`DELETE FROM images WHERE id=$1`, id)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 1 { // only names we made ourselves reach the disk
				os.Remove(filepath.Join(a.data, id+"-1200.jpg"))
				os.Remove(filepath.Join(a.data, id+"-400.jpg"))
			}
			a.audit(r, "photo removed", id)
			err = a.store.reload()
		}
		send(w, true, err)
	})

	// ---- coupons and warehouses ----
	api("GET /coupons", func(w http.ResponseWriter, r *http.Request) {
		c, err := a.store.coupons()
		send(w, c, err)
	})
	api("PUT /coupons/{code}", func(w http.ResponseWriter, r *http.Request) {
		var c Coupon
		if !read(w, r, &c) {
			return
		}
		c.Code = strings.ToUpper(r.PathValue("code"))
		_, cat := catByID[c.Cat]
		_, dateErr := time.Parse("2006-01-02", c.Ends)
		if !codeRE.MatchString(c.Code) || c.Min < 0 || c.Min > 10_000_000 || c.Value < 0 || c.Kind == "percent" && c.Value > 90 || c.Value > 1_000_000 || !slices.Contains([]string{"flat", "percent", "ship"}, c.Kind) || c.Cat != "" && !cat || c.Ends != "" && dateErr != nil {
			fail(w, UserError{"coupon"})
			return
		}
		_, err := a.store.db.Exec(`INSERT INTO coupons VALUES($1,$2,$3,$4,$5,$6,nullif($7,'')::date) ON CONFLICT(code) DO UPDATE SET kind=$2,value=$3,min=$4,cat=$5,active=$6,ends=nullif($7,'')::date`, c.Code, c.Kind, c.Value, c.Min, c.Cat, c.Active, c.Ends)
		if err == nil {
			a.audit(r, "coupon saved", c.Code)
			err = a.store.reload()
		}
		send(w, true, err)
	})
	api("GET /warehouses", func(w http.ResponseWriter, r *http.Request) {
		rows, err := a.store.db.Query(`SELECT id,name,city FROM warehouses WHERE active ORDER BY id`)
		if err != nil {
			fail(w, err)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id int
			var n, c string
			if err = rows.Scan(&id, &n, &c); err != nil {
				break
			}
			out = append(out, map[string]any{"id": id, "name": n, "city": c})
		}
		send(w, out, errors.Join(err, rows.Err()))
	})
	api("POST /warehouses", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name, City string }
		if !read(w, r, &in) {
			return
		}
		if !between(strings.TrimSpace(in.Name), 2, 80) || !between(strings.TrimSpace(in.City), 2, 60) {
			fail(w, UserError{"text"})
			return
		}
		_, err := a.store.db.Exec(`INSERT INTO warehouses(name,city) VALUES($1,$2)`, strings.TrimSpace(in.Name), strings.TrimSpace(in.City))
		a.audit(r, "warehouse added", in.Name)
		send(w, true, err)
	})

	a.paymentAdmin(api)

	// ---- orders and delivery ----
	api("GET /orders", func(w http.ResponseWriter, r *http.Request) {
		os, err := a.store.orders(r.Context(), ``)
		send(w, os, err)
	})
	api("POST /orders/{id}/move", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Status, Place, Note string }
		if !read(w, r, &in) {
			return
		}
		if !between(in.Place, 0, 100) || !between(in.Note, 0, 200) {
			fail(w, UserError{"text"})
			return
		}
		err := a.store.move(r.Context(), r.PathValue("id"), in.Status, strings.TrimSpace(in.Place), strings.TrimSpace(in.Note))
		if err == nil {
			a.audit(r, "order "+in.Status, r.PathValue("id"))
		}
		send(w, true, err)
	})
	api("PUT /orders/{id}/delivery", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Warehouse                                      int
			Courier, Tracking, URL, Rider, Phone, From, To string
		}
		if !read(w, r, &in) {
			return
		}
		known := in.Courier == "" || slices.ContainsFunc(a.couriers, func(c Courier) bool { return c.Name() == in.Courier })
		if in.Phone != "" {
			in.Phone = cleanPhone(in.Phone)
		}
		f, e1 := time.Parse("2006-01-02", in.From)
		t, e2 := time.Parse("2006-01-02", in.To)
		switch {
		case !known || !between(in.Tracking, 0, 60) || !between(in.Rider, 0, 60):
			fail(w, UserError{"text"})
		case in.Phone != "" && !phoneRE.MatchString(in.Phone):
			fail(w, UserError{"phone"})
		case !goodLink(in.URL) || len(in.URL) > 500:
			fail(w, UserError{"link"})
		case e1 != nil || e2 != nil || t.Before(f):
			fail(w, UserError{"dates"})
		default:
			res, err := a.store.db.Exec(`UPDATE orders SET warehouse_id=(SELECT id FROM warehouses WHERE id=$2),courier=$3,tracking=$4,tracking_url=$5,rider=$6,rider_phone=$7,eta_from=$8,eta_to=$9 WHERE id=$1`,
				r.PathValue("id"), in.Warehouse, in.Courier, strings.TrimSpace(in.Tracking), in.URL, strings.TrimSpace(in.Rider), in.Phone, f, t)
			if err == nil {
				if n, _ := res.RowsAffected(); n == 0 {
					err = UserError{"notfound"}
				}
				a.audit(r, "delivery details", r.PathValue("id"))
			}
			send(w, true, err)
		}
	})
	api("POST /orders/{id}/book", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Courier string }
		if !read(w, r, &in) {
			return
		}
		id := r.PathValue("id")
		i := slices.IndexFunc(a.couriers, func(c Courier) bool { return c.Name() == in.Courier })
		if i < 0 || !a.couriers[i].Auto() {
			fail(w, UserError{"manual"})
			return
		}
		// "booking" marks the order first, so a double click cannot send two riders
		var got string
		err := a.store.db.QueryRow(`UPDATE orders SET courier=$2,tracking='booking' WHERE id=$1 AND tracking='' AND status IN('confirmed','packed') RETURNING id`, id, in.Courier).Scan(&got)
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, UserError{"booked"})
			return
		}
		var o Order
		if err == nil {
			o, err = a.store.one(r.Context(), `WHERE o.id=$1`, id)
		}
		code := ""
		if err == nil {
			code, err = a.couriers[i].Book(context.WithoutCancel(r.Context()), o)
		}
		if err != nil {
			log.Print("booking: ", err)
			a.store.db.Exec(`UPDATE orders SET tracking='' WHERE id=$1 AND tracking='booking'`, id)
			fail(w, UserError{"courier"})
			return
		}
		_, err = a.store.db.Exec(`UPDATE orders SET tracking=$2 WHERE id=$1`, id, code)
		a.audit(r, "courier booked", id+" "+in.Courier)
		send(w, code, err)
	})
	api("GET /insights", func(w http.ResponseWriter, r *http.Request) {
		b, err := a.ask(r.Context(), "/insights")
		if err != nil {
			reply(w, 503, map[string]string{"error": "brain"})
			return
		}
		reply(w, 200, json.RawMessage(b))
	})
}
