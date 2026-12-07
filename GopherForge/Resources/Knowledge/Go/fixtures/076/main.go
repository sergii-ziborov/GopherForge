// go.semantics.076 — when several select cases are ready, one is chosen pseudo-randomly; order is not priority.
package main

import "fmt"

func main() {
	a := make(chan string, 1)
	b := make(chan string, 1)
	wins := map[string]int{}
	const rounds = 1000
	for range rounds {
		a <- "a"
		b <- "b" // both cases are ready before every select
		select {
		case v := <-a:
			wins[v]++
			<-b // drain the other so the next round starts empty
		case v := <-b:
			wins[v]++
			<-a
		}
	}
	fmt.Println("each select ran exactly one case:", wins["a"]+wins["b"] == rounds)
	// With a uniform choice, the chance that one case never wins in
	// 1000 rounds is 2^-999, so both lines below are true in practice.
	fmt.Println("first case won sometimes:", wins["a"] > 0)
	fmt.Println("second case won sometimes:", wins["b"] > 0)
}
