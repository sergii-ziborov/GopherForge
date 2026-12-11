// go.semantics.182 — ServeMux picks the most specific pattern, not the first one registered.
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "id=", r.PathValue("id"))
	})
	mux.HandleFunc("/items/new", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "new form")
	})

	for _, path := range []string{"/items/new", "/items/7"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		fmt.Println(path, "->", rec.Body.String())
	}
}
