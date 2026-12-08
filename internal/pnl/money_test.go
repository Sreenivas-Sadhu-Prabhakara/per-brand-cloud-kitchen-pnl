package pnl

import (
	"errors"
	"testing"
)

func TestParseMoney(t *testing.T) {
	good := map[string]Money{
		"0": 0, "": 0, "12": 1200, "12.5": 1250, "12.05": 1205, ".5": 50, "12,34,567.89": 123456789,
		"₹ 1,200": 120000, "₱1,234.00": 123400, "-40": -4000, "+3.1": 310, "Rs. 99": 9900,
	}
	for in, want := range good {
		got, err := ParseMoney(in)
		if err != nil || got != want {
			t.Errorf("ParseMoney(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"12.345", "abc", "1.2.3", "-", ".", "1e5", "99999999999999999999"} {
		if _, err := ParseMoney(in); err == nil {
			t.Errorf("ParseMoney(%q) should fail", in)
		}
	}
}

func TestFormat(t *testing.T) {
	cases := []struct {
		m    Money
		c    Currency
		want string
	}{
		{0, INR, "₹0.00"},
		{123456789, INR, "₹12,34,567.89"},
		{12345678901, INR, "₹12,34,56,789.01"},
		{100000, INR, "₹1,000.00"},
		{123456789, PHP, "₱1,234,567.89"},
		{-5, PHP, "-₱0.05"},
		{99999, INR, "₹999.99"},
	}
	for _, c := range cases {
		if got := c.m.Format(c.c); got != c.want {
			t.Errorf("Format(%d,%s) = %s; want %s", c.m, c.c, got, c.want)
		}
	}
	if got := Money(-1205).Plain(); got != "-12.05" {
		t.Errorf("Plain = %s", got)
	}
}

func TestRate(t *testing.T) {
	r, err := ParseRate("22.5%")
	if err != nil || r != 2250 {
		t.Fatalf("ParseRate = %d, %v", r, err)
	}
	if _, err := ParseRate("101"); err == nil {
		t.Error("101% should be refused")
	}
	if _, err := ParseRate("-1"); err == nil {
		t.Error("-1% should be refused")
	}
	// 22.5% of ₹1.01 is 22.725 paise -> 23; of ₹1.00 is 22.5 -> 23 (half away from zero)
	if got := Rate(2250).Of(101); got != 23 {
		t.Errorf("22.5%% of 101 = %d", got)
	}
	if got := Rate(2250).Of(100); got != 23 {
		t.Errorf("22.5%% of 100 = %d", got)
	}
	if got := Rate(2250).Of(-100); got != -23 {
		t.Errorf("22.5%% of -100 = %d", got)
	}
	if got := Rate(1000).Of(1 << 60); got != 115292150460684698 {
		t.Errorf("large amount overflowed: %d", got)
	}
}

func TestAllocateAddsBackExactly(t *testing.T) {
	cases := []struct {
		amount  Money
		weights []int64
		want    []Money
	}{
		{100, []int64{1, 1, 1}, []Money{34, 33, 33}},
		{10000, []int64{1, 1, 1}, []Money{3334, 3333, 3333}},
		{200, []int64{1, 1, 1}, []Money{67, 67, 66}},
		{1000, []int64{3, 0, 7}, []Money{300, 0, 700}},
		{1, []int64{5, 5}, []Money{1, 0}},
		{0, []int64{2, 3}, []Money{0, 0}},
		{101, []int64{1, 2}, []Money{34, 67}},
	}
	for _, c := range cases {
		got, err := Allocate(c.amount, c.weights)
		if err != nil {
			t.Fatal(err)
		}
		var sum Money
		for i := range got {
			sum += got[i]
			if got[i] != c.want[i] {
				t.Errorf("Allocate(%d,%v) = %v; want %v", c.amount, c.weights, got, c.want)
				break
			}
		}
		if sum != c.amount {
			t.Errorf("Allocate(%d,%v) sums to %d", c.amount, c.weights, sum)
		}
	}
}

func TestAllocateSumsOverManyShapes(t *testing.T) {
	for amount := Money(0); amount < 400; amount += 7 {
		for _, w := range [][]int64{{1}, {1, 2, 3}, {7, 0, 11, 13}, {1 << 40, 3, 1}, {999, 1}} {
			got, err := Allocate(amount, w)
			if err != nil {
				t.Fatal(err)
			}
			var sum Money
			for i, g := range got {
				if g < 0 || (w[i] == 0 && g != 0) {
					t.Fatalf("Allocate(%d,%v) = %v gives a bad share", amount, w, got)
				}
				sum += g
			}
			if sum != amount {
				t.Fatalf("Allocate(%d,%v) = %v sums to %d", amount, w, got, sum)
			}
		}
	}
}

func TestAllocateRefuses(t *testing.T) {
	if _, err := Allocate(100, []int64{0, 0}); !errors.Is(err, ErrNoWeight) {
		t.Errorf("all-zero weights: %v", err)
	}
	if _, err := Allocate(100, nil); !errors.Is(err, ErrNoWeight) {
		t.Errorf("no weights: %v", err)
	}
	if _, err := Allocate(-1, []int64{1}); err == nil {
		t.Error("negative amount accepted")
	}
	if _, err := Allocate(1, []int64{1, -1}); err == nil {
		t.Error("negative weight accepted")
	}
}

func TestParseCurrency(t *testing.T) {
	if c, _ := ParseCurrency("php"); c != PHP {
		t.Error("php")
	}
	if c, _ := ParseCurrency(""); c != INR {
		t.Error("default")
	}
	if _, err := ParseCurrency("USD"); err == nil {
		t.Error("USD accepted")
	}
}
