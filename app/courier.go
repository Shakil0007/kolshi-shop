package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Courier is the one shape every delivery company fits into. To add a company that has
// an API, write one more type with a Book method and list it in newCouriers.
type Courier interface {
	Name() string
	Auto() bool // true if booking happens through an API
	Book(ctx context.Context, o Order) (code string, err error)
}

// manual: booked in the company's own app or website. The shop types in the tracking details.
type manual string

func (m manual) Name() string { return string(m) }
func (manual) Auto() bool     { return false }
func (manual) Book(context.Context, Order) (string, error) {
	return "", UserError{"manual"}
}

// pathao: the Pathao Courier merchant API
type pathao struct {
	base, id, secret, user, pass string
	store                        int
	client                       *http.Client
	mu                           sync.Mutex
	token                        string
	until                        time.Time
}

func (p *pathao) Name() string { return "Pathao" }
func (p *pathao) Auto() bool   { return true }
func (p *pathao) post(ctx context.Context, path, token string, in, out any) error {
	b, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, "POST", p.base+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("pathao %s: %s", path, res.Status) // the body can hold buyer details, so it is not logged
	}
	return json.Unmarshal(body, out)
}
func (p *pathao) Book(ctx context.Context, o Order) (string, error) {
	ctx, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	p.mu.Lock()
	defer p.mu.Unlock()
	if time.Now().After(p.until) {
		var t struct {
			Token   string `json:"access_token"`
			Expires int    `json:"expires_in"`
		}
		if err := p.post(ctx, "/aladdin/api/v1/issue-token", "", map[string]string{"client_id": p.id, "client_secret": p.secret, "username": p.user, "password": p.pass, "grant_type": "password"}, &t); err != nil {
			return "", err
		}
		if t.Token == "" {
			return "", errors.New("pathao: no token")
		}
		p.token, p.until = t.Token, time.Now().Add(time.Duration(t.Expires)*time.Second-time.Minute)
	}
	n := 0
	for _, l := range o.Lines {
		n += l.Qty
	}
	var out struct {
		Data struct {
			ID string `json:"consignment_id"`
		} `json:"data"`
	}
	err := p.post(ctx, "/aladdin/api/v1/orders", p.token, map[string]any{
		"store_id": p.store, "merchant_order_id": o.ID, "recipient_name": o.Name, "recipient_phone": o.Phone,
		"recipient_address": o.Address + ", " + o.District, "delivery_type": 48, "item_type": 2,
		"special_instruction": o.Note, "item_quantity": n, "item_weight": 0.5, "amount_to_collect": o.Collect()}, &out)
	if err == nil && out.Data.ID == "" {
		err = errors.New("pathao: no consignment id")
	}
	return out.Data.ID, err
}

// Collect is what the rider takes in cash: nothing if the order is already paid
func (o Order) Collect() int {
	if o.PayStatus == "cod" {
		return o.Total
	}
	return 0
}

func newCouriers(env func(string, string) string) []Courier {
	out := []Courier{}
	store, _ := strconv.Atoi(env("PATHAO_STORE_ID", ""))
	if env("PATHAO_CLIENT_ID", "") != "" && store > 0 {
		out = append(out, &pathao{base: env("PATHAO_URL", "https://api-hermes.pathao.com"), id: env("PATHAO_CLIENT_ID", ""), secret: env("PATHAO_CLIENT_SECRET", ""),
			user: env("PATHAO_USERNAME", ""), pass: env("PATHAO_PASSWORD", ""), store: store, client: &http.Client{}})
	} else {
		out = append(out, manual("Pathao"))
	}
	return append(out, manual("Uber"), manual("Daraz"), manual("Steadfast"), manual("RedX"), manual("Own rider"))
}

// goodLink lets only real courier sites through, so a tracking link can never send a buyer to a fake page
func goodLink(s string) bool {
	if s == "" {
		return true
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	for _, d := range []string{"pathao.com", "uber.com", "daraz.com.bd", "steadfast.com.bd", "redx.com.bd"} {
		if u.Hostname() == d || strings.HasSuffix(u.Hostname(), "."+d) {
			return true
		}
	}
	return false
}

// what Pathao calls each step, and what the shop calls it
var pathaoEvents = map[string]string{
	"order.picked": "shipped", "order.at-the-sorting-hub": "hub", "order.in-transit": "hub", "order.received-at-last-mile-hub": "hub",
	"order.assigned-for-delivery": "out", "order.delivered": "delivered", "order.returned": "returned",
}

func (a *App) pathaoHook(w http.ResponseWriter, r *http.Request) {
	if len(a.hookSecret) < 16 || !same(r.Header.Get("X-PATHAO-Signature"), a.hookSecret) {
		reply(w, 401, map[string]string{"error": "signature"})
		return
	}
	var in struct {
		Event string `json:"event"`
		Order string `json:"merchant_order_id"`
		Code  string `json:"consignment_id"`
	}
	if !read(w, r, &in) {
		return
	}
	if to := pathaoEvents[in.Event]; to != "" {
		o, err := a.store.one(r.Context(), `WHERE o.id=$1 AND courier='Pathao' AND tracking=$2`, in.Order, in.Code)
		if err == nil {
			err = a.store.move(r.Context(), o.ID, to, map[string]string{"hub": "Pathao hub"}[to], "")
		}
		var u UserError
		if err != nil && !errors.As(err, &u) { // unknown or repeated events are fine. A database fault is not: Pathao will retry
			fail(w, err)
			return
		}
	}
	w.Header().Set("X-Pathao-Merchant-Webhook-Integration-Secret", a.hookReply)
	reply(w, 202, true)
}
