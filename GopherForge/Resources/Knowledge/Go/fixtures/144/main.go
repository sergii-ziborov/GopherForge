// go.semantics.144 — a constructor that returns an interface hides every method the interface does not list.
package main

import "fmt"

type Store interface {
	Get(key string) string
}

type FileStore struct{ path string }

func (f *FileStore) Get(key string) string { return key + "@" + f.path }
func (f *FileStore) Path() string          { return f.path }

func NewFileStore(path string) Store {
	return &FileStore{path: path}
}

func main() {
	s := NewFileStore("/var/db")
	fmt.Println(s.Path()) // compile error: Store has no Path
}
