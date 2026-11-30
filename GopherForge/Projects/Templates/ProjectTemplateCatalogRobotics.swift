import Foundation

extension ProjectTemplate {
    /// A survey flight with the bundled simulator: Run replays it as an
    /// animation, Test checks the mission's geometry and that it lands home.
    static let droneFlight = ProjectTemplate(
        id: "drone-flight",
        title: "Drone flight",
        summary: "Fly a survey square in a crosswind with gopherforge.app/drone, return home and land; the flight replays as an animation.",
        systemImage: "airplane",
        entryFile: "main.go",
        files: [
            "main.go": """
            package main

            import (
            	"fmt"
            	"log"

            	"gopherforge.app/drone"
            )

            // A survey flight: take off, fly a square around the field in a crosswind,
            // come home and land. Run it, then open Output: the flight replays as an
            // animation with the trail, altitude and battery.
            func main() {
            	sim := drone.New(drone.Config{
            		Wind: drone.Vec3{X: 3, Y: -1}, // 3 m/s from the west, a little from the north
            		Gust: 1.5,
            		Geofence: []drone.Vec3{
            			{X: -60, Y: -60}, {X: 60, Y: -60}, {X: 60, Y: 60}, {X: -60, Y: 60},
            		},
            		Ceiling: 50,
            		Seed:    42,
            	})
            	d := sim.Drone()

            	if err := d.Arm(); err != nil {
            		log.Fatal(err)
            	}
            	if err := d.TakeOff(12); err != nil {
            		log.Fatal(err)
            	}
            	sim.RunUntil(30, func(float64) bool { return d.State().Mode == drone.Hold })

            	for i, p := range Square(40, 12) {
            		if err := d.GoTo(p); err != nil {
            			log.Fatal(err)
            		}
            		if !sim.RunUntil(90, func(float64) bool { return d.Arrived() }) {
            			log.Fatalf("waypoint %d not reached: %+v", i+1, d.State())
            		}
            		st := d.State()
            		fmt.Printf("waypoint %d %v at %.1f s, battery %.0f%%\\n", i+1, p, sim.Time(), st.Battery)
            	}

            	if err := d.ReturnHome(); err != nil {
            		log.Fatal(err)
            	}
            	sim.RunUntil(120, func(float64) bool { return d.State().Landed })

            	st := d.State()
            	fmt.Printf("%s %.1f m from home after %.0f s, battery %.0f%%\\n", st.Mode, st.Pos.Horizontal().Len(), sim.Time(), st.Battery)
            	if err := sim.Save(); err != nil {
            		log.Fatal(err)
            	}
            }
            """,
            "mission.go": """
            package main

            import "gopherforge.app/drone"

            // Square returns the corners of a square with the given side, centred on
            // home, flown counter-clockwise at one altitude.
            func Square(side, alt float64) []drone.Vec3 {
            	h := side / 2
            	return []drone.Vec3{
            		{X: h, Y: -h, Z: alt},
            		{X: h, Y: h, Z: alt},
            		{X: -h, Y: h, Z: alt},
            		{X: -h, Y: -h, Z: alt},
            	}
            }
            """,
            "mission_test.go": """
            package main

            import (
            	"testing"

            	"gopherforge.app/drone"
            )

            func TestSquareIsCentredOnHome(t *testing.T) {
            	sum := drone.Vec3{}
            	for _, p := range Square(40, 12) {
            		sum = sum.Add(p)
            		if p.Z != 12 {
            			t.Fatalf("altitude %v", p.Z)
            		}
            	}
            	if sum.X != 0 || sum.Y != 0 {
            		t.Fatalf("not centred: %v", sum)
            	}
            }

            func TestMissionLandsAtHomeInWind(t *testing.T) {
            	sim := drone.New(drone.Config{Wind: drone.Vec3{X: 3}, Gust: 1.5, Seed: 42})
            	d := sim.Drone()
            	d.Arm()
            	d.TakeOff(12)
            	sim.RunUntil(30, func(float64) bool { return d.State().Mode == drone.Hold })
            	for _, p := range Square(40, 12) {
            		d.GoTo(p)
            		if !sim.RunUntil(90, func(float64) bool { return d.Arrived() }) {
            			t.Fatalf("did not reach %v", p)
            		}
            	}
            	d.ReturnHome()
            	if !sim.RunUntil(120, func(float64) bool { return d.State().Landed }) {
            		t.Fatalf("did not land: %+v", d.State())
            	}
            	if off := d.State().Pos.Horizontal().Len(); off > 2 {
            		t.Fatalf("landed %.1f m from home", off)
            	}
            }
            """,
        ],
        section: .robotics,
        dependencies: .bundledDrone
    )
}
