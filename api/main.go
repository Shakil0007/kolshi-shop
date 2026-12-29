// Kolshi API: products, prices, orders, stock and the admin panel.
package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type App struct {
	store                   *Store
	brain, password, secret string
	client                  *http.Client
	limits                  limiter
	trustProxy              bool
}

// limiter counts requests per visitor and action in one-minute windows
type limiter struct {
	sync.Mutex
	window int64
	hits   map[string]int
}

func (l *limiter) ok(key string, max int) bool {
	l.Lock()
	defer l.Unlock()
	if w := time.Now().Unix() / 60; w != l.window {
		l.window, l.hits = w, map[string]int{}
	}
	l.hits[key]++
	return l.hits[key] <= max
}

func (a *App) limit(name string, max int, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		if v := r.Header.Get("X-Real-IP"); a.trustProxy && v != "" {
			ip = v
		}
		if !a.limits.ok(name+ip, max) {
			reply(w, 429, map[string]string{"error": "slow"})
			return
		}
		h(w, r)
	}
}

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
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(v) != nil {
		reply(w, 400, map[string]string{"error": "json"})
		return false
	}
	return true
}

// ---- admin sign-in: a signed token that expires after 12 hours ----
func (a *App) sign(exp string) string {
	m := hmac.New(sha256.New, []byte(a.secret))
	m.Write([]byte("admin|" + exp))
	return hex.EncodeToString(m.Sum(nil))
}
func same(x, y string) bool {
	a, b := sha256.Sum256([]byte(x)), sha256.Sum256([]byte(y))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}
func (a *App) admin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		exp, sig, _ := strings.Cut(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
		t, _ := strconv.ParseInt(exp, 10, 64)
		if !same(sig, a.sign(exp)) || time.Now().Unix() > t {
			reply(w, 401, map[string]string{"error": "login"})
			return
		}
		h(w, r)
	}
}
func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password string }
	if !read(w, r, &in) {
		return
	}
	if !same(in.Password, a.password) {
		reply(w, 401, map[string]string{"error": "password"})
		return
	}
	exp := strconv.FormatInt(time.Now().Add(12*time.Hour).Unix(), 10)
	reply(w, 200, map[string]string{"token": exp + "." + a.sign(exp)})
}

// ---- calls to the Python service ----
func (a *App) ask(ctx context.Context, path string) ([]byte, error) {
	ctx, stop := context.WithTimeout(ctx, 1500*time.Millisecond)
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

// search falls back to a plain text match if the Python service is down, so the shop keeps selling
func (a *App) search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if utf8.RuneCountInString(q) > 60 {
		q = string([]rune(q)[:60])
	}
	if b, err := a.ask(r.Context(), "/search?q="+url.QueryEscape(q)); err == nil {
		reply(w, 200, json.RawMessage(b))
		return
	}
	ids := []string{}
	ps, err := a.store.products(r.Context())
	for _, p := range ps {
		if strings.Contains(strings.ToLower(p.En+" "+p.Bn+" "+p.Cat), strings.ToLower(strings.TrimSpace(q))) {
			ids = append(ids, p.ID)
		}
	}
	send(w, ids, err)
}
func (a *App) related(w http.ResponseWriter, r *http.Request) {
	b, err := a.ask(r.Context(), "/related/"+url.PathEscape(r.PathValue("id")))
	if err != nil {
		b = []byte("[]")
	}
	reply(w, 200, json.RawMessage(b))
}
func (a *App) insights(w http.ResponseWriter, r *http.Request) {
	b, err := a.ask(r.Context(), "/insights")
	if err != nil {
		reply(w, 503, map[string]string{"error": "brain"})
		return
	}
	reply(w, 200, json.RawMessage(b))
}

// ---- orders ----
var phone = regexp.MustCompile(`^01[3-9]\d{8}$`)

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

func (a *App) quote(w http.ResponseWriter, r *http.Request) {
	var in OrderIn
	if !read(w, r, &in) {
		return
	}
	ls, _, err := lines(r.Context(), a.store.db, in.Items, false)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, price(ls, in.District, strings.ToUpper(strings.TrimSpace(in.Coupon))))
}
func (a *App) order(w http.ResponseWriter, r *http.Request) {
	var in OrderIn
	if !read(w, r, &in) {
		return
	}
	in.Name, in.Address, in.Note = strings.TrimSpace(in.Name), strings.TrimSpace(in.Address), strings.TrimSpace(in.Note)
	in.Phone, in.Coupon = cleanPhone(in.Phone), strings.ToUpper(strings.TrimSpace(in.Coupon))
	switch {
	case !between(in.Name, 2, 80):
		fail(w, UserError{"name"})
	case !phone.MatchString(in.Phone):
		fail(w, UserError{"phone"})
	case !districts[in.District]:
		fail(w, UserError{"district"})
	case !between(in.Address, 6, 300) || !between(in.Note, 0, 200):
		fail(w, UserError{"address"})
	case !between(in.Key, 16, 64):
		fail(w, UserError{"key"})
	default:
		id, err := a.store.place(r.Context(), in)
		send(w, map[string]string{"id": id}, err)
	}
}

// track needs the phone number as well, so nobody can read other people's orders by guessing ids
func (a *App) track(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID, Phone string }
	if !read(w, r, &in) {
		return
	}
	os, err := a.store.orders(r.Context(), `WHERE o.id=$1 AND phone=$2`, strings.ToUpper(strings.TrimSpace(in.ID)), cleanPhone(in.Phone))
	if err == nil && len(os) == 0 {
		err = UserError{"notfound"}
	}
	if err != nil {
		fail(w, err)
		return
	}
	o := os[0]
	o.Phone, o.Address, o.Note = "", "", ""
	reply(w, 200, o)
}

var districts = map[string]bool{}

func init() {
	for _, d := range strings.Split("Bagerhat,Bandarban,Barguna,Barishal,Bhola,Bogura,Brahmanbaria,Chandpur,Chapainawabganj,Chattogram,Chuadanga,Cox's Bazar,Cumilla,Dhaka,Dinajpur,Faridpur,Feni,Gaibandha,Gazipur,Gopalganj,Habiganj,Jamalpur,Jashore,Jhalokathi,Jhenaidah,Joypurhat,Khagrachhari,Khulna,Kishoreganj,Kurigram,Kushtia,Lakshmipur,Lalmonirhat,Madaripur,Magura,Manikganj,Meherpur,Moulvibazar,Munshiganj,Mymensingh,Naogaon,Narail,Narayanganj,Narsingdi,Natore,Netrokona,Nilphamari,Noakhali,Pabna,Panchagarh,Patuakhali,Pirojpur,Rajbari,Rajshahi,Rangamati,Rangpur,Satkhira,Shariatpur,Sherpur,Sirajganj,Sunamganj,Sylhet,Tangail,Thakurgaon", ",") {
		districts[d] = true
	}
}

func (a *App) routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		send(w, map[string]bool{"ok": true}, a.store.db.PingContext(r.Context()))
	})
	m.HandleFunc("GET /api/products", func(w http.ResponseWriter, r *http.Request) {
		ps, err := a.store.products(r.Context())
		send(w, ps, err)
	})
	m.HandleFunc("GET /api/search", a.limit("search", 120, a.search))
	m.HandleFunc("GET /api/related/{id}", a.related)
	m.HandleFunc("POST /api/quote", a.limit("quote", 120, a.quote))
	m.HandleFunc("POST /api/orders", a.limit("order", 6, a.order))
	m.HandleFunc("POST /api/track", a.limit("track", 20, a.track))
	m.HandleFunc("POST /api/admin/login", a.limit("login", 5, a.login))
	m.HandleFunc("GET /api/admin/orders", a.admin(func(w http.ResponseWriter, r *http.Request) {
		os, err := a.store.orders(r.Context(), ``)
		send(w, os, err)
	}))
	m.HandleFunc("PATCH /api/admin/orders/{id}", a.admin(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Step int }
		if read(w, r, &in) {
			send(w, true, a.store.setStep(r.Context(), r.PathValue("id"), in.Step))
		}
	}))
	m.HandleFunc("PATCH /api/admin/products/{id}/{size}", a.admin(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Price, Stock int }
		i, err := strconv.Atoi(r.PathValue("size"))
		if err != nil {
			fail(w, UserError{"notfound"})
			return
		}
		if read(w, r, &in) {
			send(w, true, a.store.setSize(r.Context(), r.PathValue("id"), i, in.Price, in.Stock))
		}
	}))
	m.HandleFunc("GET /api/admin/insights", a.admin(a.insights))
	// for the Python service only: nginx never forwards /internal
	m.HandleFunc("GET /internal/sales", func(w http.ResponseWriter, r *http.Request) {
		if !same(r.Header.Get("X-Key"), a.secret) {
			reply(w, 401, map[string]string{"error": "key"})
			return
		}
		s, err := a.store.sales(r.Context())
		send(w, s, err)
	})
	return m
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func main() {
	a := &App{brain: env("BRAIN_URL", "http://localhost:8001"), password: os.Getenv("ADMIN_PASSWORD"), secret: os.Getenv("APP_SECRET"), client: &http.Client{}, trustProxy: os.Getenv("TRUST_PROXY") == "1"}
	if len(a.password) < 8 || len(a.secret) < 32 {
		log.Fatal("Set ADMIN_PASSWORD (8+ characters) and APP_SECRET (32+ characters) in the .env file")
	}
	s, err := open(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	a.store = s
	srv := &http.Server{Addr: ":" + env("PORT", "8080"), Handler: a.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second}
	log.Print("Kolshi API on ", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}
