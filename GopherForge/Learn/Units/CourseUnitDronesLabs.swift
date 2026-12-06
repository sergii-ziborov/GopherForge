#if LESSON_CATALOG_EXPORT
import Foundation

/// Short compiler-graded exercises that consume deterministic model readings.
enum CourseUnitDronesLabs {
    private struct Lab {
        let id: String
        let title: String
        let goal: String
        let instructions: String
        let program: String
        let stub: String
        let implementation: String
        let publicTest: String
        let verification: String

        var lesson: Lesson {
            Lesson(id: id, title: title, objective: goal, explanation: instructions,
                   conceptTags: [GoConcept.stdlibTesting],
                   task: .compile(starter: program.replacingOccurrences(of: "// LEARNER", with: stub), hiddenTest: verification),
                   idiomaticSolution: nil, publicTest: publicTest)
        }

        var solution: String { program.replacingOccurrences(of: "// LEARNER", with: implementation) }
    }

    static let unit = CourseUnit(
        id: "drones-labs", title: "Flight data workbench",
        summary: "Check sensor traces, write a CSV recorder, diagnose a telemetry fault and compare replays.",
        translationNote: "Use deterministic readings from a virtual flight. Run the public tests in the browser or Check your implementation in the app with additional fixtures.",
        lessons: labs.map(\.lesson)
    )
    static var solutions: [String: String] { Dictionary(uniqueKeysWithValues: labs.map { ($0.id, $0.solution) }) }
    private static var labs: [Lab] { [sensor, recorder, diagnosis, comparison] }

    private static let sensor = Lab(
        id: "drones.lab-sensor-trace", title: "Find the largest usable sensor error",
        goal: "Compare raw and estimated altitude using valid, fresh samples.",
        instructions: "Implement `PeakDelta`. Use absolute error in metres. Ignore invalid readings, ages outside 0–250 ms, NaN and infinity. Return `false` when the trace has no usable sample. A good sensor reading with zero error returns `true`. The measurements are from a virtual trace.",
        program: """
        package main

        import (
        \t"fmt"
        \t"math"
        )

        type Reading struct {
        \tRawM, EstimateM float64
        \tAgeMS           int
        \tValid           bool
        }

        func PeakDelta(trace []Reading) (float64, bool) {
        \t// LEARNER
        }

        func main() {
        \ttrace := []Reading{{18, 16, 20, true}, {28, 16, 350, true}, {0, 16, 0, false}}
        \tdelta, ok := PeakDelta(trace)
        \tfmt.Printf("Largest usable error: %.1f m (valid: %t)\\n", delta, ok)
        }
        """,
        stub: "return math.Abs(0), false",
        implementation: """
        var peak float64
        \tfound := false
        \tfor _, s := range trace {
        \t\tdelta := math.Abs(s.RawM - s.EstimateM)
        \t\tif !s.Valid || s.AgeMS < 0 || s.AgeMS > 250 || math.IsNaN(delta) || math.IsInf(delta, 0) {
        \t\t\tcontinue
        \t\t}
        \t\tpeak, found = max(peak, delta), true
        \t}
        \treturn peak, found
        """,
        publicTest: """
        package main

        import "testing"

        func TestSensorTrace(t *testing.T) {
        \tgot, ok := PeakDelta([]Reading{{18, 16, 20, true}, {28, 16, 350, true}})
        \tif !ok || got != 2 {
        \t\tt.Fatalf("want 2 m from a usable sample, got %v (%t)", got, ok)
        \t}
        }
        """,
        verification: """
        package main

        import (
        \t"math"
        \t"testing"
        )

        func TestAlternateTrace(t *testing.T) {
        \ttrace := []Reading{{-3, 0, 250, true}, {4, 9, 120, true}, {99, 0, -1, true}, {math.Inf(1), 0, 1, true}, {0, math.NaN(), 1, true}, {77, 0, 1, false}}
        \tif got, ok := PeakDelta(trace); !ok || got != 5 {
        \t\tt.Fatalf("want 5 m, got %v (%t)", got, ok)
        \t}
        \tif got, ok := PeakDelta([]Reading{{7, 7, 0, true}}); !ok || got != 0 {
        \t\tt.Fatalf("zero is a valid error: %v (%t)", got, ok)
        \t}
        \tif _, ok := PeakDelta(trace[2:]); ok {
        \t\tt.Fatal("unusable trace marked usable")
        \t}
        }
        """
    )

    private static let recorder = Lab(
        id: "drones.lab-flight-recorder", title: "Save a flight log as CSV",
        goal: "Serialize model seconds, altitude and battery with a fixed header.",
        instructions: "Implement `WriteLog` using `encoding/csv`. Output `seconds,altitude_m,battery_pct`, then one row per sample with two decimal places per value. Validate strictly increasing model time before writing any bytes. Leave `main` in place to write `workbench-flight.csv`. Open Output and save the CSV to Files to use it in a later run.",
        program: """
        package main

        import (
        \t"encoding/csv"
        \t"fmt"
        \t"io"
        \t"log"
        \t"os"
        )

        type Sample struct{ Seconds, HeightM, BatteryPct float64 }

        func WriteLog(dst io.Writer, samples []Sample) error {
        \t// LEARNER
        }

        func main() {
        \tf, err := os.Create("workbench-flight.csv")
        \tif err != nil {
        \t\tlog.Fatal(err)
        \t}
        \terr = WriteLog(f, []Sample{{0, 12.8, 99}, {0.25, 13.1, 98.9}})
        \tcloseErr := f.Close()
        \tif err != nil {
        \t\tlog.Fatal(err)
        \t}
        \tif closeErr != nil {
        \t\tlog.Fatal(closeErr)
        \t}
        \tfmt.Println("Open workbench-flight.csv in Output.")
        }
        """,
        stub: "w := csv.NewWriter(dst); return w.Error()",
        implementation: """
        for i, s := range samples {
        \t\tif i > 0 && !(s.Seconds > samples[i-1].Seconds) {
        \t\t\treturn fmt.Errorf("non-increasing time at row %d", i+1)
        \t\t}
        \t}
        \tw := csv.NewWriter(dst)
        \tif err := w.Write([]string{"seconds", "altitude_m", "battery_pct"}); err != nil {
        \t\treturn err
        \t}
        \tfor _, s := range samples {
        \t\trow := []string{fmt.Sprintf("%.2f", s.Seconds), fmt.Sprintf("%.2f", s.HeightM), fmt.Sprintf("%.2f", s.BatteryPct)}
        \t\tif err := w.Write(row); err != nil {
        \t\t\treturn err
        \t\t}
        \t}
        \tw.Flush()
        \treturn w.Error()
        """,
        publicTest: """
        package main

        import (
        \t"strings"
        \t"testing"
        )

        func TestRecord(t *testing.T) {
        \tvar b strings.Builder
        \tif err := WriteLog(&b, []Sample{{0, 12.8, 99}}); err != nil {
        \t\tt.Fatal(err)
        \t}
        \tif b.String() != "seconds,altitude_m,battery_pct\\n0.00,12.80,99.00\\n" {
        \t\tt.Fatalf("unexpected CSV: %q", b.String())
        \t}
        }
        """,
        verification: """
        package main

        import (
        \t"errors"
        \t"strings"
        \t"testing"
        )

        type brokenWriter struct{}

        func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("fixture output failed") }

        func TestRecorderHandlesUnseenRowsAndErrors(t *testing.T) {
        \tvar b strings.Builder
        \tif err := WriteLog(&b, []Sample{{0.5, -3, 87.2}, {1.25, 5, 81.5}}); err != nil {
        \t\tt.Fatal(err)
        \t}
        \tif b.String() != "seconds,altitude_m,battery_pct\\n0.50,-3.00,87.20\\n1.25,5.00,81.50\\n" {
        \t\tt.Fatalf("unexpected CSV: %q", b.String())
        \t}
        \tb.Reset()
        \tif err := WriteLog(&b, []Sample{{2, 0, 80}, {2, 1, 80}}); err == nil || b.Len() != 0 {
        \t\tt.Fatal("wrote an invalid trace")
        \t}
        \tif err := WriteLog(brokenWriter{}, []Sample{{3, 5, 50}}); err == nil {
        \t\tt.Fatal("ignored writer failure")
        \t}
        }
        """
    )

    private static let diagnosis = Lab(
        id: "drones.lab-fault-diagnosis", title: "Diagnose a missing measurement",
        goal: "Assign a reproducible diagnostic label to an interrupted virtual trace.",
        instructions: "Implement `Diagnose`. If the battery is below 20%, return `charge-low`. Otherwise, if the last valid sample is older than 500 ms, return `measurement-stale`. At the boundaries return `nominal`. `now` and `last` come from the same model clock. The result is a log label for later review.",
        program: """
        package main

        import (
        \t"fmt"
        \t"time"
        )

        func Diagnose(now, last time.Duration, battery float64) string {
        \t// LEARNER
        }

        func main() {
        \tfor _, now := range []time.Duration{200 * time.Millisecond, 900 * time.Millisecond} {
        \t\tfmt.Println(now, Diagnose(now, 0, 87))
        \t}
        }
        """,
        stub: "return \"nominal\"",
        implementation: """
        if battery < 20 {
        \t\treturn "charge-low"
        \t}
        \tif now-last > 500*time.Millisecond {
        \t\treturn "measurement-stale"
        \t}
        \treturn "nominal"
        """,
        publicTest: """
        package main

        import (
        \t"testing"
        \t"time"
        )

        func TestGap(t *testing.T) {
        \tif got := Diagnose(900*time.Millisecond, 0, 87); got != "measurement-stale" {
        \t\tt.Fatal(got)
        \t}
        }
        """,
        verification: """
        package main

        import (
        \t"testing"
        \t"time"
        )

        func TestFaultBoundaries(t *testing.T) {
        \tfor _, c := range []struct {
        \t\twhen, last int
        \t\tbattery    float64
        \t\twant       string
        \t}{
        \t\t{750, 250, 20, "nominal"}, {751, 250, 20, "measurement-stale"},
        \t\t{751, 250, 19.99, "charge-low"}, {20, 20, 19, "charge-low"}, {33, 33, 21, "nominal"},
        \t} {
        \t\tif got := Diagnose(time.Duration(c.when)*time.Millisecond, time.Duration(c.last)*time.Millisecond, c.battery); got != c.want {
        \t\t\tt.Fatalf("%+v got %s", c, got)
        \t\t}
        \t}
        }
        """
    )

    private static let comparison = Lab(
        id: "drones.lab-replay-comparison", title: "Compare two virtual replays",
        goal: "Report peak altitude difference and mode disagreements on a shared clock.",
        instructions: "Implement `Compare`. Accept only two non-empty traces of equal length and matching sample times. Return the largest absolute altitude difference in metres and the number of aligned samples with different mode labels. An invalid comparison returns an error. Read the two short fixtures in `main` before running the public test.",
        program: """
        package main

        import (
        \t"fmt"
        \t"math"
        )

        type Frame struct {
        \tTimeMS int
        \tAltM   float64
        \tMode   string
        }
        type Comparison struct {
        \tPeakM         float64
        \tDisagreements int
        }

        func Compare(a, b []Frame) (Comparison, error) {
        \t// LEARNER
        }

        func main() {
        \ta := []Frame{{100, 1, "climb"}, {300, 3, "hold"}}
        \tb := []Frame{{100, 1.5, "climb"}, {300, 5, "climb"}}
        \tdelta, err := Compare(a, b)
        \tfmt.Printf("Largest difference: %.1f m; mode disagreements: %d; error: %v\\n", delta.PeakM, delta.Disagreements, err)
        }
        """,
        stub: "return Comparison{PeakM: math.Abs(0)}, nil",
        implementation: """
        if len(a) == 0 || len(a) != len(b) {
        \t\treturn Comparison{}, fmt.Errorf("need two aligned traces")
        \t}
        \tvar result Comparison
        \tfor i, point := range a {
        \t\tif point.TimeMS != b[i].TimeMS {
        \t\t\treturn Comparison{}, fmt.Errorf("time mismatch at row %d", i+1)
        \t\t}
        \t\tresult.PeakM = max(result.PeakM, math.Abs(point.AltM-b[i].AltM))
        \t\tif point.Mode != b[i].Mode {
        \t\t\tresult.Disagreements++
        \t\t}
        \t}
        \treturn result, nil
        """,
        publicTest: """
        package main

        import "testing"

        func TestReplayDifference(t *testing.T) {
        \tgot, err := Compare([]Frame{{100, 3, "hold"}}, []Frame{{100, 5, "climb"}})
        \tif err != nil || got != (Comparison{2, 1}) {
        \t\tt.Fatalf("got %+v: %v", got, err)
        \t}
        }
        """,
        verification: """
        package main

        import "testing"

        func TestCompareWithIndependentFrames(t *testing.T) {
        \ta := []Frame{{3, 6, "up"}, {5, 8, "hold"}, {12, 7, "hold"}}
        \tb := []Frame{{3, 4, "up"}, {5, 1, "up"}, {12, 3, "down"}}
        \tif got, err := Compare(a, b); err != nil || got != (Comparison{7, 2}) {
        \t\tt.Fatalf("got %+v: %v", got, err)
        \t}
        \tif _, err := Compare(a, b[:1]); err == nil {
        \t\tt.Fatal("accepted unequal lengths")
        \t}
        \tif _, err := Compare(nil, nil); err == nil {
        \t\tt.Fatal("accepted empty traces")
        \t}
        \tb[2].TimeMS++
        \tif _, err := Compare(a, b); err == nil {
        \t\tt.Fatal("accepted different clocks")
        \t}
        }
        """
    )
}
#endif
