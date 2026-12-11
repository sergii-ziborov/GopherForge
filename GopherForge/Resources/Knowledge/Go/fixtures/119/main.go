// go.semantics.119 — a panic in a goroutine started by wg.Go is not recovered by main.
package main

import (
	"fmt"
	"sync"
)

func main() {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r)
		}
	}()
	var wg sync.WaitGroup
	wg.Go(func() {
		panic("boom")
	})
	wg.Wait()
	fmt.Println("done")
}
