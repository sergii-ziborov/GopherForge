// T10 variant, wrong on purpose — checking err before using buf[:n] drops the bytes delivered with io.EOF.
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
		if err != nil {
			break
		}
		got = append(got, buf[:n]...)
	}
	fmt.Printf("%q\n", got)
}
