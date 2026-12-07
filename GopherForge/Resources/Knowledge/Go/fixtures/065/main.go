// go.semantics.065 — process the n bytes from Read before handling err, even io.EOF.
package main

import (
	"fmt"
	"io"
)

// lastChunk is a deterministic fake Reader: its final Read returns the
// remaining bytes together with io.EOF, which the io.Reader contract allows.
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
		got = append(got, buf[:n]...) // use the bytes first
		if err == io.EOF {
			return string(got), nil
		}
		if err != nil {
			return string(got), err
		}
	}
}

func main() {
	s, err := consume(&lastChunk{data: "abcdefg"})
	fmt.Printf("%q %v\n", s, err)
}
