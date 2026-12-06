package main

import (
	"encoding/hex"
	"strconv"
	"testing"
	"time"
)

func TestKeyRotationAndTimestamp(t *testing.T) {
	now := time.Unix(1800000000, 0)
	old, next := []byte("fixture-old"), []byte("fixture-next")
	keys := []signingKey{{secret: old, retire: now.Add(time.Minute)}, {secret: next}}
	body := []byte(`{"id":"synthetic-7"}`)
	verifyAt := func(key []byte, signed, received time.Time) error {
		ts := strconv.FormatInt(signed.Unix(), 10)
		return verify(keys, ts, "v1=invalid,v1="+hex.EncodeToString(sign(key, ts, body)), body, received)
	}
	if verifyAt(old, now, now) != nil || verifyAt(next, now, now) != nil {
		t.Fatal("both keys should verify during overlap")
	}
	if verifyAt(old, now, now.Add(time.Minute)) == nil || verifyAt(next, now, now.Add(time.Minute)) != nil {
		t.Fatal("only the current key should verify at retirement")
	}
	if verifyAt([]byte("unexpected signing key"), now, now) == nil || verifyAt(next, now, now.Add(6*time.Minute)) == nil {
		t.Fatal("untrusted key or stale timestamp verified")
	}
}

func TestInboxScopeBackpressureAndRetention(t *testing.T) {
	now := time.Unix(1800000000, 0)
	in := &Inbox{seen: map[eventKey]time.Time{}, queue: make(chan delivery, 1), now: func() time.Time { return now }, retention: time.Hour, capacity: 2}
	a, b, c := source{"forecast", "alpha"}, source{"forecast", "beta"}, source{"forecast", "gamma"}
	event := Event{ID: "synthetic-7"}
	want := func(sender source, wantDuplicate, wantBusy bool) {
		t.Helper()
		if gotDuplicate, err := in.Accept(sender, event); gotDuplicate != wantDuplicate || (err == errBusy) != wantBusy {
			t.Fatalf("%v: duplicate=%t, err=%v", sender, gotDuplicate, err)
		}
	}
	want(a, false, false)
	want(a, true, false)
	want(b, false, true)
	<-in.queue
	want(b, false, false)
	<-in.queue
	want(c, false, true)
	now = now.Add(time.Hour)
	want(c, false, false)
}
