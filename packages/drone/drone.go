// Package drone is a small, deterministic multicopter simulator for learning
// flight control in Go. It models a quadcopter as a point mass that flies
// through the air: thrust tilted at most 35 degrees, quadratic drag on its
// airspeed, wind and gusts, a battery whose drain follows thrust and
// airspeed, an autopilot (takeoff, hold, go-to, velocity, land,
// return-to-home) and failsafes (low battery, geofence, ceiling). Telemetry
// is noisy the way GNSS is: an error that wanders over tens of seconds plus
// jitter. The flight is recorded so GopherForge can replay it as an
// animation.
//
// Coordinates are local ENU metres from the take-off point: X east, Y north,
// Z up. Time is simulated: Step advances it by 1/Rate seconds, and nothing
// waits on the wall clock, so a minute of flight runs in milliseconds.
//
// The airframe reaches about 18 m/s of airspeed at full tilt. A headwind
// subtracts from the ground speed, and a wind stronger than that pushes the
// drone backwards whatever the program commands.
//
// The world can also hold obstacles (vertical cylinders that Range and Scan
// measure and that end the flight when touched), landing pads whose beacon
// Beacon sees from above, a radio link with a limited range (Link, and a
// link-loss failsafe), and GPS outages (LoseGPS). None of them exists unless
// the program asks for it.
//
//	sim := drone.New(drone.Config{Wind: drone.Vec3{X: 2}})
//	d := sim.Drone()
//	d.Arm()
//	d.TakeOff(10)
//	sim.RunUntil(60, func(t float64) bool { return d.State().Mode == drone.Hold })
//	d.GoTo(drone.Vec3{X: 40, Y: 20, Z: 10})
//	sim.RunUntil(120, func(float64) bool { return d.Arrived() })
//	d.Land()
//	sim.RunUntil(180, func(float64) bool { return d.State().Landed })
//	sim.Save() // flight.gfflight: GopherForge shows it under Output
package drone

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
)

// Vec3 is a vector in metres or metres per second.
type Vec3 struct{ X, Y, Z float64 }

func (a Vec3) Add(b Vec3) Vec3      { return Vec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a Vec3) Sub(b Vec3) Vec3      { return Vec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func (a Vec3) Scale(k float64) Vec3 { return Vec3{a.X * k, a.Y * k, a.Z * k} }
func (a Vec3) Len() float64         { return math.Sqrt(a.X*a.X + a.Y*a.Y + a.Z*a.Z) }
func (a Vec3) Horizontal() Vec3     { return Vec3{a.X, a.Y, 0} }
func (a Vec3) String() string {
	return fmt.Sprintf("(%.1f, %.1f, %.1f)", tenth(a.X), tenth(a.Y), tenth(a.Z))
}

// tenth rounds to 0.1 and drops the sign of zero, so -0.04 prints as 0.0.
func tenth(v float64) float64 {
	if r := math.Round(v*10) / 10; r != 0 {
		return r
	}
	return 0
}
func clampLen(v Vec3, max float64) Vec3 {
	if l := v.Len(); l > max && l > 0 {
		return v.Scale(max / l)
	}
	return v
}

// Mode is what the autopilot is doing.
type Mode int

const (
	Idle Mode = iota
	Armed
	TakingOff
	Hold
	GoingTo
	Velocity
	Manual // collective thrust from the program; horizontal position held
	Landing
	Returning
	Landed
	Crashed
)

var modeNames = []string{"IDLE", "ARMED", "TAKEOFF", "HOLD", "GOTO", "VELOCITY", "MANUAL", "LAND", "RTL", "LANDED", "CRASHED"}

func (m Mode) String() string { return modeNames[m] }

// Config describes the world and the airframe.
type Config struct {
	Wind     Vec3    // steady wind, m/s (Z ignored)
	Gust     float64 // gust amplitude, m/s
	Battery  float64 // start charge, percent (default 100)
	MaxSpeed float64 // horizontal ground speed the autopilot commands at most, m/s (default 12)
	Rate     float64 // physics steps per second (default 50)
	Record   float64 // recorded frames per second (default 10)
	Geofence []Vec3  // polygon in X/Y; leaving it triggers return-to-home
	Ceiling  float64 // maximum altitude, m (0 = none); the autopilot stays below it
	// Deprecated: ignored. Failsafes (battery, geofence, ceiling) are on
	// unless NoFailsafe is set.
	Failsafes  bool
	NoFailsafe bool    // turn off the battery, geofence and ceiling failsafes
	GPSNoise   float64 // standard deviation of the telemetry position error, m (default 0.8)
	Seed       int64
	// Obstacles stand on the ground: buildings, masts, trees. Touching one
	// is a crash; Range and Scan measure the distance to them.
	Obstacles []Obstacle
	// Pads are landing pads with a beacon that Beacon sees from above.
	Pads []Vec3
	// LinkRange is how far from its home a drone keeps the radio link to
	// its ground station, m (0 = everywhere). Link reports it; with
	// failsafes on, a link lost for 5 s starts a return home.
	LinkRange float64
}

// Obstacle is a vertical cylinder standing on the ground.
type Obstacle struct {
	Name           string
	X, Y           float64 // centre, m
	Radius, Height float64 // m
}

func (o Obstacle) label() string {
	if o.Name != "" {
		return o.Name
	}
	return fmt.Sprintf("obstacle at (%.0f, %.0f)", o.X, o.Y)
}

// RangeMax is the farthest Range and Scan measure, m.
const RangeMax = 40.0

// State is the true state of a drone (what the simulator knows).
type State struct {
	Pos, Vel Vec3
	Yaw      float64 // radians, 0 = east, counter-clockwise
	Battery  float64 // percent
	Mode     Mode
	Armed    bool
	Landed   bool
	Thrust   float64 // collective, 0..1
}

// Telemetry is what the drone reports at 5 Hz, in every mode, like a real
// flight controller's sensors before fusion. GPS carries an error that
// wanders over about 20 s plus jitter, so averaging a few samples does not
// remove it; the barometer is unbiased but jittery; velocity has 0.1 m/s of
// noise.
type Telemetry struct {
	Time     float64
	GPS      Vec3 // position with noise
	BaroAlt  float64
	Velocity Vec3
	Battery  float64 // percent, rounded to a whole number as flight controllers report it
	Mode     Mode
}

// Drone is one vehicle in the simulation.
type Drone struct {
	Name     string
	sim      *Sim
	s        State
	home     Vec3
	target   Vec3
	velCmd   Vec3
	yawRate  float64
	thrust   float64
	integral Vec3
	velInt   Vec3 // the velocity loop's integral: in steady wind, the tilt that holds it
	gpsErr   Vec3 // the slowly wandering part of the GPS error
	altGoal  float64
	tel      Telemetry
	lastTel  float64
	frames   [][]float64
	warned   map[string]bool
	waypoint int
	// gpsLostAt..gpsLostUntil is a GPS outage; lastFix is the position
	// telemetry keeps reporting through it.
	gpsLostAt, gpsLostUntil float64
	lastFix, lastFixVel     Vec3
	linkLostAt              float64 // -1 while the link is up
}

// Event is a note on the flight's timeline: a command, an arrival, a
// failsafe, or a Mark from the program. Drone is the index in Drones, or -1.
type Event struct {
	T     float64 `json:"t"`
	Drone int     `json:"drone"`
	Text  string  `json:"text"`
}

// Sim is the world: time, wind, drones and the recording.
type Sim struct {
	cfg       Config
	t         float64
	dt        float64
	rng       *rand.Rand // sensor noise only, so telemetry never changes the flight
	aux       *rand.Rand // noise of the rangefinder and the pad beacon
	failsafes bool
	drones    []*Drone
	events    []Event
	waypoints [][]float64
	nextFrame float64
	gustPhase float64
	saved     bool
}

const (
	gravity = 9.81
	// maxTilt limits the horizontal acceleration the thrust can give: g·tan(35°).
	maxAccel = 6.87
	// dragK is quadratic drag per unit airspeed squared: maxAccel at 18 m/s.
	dragK     = maxAccel / (18 * 18)
	gpsTau    = 20.0 // s, how long the GPS error takes to wander
	gpsDrift  = 0.8  // share of GPSNoise that wanders; the rest is jitter
	gpsJitter = 0.6
)

// New creates a simulation with one drone at the origin.
func New(cfg Config) *Sim {
	if cfg.Battery <= 0 {
		cfg.Battery = 100
	}
	if cfg.MaxSpeed <= 0 {
		cfg.MaxSpeed = 12
	}
	if cfg.Rate <= 0 {
		cfg.Rate = 50
	}
	if cfg.Record <= 0 {
		cfg.Record = 10
	}
	if cfg.GPSNoise == 0 {
		cfg.GPSNoise = 0.8
	}
	s := &Sim{cfg: cfg, dt: 1 / cfg.Rate, failsafes: !cfg.NoFailsafe, rng: rand.New(rand.NewSource(cfg.Seed + 1)),
		aux: rand.New(rand.NewSource(cfg.Seed + 2))}
	s.gustPhase = s.rng.Float64() * 2 * math.Pi
	s.AddDrone("alpha", Vec3{})
	return s
}

// AddDrone adds another vehicle at a home position (for fleets and swarms).
func (s *Sim) AddDrone(name string, home Vec3) *Drone {
	d := &Drone{Name: name, sim: s, home: home, warned: map[string]bool{}, linkLostAt: -1}
	d.s = State{Pos: Vec3{home.X, home.Y, 0}, Battery: s.cfg.Battery, Mode: Idle, Landed: true}
	d.target = d.s.Pos
	n := s.cfg.GPSNoise * gpsDrift
	d.gpsErr = Vec3{s.rng.NormFloat64() * n, s.rng.NormFloat64() * n, s.rng.NormFloat64() * n * 1.5}
	d.report()
	s.drones = append(s.drones, d)
	return d
}

// Drone returns the first drone.
func (s *Sim) Drone() *Drone { return s.drones[0] }

// Drones returns every drone.
func (s *Sim) Drones() []*Drone { return s.drones }

// Time is the simulated time in seconds.
func (s *Sim) Time() float64 { return s.t }

// Dt is the length of one step in seconds.
func (s *Sim) Dt() float64 { return s.dt }

// Events returns the timeline so far: commands, arrivals and failsafes, as
// a ground station would see them in STATUSTEXT messages.
func (s *Sim) Events() []Event { return append([]Event(nil), s.events...) }

// Mark records a note on the timeline of the replay.
func (s *Sim) Mark(text string) {
	s.events = append(s.events, Event{T: round(s.t), Drone: -1, Text: text})
}

// Waypoint draws a marker on the replay's map.
func (s *Sim) Waypoint(p Vec3) {
	s.waypoints = append(s.waypoints, []float64{round(p.X), round(p.Y), round(p.Z)})
}

func (d *Drone) note(text string) {
	idx := 0
	for i, x := range d.sim.drones {
		if x == d {
			idx = i
		}
	}
	d.sim.events = append(d.sim.events, Event{T: round(d.sim.t), Drone: idx, Text: text})
}

// ---- commands

// ErrNotArmed and friends describe commands the autopilot refuses.
var (
	ErrNotArmed   = errors.New("drone: not armed")
	ErrCrashed    = errors.New("drone: crashed")
	ErrLowBattery = errors.New("drone: battery too low to arm (below 25%)")
	ErrOnGround   = errors.New("drone: on the ground: take off first")
	// Deprecated: use ErrLowBattery.
	ErrLowBattry = ErrLowBattery
)

// Arm starts the motors on the ground.
func (d *Drone) Arm() error {
	switch {
	case d.s.Mode == Crashed:
		return ErrCrashed
	case d.s.Battery < 25:
		return ErrLowBattery
	}
	if !d.s.Armed {
		d.s.Armed, d.s.Mode = true, Armed
		d.note("armed")
	}
	return nil
}

// TakeOff climbs vertically to an altitude above home and then holds.
func (d *Drone) TakeOff(alt float64) error {
	if d.s.Mode == Crashed {
		return ErrCrashed
	}
	if !d.s.Armed {
		return ErrNotArmed
	}
	alt = d.belowCeiling(alt)
	d.altGoal = alt
	d.target = Vec3{d.s.Pos.X, d.s.Pos.Y, alt}
	d.s.Mode, d.s.Landed = TakingOff, false
	d.note(fmt.Sprintf("take off to %.0f m", alt))
	return nil
}

// GoTo flies to a point and holds there. Arrived reports when it is reached.
func (d *Drone) GoTo(p Vec3) error {
	if err := d.flying(); err != nil {
		return err
	}
	p.Z = d.belowCeiling(p.Z)
	d.target, d.s.Mode = p, GoingTo
	d.integral = Vec3{}
	d.waypoint++
	d.sim.Waypoint(p)
	d.note(fmt.Sprintf("go to waypoint %d %s", d.waypoint, p))
	return nil
}

// Arrived reports whether the drone is holding at the target of its last
// TakeOff, GoTo or Hold: within 1 m and nearly stopped. Right after Hold it
// is false until the drone has braked and come back. It is false while
// anything else flies the drone: a failsafe's return home or landing,
// velocity or thrust control, or the ground.
func (d *Drone) Arrived() bool {
	return d.s.Mode == Hold && d.s.Pos.Sub(d.target).Len() < 1 && d.s.Vel.Len() < 0.5
}

// belowCeiling keeps a commanded altitude 1 m under the ceiling.
func (d *Drone) belowCeiling(z float64) float64 {
	if c := d.sim.cfg.Ceiling; c > 0 && d.sim.failsafes && z > c-1 {
		d.note(fmt.Sprintf("altitude %.0f m is above the %.0f m ceiling: flying at %.0f m", z, c, c-1))
		return c - 1
	}
	return z
}

// SetVelocity commands a ground velocity (offboard control): the autopilot
// tracks it until another command. Its velocity loop learns the tilt that
// cancels steady wind; gusts push the drone off briefly, and a wind beyond
// the airframe's 18 m/s of airspeed wins. Position is the program's job.
func (d *Drone) SetVelocity(v Vec3, yawRate float64) error {
	if err := d.flying(); err != nil {
		return err
	}
	d.velCmd, d.yawRate, d.s.Mode = clampLen(v, d.sim.cfg.MaxSpeed), yawRate, Velocity
	return nil
}

// SetThrust gives the program the collective thrust (0..1, about 0.5
// hovers): the altitude is entirely the program's job, as in a PID lesson.
// Horizontal position is still held by the autopilot.
func (d *Drone) SetThrust(thrust float64) error {
	if d.s.Mode == Crashed {
		return ErrCrashed
	}
	if !d.s.Armed {
		return ErrNotArmed
	}
	if d.s.Mode != Manual {
		d.target = Vec3{d.s.Pos.X, d.s.Pos.Y, d.s.Pos.Z}
		d.note("manual thrust")
	}
	d.thrust, d.s.Mode, d.s.Landed = math.Max(0, math.Min(1, thrust)), Manual, false
	return nil
}

// Hold stops and holds the current position.
func (d *Drone) Hold() error {
	if err := d.flying(); err != nil {
		return err
	}
	d.target, d.s.Mode = d.s.Pos, Hold
	return nil
}

// Land descends where it is and disarms on the ground.
func (d *Drone) Land() error {
	if d.s.Mode == Crashed {
		return ErrCrashed
	}
	if d.s.Landed {
		return nil
	}
	d.target, d.s.Mode = Vec3{d.s.Pos.X, d.s.Pos.Y, 0}, Landing
	d.note("land")
	return nil
}

// ReturnHome climbs to 15 m if lower, flies home and lands.
func (d *Drone) ReturnHome() error {
	if err := d.flying(); err != nil {
		return err
	}
	d.startRTL("return to home")
	return nil
}

func (d *Drone) startRTL(why string) {
	d.s.Mode = Returning
	alt := math.Max(d.s.Pos.Z, 15)
	if c := d.sim.cfg.Ceiling; c > 0 && d.sim.failsafes {
		alt = math.Min(alt, c-1)
	}
	d.target = Vec3{d.home.X, d.home.Y, alt}
	d.note(why)
}

func (d *Drone) flying() error {
	switch {
	case d.s.Mode == Crashed:
		return ErrCrashed
	case !d.s.Armed:
		return ErrNotArmed
	case d.s.Landed || d.s.Mode == Armed:
		return ErrOnGround
	}
	return nil
}

// State returns the true state.
func (d *Drone) State() State { return d.s }

// Home is where the drone took off.
func (d *Drone) Home() Vec3 { return d.home }

// Telemetry returns the latest noisy report (updated at 5 Hz).
func (d *Drone) Telemetry() Telemetry { return d.tel }

// ---- sensors and faults

// Range is a horizontal rangefinder: the distance from the drone to the
// nearest obstacle along a world heading (radians, 0 = east,
// counter-clockwise), at the drone's altitude, with about 3 cm of noise.
// With nothing within RangeMax it reads RangeMax.
func (d *Drone) Range(heading float64) float64 {
	dir := Vec3{math.Cos(heading), math.Sin(heading), 0}
	best := RangeMax
	for _, o := range d.sim.cfg.Obstacles {
		if d.s.Pos.Z >= o.Height {
			continue
		}
		if t, ok := rayCircle(d.s.Pos, dir, o); ok && t < best {
			best = t
		}
	}
	if best >= RangeMax {
		return RangeMax
	}
	// noise first, then the limit: a wall just inside RangeMax must not read
	// beyond it
	return clamp(best+d.sim.aux.NormFloat64()*0.03, 0, RangeMax)
}

// Scan sweeps the rangefinder through n headings evenly spaced
// counter-clockwise from east, like a spinning lidar: with n = 8, index 2
// looks north.
func (d *Drone) Scan(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = d.Range(2 * math.Pi * float64(i) / float64(n))
	}
	return out
}

// rayCircle is where a horizontal ray from p first meets an obstacle's
// circle; 0 when p is already inside it.
func rayCircle(p, dir Vec3, o Obstacle) (float64, bool) {
	fx, fy := p.X-o.X, p.Y-o.Y
	b := fx*dir.X + fy*dir.Y
	c := fx*fx + fy*fy - o.Radius*o.Radius
	if c <= 0 {
		return 0, true
	}
	disc := b*b - c
	if disc < 0 || b > 0 {
		return 0, false
	}
	return -b - math.Sqrt(disc), true
}

// Beacon is a downward camera that finds the nearest landing pad's beacon
// in a 40 degree cone below the drone, from 0.5 m to 30 m up. It returns
// the pad's offset from the drone (Z is minus the height) with noise of
// 2 cm plus 1% of the distance, and false with no pad in view. GPS is good
// to about a metre; a beacon is how a drone lands on a pad.
func (d *Drone) Beacon() (Vec3, bool) {
	h := d.s.Pos.Z
	if h < 0.5 || h > 30 || d.s.Mode == Crashed {
		return Vec3{}, false
	}
	var best Vec3
	found := false
	for _, p := range d.sim.cfg.Pads {
		off := Vec3{p.X - d.s.Pos.X, p.Y - d.s.Pos.Y, -h}
		if off.Horizontal().Len() > h*math.Tan(40*math.Pi/180) {
			continue
		}
		if !found || off.Len() < best.Len() {
			best, found = off, true
		}
	}
	if !found {
		return Vec3{}, false
	}
	n := 0.02 + 0.01*best.Len()
	a := d.sim.aux
	return best.Add(Vec3{a.NormFloat64() * n, a.NormFloat64() * n, a.NormFloat64() * n}), true
}

// Link reports whether the drone's radio link to its ground station is up:
// within LinkRange of home (horizontal distance), or always when LinkRange
// is 0. The link is simply up or down: it does not fade near the edge, and
// obstacles do not block it. Telemetry keeps updating either way; a ground
// station program decides what it would have received.
func (d *Drone) Link() bool {
	r := d.sim.cfg.LinkRange
	return r <= 0 || d.s.Pos.Horizontal().Sub(d.home.Horizontal()).Len() <= r
}

// LoseGPS takes the satellite fix away for some seconds, as in an urban
// canyon or under a bridge. Telemetry keeps reporting the last position
// and velocity, and GPSFix is false. Without a position the autopilot can only keep level, so
// the drone drifts with the wind; with failsafes on, after 3 s without a
// fix it lands where it is.
func (d *Drone) LoseGPS(seconds float64) {
	until := math.Max(d.gpsLostUntil, d.sim.t+seconds)
	if d.GPSFix() {
		d.gpsLostAt = d.sim.t
		d.lastFix, d.lastFixVel = d.tel.GPS, d.tel.Velocity
		d.note("GPS lost for " + duration(seconds))
	}
	// a call during an outage extends it quietly: a program that keeps
	// calling LoseGPS while the drone is in a canyon does not flood the log
	d.gpsLostUntil = until
}

// duration prints seconds without a needless decimal: "10 s", "0.5 s".
func duration(seconds float64) string {
	if r := math.Round(seconds); math.Abs(seconds-r) < 0.05 {
		return fmt.Sprintf("%.0f s", r)
	}
	return fmt.Sprintf("%.1f s", seconds)
}

// GPSFix reports whether the drone has a satellite fix.
func (d *Drone) GPSFix() bool { return d.sim.t >= d.gpsLostUntil }

// ---- simulation

// Step advances the world by one step.
func (s *Sim) Step() {
	s.t += s.dt
	gust := Vec3{}
	if s.cfg.Gust > 0 {
		gust = Vec3{X: math.Sin(s.t*0.7+s.gustPhase) * s.cfg.Gust, Y: math.Cos(s.t*0.43+s.gustPhase*2) * s.cfg.Gust * 0.6}
	}
	air := s.cfg.Wind.Horizontal().Add(gust)
	for _, d := range s.drones {
		d.step(air)
	}
	if s.t+1e-9 >= s.nextFrame {
		for _, d := range s.drones {
			d.frames = append(d.frames, []float64{round(s.t), round(d.s.Pos.X), round(d.s.Pos.Y), round(d.s.Pos.Z), round(d.s.Yaw), round(d.s.Battery), float64(d.s.Mode)})
		}
		s.nextFrame += 1 / s.cfg.Record
	}
}

// Run steps for a number of simulated seconds, calling control (if not nil)
// before every step: that is your flight-control loop.
func (s *Sim) Run(seconds float64, control func(t float64)) {
	for end := s.t + seconds; s.t < end-1e-9; {
		if control != nil {
			control(s.t)
		}
		s.Step()
	}
}

// RunUntil steps until done returns true or the time limit passes. It
// reports whether done became true.
func (s *Sim) RunUntil(limit float64, done func(t float64) bool) bool {
	for end := s.t + limit; s.t < end-1e-9; {
		if done(s.t) {
			return true
		}
		s.Step()
	}
	return done(s.t)
}

func (d *Drone) step(air Vec3) {
	s := d.sim
	dt := s.dt
	st := &d.s
	defer d.sense()
	if st.Mode == Crashed {
		// a drone that hit an obstacle in the air falls to the ground
		if st.Pos.Z > 0 {
			st.Vel.Z -= gravity * dt
			st.Pos.Z = math.Max(0, st.Pos.Z+st.Vel.Z*dt)
			if st.Pos.Z == 0 {
				st.Vel = Vec3{}
			}
		}
		return
	}
	airspeed := st.Vel.Sub(air).Horizontal()
	// battery: power follows thrust (^1.5, about 0.18 %/s in a hover), plus
	// profile drag that grows with airspeed and the work of climbing
	if st.Armed && !st.Landed {
		st.Battery -= dt * (0.18*math.Pow(st.Thrust/0.5, 1.5) + 0.0015*airspeed.Len()*airspeed.Len() + 0.012*math.Max(0, st.Vel.Z))
	} else if st.Armed {
		st.Battery -= dt * 0.01
	}
	st.Battery = math.Max(0, st.Battery)
	if s.failsafes && st.Armed && !st.Landed {
		switch {
		case st.Battery <= 10 && st.Mode != Landing && !d.warned["land"]:
			d.warned["land"] = true
			d.target, st.Mode = Vec3{st.Pos.X, st.Pos.Y, 0}, Landing
			d.note("battery 10%: forced landing")
		case st.Battery <= 20 && st.Mode != Returning && st.Mode != Landing && !d.warned["rtl"]:
			d.warned["rtl"] = true
			d.startRTL("battery 20%: return to home")
		}
		// The fence and the ceiling act on every breach, as in PX4 and
		// ArduPilot: back inside, they are armed again.
		if len(s.cfg.Geofence) >= 3 {
			if inside(s.cfg.Geofence, st.Pos) {
				d.warned["fence"] = false
			} else if st.Mode != Returning && st.Mode != Landing && !d.warned["fence"] {
				d.warned["fence"] = true
				d.startRTL("geofence breach: return to home")
			}
		}
		if c := s.cfg.Ceiling; c > 0 {
			if st.Pos.Z < c-1 {
				d.warned["ceiling"] = false
			} else if st.Pos.Z > c && !d.warned["ceiling"] {
				d.warned["ceiling"] = true
				if st.Mode == Manual {
					d.target, st.Mode = Vec3{st.Pos.X, st.Pos.Y, c - 2}, Hold
				}
				d.note(fmt.Sprintf("ceiling %.0f m: descending", c))
			}
		}
	}
	lostGPS := !d.GPSFix()
	if lostGPS {
		d.warned["gpsout"] = true
	} else if d.warned["gpsout"] {
		if d.warned["gps"] && st.Mode == Landing {
			// the failsafe landing goes on where the drone is now; it never
			// knew where it was when the fix went
			d.target = Vec3{st.Pos.X, st.Pos.Y, 0}
		}
		d.warned["gpsout"], d.warned["gps"] = false, false
		d.note("GPS fix back")
	}
	if lostGPS && s.failsafes && st.Armed && !st.Landed && st.Mode != Landing && st.Mode != Manual &&
		s.t-d.gpsLostAt >= 3 && !d.warned["gps"] {
		d.warned["gps"] = true
		d.target, st.Mode = Vec3{st.Pos.X, st.Pos.Y, 0}, Landing
		d.note("no GPS for 3 s: landing")
	}
	if s.cfg.LinkRange > 0 && st.Armed && !st.Landed {
		if d.Link() {
			if d.linkLostAt >= 0 {
				d.note("link restored")
			}
			d.linkLostAt, d.warned["link"] = -1, false
		} else {
			if d.linkLostAt < 0 {
				d.linkLostAt = s.t
				d.note("link lost")
			}
			if s.failsafes && s.t-d.linkLostAt >= 5 && st.Mode != Returning && st.Mode != Landing && !d.warned["link"] {
				d.warned["link"] = true
				d.startRTL("link lost for 5 s: return to home")
			}
		}
	}
	// desired velocity from the mode
	var want Vec3
	switch st.Mode {
	case Idle, Armed, Landed:
		st.Vel, d.velInt, st.Thrust = Vec3{}, Vec3{}, 0
		return
	case TakingOff:
		want = Vec3{Z: clamp(d.target.Z-st.Pos.Z, -1, 3)}
		want = want.Add(d.hold(d.target.Horizontal()))
		if st.Pos.Z >= d.target.Z-0.3 {
			st.Mode = Hold
			d.note(fmt.Sprintf("reached %.0f m", st.Pos.Z))
		}
	case Hold, GoingTo:
		want = d.track(d.target)
		if st.Mode == GoingTo && st.Pos.Sub(d.target).Len() < 1 && st.Vel.Len() < 0.5 {
			st.Mode = Hold
			d.note(fmt.Sprintf("arrived at waypoint %d", d.waypoint))
		}
	case Velocity:
		want = d.velCmd
	case Manual:
		want = d.hold(d.target.Horizontal())
	case Landing:
		down := -1.0
		if st.Pos.Z > 8 {
			down = -2.5
		}
		want = Vec3{Z: down}.Add(d.hold(d.target.Horizontal()))
	case Returning:
		above := Vec3{d.home.X, d.home.Y, d.target.Z}
		if st.Pos.Z < d.target.Z-1 && st.Pos.Horizontal().Sub(above.Horizontal()).Len() > 2 {
			want = Vec3{Z: 2}.Add(d.hold(st.Pos.Horizontal()))
		} else {
			want = d.track(above)
			if st.Pos.Horizontal().Sub(above.Horizontal()).Len() < 1.5 {
				d.target, st.Mode = Vec3{d.home.X, d.home.Y, 0}, Landing
				d.note("home: landing")
			}
		}
	}
	// the ceiling holds in every mode the autopilot flies
	if c := s.cfg.Ceiling; c > 0 && s.failsafes && st.Mode != Manual {
		want.Z = math.Min(want.Z, (c-1-st.Pos.Z)*0.9)
	}
	// vertical: thrust against gravity and vertical drag
	var vert float64
	if st.Mode == Manual {
		vert = d.thrust * 2 * gravity
	} else {
		vert = clamp((want.Z-st.Vel.Z)*3, -6, 8) + gravity
	}
	if st.Battery <= 0 {
		vert = 0
	}
	vert = clamp(vert, 0, 2*gravity)
	// horizontal: a PI loop on ground velocity tilts the thrust. Its integral
	// learns the tilt that holds against the wind. Tilt is limited, and what
	// is left after the vertical need, so strong wind wins.
	reach := math.Min(maxAccel, math.Sqrt(math.Max(0, 4*gravity*gravity-vert*vert)))
	errV := clampLen(want.Horizontal(), s.cfg.MaxSpeed).Sub(st.Vel.Horizontal())
	tilt := errV.Scale(2.5).Add(d.velInt)
	if tilt.Len() < reach || tilt.Add(errV).Len() < tilt.Len() {
		d.velInt = clampLen(d.velInt.Add(errV.Scale(1.5*dt)), maxAccel)
	}
	tilt = clampLen(tilt, reach)
	if lostGPS {
		// no velocity to hold: level, drifting with the wind
		tilt, d.velInt = Vec3{}, Vec3{}
	}
	thrust := math.Sqrt(vert*vert+tilt.Len()*tilt.Len()) / (2 * gravity)
	if st.Battery <= 0 {
		thrust, tilt = 0, Vec3{}
	}
	st.Thrust = clamp(thrust, 0, 1)
	drag := airspeed.Scale(-dragK * airspeed.Len())
	acc := tilt.Add(drag)
	accZ := vert - gravity - 0.3*st.Vel.Z
	st.Vel = Vec3{st.Vel.X + acc.X*dt, st.Vel.Y + acc.Y*dt, st.Vel.Z + accZ*dt}
	st.Pos = st.Pos.Add(st.Vel.Scale(dt))
	if h := st.Vel.Horizontal(); h.Len() > 0.3 {
		goal := math.Atan2(h.Y, h.X)
		st.Yaw += clamp(angleDiff(goal, st.Yaw), -1.5*dt, 1.5*dt)
	}
	st.Yaw += d.yawRate * dt
	for _, o := range s.cfg.Obstacles {
		if st.Pos.Z < o.Height && math.Hypot(st.Pos.X-o.X, st.Pos.Y-o.Y) < o.Radius+0.3 {
			st.Mode, st.Armed, st.Thrust = Crashed, false, 0
			st.Vel = Vec3{}
			d.note("hit " + o.label())
			return
		}
	}
	// ground
	if st.Pos.Z <= 0 {
		impact := -st.Vel.Z
		st.Pos.Z = 0
		if impact > 3 {
			st.Mode, st.Armed, st.Vel, st.Thrust = Crashed, false, Vec3{}, 0
			d.note(fmt.Sprintf("crashed at %.1f m/s", impact))
			return
		}
		if st.Vel.Z < 0 || st.Mode == Landing {
			st.Vel = Vec3{}
			if st.Mode == Landing || st.Mode == Manual && d.thrust < 0.5 {
				st.Mode, st.Landed, st.Armed, st.Thrust = Landed, true, false, 0
				d.velInt = Vec3{}
				d.note("landed")
			}
		}
	}
}

// sense updates the telemetry at 5 Hz. It draws from its own noise source,
// so reading sensors never changes how the drone flies.
func (d *Drone) sense() {
	s := d.sim
	n := s.cfg.GPSNoise * gpsDrift
	keep := math.Exp(-s.dt / gpsTau)
	walk := math.Sqrt(1 - keep*keep)
	d.gpsErr = Vec3{
		d.gpsErr.X*keep + s.rng.NormFloat64()*n*walk,
		d.gpsErr.Y*keep + s.rng.NormFloat64()*n*walk,
		d.gpsErr.Z*keep + s.rng.NormFloat64()*n*1.5*walk,
	}
	if s.t-d.lastTel >= 0.2-1e-9 {
		d.lastTel = s.t
		d.report()
	}
}

func (d *Drone) report() {
	s, st := d.sim, d.s
	j := s.cfg.GPSNoise * gpsJitter
	gps := st.Pos.Add(d.gpsErr).Add(Vec3{s.rng.NormFloat64() * j, s.rng.NormFloat64() * j, s.rng.NormFloat64() * j * 1.5})
	vel := st.Vel.Add(Vec3{s.rng.NormFloat64() * 0.1, s.rng.NormFloat64() * 0.1, s.rng.NormFloat64() * 0.15})
	if st.Landed || st.Mode == Crashed {
		vel = Vec3{}
	}
	if !d.GPSFix() {
		// position and velocity both come from GNSS: without a fix they
		// stay at the last good report
		gps, vel = d.lastFix, d.lastFixVel
	}
	d.tel = Telemetry{Time: s.t, GPS: gps, BaroAlt: st.Pos.Z + s.rng.NormFloat64()*0.3, Velocity: vel, Battery: math.Round(st.Battery), Mode: st.Mode}
}

// track returns the velocity that flies to p: a position loop with an
// integral term so steady wind does not leave an offset.
func (d *Drone) track(p Vec3) Vec3 {
	err := p.Sub(d.s.Pos)
	d.integral = clampLen(d.integral.Add(err.Horizontal().Scale(d.sim.dt)), 8)
	v := err.Scale(0.9).Add(d.integral.Scale(0.15))
	v = clampLen(v.Horizontal(), d.sim.cfg.MaxSpeed).Add(Vec3{Z: clamp(err.Z*0.9, -2.5, 3)})
	return v
}

func (d *Drone) hold(p Vec3) Vec3 {
	v := d.track(Vec3{p.X, p.Y, d.s.Pos.Z})
	return Vec3{v.X, v.Y, 0}
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func angleDiff(a, b float64) float64 {
	d := math.Mod(a-b+math.Pi, 2*math.Pi)
	if d < 0 {
		d += 2 * math.Pi
	}
	return d - math.Pi
}

// inside is the ray-casting point-in-polygon test, in X/Y.
func inside(poly []Vec3, p Vec3) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

// Inside reports whether a point is inside a polygon (exported for lessons).
func Inside(poly []Vec3, p Vec3) bool { return inside(poly, p) }

func round(v float64) float64 { return math.Round(v*100) / 100 }

// ---- the recording

type recording struct {
	Version   int         `json:"v"`
	Dt        float64     `json:"dt"`
	Duration  float64     `json:"duration"`
	Modes     []string    `json:"modes"`
	Fence     [][]float64 `json:"fence,omitempty"`
	Ceiling   float64     `json:"ceiling,omitempty"`
	Wind      []float64   `json:"wind"`
	Waypoints [][]float64 `json:"waypoints,omitempty"`
	Obstacles [][]float64 `json:"obstacles,omitempty"` // x, y, radius, height
	Pads      [][]float64 `json:"pads,omitempty"`      // x, y
	LinkRange float64     `json:"linkRange,omitempty"`
	Drones    []flight    `json:"drones"`
	Events    []Event     `json:"events,omitempty"`
}

type flight struct {
	Name   string      `json:"name"`
	Home   []float64   `json:"home"`
	Frames [][]float64 `json:"frames"` // t, x, y, z, yaw, battery, mode
}

// Save writes the flight recording. In GopherForge it goes to
// /sandbox/flight.gfflight and appears under Output as an animated replay;
// elsewhere it is written to the working directory. It prints a summary.
func (s *Sim) Save() error { return s.SaveAs("flight") }

// SaveAs is Save with a name, for several recordings in one program.
func (s *Sim) SaveAs(name string) error {
	rec := recording{Version: 1, Dt: round(1 / s.cfg.Record), Duration: round(s.t), Modes: modeNames, Ceiling: s.cfg.Ceiling,
		Wind: []float64{round(s.cfg.Wind.X), round(s.cfg.Wind.Y)}, Waypoints: s.waypoints, Events: s.events}
	for _, p := range s.cfg.Geofence {
		rec.Fence = append(rec.Fence, []float64{round(p.X), round(p.Y)})
	}
	for _, o := range s.cfg.Obstacles {
		rec.Obstacles = append(rec.Obstacles, []float64{round(o.X), round(o.Y), round(o.Radius), round(o.Height)})
	}
	for _, p := range s.cfg.Pads {
		rec.Pads = append(rec.Pads, []float64{round(p.X), round(p.Y)})
	}
	rec.LinkRange = s.cfg.LinkRange
	total := 0
	for _, d := range s.drones {
		total += len(d.frames)
	}
	stride := 1
	for total/stride > 6000 {
		stride++
	}
	for _, d := range s.drones {
		f := flight{Name: d.Name, Home: []float64{round(d.home.X), round(d.home.Y)}}
		for i := 0; i < len(d.frames); i += stride {
			f.Frames = append(f.Frames, d.frames[i])
		}
		if n := len(d.frames); n > 0 && (n-1)%stride != 0 {
			f.Frames = append(f.Frames, d.frames[n-1])
		}
		rec.Drones = append(rec.Drones, f)
	}
	if stride > 1 {
		rec.Dt = round(rec.Dt * float64(stride))
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	dir := "."
	if info, err := os.Stat("/sandbox"); err == nil && info.IsDir() {
		dir = "/sandbox"
	}
	file := filepath.Join(dir, strings.TrimSuffix(name, ".gfflight")+".gfflight")
	if err := os.WriteFile(file, data, 0o644); err != nil {
		return err
	}
	s.saved = true
	var states []string
	for _, d := range s.drones {
		states = append(states, fmt.Sprintf("%s %s at %s, battery %.0f%%", d.Name, strings.ToLower(d.s.Mode.String()), d.s.Pos, d.s.Battery))
	}
	fmt.Printf("flight recorded: %.1f s · %s (%s)\n", s.t, strings.Join(states, " · "), filepath.Base(file))
	return nil
}
