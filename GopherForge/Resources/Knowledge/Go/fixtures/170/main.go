// go.semantics.170 — standard base64 uses + / and = padding; RawURLEncoding uses - _ and no padding.
package main

import (
	"encoding/base64"
	"fmt"
)

func main() {
	b := []byte{0xfb, 0xff}
	std := base64.StdEncoding.EncodeToString(b)
	url := base64.RawURLEncoding.EncodeToString(b)
	fmt.Println(std, url)

	_, err := base64.StdEncoding.DecodeString(url)
	fmt.Println(err != nil)
}
