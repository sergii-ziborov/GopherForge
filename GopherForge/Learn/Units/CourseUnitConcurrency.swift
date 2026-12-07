#if LESSON_CATALOG_EXPORT
import Foundation

/// Unit F — goroutines, channels, select and cancellation.
///
/// Shapes taken from A Tour of Go's concurrency pages, written for someone
/// who already has threads and wants the Go versions of them.
enum CourseUnitConcurrency {
    static let unit = CourseUnit(
        id: "concurrency",
        title: "Concurrency",
        summary: "Goroutines, channel ownership, select, buffers and who may send.",
        translationNote: """
        A goroutine is not a promise and not a thread. It has no handle, no \
        return value and no join — which is why channels and WaitGroups exist, \
        and why "who closes this channel" is a design question rather than a \
        detail.
        """,
        lessons: [
            unbufferedRendezvous, goroutinesHaveNoHandle, senderOwnsClose,
            selectAndContext, mutexOrChannel, workerPool,
            bufferedChannels, rangeAndClose, selectDefault, directionalChannels,
            syncOnce,
        ]
    )

    static let unbufferedRendezvous = Lesson(
        id: "concurrency.unbuffered-rendezvous",
        title: "An unbuffered channel is a meeting",
        objective: "Say what blocks, and for how long, on a channel with no buffer.",
        explanation: """
        A send on an unbuffered channel does not complete until a receiver \
        takes the value, and a receive does not complete until a sender \
        provides one. It is a rendezvous, not a mailbox.

        This is why the classic first Go deadlock is one line long: send on an \
        unbuffered channel from the only goroutine there is, and nobody can \
        ever arrive to meet it. The runtime notices that every goroutine is \
        asleep and stops the program, which is a much better failure than a \
        silent hang.

        A nil channel is the extreme case: it can never meet a partner. A send to a nil channel or a receive from it blocks forever, so a channel declared with `var ch chan int` must be created with `make` before use. In a `select`, a case whose channel is nil is never ready; setting a channel variable to nil is the usual way to switch one case off, for example after that input has been closed.

        ```go
        var ch chan int // nil: never made
        select {
        case v := <-ch: // never ready
            fmt.Println(v)
        default:
            fmt.Println("not ready") // always printed
        }
        ```
        """,
        conceptTags: [GoConcept.deadlock, GoConcept.selectBranch],
        task: .predict(
            source: """
            package main

            func main() {
            \tready := make(chan string)
            \tready <- "hello"
            \tprintln(<-ready)
            }
            """,
            question: "What happens, and would a buffer of one change it?",
            answer: """
            It deadlocks: fatal error: all goroutines are asleep - deadlock!

            The send blocks waiting for a receiver, and the only goroutine that \
            could receive is the one already blocked sending. make(chan string, 1) \
            would let the send complete into the buffer, and the program would \
            print hello.
            """
        ),
        idiomaticSolution: nil
    )

    static let goroutinesHaveNoHandle = Lesson(
        id: "concurrency.no-handle",
        title: "go returns nothing",
        objective: "Get a result out of a goroutine, and know when the program stops waiting.",
        explanation: """
        go f() starts f and immediately continues. There is no future to await \
        and no value to collect, so the result has to come back through a \
        channel or a shared variable protected by something.

        The second half matters just as much: when main returns, the program \
        exits and every remaining goroutine simply stops. A goroutine still \
        blocked at that moment did not fail — it was never finished.

        A channel also orders memory. In the Go memory model, a send on a channel is synchronized before the corresponding receive completes, so everything a goroutine wrote before sending is visible to the goroutine that received: a result stored in a shared variable before `done <- true` can be read safely after `<-done`. Waiting with `time.Sleep` creates no such ordering; without a channel operation, a `sync` call or an atomic operation between them, the write and the read are a data race even if the goroutine had plenty of time to finish.

        ```go
        var result int
        done := make(chan bool)
        go func() {
            result = 42 // written before the send
            done <- true
        }()
        <-done              // the send is synchronized before this receive completes
        fmt.Println(result) // guaranteed to print 42
        ```
        """,
        conceptTags: [GoConcept.goroutineLeak, GoConcept.waitGroup],
        task: .predict(
            source: """
            package main

            import "fmt"

            func main() {
            \tresults := make(chan int)
            \tgo func() { results <- 42 }()
            \tgo func() { fmt.Println("this may never print") }()
            \tfmt.Println(<-results)
            }
            """,
            question: "Is the second goroutine guaranteed to print?",
            answer: """
            No.

            main returns as soon as it receives from results, and nothing makes \
            it wait for the second goroutine. It may print, may not, and the \
            program is wrong either way if the output matters.
            """
        ),
        idiomaticSolution: nil
    )

    static let senderOwnsClose = Lesson(
        id: "concurrency.channel-close",
        title: "The sender closes, the receiver ranges",
        objective: "Decide who closes a channel, and why the other side must not.",
        explanation: """
        Closing a channel says that no more values will be sent. Give that decision to the producer, or to a coordinator that knows all producers have finished. A receiver should not close a stream while senders may still use it.

        Receivers can drain a closed buffered channel. `v, ok := <-ch` reports false only when the channel is closed and empty; `for v := range ch` then ends. Sending after close and closing twice both panic.
        """,
        conceptTags: [GoConcept.channelClose],
        task: .compile(
            starter: """
            package main

            // squares should send each square and then let the consumer's range
            // loop finish on its own.
            func squares(n int) <-chan int {
            \tout := make(chan int)
            \tgo func() {
            \t\tfor i := 1; i <= n; i++ {
            \t\t\tout <- i * i
            \t\t}
            \t}()
            \treturn out
            }

            func main() {}
            """,
            hiddenTest: """
            package main

            import "testing"

            func TestSquaresClosesWhenDone(t *testing.T) {
            \tvar got []int
            \tfor value := range squares(3) {
            \t\tgot = append(got, value)
            \t}
            \tif len(got) != 3 || got[0] != 1 || got[2] != 9 {
            \t\tt.Fatalf("squares produced %v", got)
            \t}
            }
            """
        ),
        idiomaticSolution: """
        func squares(n int) <-chan int {
        \tout := make(chan int)
        \tgo func() {
        \t\tdefer close(out)
        \t\tfor i := 1; i <= n; i++ {
        \t\t\tout <- i * i
        \t\t}
        \t}()
        \treturn out
        }
        """
    )

    static let selectAndContext = Lesson(
        id: "concurrency.select-context",
        title: "select waits on several things; context says stop",
        objective: "Make a blocking operation cancellable without a flag or a kill switch.",
        explanation: """
        select blocks until one of its cases can proceed, and picks randomly \
        among those that are ready. Adding a case for <-ctx.Done() turns any \
        wait into a cancellable one.

        The convention that makes this composable: context is the first \
        parameter, it is passed rather than stored, and cancel is always \
        deferred so the resources behind it are released on every path.
        """,
        conceptTags: [GoConcept.selectBranch, GoConcept.contextCancel, GoConcept.contextFirstParameter],
        task: .compile(
            starter: """
            package main

            import (
            \t"context"
            \t"errors"
            )

            // waitFor should return ctx.Err() when the context is cancelled
            // before a value arrives.
            func waitFor(ctx context.Context, values <-chan int) (int, error) {
            \treturn <-values, nil
            }

            func main() { _ = errors.New }
            """,
            hiddenTest: """
            package main

            import (
            \t"context"
            \t"errors"
            \t"testing"
            )

            func TestWaitForCancelled(t *testing.T) {
            \tctx, cancel := context.WithCancel(context.Background())
            \tcancel()
            \t_, err := waitFor(ctx, make(chan int))
            \tif !errors.Is(err, context.Canceled) {
            \t\tt.Fatalf("err = %v, want context.Canceled", err)
            \t}
            }

            func TestWaitForValue(t *testing.T) {
            \tvalues := make(chan int, 1)
            \tvalues <- 7
            \tgot, err := waitFor(context.Background(), values)
            \tif err != nil || got != 7 {
            \t\tt.Fatalf("waitFor = %d, %v", got, err)
            \t}
            }
            """
        ),
        idiomaticSolution: """
        func waitFor(ctx context.Context, values <-chan int) (int, error) {
        \tselect {
        \tcase value := <-values:
        \t\treturn value, nil
        \tcase <-ctx.Done():
        \t\treturn 0, ctx.Err()
        \t}
        }
        """
    )
}

#endif
