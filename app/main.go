// Shajmaya: one Go server for the shop pages, the shop API and the admin API.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"
)

type App struct {
	store                                      *Store
	base, brain, secret, phone, whatsapp, data string
	hookSecret, hookReply                      string
	https                                      bool
	client                                     *http.Client
	limits                                     limiter
	couriers                                   []Courier
}

func today() string { return time.Now().Format("2006-01-02") }

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, err error) {
	var u UserError
	if errors.As(err, &u) {
		code := 422
		if u.Code == "notfound" {
			code = 404
		}
		reply(w, code, map[string]string{"error": u.Code})
		return
	}
	log.Print("error: ", err)
	reply(w, 500, map[string]string{"error": "server"})
}
func send(w http.ResponseWriter, v any, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, v)
}
func read(w http.ResponseWriter, r *http.Request, v any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || json.NewDecoder(r.Body).Decode(v) != nil {
		reply(w, 400, map[string]string{"error": "json"})
		return false
	}
	return true
}

func (a *App) ask(ctx context.Context, path string) ([]byte, error) {
	ctx, stop := context.WithTimeout(ctx, 800*time.Millisecond)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, "GET", a.brain+path, nil)
	if err != nil {
		return nil, err
	}
	res, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New("brain: " + res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 1<<20))
}

// ---- the shop API ----
var phoneRE = regexp.MustCompile(`^01[3-9]\d{8}$`)

func cleanPhone(s string) string {
	d := strings.Map(func(r rune) rune {
		if r >= '০' && r <= '৯' {
			return r - '০' + '0'
		}
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
	if len(d) == 13 {
		d = strings.TrimPrefix(d, "88")
	}
	return d
}
func between(s string, lo, hi int) bool { n := utf8.RuneCountInString(s); return n >= lo && n <= hi }

type cartLine struct {
	Item
	Name  string `json:"name"`
	Label string `json:"label"`
	Img   string `json:"img"`
	Price int    `json:"price"`
	Stock int    `json:"stock"`
	Lead  int    `json:"lead"`
}

func (a *App) quote(w http.ResponseWriter, r *http.Request) {
	var in struct {
		OrderIn
		Lang string `json:"lang"`
	}
	if !read(w, r, &in) {
		return
	}
	if len(in.Items) > 40 {
		fail(w, UserError{"quantity"})
		return
	}
	s := a.store.snap.Load()
	ls, out := []Line{}, []cartLine{}
	for _, it := range in.Items {
		x, ok := s.ByID[it.ID]
		if !ok || it.Size < 0 || it.Size >= len(x.Sizes) || it.Qty < 1 || it.Qty > maxQty {
			continue // gone from the shop: the basket drops it
		}
		z := x.Sizes[it.Size]
		ls = append(ls, Line{x.Cat, it.Qty, z.Price})
		out = append(out, cartLine{it, Page{Lang: in.Lang}.Name(x), z.Label, x.Img("400"), z.Price, z.Stock, x.Lead})
	}
	reply(w, 200, map[string]any{"lines": out, "quote": price(ls, in.District, strings.ToUpper(strings.TrimSpace(in.Coupon)), s.Coupons, today())})
}

func (a *App) suggest(w http.ResponseWriter, r *http.Request) {
	p := Page{Lang: r.URL.Query().Get("lang")}
	q := r.URL.Query().Get("q")
	if len(q) > 200 {
		q = ""
	}
	out := []map[string]string{}
	for i, x := range a.search(r, q) {
		if i == 6 {
			break
		}
		out = append(out, map[string]string{"url": p.U("/p/" + x.ID), "name": p.Name(x), "price": p.Tk(x.From()), "img": x.Img("400")})
	}
	reply(w, 200, out)
}

// buyer gives this device a random secret, so "My orders" works without a password
func (a *App) buyer(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie("buyer"); err == nil && len(c.Value) == 43 {
		return hash(c.Value)
	}
	v := token(32)
	http.SetCookie(w, &http.Cookie{Name: "buyer", Value: v, Path: "/", MaxAge: 365 * 86400, HttpOnly: true, Secure: a.https, SameSite: http.SameSiteLaxMode})
	return hash(v)
}

func (a *App) order(w http.ResponseWriter, r *http.Request) {
	var in OrderIn
	if !read(w, r, &in) {
		return
	}
	in.Name, in.Address, in.Note = strings.TrimSpace(in.Name), strings.TrimSpace(in.Address), strings.TrimSpace(in.Note)
	in.Phone, in.Coupon = cleanPhone(in.Phone), strings.ToUpper(strings.TrimSpace(in.Coupon))
	switch {
	case in.Website != "":
		fail(w, UserError{"empty"})
	case !between(in.Name, 3, 80):
		fail(w, UserError{"name"})
	case !phoneRE.MatchString(in.Phone):
		fail(w, UserError{"phone"})
	case !isDistrict[in.District]:
		fail(w, UserError{"district"})
	case !between(in.Address, 10, 200) || !between(in.Note, 0, 200) || !between(in.Coupon, 0, 30):
		fail(w, UserError{"address"})
	case !between(in.Key, 16, 64):
		fail(w, UserError{"key"})
	default:
		t, err := a.store.place(r.Context(), in, a.buyer(w, r))
		send(w, map[string]string{"url": "/o/" + t}, err)
	}
}

// track needs the phone number as well, so nobody can read other people's orders by guessing ids
func (a *App) track(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID, Phone string }
	if !read(w, r, &in) {
		return
	}
	o, err := a.store.one(r.Context(), `WHERE o.id=$1 AND phone=$2`, strings.ToUpper(strings.TrimSpace(in.ID)), cleanPhone(in.Phone))
	if err == nil {
		_, err = a.store.db.ExecContext(r.Context(), `INSERT INTO buyer_orders VALUES($1,$2) ON CONFLICT DO NOTHING`, a.buyer(w, r), o.ID)
	}
	send(w, map[string]string{"url": "/o/" + o.Token}, err)
}

var imgRE = regexp.MustCompile(`^[0-9a-f]{32}-(400|1200)\.jpg$`)

func (a *App) routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /", a.home)
	m.HandleFunc("GET /shop", a.list)
	m.HandleFunc("GET /c/{cat}", a.list)
	m.HandleFunc("GET /p/{id}", a.product)
	m.HandleFunc("GET /guide/{slug}", a.guide)
	m.HandleFunc("GET /checkout", a.simple("checkout", "Checkout", "চেকআউট"))
	m.HandleFunc("GET /account", a.simple("account", "My orders", "আমার অর্ডার"))
	m.HandleFunc("GET /o/{token}", a.limit("o", 120, a.orderPage))
	m.HandleFunc("GET /sitemap.xml", a.sitemap)
	m.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "User-agent: *\nDisallow: /api/\nDisallow: /admin/\n\nSitemap: "+a.base+"/sitemap.xml\n")
	})
	m.HandleFunc("GET /art/{file}", func(w http.ResponseWriter, r *http.Request) {
		x, ok := a.store.snap.Load().ByID[strings.TrimSuffix(r.PathValue("file"), ".svg")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		io.WriteString(w, x.Art.SVG())
	})
	m.HandleFunc("GET /img/{file}", func(w http.ResponseWriter, r *http.Request) {
		f := r.PathValue("file")
		if !imgRE.MatchString(f) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeFile(w, r, filepath.Join(a.data, f))
	})
	static := http.FileServerFS(files)
	m.HandleFunc("GET /static/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		if strings.HasSuffix(r.URL.Path, "spec.json") {
			w.Header().Set("Content-Type", "application/speculationrules+json")
		}
		static.ServeHTTP(w, r)
	})
	m.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/static/icon.svg", 301) })
	m.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		send(w, map[string]bool{"ok": true}, a.store.db.PingContext(r.Context()))
	})
	m.HandleFunc("GET /api/suggest", a.limit("suggest", 120, a.suggest))
	m.HandleFunc("POST /api/quote", a.limit("quote", 180, a.quote))
	m.HandleFunc("POST /api/order", a.limit("order", 6, a.order))
	m.HandleFunc("POST /api/track", a.limit("track", 10, a.track))
	m.HandleFunc("POST /hooks/pathao", a.limit("hook", 300, a.pathaoHook))
	a.adminRoutes(m)
	return a.guard(lang(m))
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "health" {
		res, err := http.Get("http://127.0.0.1:" + env("PORT", "8080") + "/api/health")
		if err != nil || res.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	if z, err := time.LoadLocation(env("TZ", "Asia/Dhaka")); err == nil {
		time.Local = z
	}
	a := &App{base: strings.TrimSuffix(env("BASE_URL", "http://localhost:3000"), "/"), brain: env("BRAIN_URL", "http://localhost:8001"), secret: os.Getenv("APP_SECRET"),
		phone: env("SHOP_PHONE", ""), whatsapp: strings.TrimPrefix(cleanPhone(env("SHOP_WHATSAPP", "")), "0"), data: env("DATA_DIR", "/data"), hookSecret: os.Getenv("PATHAO_WEBHOOK_SECRET"),
		hookReply: env("PATHAO_INTEGRATION_SECRET", os.Getenv("PATHAO_WEBHOOK_SECRET")), client: &http.Client{}, couriers: newCouriers(env)}
	u, err := url.Parse(a.base)
	if err != nil || u.Host == "" {
		log.Fatal("BASE_URL must look like https://your-domain.com")
	}
	a.https = u.Scheme == "https"
	if len(a.secret) < 32 {
		log.Fatal("Set APP_SECRET (32+ characters) in the .env file")
	}
	if err := loadTemplates(); err != nil {
		log.Fatal(err)
	}
	if a.store, err = open(os.Getenv("DATABASE_URL")); err != nil {
		log.Fatal(err)
	}
	if err := a.firstAdmin(os.Getenv("ADMIN_PASSWORD"), len(os.Args) > 1 && os.Args[1] == "reset-admin"); err != nil {
		log.Fatal(err)
	}
	if len(os.Args) > 1 {
		log.Print("Admin password reset. Two-step sign-in is off until you turn it on again.")
		return
	}
	// a second, private port that only the Python service can reach
	in := http.NewServeMux()
	key := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !same(r.Header.Get("X-Key"), a.secret) {
				reply(w, 401, nil)
				return
			}
			h(w, r)
		}
	}
	in.HandleFunc("GET /products", key(func(w http.ResponseWriter, r *http.Request) { reply(w, 200, a.store.snap.Load().Live) }))
	in.HandleFunc("GET /sales", key(func(w http.ResponseWriter, r *http.Request) {
		s, err := a.store.sales(r.Context())
		send(w, s, err)
	}))
	go func() {
		log.Fatal((&http.Server{Addr: ":" + env("PRIVATE_PORT", "8081"), Handler: in, ReadHeaderTimeout: 5 * time.Second}).ListenAndServe())
	}()
	srv := &http.Server{Addr: ":" + env("PORT", "8080"), Handler: a.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 40 * time.Second, IdleTimeout: 90 * time.Second, MaxHeaderBytes: 32 << 10}
	log.Print("Shajmaya on ", srv.Addr, " for ", a.base)
	log.Fatal(srv.ListenAndServe())
}
