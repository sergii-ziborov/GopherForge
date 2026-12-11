// go.semantics.184 (contrast) — "GET /items/new" is more specific than "GET /items/{id}" in every respect, so both register.
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "item ", r.PathValue("id"))
	})
	mux.HandleFunc("GET /items/new", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "new form")
	})

	for _, path := range []string{"/items/new", "/items/7"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		fmt.Println(path, "->", rec.Body.String())
	}
}
