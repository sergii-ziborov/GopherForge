// go.semantics.146 contrast — a method declared on File itself is shallower and wins; it decides what Close means.
package main

import (
	"errors"
	"fmt"
)

type Reader struct{}

func (Reader) Close() error { fmt.Println("reader closed"); return nil }

type Writer struct{}

func (Writer) Close() error { fmt.Println("writer closed"); return nil }

type File struct {
	Reader
	Writer
}

func (f File) Close() error {
	return errors.Join(f.Writer.Close(), f.Reader.Close())
}

func main() {
	var f File
	fmt.Println(f.Close())
}
