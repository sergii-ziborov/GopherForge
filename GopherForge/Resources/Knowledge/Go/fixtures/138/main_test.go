package main

import "testing"

func FuzzReverse(f *testing.F) {
	f.Add(42) // the target below takes a string
	f.Fuzz(func(t *testing.T, s string) {
		if Reverse(Reverse(s)) != s {
			t.Errorf("round trip changed %q", s)
		}
	})
}
