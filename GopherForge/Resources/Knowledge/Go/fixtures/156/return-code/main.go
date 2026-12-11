// go.semantics.156 contrast — do the work in run, let its defers finish, and call os.Exit only with run's result.
package main

import (
	"bufio"
	"fmt"
	"os"
)

func run() int {
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()

	fmt.Fprintln(w, "report ready")
	return 0
}

func main() {
	os.Exit(run())
}
