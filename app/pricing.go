package main

import (
	"math"
	"time"
)

// Shop rules live here, in one place.
const (
	freeFrom  = 3000 // free delivery from this subtotal
	shipDhaka = 70
	shipOther = 130
	maxQty    = 10
)

type Line struct {
	Cat        string
	Qty, Price int
}

func (l Line) Sum() int { return l.Qty * l.Price }

type Coupon struct {
	Code   string `json:"code"`
	Kind   string `json:"kind"` // flat, percent or ship
	Value  int    `json:"value"`
	Min    int    `json:"min"`
	Cat    string `json:"cat"`
	Active bool   `json:"active"`
	Ends   string `json:"ends"` // 2027-01-31, or empty
}

func (c Coupon) live(today string) bool { return c.Active && (c.Ends == "" || c.Ends >= today) }

func (c Coupon) off(lines []Line) int {
	base := 0
	for _, l := range lines {
		if c.Cat == "" || c.Cat == l.Cat {
			base += l.Sum()
		}
	}
	switch c.Kind {
	case "flat":
		return min(c.Value, base)
	case "percent":
		return int(math.Round(float64(base) * float64(c.Value) / 100))
	}
	return 0
}

type Quote struct {
	Sub    int    `json:"sub"`
	Off    int    `json:"off"`
	Ship   *int   `json:"ship"` // null until a district is chosen
	Total  int    `json:"total"`
	Coupon string `json:"coupon"` // "", ok, invalid or min
	Min    int    `json:"min"`
	Free   int    `json:"free"`
}

func price(lines []Line, district, code string, coupons map[string]Coupon, today string) Quote {
	q := Quote{Free: freeFrom}
	for _, l := range lines {
		q.Sub += l.Sum()
	}
	free := q.Sub >= freeFrom
	if code != "" {
		c, found := coupons[code]
		switch {
		case !found || !c.live(today):
			q.Coupon = "invalid"
		case q.Sub < c.Min:
			q.Coupon, q.Min = "min", c.Min
		default:
			q.Coupon = "ok"
			q.Off = c.off(lines)
			free = free || c.Kind == "ship"
		}
	}
	q.Total = q.Sub - q.Off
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

// eta is the promise shown to the shopper. Items that must be brought in add their own days.
func eta(from time.Time, district string, lead int) (time.Time, time.Time) {
	a, b := 3, 5
	if district == "Dhaka" {
		a, b = 1, 2
	}
	return from.AddDate(0, 0, a+lead), from.AddDate(0, 0, b+lead)
}

// ---- the journey of a parcel ----
var rank = map[string]int{"placed": 0, "confirmed": 1, "packed": 2, "shipped": 3, "hub": 4, "out": 5, "delivered": 6}

// canMove: forward only. Cancel before the courier has it, return after.
func canMove(from, to string) bool {
	f, ok := rank[from]
	if !ok || from == "delivered" {
		return from == "delivered" && to == "returned"
	}
	switch to {
	case "cancelled":
		return f < 3
	case "returned":
		return f >= 3
	}
	t, ok := rank[to]
	return ok && (t > f || to == "hub" && from == "hub" || to == "out" && from == "out")
}
