// T10 — use the n bytes from Read before looking at err: this reader returns its last bytes together with io.EOF.
package main

import (
	"fmt"
	"strings"
	"testing/iotest"
)

func main() {
	r := iotest.DataErrReader(strings.NewReader("abcdefg"))
	buf := make([]byte, 4)
	var got []byte
	for {
		n, err := r.Read(buf)
		fmt.Println(n, err)
		got = append(got, buf[:n]...)
		if err != nil {
			break
		}
	}
	fmt.Printf("%q\n", got)
}
