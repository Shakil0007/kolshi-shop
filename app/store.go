package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"sort"
	"sync/atomic"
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
type Art struct {
	Kind  string `json:"kind"`
	A     string `json:"a"`
	B     string `json:"b"`
	C     string `json:"c"`
	Motif string `json:"motif"`
}
type Product struct {
	ID       string    `json:"id"`
	En       string    `json:"en"`
	Bn       string    `json:"bn"`
	Cat      string    `json:"cat"`
	Desc     string    `json:"desc"`
	DescBn   string    `json:"descBn"`
	Origin   string    `json:"origin"`
	Fabric   string    `json:"fabric"`
	FabricBn string    `json:"fabricBn"`
	Art      Art       `json:"art"`
	Flags    []string  `json:"flags"`
	Lead     int       `json:"lead"`
	Active   bool      `json:"active"`
	Sizes    []Size    `json:"sizes"`
	Images   []string  `json:"images"`
	Updated  time.Time `json:"-"`
}

func (p Product) From() int {
	m := p.Sizes[0].Price
	for _, z := range p.Sizes {
		m = min(m, z.Price)
	}
	return m
}
func (p Product) Was() int { // the old price of the cheapest size, if it is on offer
	for _, z := range p.Sizes {
		if z.Price == p.From() && z.Was > z.Price {
			return z.Was
		}
	}
	return 0
}
func (p Product) Stock() (n int) {
	for _, z := range p.Sizes {
		n += z.Stock
	}
	return
}
func (p Product) First() int { // the first size that can be bought
	for i, z := range p.Sizes {
		if z.Stock > 0 {
			return i
		}
	}
	return 0
}
func (p Product) Has(f string) bool {
	for _, x := range p.Flags {
		if x == f {
			return true
		}
	}
	return false
}
func (p Product) Img(w string) string {
	if len(p.Images) > 0 {
		return "/img/" + p.Images[0] + "-" + w + ".jpg"
	}
	return "/art/" + p.ID + ".svg?v=" + hash(p.Art.Kind + p.Art.A + p.Art.B + p.Art.C + p.Art.Motif + artVersion)[:8]
}

type Item struct {
	ID   string `json:"id"`
	Size int    `json:"size"`
	Qty  int    `json:"qty"`
}

// Extra holds the finer delivery wishes.
type Extra struct {
	Thana    string `json:"thana"`
	Landmark string `json:"landmark"`
	Postcode string `json:"postcode"`
	AltPhone string `json:"altPhone"`
	Place    string `json:"place"` // home or office
	Slot     string `json:"slot"`  // any, morning, afternoon or evening
	Gift     bool   `json:"gift"`
	GiftNote string `json:"giftNote"`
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
	Pay      string `json:"pay"`     // cod, or the number of a payment account
	Website  string `json:"website"` // a trap: people never see this field, bots fill it in
	Agree    bool   `json:"agree"`
	Extra
}
type OrderLine struct {
	ID    string `json:"id"`
	Size  int    `json:"size"`
	Name  string `json:"name"`
	Qty   int    `json:"qty"`
	Price int    `json:"price"`
}
type Event struct {
	Status string    `json:"status"`
	Place  string    `json:"place"`
	Note   string    `json:"note"`
	At     time.Time `json:"at"`
}
type Order struct {
	ID          string      `json:"id"`
	Token       string      `json:"token"`
	Name        string      `json:"name"`
	Phone       string      `json:"phone"`
	District    string      `json:"district"`
	Address     string      `json:"address"`
	Note        string      `json:"note"`
	Coupon      string      `json:"coupon"`
	Sub         int         `json:"sub"`
	Off         int         `json:"off"`
	Ship        int         `json:"ship"`
	Total       int         `json:"total"`
	Status      string      `json:"status"`
	WarehouseID int         `json:"warehouseId"`
	Warehouse   string      `json:"warehouse"`
	Courier     string      `json:"courier"`
	Tracking    string      `json:"tracking"`
	TrackingURL string      `json:"trackingUrl"`
	Rider       string      `json:"rider"`
	RiderPhone  string      `json:"riderPhone"`
	EtaFrom     time.Time   `json:"etaFrom"`
	EtaTo       time.Time   `json:"etaTo"`
	At          time.Time   `json:"at"`
	Lines       []OrderLine `json:"lines"`
	Events      []Event     `json:"events"`
	CustomerID  int         `json:"customerId"`
	Email       string      `json:"email"`
	Extra       Extra       `json:"extra"`
	PayStatus   string      `json:"payStatus"` // cod, unpaid, review, paid, rejected or refunded
	PayTo       PayAccount  `json:"payTo"`
	Payments    []Payment   `json:"payments"`
}

// UserError is safe to show to a shopper.
type UserError struct{ Code string }

func (e UserError) Error() string { return e.Code }

// Snapshot is the whole catalogue in memory, so a page needs no database call.
type Snapshot struct {
	All     []Product // hidden ones too, for the admin
	Live    []Product
	ByID    map[string]Product
	Coupons map[string]Coupon
	Updated time.Time
}
type Store struct {
	db   *sql.DB
	snap atomic.Pointer[Snapshot]
}

func open(url string) (*Store, error) {
	db, err := sql.Open("postgres", url)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	for i := 0; ; i++ {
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
	s := &Store{db: db}
	var n int
	if err = db.QueryRow(`SELECT count(*) FROM products`).Scan(&n); err != nil {
		return nil, err
	}
	if n == 0 {
		if err = s.seed(); err != nil {
			return nil, err
		}
	}
	return s, s.reload()
}

func (s *Store) seed() error {
	var ps []Product
	if err := json.Unmarshal(seed, &ps); err != nil {
		return err
	}
	for _, p := range ps {
		p.Active = true
		if err := s.saveProduct(context.Background(), p); err != nil {
			return err
		}
	}
	_, err := s.db.Exec(`INSERT INTO warehouses(name,city) SELECT 'Dhaka main store','Dhaka' WHERE NOT EXISTS(SELECT 1 FROM warehouses)`)
	return err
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

func (s *Store) reload() error {
	n := &Snapshot{ByID: map[string]Product{}, Coupons: map[string]Coupon{}}
	rows, err := s.db.Query(`SELECT p.id,en,bn,cat,descr,descr_bn,origin,fabric,fabric_bn,art,flags,lead_days,active,updated,
		(SELECT json_agg(json_build_object('label',label,'price',price,'was',was,'stock',stock) ORDER BY idx) FROM sizes WHERE product_id=p.id),
		(SELECT coalesce(json_agg(id ORDER BY pos),'[]') FROM images WHERE product_id=p.id)
		FROM products p ORDER BY pos`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var p Product
		var art, flags, sizes, images []byte
		if err := rows.Scan(&p.ID, &p.En, &p.Bn, &p.Cat, &p.Desc, &p.DescBn, &p.Origin, &p.Fabric, &p.FabricBn, &art, &flags, &p.Lead, &p.Active, &p.Updated, &sizes, &images); err != nil {
			return err
		}
		if err := errors.Join(json.Unmarshal(art, &p.Art), json.Unmarshal(flags, &p.Flags), json.Unmarshal(sizes, &p.Sizes), json.Unmarshal(images, &p.Images)); err != nil {
			return err
		}
		n.All = append(n.All, p)
		if p.Active {
			n.Live = append(n.Live, p)
			n.ByID[p.ID] = p
			if p.Updated.After(n.Updated) {
				n.Updated = p.Updated
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	cs, err := s.coupons()
	if err != nil {
		return err
	}
	for _, c := range cs {
		n.Coupons[c.Code] = c
	}
	s.snap.Store(n)
	return nil
}

func (s *Store) coupons() ([]Coupon, error) {
	rows, err := s.db.Query(`SELECT code,kind,value,min,cat,active,coalesce(ends::text,'') FROM coupons ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Coupon{}
	for rows.Next() {
		var c Coupon
		if err := rows.Scan(&c.Code, &c.Kind, &c.Value, &c.Min, &c.Cat, &c.Active, &c.Ends); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) saveProduct(ctx context.Context, p Product) error {
	art, _ := json.Marshal(p.Art)
	flags, _ := json.Marshal(p.Flags)
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO products(id,en,bn,cat,descr,descr_bn,origin,fabric,fabric_bn,art,flags,lead_days,active) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
			ON CONFLICT(id) DO UPDATE SET en=$2,bn=$3,cat=$4,descr=$5,descr_bn=$6,origin=$7,fabric=$8,fabric_bn=$9,art=$10,flags=$11,lead_days=$12,active=$13,updated=now()`,
			p.ID, p.En, p.Bn, p.Cat, p.Desc, p.DescBn, p.Origin, p.Fabric, p.FabricBn, string(art), string(flags), p.Lead, p.Active); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM sizes WHERE product_id=$1 AND idx>=$2`, p.ID, len(p.Sizes)); err != nil {
			return err
		}
		for i, z := range p.Sizes {
			if _, err := tx.Exec(`INSERT INTO sizes VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(product_id,idx) DO UPDATE SET label=$3,price=$4,was=$5,stock=$6`, p.ID, i, z.Label, z.Price, z.Was, z.Stock); err != nil {
				return err
			}
		}
		return nil
	})
}

func newID() string {
	const abc = "ABCDEFGHJKMNPQRSTVWXYZ23456789"
	b := make([]byte, 6)
	rand.Read(b)
	for i := range b {
		b[i] = abc[int(b[i])%len(abc)]
	}
	return "SM" + time.Now().Format("0601") + string(b)
}

// place saves the order and takes the stock in one transaction: both happen or neither does.
// Prices always come from the database, never from the browser.
func (s *Store) place(ctx context.Context, in OrderIn, u *Customer) (tok string, err error) {
	items := append([]Item{}, in.Items...)
	if len(items) == 0 || len(items) > 40 {
		return "", UserError{"empty"}
	}
	// a fixed lock order stops two orders from deadlocking
	sort.Slice(items, func(a, b int) bool {
		return items[a].ID < items[b].ID || items[a].ID == items[b].ID && items[a].Size < items[b].Size
	})
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, u.ID); err != nil {
			return err
		}
		// the same key sent twice (double tap, slow network) returns the first order
		err := tx.QueryRowContext(ctx, `SELECT token FROM orders WHERE idem=$1 AND customer_id=$2`, in.Key, u.ID).Scan(&tok)
		if err == nil || !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var recent int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM orders WHERE customer_id=$1 AND created_at>now()-interval '1 hour'`, u.ID).Scan(&recent); err != nil {
			return err
		}
		if recent >= 5 {
			return UserError{"many"}
		}
		payID, payStatus := sql.NullInt64{}, "cod"
		if in.Pay == "cod" {
			if on, err := s.codOn(ctx); err != nil || !on {
				return errors.Join(err, UserError{"pay"})
			}
		} else {
			payStatus = "unpaid"
			err := tx.QueryRowContext(ctx, `SELECT id FROM pay_accounts WHERE id::text=$1 AND active`, in.Pay).Scan(&payID)
			if errors.Is(err, sql.ErrNoRows) {
				return UserError{"pay"}
			} else if err != nil {
				return err
			}
		}
		extra, _ := json.Marshal(in.Extra)
		var ls []Line
		var ols []OrderLine
		lead := 0
		for i, it := range items {
			if it.Qty < 1 || it.Qty > maxQty || i > 0 && items[i-1].ID == it.ID && items[i-1].Size == it.Size {
				return UserError{"quantity"}
			}
			var cat, en, label string
			var p, stock, days int
			err := tx.QueryRowContext(ctx, `SELECT cat,en,label,price,stock,lead_days FROM sizes z JOIN products p ON p.id=z.product_id WHERE p.active AND p.id=$1 AND idx=$2 FOR UPDATE OF z`, it.ID, it.Size).Scan(&cat, &en, &label, &p, &stock, &days)
			if errors.Is(err, sql.ErrNoRows) {
				return UserError{"gone"}
			} else if err != nil {
				return err
			}
			if stock < it.Qty {
				return UserError{"stock:" + it.ID}
			}
			lead = max(lead, days)
			ls = append(ls, Line{cat, it.Qty, p})
			ols = append(ols, OrderLine{it.ID, it.Size, en + ", " + label, it.Qty, p})
		}
		q := price(ls, in.District, in.Coupon, s.snap.Load().Coupons, today())
		a, b := eta(time.Now(), in.District, lead)
		id := newID()
		tok = token(24)
		if _, err = tx.ExecContext(ctx, `INSERT INTO orders(id,token,idem,name,phone,district,address,note,coupon,sub,off,ship,total,eta_from,eta_to,customer_id,email,extra,pay_id,pay_status,warehouse_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,(SELECT min(id) FROM warehouses WHERE active))`,
			id, tok, in.Key, in.Name, in.Phone, in.District, in.Address, in.Note, in.Coupon, q.Sub, q.Off, *q.Ship, q.Total, a, b, u.ID, u.Email, string(extra), payID, payStatus); err != nil {
			return err
		}
		for _, l := range ols {
			if _, err = tx.ExecContext(ctx, `INSERT INTO order_items VALUES($1,$2,$3,$4,$5,$6)`, id, l.ID, l.Size, l.Name, l.Qty, l.Price); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `UPDATE sizes SET stock=stock-$1 WHERE product_id=$2 AND idx=$3`, l.Qty, l.ID, l.Size); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO events(order_id,status) VALUES($1,'placed')`, id)
		return err
	})
	if err == nil {
		err = s.reload()
	}
	return tok, err
}

func (s *Store) orders(ctx context.Context, where string, args ...any) ([]Order, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT o.id,token,o.name,phone,district,address,o.note,coupon,sub,off,ship,total,status,coalesce(warehouse_id,0),coalesce(w.name||', '||w.city,''),
		courier,tracking,tracking_url,rider,rider_phone,eta_from,eta_to,created_at,
		(SELECT json_agg(json_build_object('id',product_id,'size',idx,'name',i.name,'qty',qty,'price',price)) FROM order_items i WHERE order_id=o.id),
		(SELECT json_agg(json_build_object('status',e.status,'place',place,'note',e.note,'at',at) ORDER BY e.id DESC) FROM events e WHERE order_id=o.id),
		coalesce(customer_id,0),email,extra,pay_status,coalesce(a.id,0),coalesce(a.kind,''),coalesce(a.title,''),coalesce(a.number,''),coalesce(a.holder,''),coalesce(a.note,''),
		(SELECT coalesce(json_agg(json_build_object('id',p.id,'title',coalesce(b.title,''),'sender',sender,'trx',trx,'amount',amount,'status',p.status,'note',p.note,'at',p.at) ORDER BY p.id DESC),'[]') FROM payments p LEFT JOIN pay_accounts b ON b.id=p.pay_id WHERE order_id=o.id)
		FROM orders o LEFT JOIN warehouses w ON w.id=warehouse_id LEFT JOIN pay_accounts a ON a.id=o.pay_id `+where+` ORDER BY created_at DESC LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Order{}
	for rows.Next() {
		var o Order
		var l, e, x, ps []byte
		if err := rows.Scan(&o.ID, &o.Token, &o.Name, &o.Phone, &o.District, &o.Address, &o.Note, &o.Coupon, &o.Sub, &o.Off, &o.Ship, &o.Total, &o.Status, &o.WarehouseID, &o.Warehouse,
			&o.Courier, &o.Tracking, &o.TrackingURL, &o.Rider, &o.RiderPhone, &o.EtaFrom, &o.EtaTo, &o.At, &l, &e,
			&o.CustomerID, &o.Email, &x, &o.PayStatus, &o.PayTo.ID, &o.PayTo.Kind, &o.PayTo.Title, &o.PayTo.Number, &o.PayTo.Holder, &o.PayTo.Note, &ps); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal(l, &o.Lines), json.Unmarshal(e, &o.Events), json.Unmarshal(x, &o.Extra), json.Unmarshal(ps, &o.Payments)); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
func (s *Store) one(ctx context.Context, where string, args ...any) (Order, error) {
	os, err := s.orders(ctx, where, args...)
	if err == nil && len(os) == 0 {
		err = UserError{"notfound"}
	}
	if err != nil {
		return Order{}, err
	}
	return os[0], nil
}

// moveTx records one step of the parcel's journey, inside a transaction
func moveTx(ctx context.Context, tx *sql.Tx, id, to, place, note string) error {
	var now, pay string
	err := tx.QueryRowContext(ctx, `SELECT status,pay_status FROM orders WHERE id=$1 FOR UPDATE`, id).Scan(&now, &pay)
	if errors.Is(err, sql.ErrNoRows) {
		return UserError{"notfound"}
	} else if err != nil {
		return err
	}
	if !canMove(now, to) {
		return UserError{"step"}
	}
	if rank[to] > 0 && pay != "cod" && pay != "paid" { // a prepaid order moves only after its payment is approved
		return UserError{"unpaid"}
	}
	if to == "cancelled" || to == "returned" { // put the goods back on the shelf
		if pay == "review" {
			return UserError{"reviewfirst"}
		}
		if _, err = tx.ExecContext(ctx, `UPDATE sizes z SET stock=stock+qty FROM order_items i WHERE i.order_id=$1 AND z.product_id=i.product_id AND z.idx=i.idx`, id); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE orders SET status=$1 WHERE id=$2`, to, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO events(order_id,status,place,note) VALUES($1,$2,$3,$4)`, id, to, place, note)
	return err
}
func (s *Store) move(ctx context.Context, id, to, place, note string) error {
	err := s.tx(ctx, func(tx *sql.Tx) error { return moveTx(ctx, tx, id, to, place, note) })
	if err == nil && (to == "cancelled" || to == "returned") {
		err = s.reload()
	}
	return err
}

// sales feeds the Python service. No names, phones or addresses leave here.
func (s *Store) sales(ctx context.Context) ([]map[string]any, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT o.id,(now()::date-created_at::date),product_id,idx,qty,qty*price FROM orders o JOIN order_items i ON i.order_id=o.id WHERE status NOT IN('cancelled','returned') AND created_at>now()-interval '90 days'`)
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
