// go.semantics.156 — os.Exit ends the process at once: deferred calls, including a bufio Flush, never run.
package main

import (
	"bufio"
	"fmt"
	"os"
)

func main() {
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()

	fmt.Fprintln(w, "report ready")
	os.Exit(0) // the buffered line is lost
}
