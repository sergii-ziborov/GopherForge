// go.semantics.186 — headers changed after WriteHeader are not sent.
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
)

func handler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusCreated)
	w.Header().Set("Location", "/items/7") // too late
	fmt.Fprint(w, "created")
}

func main() {
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest("POST", "/items", nil))
	resp := rec.Result() // what the client would receive
	fmt.Printf("%d Location=%q\n", resp.StatusCode, resp.Header.Get("Location"))
}
