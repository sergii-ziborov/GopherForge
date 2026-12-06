package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gopherforge.app/drone"
)

func TestCreateReplayPreservesLocation(t *testing.T) {
	srv := &Server{}
	// Use the same store construction as the demonstration.
	srv.keys = make(map[string]creation)
	post := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/missions", strings.NewReader(`{"target":[7,9],"alt":18,"hover":1}`))
		req.Header.Set("Idempotency-Key", "retry-after-disconnect")
		w := httptest.NewRecorder()
		srv.create(w, req)
		return w
	}
	first, retry := post(), post()
	if first.Code != 201 || retry.Code != first.Code || len(srv.missions) != 1 {
		t.Fatalf("statuses %d/%d, missions %d", first.Code, retry.Code, len(srv.missions))
	}
	if loc := first.Header().Get("Location"); loc == "" || retry.Header().Get("Location") != loc || retry.Body.String() != first.Body.String() {
		t.Fatalf("creation %v %s differs from replay %v %s", first.Header(), first.Body, retry.Header(), retry.Body)
	}
}

func TestFinishedMissionHistoryIsIndependentOfVehicle(t *testing.T) {
	for _, terminal := range []State{Done, Failed} {
		t.Run(string(terminal), func(t *testing.T) {
			sim := drone.New(drone.Config{Seed: 31, MaxSpeed: 8, LinkRange: 50})
			vehicle := sim.Drone()
			target := [2]float64{8, 9}
			if terminal == Failed {
				target = [2]float64{100, 1}
			}
			m := &Mission{ID: "previous", State: Queued, Target: target, Alt: 15, Hover: 1}
			srv := &Server{missions: []*Mission{m}}
			step := func(_ float64) bool { Dispatch(srv, sim); return m.State == terminal }
			if !sim.RunUntil(150, step) || len(m.Pos) != 3 || m.Battery == 0 || (terminal == Failed && m.Reason == "") {
				t.Fatalf("mission never captured its terminal snapshot: %+v", m)
			}
			before, _ := json.Marshal(m)
			next := &Mission{ID: "next", State: Queued, Target: [2]float64{12, 10}, Alt: 20, Hover: 1}
			srv.missions = append(srv.missions, next)
			if !sim.RunUntil(90, func(_ float64) bool { Dispatch(srv, sim); return next.State == Flying }) {
				t.Fatalf("vehicle was never assigned again: %+v", next)
			}
			sim.Run(5, func(_ float64) { Dispatch(srv, sim) })
			after, _ := json.Marshal(m)
			if string(before) != string(after) || next.Drone != vehicle.Name || next.State != Flying {
				t.Fatalf("history during reassignment (%s): %s -> %s", next.State, before, after)
			}
		})
	}
}
