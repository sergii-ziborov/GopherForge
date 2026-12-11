// go.semantics.189 — wrapping middleware in a loop makes the last one the outermost.
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
)

type Middleware func(http.Handler) http.Handler

// tag prints "name in", calls next, then prints "name out".
func tag(name string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Println(name, "in")
			next.ServeHTTP(w, r)
			fmt.Println(name, "out")
		})
	}
}

var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	fmt.Println("handler")
})

func main() {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/", nil)

	h := handler
	for _, m := range []Middleware{
		tag("auth"), tag("log"),
	} {
		h = m(h)
	}
	h.ServeHTTP(rec, req)
}
