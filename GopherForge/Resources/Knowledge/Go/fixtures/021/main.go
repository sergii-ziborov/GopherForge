// go.semantics.021 — len counts UTF-8 bytes; utf8.RuneCountInString counts code points.
package main

import (
	"fmt"
	"unicode/utf8"
)

func main() {
	s := "é🙂"
	fmt.Println(len(s), utf8.RuneCountInString(s))
}
