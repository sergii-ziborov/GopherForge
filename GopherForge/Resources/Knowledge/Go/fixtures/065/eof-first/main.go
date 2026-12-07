// Wrong on purpose, for go.semantics.065: this consumer checks io.EOF before
// using n, so it drops "efg", the bytes delivered together with io.EOF.
package main

import (
	"fmt"
	"io"
)

type lastChunk struct{ data string }

func (r *lastChunk) Read(p []byte) (int, error) {
	n := copy(p, r.data)
	r.data = r.data[n:]
	if r.data == "" {
		return n, io.EOF
	}
	return n, nil
}

func consume(r io.Reader) (string, error) {
	var got []byte
	buf := make([]byte, 4)
	for {
		n, err := r.Read(buf)
		if err == io.EOF {
			return string(got), nil // bug: buf[:n] is never used
		}
		if err != nil {
			return string(got), err
		}
		got = append(got, buf[:n]...)
	}
}

func main() {
	s, err := consume(&lastChunk{data: "abcdefg"})
	fmt.Printf("%q %v\n", s, err)
}
