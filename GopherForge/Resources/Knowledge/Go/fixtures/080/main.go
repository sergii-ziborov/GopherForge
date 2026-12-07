// go.semantics.080 — a goroutine outlives the function that started it; it ends when its own function returns.
package main

import "fmt"

var (
	release = make(chan struct{})
	stopped = make(chan struct{})
)

func start() {
	go func() {
		defer close(stopped)
		<-release // blocks until someone closes release
	}()
}

func main() {
	start()

	select {
	case <-stopped:
		fmt.Println("goroutine ended with start")
	default:
		fmt.Println("start returned; goroutine still running")
	}

	close(release) // give it an exit path...
	<-stopped      // ...and wait for it to finish
	fmt.Println("goroutine ended after release")
}
