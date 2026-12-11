// go.semantics.145 — functional options must be applied after the defaults, or the defaults overwrite them.
package main

import "fmt"

type Server struct {
	port     int
	maxConns int
}

type Option func(*Server)

func WithPort(p int) Option {
	return func(s *Server) { s.port = p }
}

func New(opts ...Option) *Server {
	s := &Server{}
	for _, opt := range opts {
		opt(s)
	}
	s.port = 80 // defaults, set too late
	s.maxConns = 100
	return s
}

func main() {
	fmt.Println(New(WithPort(9000)).port)
}
