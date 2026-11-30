package drone

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestMissionWithWindArrivesAndLands(t *testing.T) {
	sim := New(Config{Wind: Vec3{X: 4}, Gust: 1.5, Seed: 7})
	d := sim.Drone()
	if err := d.GoTo(Vec3{X: 5}); err != ErrNotArmed {
		t.Fatalf("go-to before arming: %v", err)
	}
	if err := d.Arm(); err != nil {
		t.Fatal(err)
	}
	if err := d.TakeOff(10); err != nil {
		t.Fatal(err)
	}
	if !sim.RunUntil(30, func(float64) bool { return d.State().Mode == Hold }) {
		t.Fatalf("take-off did not finish: %+v", d.State())
	}
	for _, p := range []Vec3{{40, 0, 10}, {40, 30, 15}, {0, 30, 10}} {
		if err := d.GoTo(p); err != nil {
			t.Fatal(err)
		}
		if !sim.RunUntil(60, func(float64) bool { return d.Arrived() }) {
			t.Fatalf("did not reach %v: %+v", p, d.State())
		}
	}
	d.ReturnHome()
	if !sim.RunUntil(120, func(float64) bool { return d.State().Landed }) {
		t.Fatalf("did not land: %+v", d.State())
	}
	if home := d.State().Pos.Horizontal().Len(); home > 2 {
		t.Fatalf("landed %.1f m from home", home)
	}
	if b := d.State().Battery; b <= 50 || b >= 100 {
		t.Fatalf("battery %.1f", b)
	}
}

func TestPIDAltitudeHoldThroughManualThrust(t *testing.T) {
	sim := New(Config{Seed: 1})
	d := sim.Drone()
	d.Arm()
	target, integral, prev := 10.0, 0.0, 0.0
	kp, ki, kd := 0.08, 0.02, 0.12
	sim.Run(30, func(float64) {
		alt := d.State().Pos.Z
		err := target - alt
		integral += err * sim.Dt()
		deriv := (err - prev) / sim.Dt()
		prev = err
		d.SetThrust(0.5 + kp*err + ki*integral + kd*deriv)
	})
	if alt := d.State().Pos.Z; math.Abs(alt-10) > 0.5 {
		t.Fatalf("PID should hold 10 m, at %.2f", alt)
	}
}

func TestFailsafesCrashAndRecording(t *testing.T) {
	sim := New(Config{Battery: 30, Geofence: []Vec3{{-20, -20, 0}, {20, -20, 0}, {20, 20, 0}, {-20, 20, 0}}, Ceiling: 40, Seed: 3})
	d := sim.Drone()
	d.Arm()
	d.TakeOff(10)
	sim.RunUntil(30, func(float64) bool { return d.State().Mode == Hold })
	d.GoTo(Vec3{X: 60, Z: 10}) // outside the fence
	sim.RunUntil(200, func(float64) bool { return d.State().Landed })
	st := d.State()
	if !st.Landed || st.Pos.Horizontal().Len() > 2 {
		t.Fatalf("geofence breach should bring it home: %+v", st)
	}
	found := false
	for _, e := range sim.events {
		if e.Text == "geofence breach: return to home" {
			found = true
		}
	}
	if !found {
		t.Fatalf("events: %+v", sim.events)
	}
	// cutting thrust from 20 m crashes
	sim2 := New(Config{})
	d2 := sim2.Drone()
	d2.Arm()
	d2.TakeOff(20)
	sim2.RunUntil(30, func(float64) bool { return d2.State().Mode == Hold })
	d2.SetThrust(0)
	sim2.Run(5, nil)
	if d2.State().Mode != Crashed {
		t.Fatalf("free fall should crash: %+v", d2.State())
	}
	dir := t.TempDir()
	old, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(old)
	if err := sim.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "flight.gfflight"))
	if err != nil {
		t.Fatal(err)
	}
	var rec recording
	if err := json.Unmarshal(data, &rec); err != nil || rec.Version != 1 || len(rec.Drones) != 1 || len(rec.Drones[0].Frames) < 100 || len(rec.Fence) != 4 {
		t.Fatalf("recording: %v %d bytes", err, len(data))
	}
	t.Logf("recording %d bytes, %d frames", len(data), len(rec.Drones[0].Frames))
}

func TestSwarmAndTelemetryNoise(t *testing.T) {
	sim := New(Config{Seed: 9})
	sim.AddDrone("bravo", Vec3{X: 5})
	sim.AddDrone("charlie", Vec3{X: 10})
	for _, d := range sim.Drones() {
		d.Arm()
		d.TakeOff(8)
	}
	sim.Run(15, nil)
	for _, d := range sim.Drones() {
		tel, st := d.Telemetry(), d.State()
		if math.Abs(tel.GPS.Z-st.Pos.Z) > 5 || tel.Time == 0 {
			t.Fatalf("telemetry %+v vs %+v", tel, st)
		}
		if st.Mode != Hold {
			t.Fatalf("%s: %v", d.Name, st.Mode)
		}
	}
}

// fly arms, takes off to alt and holds.
func fly(t *testing.T, sim *Sim, alt float64) *Drone {
	t.Helper()
	d := sim.Drone()
	if err := d.Arm(); err != nil {
		t.Fatal(err)
	}
	if err := d.TakeOff(alt); err != nil {
		t.Fatal(err)
	}
	// Mode, not Arrived: in a gale the drone reaches altitude but cannot hold.
	if !sim.RunUntil(40, func(float64) bool { return d.State().Mode == Hold }) {
		t.Fatalf("take-off did not finish: %+v", d.State())
	}
	return d
}

func TestWindIsAirRelativeAndStrongWindWins(t *testing.T) {
	// A 10 m/s ground-speed command into an 8 m/s headwind needs 18 m/s of
	// airspeed, the airframe's limit: it gets close but pays for it.
	calm := New(Config{Seed: 1, NoFailsafe: true})
	head := New(Config{Seed: 1, NoFailsafe: true, Wind: Vec3{X: -8}})
	var drain [2]float64
	for i, sim := range []*Sim{calm, head} {
		d := fly(t, sim, 10)
		start := d.State().Battery
		d.SetVelocity(Vec3{X: 10}, 0)
		sim.Run(20, nil)
		drain[i] = start - d.State().Battery
		if v := d.State().Vel.X; v < 7 || v > 10.5 {
			t.Fatalf("ground speed %.1f m/s in %v", v, sim.cfg.Wind)
		}
	}
	if drain[1] < drain[0]*1.5 {
		t.Fatalf("a headwind should cost more: calm %.2f%%, headwind %.2f%%", drain[0], drain[1])
	}
	// Holding position in a 25 m/s gale is beyond the airframe: it drifts downwind.
	gale := New(Config{Seed: 1, NoFailsafe: true, Wind: Vec3{X: 25}})
	d := fly(t, gale, 10)
	d.Hold()
	start := d.State().Pos.X
	gale.Run(10, nil)
	if moved := d.State().Pos.X - start; moved < 30 {
		t.Fatalf("a 25 m/s wind moved the drone only %.1f m in 10 s", moved)
	}
}

func TestCeilingHoldsInEveryModeAndFenceTriggersAgain(t *testing.T) {
	sim := New(Config{Seed: 2, Ceiling: 30, Geofence: []Vec3{{-50, -50, 0}, {50, -50, 0}, {50, 50, 0}, {-50, 50, 0}}})
	d := fly(t, sim, 10)
	d.SetVelocity(Vec3{Z: 3}, 0)
	sim.Run(20, nil)
	if z := d.State().Pos.Z; z > 30.2 {
		t.Fatalf("velocity control climbed through the ceiling to %.1f m", z)
	}
	d.GoTo(Vec3{Z: 45})
	sim.RunUntil(30, func(float64) bool { return d.Arrived() })
	if z := d.State().Pos.Z; z > 30 || z < 28 {
		t.Fatalf("a go-to above the ceiling should stop at 29 m, got %.1f", z)
	}
	// The fence: breach, return, fly out again, and it acts again.
	for i := 0; i < 2; i++ {
		d.GoTo(Vec3{X: 80, Z: 20})
		if !sim.RunUntil(60, func(float64) bool { return d.State().Mode == Returning }) {
			t.Fatalf("breach %d did not start a return: %+v", i+1, d.State())
		}
		if d.Arrived() {
			t.Fatal("Arrived must be false while a failsafe flies the drone")
		}
		sim.RunUntil(60, func(float64) bool { return Inside(sim.cfg.Geofence, d.State().Pos) && d.State().Pos.X < 40 })
	}
	breaches := 0
	for _, e := range sim.Events() {
		if e.Text == "geofence breach: return to home" {
			breaches++
		}
	}
	if breaches != 2 {
		t.Fatalf("want 2 geofence events, got %d: %v", breaches, sim.Events())
	}
}

func TestTelemetryOnTheGroundAndCorrelatedGPS(t *testing.T) {
	// A battery that lasts, so the hover is long enough to measure.
	sim := New(Config{Seed: 3, Battery: 100000})
	d := sim.Drone()
	if tel := d.Telemetry(); tel.Battery != 100000 || tel.Mode != Idle {
		t.Fatalf("telemetry before arming: %+v", tel)
	}
	d.Arm()
	sim.Run(1, nil)
	if tel := d.Telemetry(); tel.Mode != Armed || tel.Time < 0.8 {
		t.Fatalf("telemetry while armed: %+v", tel)
	}
	// Hovering, the GPS error of samples 1 s apart is strongly correlated:
	// averaging them barely helps, unlike white noise.
	d.TakeOff(10)
	sim.RunUntil(30, func(float64) bool { return d.Arrived() })
	var a, b []float64
	for i := 0; i < 3000; i++ {
		sim.Run(1, nil)
		a = append(a, d.Telemetry().GPS.X-d.State().Pos.X)
		sim.Run(1, nil)
		b = append(b, d.Telemetry().GPS.X-d.State().Pos.X)
	}
	var ab, aa, bb float64
	for i := range a {
		ab, aa, bb = ab+a[i]*b[i], aa+a[i]*a[i], bb+b[i]*b[i]
	}
	if r := ab / math.Sqrt(aa*bb); r < 0.4 {
		t.Fatalf("GPS errors 1 s apart correlate only %.2f", r)
	}
	if v := d.Telemetry().Velocity.Sub(d.State().Vel).Len(); v == 0 {
		t.Fatal("velocity telemetry should be noisy")
	}
	d.Land()
	sim.RunUntil(60, func(float64) bool { return d.State().Landed })
	sim.Run(1, nil)
	if tel := d.Telemetry(); tel.Mode != Landed || tel.Velocity != (Vec3{}) {
		t.Fatalf("telemetry after landing: %+v", tel)
	}
}

func TestVecStringHasNoNegativeZeroAndErrorsKeepOldName(t *testing.T) {
	if s := (Vec3{-0.04, -0.0, 0.05}).String(); s != "(0.0, 0.0, 0.1)" {
		t.Fatalf("got %s", s)
	}
	if ErrLowBattry != ErrLowBattery {
		t.Fatal("the old error name must stay an alias")
	}
	sim := New(Config{Battery: 20})
	if err := sim.Drone().Arm(); err != ErrLowBattery {
		t.Fatalf("arming at 20%%: %v", err)
	}
}

func TestArrivedWaitsForTheDroneToStopAfterHold(t *testing.T) {
	sim := New(Config{Seed: 4})
	d := fly(t, sim, 10)
	d.SetVelocity(Vec3{X: 10}, 0)
	sim.Run(5, nil)
	d.Hold()
	if d.Arrived() {
		t.Fatal("Arrived right after Hold while moving at 10 m/s")
	}
	if !sim.RunUntil(20, func(float64) bool { return d.Arrived() }) {
		t.Fatalf("never settled: %+v", d.State())
	}
}
