// go.semantics.169 — the same bytes are different numbers in big- and little-endian order.
package main

import (
	"encoding/binary"
	"fmt"
)

func main() {
	b := []byte{0x00, 0x01}
	big := binary.BigEndian.Uint16(b)
	little := binary.LittleEndian.Uint16(b)
	fmt.Println(big, little)
}
