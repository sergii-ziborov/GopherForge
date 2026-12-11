// go.semantics.146 — two embedded fields promote the same method at the same depth: the selector is ambiguous.
package main

import "fmt"

type Reader struct{}

func (Reader) Close() error { fmt.Println("reader closed"); return nil }

type Writer struct{}

func (Writer) Close() error { fmt.Println("writer closed"); return nil }

type File struct {
	Reader
	Writer
}

func main() {
	var f File
	f.Close() // compile error: ambiguous selector
}
