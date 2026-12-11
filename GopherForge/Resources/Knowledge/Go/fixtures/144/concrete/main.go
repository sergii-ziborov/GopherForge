// go.semantics.144 contrast — return the concrete type; it still satisfies Store wherever one is needed.
package main

import "fmt"

type Store interface {
	Get(key string) string
}

type FileStore struct{ path string }

func (f *FileStore) Get(key string) string { return key + "@" + f.path }
func (f *FileStore) Path() string          { return f.path }

func NewFileStore(path string) *FileStore {
	return &FileStore{path: path}
}

func lookup(s Store, key string) string { return s.Get(key) } // accept the interface

func main() {
	s := NewFileStore("/var/db")
	fmt.Println(s.Path())
	fmt.Println(lookup(s, "user"))
}
