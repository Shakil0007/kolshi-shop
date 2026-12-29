package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPrice(t *testing.T) {
	c := map[string]Coupon{"TEN": {Code: "TEN", Kind: "percent", Value: 10, Cat: "saree", Active: true}, "FLAT": {Kind: "flat", Value: 200, Min: 1000, Active: true}, "SHIP": {Kind: "ship", Active: true}, "OLD": {Kind: "flat", Value: 50, Active: true, Ends: "2026-01-01"}, "OFF": {Kind: "flat", Value: 50}}
	mix := []Line{{"saree", 1, 2000}, {"jewellery", 1, 500}}
	for _, x := range []struct {
		name, district, code string
		lines                []Line
		total                int
		coupon               string
	}{
		{"percent on one kind", "Dhaka", "TEN", mix, 2370, "ok"}, {"flat", "Sylhet", "FLAT", mix, 2430, "ok"}, {"free delivery code", "Sylhet", "SHIP", mix, 2500, "ok"},
		{"free from 3000", "Sylhet", "", []Line{{"saree", 1, 3000}}, 3000, ""}, {"ended", "Dhaka", "OLD", mix, 2570, "invalid"}, {"turned off", "Dhaka", "OFF", mix, 2570, "invalid"}, {"below minimum", "Dhaka", "FLAT", mix[1:], 570, "min"},
	} {
		if q := price(x.lines, x.district, x.code, c, "2026-12-29"); q.Total != x.total || q.Coupon != x.coupon {
			t.Errorf("%s: %+v, want %d %q", x.name, q, x.total, x.coupon)
		}
	}
}

func TestMove(t *testing.T) {
	for _, x := range []struct {
		from, to string
		ok       bool
	}{{"placed", "confirmed", true}, {"shipped", "out", true}, {"hub", "hub", true}, {"out", "shipped", false}, {"placed", "cancelled", true}, {"shipped", "cancelled", false}, {"out", "returned", true}, {"delivered", "returned", true}, {"cancelled", "placed", false}, {"returned", "returned", false}, {"placed", "nonsense", false}} {
		if canMove(x.from, x.to) != x.ok {
			t.Errorf("%s to %s should be %v", x.from, x.to, x.ok)
		}
	}
}

func TestTOTP(t *testing.T) { // the published RFC 6238 test value
	key := []byte("12345678901234567890")
	if got := totpAt(key, 59/30); got != "287082" {
		t.Fatal(got)
	}
	now := time.Unix(59, 0)
	if s := checkTOTP(key, "287082", 0, now); s != 1 {
		t.Fatal("good code refused")
	}
	if checkTOTP(key, "287082", 1, now) != 0 {
		t.Fatal("a used code worked twice")
	}
}

func TestSecrets(t *testing.T) {
	h := hashPassword("correct horse battery")
	if !checkPassword("correct horse battery", h) || checkPassword("wrong", h) || checkPassword("x", "junk") {
		t.Fatal("password check")
	}
	b, err := unseal("k", seal("k", []byte("hello")))
	if err != nil || string(b) != "hello" {
		t.Fatal(err)
	}
	if _, err := unseal("other", seal("k", []byte("hello"))); err == nil {
		t.Fatal("opened with the wrong key")
	}
}

func TestPhotoAndLink(t *testing.T) {
	for _, bad := range []string{"<?php system($_GET[0]);", "<svg onload=alert(1)>", "GIF89a", ""} {
		if _, err := savePhoto(t.TempDir(), []byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 500, 600)))
	if _, err := savePhoto(t.TempDir(), append(b.Bytes(), "<script>"...)); err != nil {
		t.Error(err)
	}
	for u, ok := range map[string]bool{"": true, "https://pathao.com/t/1": true, "https://trip.uber.com/x": true, "http://pathao.com": false, "https://pathao.com.evil.com": false, "https://evilpathao.com": false, "javascript:alert(1)": false, "https://pathao.com@evil.com": false} {
		if goodLink(u) != ok {
			t.Errorf("%s should be %v", u, ok)
		}
	}
}

func TestPathao(t *testing.T) { // against a pretend Pathao server
	var got map[string]any
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "issue-token") {
			w.Write([]byte(`{"access_token":"T","expires_in":3600}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer T" {
			w.WriteHeader(401)
			return
		}
		json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{"data":{"consignment_id":"DX1"}}`))
	}))
	defer s.Close()
	p := &pathao{base: s.URL, store: 7, client: s.Client()}
	id, err := p.Book(t.Context(), Order{ID: "SM1", Total: 2570, PayStatus: "cod", Address: "House 1", District: "Dhaka", Lines: []OrderLine{{Qty: 2}}})
	if err != nil || id != "DX1" || got["amount_to_collect"] != 2570.0 || got["item_quantity"] != 2.0 {
		t.Fatal(id, err, got)
	}
}

func TestSMS(t *testing.T) { // against pretend gateways
	var got string
	answer := `{"error":0}`
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.FormValue("to") + r.FormValue("number")
		w.Write([]byte(answer))
	}))
	defer s.Close()
	if err := (alphaSMS{s.URL, "k", s.Client()}).Send(t.Context(), "01712345678", "hi"); err != nil || got != "8801712345678" {
		t.Fatal(err, got)
	}
	answer = `{"error":405}`
	if (alphaSMS{s.URL, "k", s.Client()}).Send(t.Context(), "01712345678", "hi") == nil {
		t.Fatal("a refused message counted as sent")
	}
	answer = `{"response_code":202}`
	if err := (bulkSMSBD{s.URL, "k", "S", s.Client()}).Send(t.Context(), "01712345678", "hi"); err != nil {
		t.Fatal(err)
	}
	if (Order{PayStatus: "paid", Total: 9}).Collect() != 0 {
		t.Fatal("a paid order would be charged twice")
	}
}
