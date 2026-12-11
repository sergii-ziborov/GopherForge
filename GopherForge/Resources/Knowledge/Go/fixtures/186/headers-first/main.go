// go.semantics.186 (contrast) — set headers first, then WriteHeader.
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
)

func handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Location", "/items/7")
	w.WriteHeader(http.StatusCreated)
	fmt.Fprint(w, "created")
}

func main() {
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest("POST", "/items", nil))
	resp := rec.Result()
	fmt.Printf("%d Location=%q\n", resp.StatusCode, resp.Header.Get("Location"))
}
