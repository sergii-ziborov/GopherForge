// go.semantics.187 — http.Error writes a response but does not stop the handler.
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
)

func handler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("id") == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
	}
	fmt.Fprintln(w, "deleted item")
}

func main() {
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest("DELETE", "/items", nil))
	fmt.Printf("%d %q\n", rec.Code, rec.Body.String())
}
