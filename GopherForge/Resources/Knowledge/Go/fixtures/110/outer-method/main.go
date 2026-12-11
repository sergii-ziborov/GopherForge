// go.semantics.110 (contrast) — the ambiguity is harmless until the selector is used, and an outer method resolves it.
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

func (p Pipe) Close() error {
	p.Conn.Close()
	return p.File.Close()
}

func main() {
	var p Pipe
	fmt.Println(p.Close())
}
