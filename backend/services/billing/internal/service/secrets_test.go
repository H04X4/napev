package service

import "testing"

func TestSealer(t *testing.T) {
	s := newSealer("key-1")
	sealed := s.seal("410012345678901.ABCDEF")
	if sealed == "410012345678901.ABCDEF" || sealed[:len(sealedPrefix)] != sealedPrefix {
		t.Fatalf("value was not sealed: %q", sealed)
	}
	if got, err := s.open(sealed); err != nil || got != "410012345678901.ABCDEF" {
		t.Fatalf("open: %q %v", got, err)
	}
	if _, err := newSealer("key-2").open(sealed); err == nil {
		t.Fatal("a different key must not open the value")
	}
	if got, err := s.open("legacy-plain"); err != nil || got != "legacy-plain" {
		t.Fatalf("plain values must pass through: %q %v", got, err)
	}
	if s.seal("") != "" {
		t.Fatal("empty stays empty")
	}
}

func TestAmountCovers(t *testing.T) {
	cases := []struct {
		paid, price int
		net, want   bool
	}{
		{2500, 2500, false, true},
		{2499, 2500, false, false},
		{2425, 2500, true, true}, // card commission 3%
		{2300, 2500, true, false},
	}
	for _, c := range cases {
		if got := amountCovers(c.paid, c.price, c.net); got != c.want {
			t.Errorf("amountCovers(%d, %d, %v) = %v", c.paid, c.price, c.net, got)
		}
	}
}
