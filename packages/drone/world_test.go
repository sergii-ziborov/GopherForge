package drone

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func hasEvent(sim *Sim, text string) bool {
	for _, e := range sim.Events() {
		if strings.Contains(e.Text, text) {
			return true
		}
	}
	return false
}

func hover(t *testing.T, sim *Sim, d *Drone, alt float64) {
	t.Helper()
	d.Arm()
	d.TakeOff(alt)
	if !sim.RunUntil(30, func(float64) bool { return d.Arrived() }) {
		t.Fatalf("take-off did not finish: %+v", d.State())
	}
}

func TestRangefinderSeesObstaclesAndTouchingOneIsACrash(t *testing.T) {
	sim := New(Config{Seed: 3, Obstacles: []Obstacle{{Name: "mast", X: 20, Radius: 2, Height: 30}, {X: 0, Y: -12, Radius: 1, Height: 5}}})
	d := sim.Drone()
	hover(t, sim, d, 10)
	if r := d.Range(0); math.Abs(r-18) > 0.3 {
		t.Fatalf("range east %.2f, want about 18", r)
	}
	scan := d.Scan(4)
	if math.Abs(scan[0]-18) > 0.3 || scan[1] != RangeMax || scan[2] != RangeMax {
		t.Fatalf("scan %v", scan)
	}
	// the 5 m obstacle to the south is below the drone at 10 m
	if scan[3] != RangeMax {
		t.Fatalf("a lower obstacle was measured: %v", scan)
	}
	d.GoTo(Vec3{X: 40, Z: 10})
	sim.RunUntil(30, func(float64) bool { return d.State().Mode == Crashed })
	if d.State().Mode != Crashed || !hasEvent(sim, "hit mast") {
		t.Fatalf("flew through the mast: %+v %v", d.State(), sim.Events())
	}
	sim.Run(5, nil)
	if z := d.State().Pos.Z; z != 0 {
		t.Fatalf("a crashed drone stays in the air at %.1f m", z)
	}
	if err := d.Arm(); err != ErrCrashed {
		t.Fatalf("arm after crash: %v", err)
	}
}

func TestBeaconSeesAPadBelowWithinItsCone(t *testing.T) {
	sim := New(Config{Seed: 5, Pads: []Vec3{{X: 3, Y: 2}, {X: 40}}})
	d := sim.Drone()
	if _, ok := d.Beacon(); ok {
		t.Fatal("a beacon on the ground sees the pad")
	}
	hover(t, sim, d, 10)
	off, ok := d.Beacon()
	if !ok || math.Abs(off.X-3) > 0.5 || math.Abs(off.Y-2) > 0.5 || math.Abs(off.Z+10) > 0.5 {
		t.Fatalf("beacon %v %v", off, ok)
	}
	// land on the pad by flying the beacon's offset, as precision landing does
	for i := 0; i < 3; i++ {
		off, _ := d.Beacon()
		p := d.State().Pos.Add(off.Horizontal())
		d.GoTo(Vec3{p.X, p.Y, 10})
		sim.RunUntil(30, func(float64) bool { return d.Arrived() })
	}
	d.Land()
	sim.RunUntil(30, func(float64) bool { return d.State().Landed })
	if miss := d.State().Pos.Sub(Vec3{X: 3, Y: 2}).Len(); miss > 0.5 {
		t.Fatalf("landed %.2f m from the pad", miss)
	}
}

func TestLinkLossStartsAReturnHomeAfterFiveSeconds(t *testing.T) {
	sim := New(Config{Seed: 2, LinkRange: 50})
	d := sim.Drone()
	hover(t, sim, d, 10)
	if !d.Link() {
		t.Fatal("no link at home")
	}
	d.GoTo(Vec3{X: 90, Z: 10})
	sim.RunUntil(60, func(float64) bool { return !d.Link() })
	lost := sim.Time()
	sim.RunUntil(20, func(float64) bool { return d.State().Mode == Returning })
	if d.State().Mode != Returning || sim.Time()-lost < 4.9 || sim.Time()-lost > 5.2 {
		t.Fatalf("mode %v %.1f s after the link dropped", d.State().Mode, sim.Time()-lost)
	}
	sim.RunUntil(120, func(float64) bool { return d.State().Landed })
	if !hasEvent(sim, "link lost for 5 s: return to home") || !hasEvent(sim, "link restored") || !d.State().Landed {
		t.Fatalf("events %v state %+v", sim.Events(), d.State())
	}
}

func TestGPSLossFreezesTelemetryDriftsAndLands(t *testing.T) {
	sim := New(Config{Seed: 4, Wind: Vec3{X: 4}})
	d := sim.Drone()
	hover(t, sim, d, 20)
	start := d.State().Pos
	d.LoseGPS(10)
	frozen, frozenVel := d.Telemetry().GPS, d.Telemetry().Velocity
	sim.Run(2.5, nil)
	if d.GPSFix() || d.Telemetry().GPS != frozen || d.Telemetry().Velocity != frozenVel || d.State().Mode != Hold {
		t.Fatalf("fix %v gps %v (was %v) mode %v", d.GPSFix(), d.Telemetry().GPS, frozen, d.State().Mode)
	}
	sim.Run(1, nil)
	if d.State().Mode != Landing || !hasEvent(sim, "no GPS for 3 s: landing") {
		t.Fatalf("mode %v events %v", d.State().Mode, sim.Events())
	}
	if drift := d.State().Pos.X - start.X; drift < 1 {
		t.Fatalf("drifted %.1f m downwind without GPS", drift)
	}
	sim.RunUntil(30, func(float64) bool { return d.GPSFix() })
	sim.Run(0.4, nil)
	if !hasEvent(sim, "GPS fix back") || d.Telemetry().GPS == frozen {
		t.Fatalf("fix did not come back: %v", sim.Events())
	}
}

func TestNewWorldFeaturesAreRecorded(t *testing.T) {
	dir := t.TempDir()
	wd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(wd)
	sim := New(Config{Obstacles: []Obstacle{{X: 5, Y: 6, Radius: 2, Height: 12}}, Pads: []Vec3{{X: 1, Y: 2}}, LinkRange: 80})
	sim.Run(1, nil)
	if err := sim.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "flight.gfflight"))
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Obstacles [][]float64 `json:"obstacles"`
		Pads      [][]float64 `json:"pads"`
		LinkRange float64     `json:"linkRange"`
	}
	json.Unmarshal(data, &rec)
	if len(rec.Obstacles) != 1 || rec.Obstacles[0][3] != 12 || len(rec.Pads) != 1 || rec.LinkRange != 80 {
		t.Fatalf("recording %s", data)
	}
}

func TestRangeNeverReadsBeyondRangeMax(t *testing.T) {
	sim := New(Config{Seed: 9, Obstacles: []Obstacle{{X: RangeMax - 0.02 + 1, Radius: 1, Height: 50}}})
	d := sim.Drone()
	hover(t, sim, d, 5)
	for i := 0; i < 1000; i++ {
		if r := d.Range(0); r > RangeMax {
			t.Fatalf("reading %d is %.3f m, beyond RangeMax", i, r)
		}
	}
}

func TestFixBackDuringTheFailsafeLandingLandsWhereTheDroneIs(t *testing.T) {
	sim := New(Config{Seed: 6, Wind: Vec3{X: 5}})
	d := sim.Drone()
	hover(t, sim, d, 30)
	d.LoseGPS(8)
	sim.RunUntil(20, func(float64) bool { return d.GPSFix() })
	back := d.State().Pos
	if d.State().Mode != Landing || back.Z < 3 {
		t.Fatalf("expected a failsafe landing in progress, got %v at %v", d.State().Mode, back)
	}
	sim.RunUntil(60, func(float64) bool { return d.State().Landed })
	if moved := d.State().Pos.Horizontal().Sub(back.Horizontal()).Len(); moved > 2 {
		t.Fatalf("flew %.1f m back after the fix returned", moved)
	}
	d2 := New(Config{}).Drone()
	d2.LoseGPS(1)
	d2.LoseGPS(0.5)
	d2.LoseGPS(4)
	if ev := d2.sim.Events(); len(ev) != 1 || ev[0].Text != "GPS lost for 1 s" || d2.gpsLostUntil != 4 {
		t.Fatalf("events %v, outage until %.1f", ev, d2.gpsLostUntil)
	}
	d3 := New(Config{}).Drone()
	d3.LoseGPS(0.5)
	if !hasEvent(d3.sim, "GPS lost for 0.5 s") {
		t.Fatalf("events %v", d3.sim.Events())
	}
}
