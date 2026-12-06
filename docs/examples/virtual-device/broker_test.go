package main

import (
	"errors"
	"testing"
)

func TestBrokerReconnectDuplicateExpiryAndBounds(t *testing.T) {
	b := newBroker([]string{"board-a", "board-b"}, map[string][]string{"warehouse": {"board-a"}, "auditor": {"board-a"}}, 1)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := b.connect("warehouse", 0)
	must(err)
	must(b.subscribe("warehouse", "board-a", 0))
	if err := b.subscribe("warehouse", "board-b", 0); !errors.Is(err, ErrForbidden) {
		t.Fatalf("unexpected access result: %v", err)
	}
	e := Event{ID: "e-7", Device: "board-a", AtMS: 5, ExpiresMS: 100, TempC: 21}
	if err := b.publish("board-b", e, 5, true); !errors.Is(err, ErrForbidden) {
		t.Fatalf("published to another device: %v", err)
	}
	must(b.publish("board-a", e, 5, true))
	first, ok := b.next("warehouse", 5)
	if !ok || first.Duplicate {
		t.Fatalf("first delivery: %+v %t", first, ok)
	}
	b.disconnect("warehouse", 6, 45)
	if _, ok := b.next("warehouse", 6); ok {
		t.Fatal("delivered to disconnected reader")
	}
	other := Event{ID: "e-8", Device: "board-a", AtMS: 7, ExpiresMS: 90, TempC: 22}
	if err := b.publish("board-a", other, 7, true); !errors.Is(err, ErrFull) {
		t.Fatalf("queue did not signal overload: %v", err)
	}
	resumed, err := b.connect("warehouse", 8)
	must(err)
	retry, ok := b.next("warehouse", 8)
	if !resumed || !ok || !retry.Duplicate || retry.Event != first.Event {
		t.Fatalf("lost in-flight retry: %+v %t %t", retry, resumed, ok)
	}
	b.ack("warehouse", retry.Device, retry.ID)
	_, err = b.connect("auditor", 9)
	must(err)
	must(b.subscribe("auditor", "board-a", 9))
	retained, ok := b.next("auditor", 9)
	if !ok || retained.Event != e {
		t.Fatalf("overload replaced retained event: %+v %t", retained, ok)
	}
	b.disconnect("warehouse", 16, 5)
	resumed, err = b.connect("warehouse", 21)
	must(err)
	if resumed {
		t.Fatal("resumed a session at expiry")
	}
	if _, ok := b.next("auditor", 100); ok {
		t.Fatal("delivered expired event")
	}
	if err := b.publish("board-a", e, 100, true); !errors.Is(err, ErrExpired) {
		t.Fatalf("accepted expired event: %v", err)
	}
}
