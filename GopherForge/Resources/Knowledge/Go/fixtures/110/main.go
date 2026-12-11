// go.semantics.110 — two embedded fields at the same depth make the promoted name ambiguous.
package main

import "fmt"

type File struct{}

func (File) Close() error { return nil }

type Conn struct{}

func (Conn) Close() error { return nil }

type Pipe struct {
	File
	Conn
}

func main() {
	var p Pipe
	fmt.Println(p.Close())
}
