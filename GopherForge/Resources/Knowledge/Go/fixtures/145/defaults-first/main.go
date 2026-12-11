// go.semantics.145 contrast — start from the defaults, then let each option override them in order.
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
	s := &Server{port: 80, maxConns: 100}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func main() {
	fmt.Println(New(WithPort(9000)).port)
	fmt.Println(New().port)
}
