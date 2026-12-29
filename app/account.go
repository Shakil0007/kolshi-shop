package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
)

type Customer struct {
	ID                 int
	Name, Phone, Email string
}
type Address struct {
	ID       int    `json:"id"`
	Label    string `json:"label"`
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	District string `json:"district"`
	Thana    string `json:"thana"`
	Address  string `json:"address"`
	Landmark string `json:"landmark"`
	Postcode string `json:"postcode"`
}

// user returns the signed-in customer, or nil
func (a *App) user(r *http.Request) *Customer {
	c, err := r.Cookie("customer")
	if err != nil {
		return nil
	}
	u := &Customer{}
	err = a.store.db.QueryRowContext(r.Context(), `SELECT c.id,name,phone,email FROM customer_sessions s JOIN customers c ON c.id=customer_id WHERE hash=$1 AND expires>now() AND NOT blocked`, hash(c.Value)).Scan(&u.ID, &u.Name, &u.Phone, &u.Email)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			log.Print("session: ", err)
		}
		return nil
	}
	return u
}

type userHandler func(http.ResponseWriter, *http.Request, *Customer)

func (a *App) member(h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if u := a.user(r); u != nil {
			h(w, r, u)
			return
		}
		reply(w, 401, map[string]string{"error": "login"})
	}
}
func (a *App) memberPage(h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if u := a.user(r); u != nil {
			h(w, r, u)
			return
		}
		p := a.page(r)
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, p.U("/login")+"?next="+p.U(p.Path), 302)
	}
}
func (a *App) signIn(w http.ResponseWriter, ctx context.Context, id int) error {
	v := token(32)
	if _, err := a.store.db.ExecContext(ctx, `INSERT INTO customer_sessions VALUES($1,$2,now()+interval '30 days')`, hash(v), id); err != nil {
		return err
	}
	a.store.db.Exec(`DELETE FROM customer_sessions WHERE expires<now()`)
	http.SetCookie(w, &http.Cookie{Name: "customer", Value: v, Path: "/", MaxAge: 30 * 86400, HttpOnly: true, Secure: a.https, SameSite: http.SameSiteLaxMode})
	return nil
}

// ---- one-time codes ----
func (a *App) seal(ref, code string) string {
	m := hmac.New(sha256.New, []byte(a.secret))
	m.Write([]byte("otp|" + ref + "|" + code))
	return hex.EncodeToString(m.Sum(nil))
}

// sendCode texts a six-digit code. Limits stop anyone from running up the SMS bill or flooding a stranger's phone.
func (a *App) sendCode(ctx context.Context, purpose, phone string, payload any, really bool) (map[string]string, error) {
	var quarter, day, hour int
	err := a.store.db.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE phone=$1 AND created_at>now()-interval '15 minutes'),count(*) FILTER(WHERE phone=$1),count(*) FILTER(WHERE created_at>now()-interval '1 hour') FROM otps WHERE created_at>now()-interval '1 day'`, phone).Scan(&quarter, &day, &hour)
	if err != nil {
		return nil, err
	}
	if quarter >= 3 || day >= 8 || hour >= 300 {
		return nil, UserError{"codes"}
	}
	if a.sms == nil && !a.local {
		return nil, UserError{"smsoff"}
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return nil, err
	}
	ref, code := token(24), fmt.Sprintf("%06d", n)
	b, _ := json.Marshal(payload)
	if _, err = a.store.db.ExecContext(ctx, `INSERT INTO otps(ref,purpose,phone,code,payload,expires) VALUES($1,$2,$3,$4,$5,now()+interval '5 minutes')`, ref, purpose, phone, a.seal(ref, code), string(b)); err != nil {
		return nil, err
	}
	out := map[string]string{"ref": ref}
	if !really { // same answer for an unknown number, so nobody can test who shops here
		return out, nil
	}
	if a.sms == nil {
		out["test"] = code // only on your own computer, when no SMS account is set
		return out, nil
	}
	if err = a.sms.Send(ctx, phone, "Shajmaya code: "+code+". It works for 5 minutes. Never share it with anyone."); err != nil {
		log.Print(err)
		return nil, UserError{"smsfail"}
	}
	return out, nil
}

// checkCode counts the try first, so parallel guesses cannot get extra chances
func (a *App) checkCode(ctx context.Context, purpose, ref, code string, payload any) (phone string, err error) {
	var want string
	var b []byte
	err = a.store.db.QueryRowContext(ctx, `UPDATE otps SET tries=tries+1 WHERE ref=$1 AND purpose=$2 AND NOT used AND tries<5 AND expires>now() RETURNING code,phone,payload`, ref, purpose).Scan(&want, &phone, &b)
	if errors.Is(err, sql.ErrNoRows) {
		return "", UserError{"oldcode"}
	} else if err != nil {
		return "", err
	}
	if !same(a.seal(ref, strings.TrimSpace(cleanDigits(code))), want) {
		return "", UserError{"badcode"}
	}
	res, err := a.store.db.ExecContext(ctx, `UPDATE otps SET used=true WHERE ref=$1 AND NOT used`, ref)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return "", UserError{"oldcode"}
	}
	return phone, json.Unmarshal(b, payload)
}

// goodEmail checks the shape and that the domain can receive mail. A slow name server never blocks a real shopper.
func goodEmail(ctx context.Context, s string) bool {
	m, err := mail.ParseAddress(s)
	if err != nil || m.Address != s || len(s) > 120 {
		return false
	}
	host := s[strings.LastIndex(s, "@")+1:]
	if !strings.Contains(host, ".") {
		return false
	}
	ctx, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	gone := func(err error) bool {
		var d *net.DNSError
		return errors.As(err, &d) && d.IsNotFound
	}
	if _, err = net.DefaultResolver.LookupMX(ctx, host); !gone(err) {
		return true
	}
	if _, err = net.DefaultResolver.LookupHost(ctx, host); !gone(err) {
		return true // mail can also go straight to the domain itself
	}
	// before turning anyone away, make sure name lookups work here at all
	_, err = net.DefaultResolver.LookupMX(ctx, "gmail.com")
	return err != nil
}
func goodPassword(s string) bool { return len(s) >= 8 && len(s) <= 100 }

type newCustomer struct{ Name, Phone, Email, Pass string }

func unique(err error) error {
	var p *pq.Error
	if errors.As(err, &p) && p.Code == "23505" {
		if strings.Contains(p.Constraint, "email") {
			return UserError{"hasemail"}
		}
		return UserError{"hasphone"}
	}
	return err
}

func (a *App) accountRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/register", a.limit("register", 6, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name, Phone, Email, Password string
			Agree                        bool
		}
		if !read(w, r, &in) {
			return
		}
		in.Name, in.Phone, in.Email = strings.TrimSpace(in.Name), cleanPhone(in.Phone), strings.ToLower(strings.TrimSpace(in.Email))
		switch {
		case !between(in.Name, 3, 80):
			fail(w, UserError{"name"})
		case !phoneRE.MatchString(in.Phone):
			fail(w, UserError{"phone"})
		case !goodEmail(r.Context(), in.Email):
			fail(w, UserError{"email"})
		case !goodPassword(in.Password):
			fail(w, UserError{"password"})
		case !in.Agree:
			fail(w, UserError{"agree"})
		default:
			out, err := a.sendCode(r.Context(), "register", in.Phone, newCustomer{in.Name, in.Phone, in.Email, hashPassword(in.Password)}, true)
			send(w, out, err)
		}
	}))
	m.HandleFunc("POST /api/register/verify", a.limit("verify", 15, func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Ref, Code string }
		if !read(w, r, &in) {
			return
		}
		var c newCustomer
		_, err := a.checkCode(r.Context(), "register", in.Ref, in.Code, &c)
		id := 0
		if err == nil { // only the owner of the SIM gets this far, so it is safe to say "you already have an account"
			err = unique(a.store.db.QueryRow(`INSERT INTO customers(name,phone,email,pass) VALUES($1,$2,$3,$4) RETURNING id`, c.Name, c.Phone, c.Email, c.Pass).Scan(&id))
		}
		if err == nil {
			_, err = a.store.db.Exec(`UPDATE orders SET customer_id=$1 WHERE customer_id IS NULL AND phone=$2`, id, c.Phone)
		}
		if err == nil {
			err = a.signIn(w, r.Context(), id)
		}
		send(w, true, err)
	}))
	dummy := hashPassword("nobody has this password")
	m.HandleFunc("POST /api/login", a.limit("signin", 8, func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Login, Password string }
		if !read(w, r, &in) {
			return
		}
		phone, email := cleanPhone(in.Login), strings.ToLower(strings.TrimSpace(in.Login))
		if strings.Contains(email, "@") {
			phone = "-"
		}
		if !a.limits.ok("signin-as"+phone+email, 8) || !a.limits.ok("signin-all", 120) || len(in.Password) > 100 {
			reply(w, 429, map[string]string{"error": "slow"})
			return
		}
		id, pass, blocked := 0, dummy, false
		err := a.store.db.QueryRow(`SELECT id,pass,blocked FROM customers WHERE phone=$1 OR lower(email)=$2`, phone, email).Scan(&id, &pass, &blocked)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			fail(w, err)
			return
		}
		if ok := checkPassword(in.Password, pass); !ok || id == 0 { // same words and same time, whichever part was wrong
			fail(w, UserError{"signin"})
			return
		}
		if blocked {
			fail(w, UserError{"blocked"})
			return
		}
		send(w, true, a.signIn(w, r.Context(), id))
	}))
	m.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("customer"); err == nil {
			a.store.db.Exec(`DELETE FROM customer_sessions WHERE hash=$1`, hash(c.Value))
		}
		http.SetCookie(w, &http.Cookie{Name: "customer", Path: "/", MaxAge: -1, HttpOnly: true, Secure: a.https, SameSite: http.SameSiteLaxMode})
		reply(w, 200, true)
	})
	m.HandleFunc("POST /api/forgot", a.limit("forgot", 5, func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Phone string }
		if !read(w, r, &in) {
			return
		}
		in.Phone = cleanPhone(in.Phone)
		if !phoneRE.MatchString(in.Phone) {
			fail(w, UserError{"phone"})
			return
		}
		var n int
		err := a.store.db.QueryRow(`SELECT count(*) FROM customers WHERE phone=$1 AND NOT blocked`, in.Phone).Scan(&n)
		var out map[string]string
		if err == nil {
			out, err = a.sendCode(r.Context(), "forgot", in.Phone, 0, n == 1)
		}
		send(w, out, err)
	}))
	m.HandleFunc("POST /api/forgot/verify", a.limit("verify", 15, func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Ref, Code, Password string }
		if !read(w, r, &in) {
			return
		}
		if !goodPassword(in.Password) {
			fail(w, UserError{"password"})
			return
		}
		var x int
		phone, err := a.checkCode(r.Context(), "forgot", in.Ref, in.Code, &x)
		id := 0
		if err == nil {
			err = a.store.db.QueryRow(`UPDATE customers SET pass=$1 WHERE phone=$2 RETURNING id`, hashPassword(in.Password), phone).Scan(&id)
		}
		if err == nil { // whoever knew the old password is signed out everywhere
			_, err = a.store.db.Exec(`DELETE FROM customer_sessions WHERE customer_id=$1`, id)
		}
		if err == nil {
			err = a.signIn(w, r.Context(), id)
		}
		send(w, true, err)
	}))

	// ---- the customer's own page ----
	checkPass := func(u *Customer, p string) error {
		var pass string
		if err := a.store.db.QueryRow(`SELECT pass FROM customers WHERE id=$1`, u.ID).Scan(&pass); err != nil {
			return err
		}
		if len(p) > 100 || !checkPassword(p, pass) {
			return UserError{"oldpass"}
		}
		return nil
	}
	m.HandleFunc("POST /api/account/details", a.limit("details", 8, a.member(func(w http.ResponseWriter, r *http.Request, u *Customer) {
		var in struct{ Name, Email, Password string }
		if !read(w, r, &in) {
			return
		}
		in.Name, in.Email = strings.TrimSpace(in.Name), strings.ToLower(strings.TrimSpace(in.Email))
		var err error
		switch {
		case !between(in.Name, 3, 80):
			err = UserError{"name"}
		case in.Email != u.Email && !goodEmail(r.Context(), in.Email):
			err = UserError{"email"}
		case in.Email != u.Email: // a borrowed phone must not be enough to take the account over
			err = checkPass(u, in.Password)
		}
		if err == nil {
			_, err = a.store.db.Exec(`UPDATE customers SET name=$1,email=$2 WHERE id=$3`, in.Name, in.Email, u.ID)
			err = unique(err)
		}
		send(w, true, err)
	})))
	m.HandleFunc("POST /api/account/password", a.limit("details", 8, a.member(func(w http.ResponseWriter, r *http.Request, u *Customer) {
		var in struct{ Old, Password string }
		if !read(w, r, &in) {
			return
		}
		err := checkPass(u, in.Old)
		if err == nil && !goodPassword(in.Password) {
			err = UserError{"password"}
		}
		if err == nil {
			_, err = a.store.db.Exec(`UPDATE customers SET pass=$1 WHERE id=$2`, hashPassword(in.Password), u.ID)
		}
		if err == nil {
			c, _ := r.Cookie("customer")
			_, err = a.store.db.Exec(`DELETE FROM customer_sessions WHERE customer_id=$1 AND hash<>$2`, u.ID, hash(c.Value))
		}
		send(w, true, err)
	})))
	m.HandleFunc("POST /api/account/phone", a.limit("register", 6, a.member(func(w http.ResponseWriter, r *http.Request, u *Customer) {
		var in struct{ Phone, Password string }
		if !read(w, r, &in) {
			return
		}
		in.Phone = cleanPhone(in.Phone)
		err := checkPass(u, in.Password)
		if err == nil && (!phoneRE.MatchString(in.Phone) || in.Phone == u.Phone) {
			err = UserError{"phone"}
		}
		var out map[string]string
		if err == nil {
			out, err = a.sendCode(r.Context(), "phone"+strconv.Itoa(u.ID), in.Phone, 0, true)
		}
		send(w, out, err)
	})))
	m.HandleFunc("POST /api/account/phone/verify", a.limit("verify", 15, a.member(func(w http.ResponseWriter, r *http.Request, u *Customer) {
		var in struct{ Ref, Code string }
		if !read(w, r, &in) {
			return
		}
		var x int
		phone, err := a.checkCode(r.Context(), "phone"+strconv.Itoa(u.ID), in.Ref, in.Code, &x)
		if err == nil {
			_, err = a.store.db.Exec(`UPDATE customers SET phone=$1 WHERE id=$2`, phone, u.ID)
			err = unique(err)
		}
		send(w, true, err)
	})))
	m.HandleFunc("POST /api/account/address", a.limit("address", 20, a.member(func(w http.ResponseWriter, r *http.Request, u *Customer) {
		var in Address
		if !read(w, r, &in) {
			return
		}
		if err := in.check(); err != nil {
			fail(w, err)
			return
		}
		if in.Label = strings.TrimSpace(in.Label); !between(in.Label, 1, 30) {
			fail(w, UserError{"label"})
			return
		}
		res, err := a.store.db.Exec(`INSERT INTO addresses(customer_id,label,name,phone,district,thana,address,landmark,postcode) SELECT $1::int,$2,$3,$4,$5,$6,$7,$8,$9 WHERE (SELECT count(*) FROM addresses WHERE customer_id=$1)<10`, u.ID, in.Label, in.Name, in.Phone, in.District, in.Thana, in.Address, in.Landmark, in.Postcode)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				err = UserError{"full"}
			}
		}
		send(w, true, err)
	})))
	m.HandleFunc("POST /api/account/address/{id}/remove", a.member(func(w http.ResponseWriter, r *http.Request, u *Customer) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		_, err := a.store.db.Exec(`DELETE FROM addresses WHERE id=$1 AND customer_id=$2`, id, u.ID)
		send(w, true, err)
	}))
}

func (x *Address) check() error {
	for _, s := range []*string{&x.Name, &x.Thana, &x.Address, &x.Landmark, &x.Postcode} {
		*s = strings.TrimSpace(*s)
	}
	x.Phone, x.Postcode = cleanPhone(x.Phone), cleanDigits(x.Postcode)
	switch {
	case !between(x.Name, 3, 80):
		return UserError{"name"}
	case !phoneRE.MatchString(x.Phone):
		return UserError{"phone"}
	case !isDistrict[x.District]:
		return UserError{"district"}
	case !between(x.Thana, 2, 50):
		return UserError{"thana"}
	case !between(x.Address, 8, 140):
		return UserError{"address"}
	case !between(x.Landmark, 0, 100):
		return UserError{"landmark"}
	case x.Postcode != "" && !postRE.MatchString(x.Postcode):
		return UserError{"postcode"}
	}
	return nil
}
func (s *Store) addresses(ctx context.Context, id int) ([]Address, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,label,name,phone,district,thana,address,landmark,postcode FROM addresses WHERE customer_id=$1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Address{}
	for rows.Next() {
		var x Address
		if err := rows.Scan(&x.ID, &x.Label, &x.Name, &x.Phone, &x.District, &x.Thana, &x.Address, &x.Landmark, &x.Postcode); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
