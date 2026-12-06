package spool

import (
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	_ "modernc.org/sqlite"
)

func TestSpoolRestartDuplicateOverloadAndExpiry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "offline.db")
	ctx := t.Context()
	open := func() (*sql.DB, *Spool) {
		t.Helper()
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		spool, err := Open(ctx, db, 2)
		if err != nil {
			db.Close()
			t.Fatal(err)
		}
		return db, spool
	}
	da := Event{"board-a", "e-1", 20, 40, 27.5}
	db1 := Event{"board-b", "e-1", 4, 1000, 15.5}
	conn, s := open()
	for _, e := range []Event{da, db1} {
		if added, err := s.Put(ctx, e); !added || err != nil {
			t.Fatalf("put: %t %v", added, err)
		}
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	conn, s = open()
	defer conn.Close()
	if added, err := s.Put(ctx, da); added || err != nil {
		t.Fatalf("retry after restart: %t %v", added, err)
	}
	changed := da
	changed.Celsius++
	if _, err := s.Put(ctx, changed); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("conflicting retry: %v", err)
	}
	third := Event{"board-a", "e-8", 25, 88, 28}
	if _, err := s.Put(ctx, third); !errors.Is(err, ErrFull) {
		t.Fatalf("overload: %v", err)
	}
	pending, err := s.Pending(ctx, 30, 2)
	if err != nil || !slices.Equal(pending, []Event{db1, da}) {
		t.Fatalf("order after restart: %v %v", pending, err)
	}
	if removed, err := s.Expire(ctx, 40); removed != 1 || err != nil {
		t.Fatalf("expiry: %d %v", removed, err)
	}
	if added, err := s.Put(ctx, third); !added || err != nil {
		t.Fatalf("put after expiry: %t %v", added, err)
	}
	if err := s.Ack(ctx, db1.Device, db1.ID); err != nil {
		t.Fatal(err)
	}
	pending, err = s.Pending(ctx, 50, 2)
	if err != nil || !slices.Equal(pending, []Event{third}) {
		t.Fatalf("remaining events: %v %v", pending, err)
	}
}
