// go.semantics.086 — Load then Store is not an atomic increment: another goroutine can write in between.
package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

// interleave runs first in a new goroutine and runs second to completion
// while first is paused between its read and its write. The scheduler may
// choose that order at any time; the channels only make it happen every run.
func interleave(first func(pause func()), second func()) {
	paused := make(chan struct{})
	resume := make(chan struct{})
	done := make(chan struct{})
	var once sync.Once
	pause := func() {
		once.Do(func() {
			paused <- struct{}{}
			<-resume
		})
	}
	go func() {
		defer close(done)
		first(pause)
	}()
	<-paused
	second()
	close(resume)
	<-done
}

func main() {
	var n atomic.Int64
	interleave(func(pause func()) {
		v := n.Load() // reads 0
		pause()
		n.Store(v + 1) // writes 1, erasing the other increment
	}, func() {
		n.Store(n.Load() + 1)
	})
	fmt.Println("Load then Store:", n.Load())

	var m atomic.Int64
	interleave(func(pause func()) {
		for {
			v := m.Load()
			pause()
			if m.CompareAndSwap(v, v+1) { // fails once because m changed, then retries
				return
			}
		}
	}, func() {
		m.Add(1)
	})
	fmt.Println("CompareAndSwap loop:", m.Load())
}
