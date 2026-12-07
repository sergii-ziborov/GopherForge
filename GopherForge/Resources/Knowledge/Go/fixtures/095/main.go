// go.semantics.095 — one successful Decode reads one JSON value; require io.EOF from a second Decode.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// decodeOne accepts a body only if it holds exactly one JSON value.
func decodeOne(body string) (int, error) {
	dec := json.NewDecoder(strings.NewReader(body))
	var v struct{ ID int }
	if err := dec.Decode(&v); err != nil {
		return 0, err
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		return 0, fmt.Errorf("data after the first value (second Decode: %v)", err)
	}
	return v.ID, nil
}

func main() {
	bodies := []string{
		`{"id":1}` + "\n",
		`{"id":1} {"id":2}`,
		`{"id":1} x`,
	}
	for _, body := range bodies {
		id, err := decodeOne(body)
		if err != nil {
			fmt.Printf("%q -> rejected: %v\n", body, err)
			continue
		}
		fmt.Printf("%q -> accepted: id %d\n", body, id)
	}
}
