package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// PayAccount is a wallet or bank account of the shop that buyers send money to.
type PayAccount struct {
	ID     int    `json:"id"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Number string `json:"number"`
	Holder string `json:"holder"`
	Note   string `json:"note"`
	Active bool   `json:"active"`
}
type Payment struct {
	ID     int       `json:"id"`
	Title  string    `json:"title"`
	Sender string    `json:"sender"`
	Trx    string    `json:"trx"`
	Amount int       `json:"amount"`
	Status string    `json:"status"`
	Note   string    `json:"note"`
	At     time.Time `json:"at"`
}

var payKinds = []string{"bkash", "nagad", "rocket", "dbbl", "bank"}
var trxRE = regexp.MustCompile(`^[A-Z0-9-]{6,40}$`)
var postRE = regexp.MustCompile(`^\d{4}$`)

const payHours = 24 // an unpaid order gives its stock back after this

func (s *Store) payAccounts(ctx context.Context, all bool) ([]PayAccount, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,kind,title,number,holder,note,active FROM pay_accounts WHERE active OR $1 ORDER BY id`, all)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PayAccount{}
	for rows.Next() {
		var p PayAccount
		if err := rows.Scan(&p.ID, &p.Kind, &p.Title, &p.Number, &p.Holder, &p.Note, &p.Active); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (s *Store) codOn(ctx context.Context) (bool, error) {
	v := "on"
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key='cod'`).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return v == "on", err
}

// pay: the buyer says "I sent the money, here is the transaction id". Nothing is confirmed until the shop checks it.
func (a *App) pay(w http.ResponseWriter, r *http.Request, u *Customer) {
	var in struct {
		Sender, Trx string
		Amount      int
	}
	if !read(w, r, &in) {
		return
	}
	in.Trx = strings.ToUpper(strings.Join(strings.Fields(in.Trx), ""))
	in.Sender = strings.TrimSpace(in.Sender)
	if !trxRE.MatchString(in.Trx) {
		fail(w, UserError{"trx"})
		return
	}
	if !between(in.Sender, 4, 40) {
		fail(w, UserError{"sender"})
		return
	}
	if in.Amount < 1 || in.Amount > 10_000_000 {
		fail(w, UserError{"amount"})
		return
	}
	err := a.store.tx(r.Context(), func(tx *sql.Tx) error {
		var id, status, pay string
		var acc sql.NullInt64
		err := tx.QueryRow(`SELECT id,status,pay_status,pay_id FROM orders WHERE token=$1 AND customer_id=$2 FOR UPDATE`, r.PathValue("token"), u.ID).Scan(&id, &status, &pay, &acc)
		if errors.Is(err, sql.ErrNoRows) {
			return UserError{"notfound"}
		} else if err != nil {
			return err
		}
		if status != "placed" || pay != "unpaid" && pay != "rejected" {
			return UserError{"paydone"}
		}
		if _, err = tx.Exec(`INSERT INTO payments(order_id,pay_id,sender,trx,amount) VALUES($1,$2,$3,$4,$5)`, id, acc, in.Sender, in.Trx, in.Amount); err != nil {
			if errors.Is(unique(err), UserError{"hasphone"}) {
				return UserError{"trxused"}
			}
			return err
		}
		_, err = tx.Exec(`UPDATE orders SET pay_status='review' WHERE id=$1`, id)
		return err
	})
	send(w, true, err)
}

// review: the shop owner compared the transaction id with the real statement
func (s *Store) review(ctx context.Context, id int, ok bool, note string) (order string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var pay, status string
		err := tx.QueryRow(`SELECT o.id,o.pay_status,o.status FROM orders o JOIN payments p ON p.order_id=o.id WHERE p.id=$1 AND p.status='review' FOR UPDATE`, id).Scan(&order, &pay, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return UserError{"reviewed"}
		} else if err != nil {
			return err
		}
		word := "rejected"
		if ok {
			word = "paid"
		}
		if _, err = tx.Exec(`UPDATE payments SET status=$1,note=$2,reviewed_at=now() WHERE id=$3`, word, note, id); err != nil {
			return err
		}
		if _, err = tx.Exec(`UPDATE orders SET pay_status=$1 WHERE id=$2`, word, order); err != nil {
			return err
		}
		if ok && status == "placed" {
			return moveTx(ctx, tx, order, "confirmed", "", "")
		}
		return nil
	})
	return
}

// cancelUnpaid frees the stock of orders whose payment never came
func (s *Store) cancelUnpaid(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM orders o WHERE status='placed' AND pay_status IN('unpaid','rejected') AND greatest(created_at,(SELECT max(reviewed_at) FROM payments WHERE order_id=o.id))<now()-make_interval(hours=>$1)`, payHours)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if err := s.move(ctx, id, "cancelled", "", "No payment arrived in time."); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (a *App) cancelMine(w http.ResponseWriter, r *http.Request, u *Customer) {
	var id string
	err := a.store.db.QueryRow(`SELECT id FROM orders WHERE token=$1 AND customer_id=$2 AND status='placed' AND pay_status IN('cod','unpaid','rejected')`, r.PathValue("token"), u.ID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = UserError{"toolate"}
	}
	if err == nil {
		err = a.store.move(r.Context(), id, "cancelled", "", "Cancelled by the buyer.")
	}
	send(w, true, err)
}

func (a *App) paymentAdmin(api func(string, http.HandlerFunc)) {
	api("GET /payments", func(w http.ResponseWriter, r *http.Request) {
		os, err := a.store.orders(r.Context(), `WHERE o.id IN(SELECT order_id FROM payments)`)
		send(w, os, err)
	})
	api("POST /payments/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			OK   bool
			Note string
		}
		if !read(w, r, &in) {
			return
		}
		in.Note = strings.TrimSpace(in.Note)
		if !between(in.Note, 0, 200) || !in.OK && in.Note == "" {
			fail(w, UserError{"reason"})
			return
		}
		id, _ := strconv.Atoi(r.PathValue("id"))
		order, err := a.store.review(r.Context(), id, in.OK, in.Note)
		if err == nil {
			a.audit(r, map[bool]string{true: "payment approved", false: "payment rejected"}[in.OK], order)
		}
		send(w, true, err)
	})
	api("POST /orders/{id}/refunded", func(w http.ResponseWriter, r *http.Request) {
		res, err := a.store.db.Exec(`UPDATE orders SET pay_status='refunded' WHERE id=$1 AND pay_status='paid' AND status IN('cancelled','returned')`, r.PathValue("id"))
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				err = UserError{"step"}
			} else {
				a.audit(r, "refund recorded", r.PathValue("id"))
			}
		}
		send(w, true, err)
	})
	api("GET /pay-accounts", func(w http.ResponseWriter, r *http.Request) {
		ps, err := a.store.payAccounts(r.Context(), true)
		cod, e2 := a.store.codOn(r.Context())
		send(w, map[string]any{"accounts": ps, "cod": cod}, errors.Join(err, e2))
	})
	api("PUT /pay-accounts/{id}", func(w http.ResponseWriter, r *http.Request) {
		var p PayAccount
		if !read(w, r, &p) {
			return
		}
		for _, s := range []*string{&p.Title, &p.Number, &p.Holder, &p.Note} {
			*s = strings.TrimSpace(*s)
		}
		if !slices.Contains(payKinds, p.Kind) || !between(p.Title, 2, 60) || !between(p.Number, 5, 40) || !between(p.Holder, 0, 80) || !between(p.Note, 0, 200) {
			fail(w, UserError{"payacc"})
			return
		}
		id, _ := strconv.Atoi(r.PathValue("id"))
		var err error
		if id == 0 {
			_, err = a.store.db.Exec(`INSERT INTO pay_accounts(kind,title,number,holder,note,active) VALUES($1,$2,$3,$4,$5,$6)`, p.Kind, p.Title, p.Number, p.Holder, p.Note, p.Active)
		} else {
			_, err = a.store.db.Exec(`UPDATE pay_accounts SET kind=$1,title=$2,number=$3,holder=$4,note=$5,active=$6 WHERE id=$7`, p.Kind, p.Title, p.Number, p.Holder, p.Note, p.Active, id)
		}
		a.audit(r, "payment account saved", p.Title+" "+p.Number)
		send(w, true, err)
	})
	api("PUT /cod", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ On bool }
		if !read(w, r, &in) {
			return
		}
		v := map[bool]string{true: "on", false: "off"}[in.On]
		_, err := a.store.db.Exec(`INSERT INTO settings VALUES('cod',$1) ON CONFLICT(key) DO UPDATE SET value=$1`, v)
		a.audit(r, "cash on delivery "+v, "")
		send(w, true, err)
	})
	api("GET /customers", func(w http.ResponseWriter, r *http.Request) {
		rows, err := a.store.db.Query(`SELECT c.id,c.name,c.phone,c.email,blocked,c.created_at,count(o.id),coalesce(sum(o.total) FILTER(WHERE o.status='delivered'),0) FROM customers c LEFT JOIN orders o ON o.customer_id=c.id GROUP BY c.id ORDER BY c.id DESC LIMIT 500`)
		if err != nil {
			fail(w, err)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id, n, spent int
			var name, phone, email string
			var blocked bool
			var at time.Time
			if err = rows.Scan(&id, &name, &phone, &email, &blocked, &at, &n, &spent); err != nil {
				break
			}
			out = append(out, map[string]any{"id": id, "name": name, "phone": phone, "email": email, "blocked": blocked, "at": at, "orders": n, "spent": spent})
		}
		send(w, out, errors.Join(err, rows.Err()))
	})
	api("POST /customers/{id}/block", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ On bool }
		if !read(w, r, &in) {
			return
		}
		id, _ := strconv.Atoi(r.PathValue("id"))
		_, err := a.store.db.Exec(`UPDATE customers SET blocked=$1 WHERE id=$2`, in.On, id)
		if err == nil && in.On {
			_, err = a.store.db.Exec(`DELETE FROM customer_sessions WHERE customer_id=$1`, id)
		}
		a.audit(r, map[bool]string{true: "customer blocked", false: "customer unblocked"}[in.On], strconv.Itoa(id))
		send(w, true, err)
	})
}

func (a *App) housekeeping() {
	for {
		if err := a.store.cancelUnpaid(context.Background()); err != nil {
			log.Print("cancel unpaid: ", err)
		}
		if _, err := a.store.db.Exec(`DELETE FROM otps WHERE created_at<now()-interval '2 days'`); err != nil {
			log.Print("old codes: ", err)
		}
		time.Sleep(10 * time.Minute)
	}
}
