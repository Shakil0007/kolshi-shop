package main

import (
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

func token(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
func hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func same(a, b string) bool {
	x, y := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(x[:], y[:]) == 1
}

// ---- passwords: PBKDF2-SHA256, 600,000 rounds ----
const rounds = 600_000

func hashPassword(p string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	k, err := pbkdf2.Key(sha256.New, p, salt, rounds, 32)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%d.%x.%x", rounds, salt, k)
}
func checkPassword(p, stored string) bool {
	f := strings.Split(stored, ".")
	if len(f) != 3 {
		return false
	}
	n, _ := strconv.Atoi(f[0])
	salt, _ := hex.DecodeString(f[1])
	want, _ := hex.DecodeString(f[2])
	k, err := pbkdf2.Key(sha256.New, p, salt, n, 32)
	return err == nil && subtle.ConstantTimeCompare(k, want) == 1
}

// ---- two-step sign-in: RFC 6238 codes from an authenticator app ----
var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func totpAt(secret []byte, step int64) string {
	var m [8]byte
	binary.BigEndian.PutUint64(m[:], uint64(step))
	h := hmac.New(sha1.New, secret)
	h.Write(m[:])
	s := h.Sum(nil)
	o := s[len(s)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(s[o:])&0x7fffffff)%1_000_000)
}

// checkTOTP returns the time step that matched, or 0. A step at or before last was already used.
func checkTOTP(secret []byte, code string, last int64, now time.Time) int64 {
	step := now.Unix() / 30
	for s := step - 1; s <= step+1; s++ {
		if s > last && same(totpAt(secret, s), strings.TrimSpace(code)) {
			return s
		}
	}
	return 0
}

// seal and unseal keep the authenticator secret encrypted in the database
func gcm(key string) cipher.AEAD {
	k := sha256.Sum256([]byte("totp|" + key))
	b, _ := aes.NewCipher(k[:])
	g, _ := cipher.NewGCM(b)
	return g
}
func seal(key string, data []byte) string {
	g := gcm(key)
	n := make([]byte, g.NonceSize())
	rand.Read(n)
	return hex.EncodeToString(g.Seal(n, n, data, nil))
}
func unseal(key, s string) ([]byte, error) {
	g := gcm(key)
	b, err := hex.DecodeString(s)
	if err != nil || len(b) < g.NonceSize() {
		return nil, errors.New("bad secret")
	}
	return g.Open(nil, b[:g.NonceSize()], b[g.NonceSize():], nil)
}

// ---- request limits: counts per visitor and action in one-minute windows ----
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

func (a *App) ip(r *http.Request) string {
	if v := r.Header.Get("X-Real-IP"); a.https && net.ParseIP(v) != nil {
		return v // set by Caddy, which is the only way in when the shop is live
	}
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	return h
}
func (a *App) limit(name string, max int, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.limits.ok(name+a.ip(r), max) {
			w.Header().Set("Retry-After", "60")
			reply(w, 429, map[string]string{"error": "slow"})
			return
		}
		h(w, r)
	}
}

const csp = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; manifest-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

// guard wraps every request: headers, body size, crash safety, cross-site protection and compression
func (a *App) guard(next http.Handler) http.Handler {
	next = http.NewCrossOriginProtection().Handler(next) // blocks forged requests from other sites
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if e := recover(); e != nil && e != http.ErrAbortHandler {
				log.Print("panic: ", e)
				http.Error(w, "Something went wrong", 500)
			}
		}()
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-site")
		if a.https {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if !a.limits.ok("all"+a.ip(r), 600) {
			h.Set("Retry-After", "60")
			http.Error(w, "Too many requests", 429)
			return
		}
		size := int64(64 << 10)
		if strings.HasPrefix(r.URL.Path, "/admin/api/images/") {
			size = 8 << 20
		}
		r.Body = http.MaxBytesReader(w, r.Body, size)
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") && !strings.HasPrefix(r.URL.Path, "/img/") && !strings.HasSuffix(r.URL.Path, ".woff2") && !strings.HasSuffix(r.URL.Path, ".jpg") {
			z := zips.Get().(*gzip.Writer)
			g := &zipped{ResponseWriter: w, z: z}
			defer func() { g.done(); zips.Put(z) }()
			w = g
		}
		next.ServeHTTP(w, r)
	})
}

var zips = sync.Pool{New: func() any { return gzip.NewWriter(io.Discard) }}

type zipped struct {
	http.ResponseWriter
	z           *gzip.Writer
	wrote, skip bool
}

func (g *zipped) WriteHeader(c int) {
	if !g.wrote {
		g.wrote = true
		g.skip = c == 204 || c == 304 || c >= 300 && c < 400
		if !g.skip {
			g.Header().Set("Content-Encoding", "gzip")
			g.Header().Add("Vary", "Accept-Encoding")
			g.Header().Del("Content-Length")
			g.z.Reset(g.ResponseWriter)
		}
	}
	g.ResponseWriter.WriteHeader(c)
}
func (g *zipped) Write(b []byte) (int, error) {
	if !g.wrote {
		if g.Header().Get("Content-Type") == "" {
			g.Header().Set("Content-Type", http.DetectContentType(b))
		}
		g.WriteHeader(200)
	}
	if g.skip {
		return g.ResponseWriter.Write(b)
	}
	return g.z.Write(b)
}
func (g *zipped) done() {
	if g.wrote && !g.skip {
		g.z.Close()
	}
}
