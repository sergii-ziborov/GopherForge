package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCommittedWorkSurvivesProcessExit(t *testing.T) {
	const marker = "GOPHERFORGE_TEST_RECEIPTS_DB"
	raw := []byte(`{"title":"Night shift"}`)
	if path := os.Getenv(marker); path != "" {
		db, err := sql.Open("sqlite", path)
		must(err)
		_, err = db.Exec(schema)
		must(err)
		_, err = create(context.Background(), db, "north", "night-2", "Night shift", raw)
		must(err)
		_, err = accept(db, "forecast", "north", "sample-42", raw)
		must(err)
		os.Exit(23) // simulate process loss after commits, before either reply or Close
	}
	path := filepath.Join(t.TempDir(), "restart.db")
	command := exec.Command(os.Args[0], "-test.run=^TestCommittedWorkSurvivesProcessExit$")
	command.Env = append(os.Environ(), marker+"="+path)
	out, err := command.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 23 {
		t.Fatalf("expected stopped process, got %v: %s", err, out)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	retry, err := create(context.Background(), db, "north", "night-2", "Night shift", raw)
	if err != nil || retry.Status != 201 || retry.Location != "/notes/1" || string(retry.Body) != `{"id":1,"title":"Night shift"}` {
		t.Fatalf("lost reply after restart: %+v %v", retry, err)
	}
	if added, err := accept(db, "forecast", "north", "sample-42", raw); added || err != nil {
		t.Fatalf("event was accepted twice: %t %v", added, err)
	}
	var notes, pending int
	must(db.QueryRow(`SELECT count(*) FROM notes`).Scan(&notes))
	must(db.QueryRow(`SELECT count(*) FROM inbox WHERE processed = 0`).Scan(&pending))
	if notes != 1 || pending != 1 {
		t.Fatalf("notes %d, pending events %d", notes, pending)
	}
}
