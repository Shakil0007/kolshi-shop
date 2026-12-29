package main

import "testing"

func TestPrice(t *testing.T) {
	four := []Line{{"a", "honey", 1, 290}, {"b", "gur", 1, 360}, {"c", "oil", 1, 420}, {"d", "oil", 1, 190}}
	for _, c := range []struct {
		name, district, code string
		lines                []Line
		total                int
		coupon               string
	}{
		{"mix and flat coupon", "Dhaka", "HELLO50", four, 1207, "ok"},
		{"outside Dhaka", "Sylhet", "", four[:1], 410, ""},
		{"free delivery from 2500", "Sylhet", "", []Line{{"a", "honey", 5, 500}}, 2500, ""},
		{"spice only", "Dhaka", "SPICE10", []Line{{"s", "spice", 2, 200}, {"a", "honey", 1, 290}}, 710, "ok"},
		{"below minimum", "Dhaka", "SHIPFREE", four[:1], 350, "min"},
		{"unknown code", "Dhaka", "NOPE", four[:1], 350, "invalid"},
	} {
		if q := price(c.lines, c.district, c.code); q.Total != c.total || q.Coupon != c.coupon {
			t.Errorf("%s: got %+v, want total %d coupon %q", c.name, q, c.total, c.coupon)
		}
	}
}
