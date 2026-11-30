// Generated from tested sources by a one-off script; each template was built
// for wasip1, run, vetted and tested before it was written here.
import Foundation

extension ProjectTemplate {
    static let cobraCLI = ProjectTemplate(
        id: "cobra-cli",
        title: "Cobra CLI",
        summary: "Subcommands, flags and help with spf13/cobra.",
        systemImage: "chevron.left.forwardslash.chevron.right",
        entryFile: "main.go",
        files: [
            "main.go": """
            package main

            import (
            \t"fmt"
            \t"os"
            \t"strings"

            \t"github.com/spf13/cobra"
            )

            func newRootCommand() *cobra.Command {
            \troot := &cobra.Command{
            \t\tUse:   "forge",
            \t\tShort: "A small command-line tool built with Cobra",
            \t}

            \tvar shout bool
            \tgreet := &cobra.Command{
            \t\tUse:   "greet [name]",
            \t\tShort: "Greet someone",
            \t\tArgs:  cobra.MaximumNArgs(1),
            \t\tRun: func(cmd *cobra.Command, args []string) {
            \t\t\tname := "gopher"
            \t\t\tif len(args) == 1 {
            \t\t\t\tname = args[0]
            \t\t\t}
            \t\t\tmessage := fmt.Sprintf("hello, %s", name)
            \t\t\tif shout {
            \t\t\t\tmessage = strings.ToUpper(message)
            \t\t\t}
            \t\t\tfmt.Fprintln(cmd.OutOrStdout(), message)
            \t\t},
            \t}
            \tgreet.Flags().BoolVarP(&shout, "shout", "s", false, "print in capitals")

            \tcount := &cobra.Command{
            \t\tUse:   "count word...",
            \t\tShort: "Count the words given",
            \t\tArgs:  cobra.MinimumNArgs(1),
            \t\tRun: func(cmd *cobra.Command, args []string) {
            \t\t\tfmt.Fprintf(cmd.OutOrStdout(), "%d words\\n", len(args))
            \t\t},
            \t}

            \troot.AddCommand(greet, count)
            \treturn root
            }

            // Cobra is downloaded on the first build. Run arguments go to the program as
            // usual; with none, a short demonstration runs instead.
            func main() {
            \troot := newRootCommand()
            \tif len(os.Args) > 1 {
            \t\tif err := root.Execute(); err != nil {
            \t\t\tos.Exit(1)
            \t\t}
            \t\treturn
            \t}
            \tfor _, args := range [][]string{{"greet"}, {"greet", "ada", "--shout"}, {"count", "go", "is", "fun"}} {
            \t\tfmt.Printf("$ forge %s\\n", strings.Join(args, " "))
            \t\troot.SetArgs(args)
            \t\t_ = root.Execute()
            \t}
            }
            """,
        ],
        section: .commandLine,
        dependencies: .modules(
            [
                GoModule.Requirement(path: "github.com/spf13/cobra", version: "v1.10.2", isIndirect: false),
                GoModule.Requirement(path: "github.com/inconshreveable/mousetrap", version: "v1.1.0", isIndirect: true),
                GoModule.Requirement(path: "github.com/spf13/pflag", version: "v1.0.9", isIndirect: true),
            ],
            sum: """
            github.com/inconshreveable/mousetrap v1.1.0 h1:wN+x4NVGpMsO7ErUn/mUI3vEoE6Jt13X2s0bqwp9tc8=
            github.com/inconshreveable/mousetrap v1.1.0/go.mod h1:vpF70FUmC8bwa3OWnCshd2FqLfsEA9PFc4w1p2J65bw=
            github.com/spf13/cobra v1.10.2 h1:DMTTonx5m65Ic0GOoRY2c16WCbHxOOw6xxezuLaBpcU=
            github.com/spf13/cobra v1.10.2/go.mod h1:7C1pvHqHw5A4vrJfjNwvOdzYu0Gml16OCs2GRiTUUS4=
            github.com/spf13/pflag v1.0.9 h1:9exaQaMOCwffKiiiYk6/BndUBv+iRViNW+4lEMi0PvY=
            github.com/spf13/pflag v1.0.9/go.mod h1:McXfInJRrz4CZXVZOBLb0bTZqETkiAhM9Iw0y3An2Bg=

            """
        )
    )

    static let genericsLibrary = ProjectTemplate(
        id: "generics",
        title: "Generic collections",
        summary: "Map, Filter, Reduce and a Set[T], with type parameters and tests.",
        systemImage: "square.stack.3d.up",
        entryFile: "main.go",
        files: [
            "collections.go": """
            package main

            import "cmp"

            // Map applies f to every element, keeping the order.
            func Map[T, U any](items []T, f func(T) U) []U {
            \tout := make([]U, 0, len(items))
            \tfor _, item := range items {
            \t\tout = append(out, f(item))
            \t}
            \treturn out
            }

            // Filter keeps the elements keep says yes to.
            func Filter[T any](items []T, keep func(T) bool) []T {
            \tvar out []T
            \tfor _, item := range items {
            \t\tif keep(item) {
            \t\t\tout = append(out, item)
            \t\t}
            \t}
            \treturn out
            }

            // Reduce folds the slice into one value, starting from initial.
            func Reduce[T, A any](items []T, initial A, f func(A, T) A) A {
            \tacc := initial
            \tfor _, item := range items {
            \t\tacc = f(acc, item)
            \t}
            \treturn acc
            }

            // Max returns the largest value, or the zero value for no values.
            func Max[T cmp.Ordered](values ...T) T {
            \tvar best T
            \tfor i, value := range values {
            \t\tif i == 0 || value > best {
            \t\t\tbest = value
            \t\t}
            \t}
            \treturn best
            }

            // Set is a set of comparable values.
            type Set[T comparable] struct{ items map[T]struct{} }

            func NewSet[T comparable](values ...T) Set[T] {
            \tset := Set[T]{items: make(map[T]struct{}, len(values))}
            \tfor _, value := range values {
            \t\tset.Add(value)
            \t}
            \treturn set
            }

            func (s Set[T]) Add(value T)      { s.items[value] = struct{}{} }
            func (s Set[T]) Has(value T) bool { _, ok := s.items[value]; return ok }
            func (s Set[T]) Len() int         { return len(s.items) }
            """,
            "collections_test.go": """
            package main

            import (
            \t"slices"
            \t"testing"
            )

            func TestMapFilterReduce(t *testing.T) {
            \tdoubled := Map([]int{1, 2, 3}, func(n int) int { return n * 2 })
            \tif !slices.Equal(doubled, []int{2, 4, 6}) {
            \t\tt.Fatalf("Map = %v", doubled)
            \t}
            \teven := Filter([]int{1, 2, 3, 4}, func(n int) bool { return n%2 == 0 })
            \tif !slices.Equal(even, []int{2, 4}) {
            \t\tt.Fatalf("Filter = %v", even)
            \t}
            \tif sum := Reduce([]int{1, 2, 3}, 0, func(a, n int) int { return a + n }); sum != 6 {
            \t\tt.Fatalf("Reduce = %d", sum)
            \t}
            }

            func TestMaxAndSet(t *testing.T) {
            \tif got := Max(3, 9, 2); got != 9 {
            \t\tt.Fatalf("Max = %d", got)
            \t}
            \tif got := Max[string](); got != "" {
            \t\tt.Fatalf("Max of nothing = %q", got)
            \t}
            \tset := NewSet("a", "b", "a")
            \tif set.Len() != 2 || !set.Has("a") || set.Has("z") {
            \t\tt.Fatalf("set = %v", set.items)
            \t}
            }
            """,
            "main.go": """
            package main

            import (
            \t"fmt"
            \t"strings"
            )

            func main() {
            \twords := []string{"go", "is", "a", "small", "language", "go"}

            \tlengths := Map(words, func(w string) int { return len(w) })
            \tlong := Filter(words, func(w string) bool { return len(w) > 2 })
            \ttotal := Reduce(lengths, 0, func(sum, n int) int { return sum + n })
            \tunique := NewSet(words...)

            \tfmt.Println("lengths:", lengths)
            \tfmt.Println("long words:", strings.Join(long, " "))
            \tfmt.Println("letters:", total)
            \tfmt.Println("distinct words:", unique.Len(), "contains go:", unique.Has("go"))
            \tfmt.Println("max length:", Max(lengths...))
            }
            """,
        ],
        section: .basics,
        dependencies: .none
    )
}
