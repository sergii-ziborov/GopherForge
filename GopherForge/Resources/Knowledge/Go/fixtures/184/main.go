// go.semantics.184 — two patterns that overlap with neither more specific conflict, and registration panics.
package main

import (
	"fmt"
	"net/http"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) {})
	fmt.Println("registered GET /items/{id}")
	mux.HandleFunc("/items/new", func(w http.ResponseWriter, r *http.Request) {})
	fmt.Println("registered /items/new")
}
