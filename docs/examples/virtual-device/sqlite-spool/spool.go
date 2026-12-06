package spool

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
)

var keyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
var ErrFull = errors.New("offline spool is full")
var ErrCorrupt = errors.New("event ID already has a different payload")

// Event identifies one synthetic sample. Timestamp and expiry use model milliseconds.
type Event struct {
	Device, ID  string
	At, Expires int64
	Celsius     float64
}

type Spool struct {
	db       *sql.DB
	capacity int
}

func Open(ctx context.Context, db *sql.DB, capacity int) (*Spool, error) {
	if capacity < 1 || capacity > 1024 {
		return nil, errors.New("spool capacity must be 1–1024 rows")
	}
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS spool (
 device TEXT NOT NULL, id TEXT NOT NULL, t INTEGER NOT NULL, expires INTEGER NOT NULL,
 celsius REAL NOT NULL, PRIMARY KEY(device, id), CHECK(t >= 0 AND expires > t)
) STRICT`)
	if err != nil {
		return nil, err
	}
	return &Spool{db, capacity}, nil
}

// Put atomically enforces the limit and keys the sample by device and event ID.
// Expire or acknowledge old entries explicitly before admitting new samples.
func (s *Spool) Put(ctx context.Context, event Event) (added bool, err error) {
	if !keyPattern.MatchString(event.Device) || !keyPattern.MatchString(event.ID) ||
		event.At < 0 || event.Expires <= event.At || math.IsNaN(event.Celsius) || event.Celsius < -40 || event.Celsius > 125 {
		return false, errors.New("invalid telemetry sample")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `INSERT INTO spool (device, id, t, expires, celsius)
 SELECT ?, ?, ?, ?, ? WHERE (SELECT count(*) FROM spool) < ?
 ON CONFLICT (device,id) DO NOTHING`, event.Device, event.ID, event.At, event.Expires, event.Celsius, s.capacity)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if rows == 0 {
		var previous Event
		previous.Device, previous.ID = event.Device, event.ID
		err := tx.QueryRowContext(ctx, `SELECT t,expires,celsius FROM spool WHERE device = ? AND id = ?`, event.Device, event.ID).
			Scan(&previous.At, &previous.Expires, &previous.Celsius)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return false, ErrFull
		case err != nil:
			return false, err
		case previous != event:
			return false, ErrCorrupt
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return rows == 1, nil
}

func (s *Spool) Pending(ctx context.Context, now int64, limit int) ([]Event, error) {
	if limit < 1 || limit > s.capacity {
		return nil, fmt.Errorf("batch size must be 1–%d", s.capacity)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT device,id,t,expires,celsius FROM spool WHERE expires > ? ORDER BY t,device,id LIMIT ?`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pending []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.Device, &e.ID, &e.At, &e.Expires, &e.Celsius); err != nil {
			return nil, err
		}
		pending = append(pending, e)
	}
	return pending, rows.Err()
}

func (s *Spool) Ack(ctx context.Context, device, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM spool WHERE device = ? AND id = ?`, device, id)
	return err
}

func (s *Spool) Expire(ctx context.Context, now int64) (int64, error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM spool WHERE expires <= ?`, now)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
