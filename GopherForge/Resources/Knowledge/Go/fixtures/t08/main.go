// T08 — with two ready cases select may run either one; the send value next() is evaluated on entry either way.
package main

import "fmt"

// round is the trace's program. It reports which case ran and how many
// times next() was called, instead of printing one random outcome.
func round() (string, int) {
	a := make(chan int, 1)
	b := make(chan int, 1)
	a <- 1
	calls := 0
	next := func() int { calls++; return 2 }
	select {
	case v := <-a:
		return fmt.Sprint("received ", v), calls
	case b <- next():
		return fmt.Sprint("sent ", <-b), calls
	}
}

func main() {
	const rounds = 1000
	ran := map[string]int{}
	onceEach := true
	for range rounds {
		which, calls := round()
		ran[which]++
		onceEach = onceEach && calls == 1
	}
	fmt.Println("next() called once in every select:", onceEach)
	fmt.Println("every select ran exactly one case:", ran["received 1"]+ran["sent 2"] == rounds)
	// The choice is uniform, so the chance that one case never runs in
	// 1000 selects is 2^-999: both lines below are true in practice.
	fmt.Println("case <-a ran sometimes:", ran["received 1"] > 0)
	fmt.Println("case b <- next() ran sometimes:", ran["sent 2"] > 0)
}
