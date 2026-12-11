// go.semantics.160 — an unrecovered panic in any goroutine kills the whole program; recover in main cannot catch it.
package main

import "fmt"

func main() {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r)
		}
	}()

	done := make(chan struct{})
	go func() {
		panic("worker failed")
	}()
	<-done
}
