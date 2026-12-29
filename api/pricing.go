package main

import "math"

// Shop rules. Change prices of delivery and discounts here, in one place.
const (
	freeFrom  = 2500 // free delivery from this subtotal
	mixCount  = 4    // different products needed for the mixed basket discount
	mixPct    = 0.05
	shipDhaka = 60
	shipOther = 120
	maxQty    = 20
)

type Line struct {
	Product, Cat string
	Qty, Price   int
}

func (l Line) Sum() int { return l.Qty * l.Price }

// Coupon is an interface: each kind of coupon has its own behaviour.
type Coupon interface {
	Min() int
	Off(lines []Line) int
	FreeShip() bool
}
type base struct{ min int }

func (b base) Min() int       { return b.min }
func (b base) Off([]Line) int { return 0 }
func (b base) FreeShip() bool { return false }

type flat struct {
	base
	amount int
}

func (c flat) Off([]Line) int { return c.amount }

type category struct {
	base
	cat string
	pct float64
}

func (c category) Off(lines []Line) int {
	s := 0
	for _, l := range lines {
		if l.Cat == c.cat {
			s += l.Sum()
		}
	}
	return round(float64(s) * c.pct)
}

type freeShip struct{ base }

func (freeShip) FreeShip() bool { return true }

var coupons = map[string]Coupon{
	"HELLO50":  flat{base{500}, 50},
	"SPICE10":  category{base{300}, "spice", .10},
	"SHIPFREE": freeShip{base{800}},
}

type Quote struct {
	Sub       int    `json:"sub"`
	Mix       int    `json:"mix"`
	Off       int    `json:"off"`
	Ship      *int   `json:"ship"` // null until a district is chosen
	Total     int    `json:"total"`
	Coupon    string `json:"coupon"` // "", "ok", "invalid" or "min"
	CouponMin int    `json:"couponMin"`
}

func round(f float64) int { return int(math.Floor(f + .5)) }

func price(lines []Line, district, code string) Quote {
	q := Quote{}
	seen := map[string]bool{}
	for _, l := range lines {
		q.Sub += l.Sum()
		seen[l.Product] = true
	}
	if len(seen) >= mixCount {
		q.Mix = round(float64(q.Sub) * mixPct)
	}
	free := q.Sub >= freeFrom || len(lines) == 0
	if code != "" {
		c, found := coupons[code]
		switch {
		case !found:
			q.Coupon = "invalid"
		case q.Sub < c.Min():
			q.Coupon, q.CouponMin = "min", c.Min()
		default:
			q.Coupon = "ok"
			q.Off = min(c.Off(lines), q.Sub-q.Mix)
			free = free || c.FreeShip()
		}
	}
	q.Total = q.Sub - q.Mix - q.Off
	if free || district != "" {
		s := 0
		if !free {
			s = shipOther
			if district == "Dhaka" {
				s = shipDhaka
			}
		}
		q.Ship = &s
		q.Total += s
	}
	return q
}
