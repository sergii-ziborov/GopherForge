// go.semantics.185 — the first Write sends an implicit 200; a later WriteHeader cannot change the status.
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
)

func handler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprint(w, "partial result")
	w.WriteHeader(http.StatusInternalServerError) // too late
}

func main() {
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest("GET", "/report", nil))
	fmt.Println(rec.Code, rec.Body.String())
}
