// go.semantics.115 (contrast) — releasing with defer frees the slot on every path.
package main

import (
	"errors"
	"fmt"
	"sync"
)

func work(i int) error {
	if i < 2 {
		return errors.New("fail")
	}
	return nil
}

func main() {
	sem := make(chan struct{}, 2)
	var wg sync.WaitGroup
	for i := range 3 {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			if err := work(i); err != nil {
				return
			}
		})
	}
	wg.Wait()
	fmt.Println("done")
}
