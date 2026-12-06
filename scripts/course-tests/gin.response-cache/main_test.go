package main

import (
	"context"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func cacheForTest() (*Clock, *ResponseCache) {
	clock := &Clock{now: time.Unix(0, 0)}
	return clock, &ResponseCache{now: clock.Now, ttl: time.Minute, coalesce: true, capacity: 8,
		allowed: map[string][]string{"/articles": {"page"}}, entries: map[cacheKey]entry{},
		gen: map[string]uint64{}, flights: map[flightKey]chan struct{}{}}
}

type waitingContext struct {
	context.Context
	once sync.Once
	wait chan struct{}
}

func (c *waitingContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.wait) })
	return c.Context.Done()
}

func TestOnlyShareableOriginResponseIsCoalesced(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, header := range []string{"public", "Vary", "Set-Cookie", "private", "no-store", "no-cache", "cancel"} {
		t.Run(header, func(t *testing.T) {
			_, rc := cacheForTest()
			var calls atomic.Int32
			started, release := make(chan struct{}), make(chan struct{})
			r := gin.New()
			r.GET("/articles", rc.Middleware, func(c *gin.Context) {
				if calls.Add(1) == 1 {
					close(started)
					<-release
				}
				c.Header("Cache-Control", "public, max-age=10")
				body := `"public"`
				switch header {
				case "Vary":
					c.Header("Vary", "Accept-Language")
				case "Set-Cookie":
					c.Header("Set-Cookie", "fixture="+c.GetHeader("Accept-Language"))
				case "private", "no-store", "no-cache":
					c.Writer.Header().Add("Cache-Control", header)
				}
				if header != "public" && header != "cancel" {
					body = strconv.Quote(c.GetHeader("Accept-Language"))
				}
				c.Data(200, "application/json", []byte(body))
			})
			request := func(ctx context.Context, language string) *httptest.ResponseRecorder {
				req := httptest.NewRequest("GET", "/articles?page=1", nil).WithContext(ctx)
				req.Header.Set("Accept-Language", language)
				w := httptest.NewRecorder()
				r.ServeHTTP(w, req)
				return w
			}
			first, second := make(chan *httptest.ResponseRecorder, 1), make(chan *httptest.ResponseRecorder, 1)
			go func() { first <- request(context.Background(), "en") }()
			<-started
			base, cancel := context.WithCancel(context.Background())
			defer cancel()
			ctx := &waitingContext{Context: base, wait: make(chan struct{})}
			go func() { second <- request(ctx, "fr") }()
			select {
			case <-ctx.wait:
			case <-time.After(time.Second):
				close(release)
				t.Fatal("the follower never waited for the leader")
			}
			if header == "cancel" {
				cancel()
				select {
				case w := <-second:
					if w.Body.Len() != 0 {
						t.Error("canceled follower got a response")
					}
				case <-time.After(time.Second):
					t.Error("canceled follower kept waiting")
				}
				close(release)
				<-first
				if calls.Load() != 1 {
					t.Errorf("canceled follower ran origin: %d calls", calls.Load())
				}
				return
			}
			close(release)
			a, b := <-first, <-second
			if header == "public" {
				if calls.Load() != 1 || a.Body.String() != b.Body.String() || b.Header().Get("X-Cache") != "HIT" {
					t.Fatalf("public response was not coalesced: calls %d, %s / %s", calls.Load(), a.Body, b.Body)
				}
			} else if calls.Load() != 2 || a.Body.String() != `"en"` || b.Body.String() != `"fr"` || len(rc.entries) != 0 {
				t.Fatalf("response shared unexpectedly: calls %d, %s / %s, cached %d", calls.Load(), a.Body, b.Body, len(rc.entries))
			}
		})
	}
}

func TestFreshnessBoundsAndConditionalBypass(t *testing.T) {
	gin.SetMode(gin.TestMode)
	clock, rc := cacheForTest()
	r := gin.New()
	var calls int
	r.GET("/articles", rc.Middleware, func(c *gin.Context) {
		calls++
		c.Header("Cache-Control", "public, max-age=1")
		if c.GetHeader("If-Modified-Since") == "Wed, 21 Oct 2015 07:28:00 GMT" {
			c.Status(304)
			return
		}
		c.Data(200, "application/json", []byte("{}"))
	})
	get := func(page int, conditional bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/articles?page="+strconv.Itoa(page), nil)
		if conditional {
			req.Header.Set("If-Modified-Since", "Wed, 21 Oct 2015 07:28:00 GMT")
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	get(0, false)
	if w := get(0, false); calls != 1 || w.Header().Get("X-Cache") != "HIT" {
		t.Fatal("fresh GET missed")
	}
	if w := get(0, true); w.Code != 304 || calls != 2 {
		t.Fatal("If-Modified-Since was not forwarded")
	}
	clock.Advance(2 * time.Second)
	if w := get(0, false); calls != 3 || w.Header().Get("X-Cache") != "MISS" {
		t.Fatal("expired GET was replayed")
	}
	for page := 1; page <= 1000; page++ {
		get(page, false)
	}
	if len(rc.entries) != rc.capacity || get(0, false).Header().Get("X-Cache") != "MISS" {
		t.Fatalf("bounded cache did not evict: %d entries", len(rc.entries))
	}
}
