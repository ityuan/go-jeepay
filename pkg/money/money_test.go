package money

import (
	"errors"
	"math"
	"testing"
)

func TestAddAndSub(t *testing.T) {
	a, err := New(1250, "cny")
	if err != nil {
		t.Fatal(err)
	}
	if a.Currency != "CNY" {
		t.Fatalf("New() currency = %q, want CNY", a.Currency)
	}
	b, _ := New(250, "CNY")
	sum, err := a.Add(b)
	if err != nil || sum.Minor != 1500 {
		t.Fatalf("Add() = %#v, %v; want 1500 CNY", sum, err)
	}
	diff, err := sum.Sub(b)
	if err != nil || diff.Minor != 1250 {
		t.Fatalf("Sub() = %#v, %v; want 1250 CNY", diff, err)
	}
}

func TestCurrencyMismatch(t *testing.T) {
	a, _ := New(100, "CNY")
	b, _ := New(100, "USD")
	if _, err := a.Add(b); !errors.Is(err, ErrCurrencyMismatch) {
		t.Fatalf("Add() error = %v, want ErrCurrencyMismatch", err)
	}
}

func TestOverflow(t *testing.T) {
	a, _ := New(math.MaxInt64, "CNY")
	b, _ := New(1, "CNY")
	if _, err := a.Add(b); !errors.Is(err, ErrOverflow) {
		t.Fatalf("Add() error = %v, want ErrOverflow", err)
	}
}
