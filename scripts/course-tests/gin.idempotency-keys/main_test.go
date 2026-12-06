package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestExpiredOwnerCannotCommitOrReleaseReplacement(t *testing.T) {
	start := time.Unix(1800000000, 0)
	var advance atomic.Int64
	s := &IdempotencyStore{records: map[scope]*record{}, lease: time.Second, retention: time.Hour, capacity: 8,
		now: func() time.Time { return start.Add(time.Duration(advance.Load())) }}
	key, fp := scope{"tenant-a/user-1", "POST /notes", "k"}, [32]byte{1}
	_, a, _ := s.Begin(key, fp)
	proceed, finished := make(chan struct{}), make(chan bool, 1)
	go func() {
		<-proceed
		_, committed := s.Finish(key, a, "Old owner")
		s.Release(key, a)
		finished <- committed
	}()
	advance.Store(int64(time.Second))
	state, b, _ := s.Begin(key, fp)
	close(proceed)
	if committed := <-finished; committed || state != started || a == b {
		t.Fatalf("expired owner committed: %t, replacement state %d", committed, state)
	}
	if result, ok := s.Finish(key, b, "Replacement"); !ok || result.status != 201 || len(s.notes) != 1 || s.notes[0].Title != "Replacement" {
		t.Fatalf("replacement reservation changed: %t, %+v, %+v", ok, result, s.notes)
	}
	advance.Store(int64(2 * time.Second))
	if state, _, _ := s.Begin(key, fp); state != replay {
		t.Fatalf("committed response expired with pending lease: %d", state)
	}
}

func TestReplayContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := &IdempotencyStore{records: map[scope]*record{}, now: func() time.Time { return time.Unix(0, 0) }, lease: time.Minute, retention: time.Hour, capacity: 5}
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("principal", c.GetHeader("Test-Principal")) })
	r.POST("/projects/:id/notes", s.create(nil))
	post := func(tenant, id, key, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/projects/"+id+"/notes", strings.NewReader(body))
		req.Header.Set("Test-Principal", tenant)
		req.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	good, bad := `{"title":"test"}`, `{"title":42}`
	first, retry := post("tenant-a/u1", "alpha", "a", good), post("tenant-a/u1", "alpha", "a", good)
	if first.Code != 201 || retry.Code != first.Code || retry.Body.String() != first.Body.String() || retry.Header().Get("Location") != first.Header().Get("Location") || retry.Header().Get("Idempotent-Replayed") != "true" {
		t.Fatalf("201 replay: %+v / %+v", first, retry)
	}
	if other := post("tenant-a/u1", "beta", "a", good); other.Code != 422 {
		t.Fatalf("different resource was treated as the same request: %d", other.Code)
	}
	if other := post("tenant-b/u1", "alpha", "a", good); other.Code != 201 || other.Header().Get("Location") == first.Header().Get("Location") || other.Header().Get("Idempotent-Replayed") != "" {
		t.Fatalf("different tenant shared a replay: %+v", other)
	}
	for range 2 {
		if w := post("tenant-a/u1", "alpha", "b", bad); w.Code != 400 || w.Header().Get("Content-Type") != "application/problem+json" {
			t.Fatalf("400 lost its contract: %+v", w)
		}
	}
	if w := post("tenant-a/u1", "alpha", "c", strings.Repeat("x", maxRequest+1)); w.Code != 413 || len(s.notes) != 2 || len(s.records) != 3 {
		t.Fatalf("oversize altered state: status=%d notes=%d records=%d", w.Code, len(s.notes), len(s.records))
	}
}
