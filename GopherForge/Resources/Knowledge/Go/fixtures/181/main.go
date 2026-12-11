// go.semantics.181 — a Go 1.22 pattern can name a method and wildcards; r.PathValue reads the segment, other methods get 405.
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "item ", r.PathValue("id"))
	})

	for _, method := range []string{"GET", "POST"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, "/items/42", nil))
		fmt.Println(method, rec.Code, strings.TrimSpace(rec.Body.String()))
	}
}
