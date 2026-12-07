// T10 variant — strings.Reader reports io.EOF on a separate call with n == 0; the same loop keeps every byte.
package main

import (
	"fmt"
	"strings"
)

func main() {
	r := strings.NewReader("gopher")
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
