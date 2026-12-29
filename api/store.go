package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"sort"
	"time"

	_ "github.com/lib/pq"
)

//go:embed schema.sql
var schema string

//go:embed seed.json
var seed []byte

type Size struct {
	Label string `json:"label"`
	Price int    `json:"price"`
	Was   int    `json:"was"`
	Stock int    `json:"stock"`
}
type Product struct {
	ID    string          `json:"id"`
	En    string          `json:"en"`
	Bn    string          `json:"bn"`
	Cat   string          `json:"cat"`
	Art   json.RawMessage `json:"art"`
	Tags  json.RawMessage `json:"tags"`
	Flags json.RawMessage `json:"flags"`
	Desc  string          `json:"desc"`
	Image string          `json:"image"`
	Sizes []Size          `json:"sizes"`
}
type Item struct {
	ID   string `json:"id"`
	Size int    `json:"size"`
	Qty  int    `json:"qty"`
}
type OrderIn struct {
	Items    []Item `json:"items"`
	District string `json:"district"`
	Coupon   string `json:"coupon"`
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Address  string `json:"address"`
	Note     string `json:"note"`
	Key      string `json:"key"`
}
type OrderLine struct {
	ID    string `json:"id"`
	Size  int    `json:"size"`
	Name  string `json:"name"`
	Qty   int    `json:"qty"`
	Price int    `json:"price"`
}
type Order struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Phone    string      `json:"phone,omitempty"`
	District string      `json:"district"`
	Address  string      `json:"address,omitempty"`
	Note     string      `json:"note,omitempty"`
	Total    int         `json:"total"`
	Step     int         `json:"step"` // 0 placed, 1 confirmed, 2 packed, 3 with rider, 4 delivered, -1 cancelled
	At       time.Time   `json:"at"`
	Lines    []OrderLine `json:"lines"`
}

// UserError is safe to show to a shopper.
type UserError struct{ Code string }

func (e UserError) Error() string { return e.Code }

type Store struct{ db *sql.DB }

func open(url string) (*Store, error) {
	db, err := sql.Open("postgres", url)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(20)
	for i := 0; ; i++ { // the database may still be starting
		if err = db.Ping(); err == nil {
			break
		}
		if i == 30 {
			return nil, err
		}
		time.Sleep(time.Second)
	}
	if _, err = db.Exec(schema); err != nil {
		return nil, err
	}
	s := &Store{db}
	var n int
	if err = db.QueryRow(`SELECT count(*) FROM products`).Scan(&n); err != nil || n > 0 {
		return s, err
	}
	return s, s.seed()
}

func (s *Store) seed() error {
	var ps []Product
	if err := json.Unmarshal(seed, &ps); err != nil {
		return err
	}
	return s.tx(context.Background(), func(tx *sql.Tx) error {
		for _, p := range ps {
			if _, err := tx.Exec(`INSERT INTO products(id,en,bn,cat,art,tags,flags,descr,image) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
				p.ID, p.En, p.Bn, p.Cat, string(p.Art), string(p.Tags), string(p.Flags), p.Desc, p.Image); err != nil {
				return err
			}
			for i, z := range p.Sizes {
				if _, err := tx.Exec(`INSERT INTO sizes VALUES($1,$2,$3,$4,$5,$6)`, p.ID, i, z.Label, z.Price, z.Was, z.Stock); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (s *Store) tx(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) products(ctx context.Context) ([]Product, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT p.id,en,bn,cat,art,tags,flags,descr,image,label,price,was,stock
		FROM products p JOIN sizes z ON z.product_id=p.id WHERE active ORDER BY pos,idx`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Product{}
	for rows.Next() {
		var p Product
		var z Size
		var a, t, f []byte
		if err := rows.Scan(&p.ID, &p.En, &p.Bn, &p.Cat, &a, &t, &f, &p.Desc, &p.Image, &z.Label, &z.Price, &z.Was, &z.Stock); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || out[n-1].ID != p.ID {
			p.Art, p.Tags, p.Flags = a, t, f
			out = append(out, p)
		}
		last := &out[len(out)-1]
		last.Sizes = append(last.Sizes, z)
	}
	return out, rows.Err()
}

type querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// lines reads prices from the database. A price sent by the browser is never trusted.
func lines(ctx context.Context, q querier, items []Item, lock bool) ([]Line, []OrderLine, error) {
	if len(items) == 0 || len(items) > 60 {
		return nil, nil, UserError{"empty"}
	}
	items = append([]Item{}, items...)
	// a fixed lock order stops two orders from deadlocking
	sort.Slice(items, func(a, b int) bool {
		return items[a].ID < items[b].ID || items[a].ID == items[b].ID && items[a].Size < items[b].Size
	})
	query := `SELECT cat,en,label,price,stock FROM sizes z JOIN products p ON p.id=z.product_id WHERE p.active AND p.id=$1 AND idx=$2`
	if lock {
		query += ` FOR UPDATE OF z`
	}
	var ls []Line
	var os []OrderLine
	for i, it := range items {
		if it.Qty < 1 || it.Qty > maxQty || i > 0 && items[i-1].ID == it.ID && items[i-1].Size == it.Size {
			return nil, nil, UserError{"quantity"}
		}
		var cat, en, label string
		var p, stock int
		err := q.QueryRowContext(ctx, query, it.ID, it.Size).Scan(&cat, &en, &label, &p, &stock)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, UserError{"gone"}
		} else if err != nil {
			return nil, nil, err
		}
		if lock && stock < it.Qty {
			return nil, nil, UserError{"stock:" + it.ID}
		}
		ls = append(ls, Line{it.ID, cat, it.Qty, p})
		os = append(os, OrderLine{it.ID, it.Size, en + " " + label, it.Qty, p})
	}
	return ls, os, nil
}

func newID() string {
	const abc = "ABCDEFGHJKMNPQRSTVWXYZ23456789"
	b := make([]byte, 6)
	rand.Read(b)
	for i := range b {
		b[i] = abc[int(b[i])%len(abc)]
	}
	return "KL" + time.Now().Format("0601") + string(b)
}

// place saves the order and takes the stock in one transaction: both happen or neither does.
func (s *Store) place(ctx context.Context, in OrderIn) (string, error) {
	id := ""
	err := s.tx(ctx, func(tx *sql.Tx) error {
		// the same key sent twice (double tap, slow network) returns the first order
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, in.Key); err != nil {
			return err
		}
		err := tx.QueryRowContext(ctx, `SELECT id FROM orders WHERE idem=$1`, in.Key).Scan(&id)
		if err == nil || !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		ls, os, err := lines(ctx, tx, in.Items, true)
		if err != nil {
			return err
		}
		q := price(ls, in.District, in.Coupon)
		id = newID()
		if _, err = tx.ExecContext(ctx, `INSERT INTO orders(id,idem,name,phone,district,address,note,coupon,sub,mix,off,ship,total) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
			id, in.Key, in.Name, in.Phone, in.District, in.Address, in.Note, in.Coupon, q.Sub, q.Mix, q.Off, *q.Ship, q.Total); err != nil {
			return err
		}
		for _, l := range os {
			if _, err = tx.ExecContext(ctx, `INSERT INTO order_items VALUES($1,$2,$3,$4,$5,$6)`, id, l.ID, l.Size, l.Name, l.Qty, l.Price); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `UPDATE sizes SET stock=stock-$1 WHERE product_id=$2 AND idx=$3`, l.Qty, l.ID, l.Size); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

func (s *Store) orders(ctx context.Context, where string, args ...any) ([]Order, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT o.id,o.name,phone,district,address,note,total,step,created_at,
		(SELECT json_agg(json_build_object('id',product_id,'size',idx,'name',i.name,'qty',qty,'price',price)) FROM order_items i WHERE order_id=o.id)
		FROM orders o `+where+` ORDER BY created_at DESC LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Order{}
	for rows.Next() {
		var o Order
		var l []byte
		if err := rows.Scan(&o.ID, &o.Name, &o.Phone, &o.District, &o.Address, &o.Note, &o.Total, &o.Step, &o.At, &l); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(l, &o.Lines); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// setStep moves an order. Allowed: one step forward, or cancel before the rider has it.
func (s *Store) setStep(ctx context.Context, id string, step int) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var now int
		err := tx.QueryRowContext(ctx, `SELECT step FROM orders WHERE id=$1 FOR UPDATE`, id).Scan(&now)
		if errors.Is(err, sql.ErrNoRows) {
			return UserError{"notfound"}
		} else if err != nil {
			return err
		}
		cancel := step == -1 && now >= 0 && now < 3
		if !cancel && !(now >= 0 && now < 4 && step == now+1) {
			return UserError{"step"}
		}
		if cancel { // put the goods back on the shelf
			if _, err = tx.ExecContext(ctx, `UPDATE sizes z SET stock=stock+qty FROM order_items i WHERE i.order_id=$1 AND z.product_id=i.product_id AND z.idx=i.idx`, id); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE orders SET step=$1 WHERE id=$2`, step, id)
		return err
	})
}

func (s *Store) setSize(ctx context.Context, id string, idx, price, stock int) error {
	if price < 1 || price > 1_000_000 || stock < 0 || stock > 1_000_000 {
		return UserError{"number"}
	}
	r, err := s.db.ExecContext(ctx, `UPDATE sizes SET was=CASE WHEN was>$1 THEN was ELSE 0 END,price=$1,stock=$2 WHERE product_id=$3 AND idx=$4`, price, stock, id, idx)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return UserError{"notfound"}
	}
	return nil
}

// sales feeds the Python service. No names, phones or addresses leave here.
func (s *Store) sales(ctx context.Context) ([]map[string]any, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT o.id,(now()::date-created_at::date),product_id,idx,qty,qty*price FROM orders o JOIN order_items i ON i.order_id=o.id WHERE step>=0 AND created_at>now()-interval '90 days'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var o, p string
		var ago, idx, qty, sum int
		if err := rows.Scan(&o, &ago, &p, &idx, &qty, &sum); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"order": o, "ago": ago, "id": p, "size": idx, "qty": qty, "sum": sum})
	}
	return out, rows.Err()
}
