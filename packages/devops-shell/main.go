package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

type request struct {
	Source string `json:"source"`
	State  State  `json:"state"`
	// Probes are a lab's checks: commands run read-only against the state
	// the source left, whose output the app compares. Their effects are
	// discarded.
	Probes []string `json:"probes,omitempty"`
}

func main() {
	// These are fixed control files in the sole WASI preopen. They are never
	// interpreted as user paths; the shell's filesystem is only the State map.
	f, e := os.Open("/control/request.json")
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(2)
	}
	var req request
	d := json.NewDecoder(io.LimitReader(f, 16*1024*1024))
	e = d.Decode(&req)
	f.Close()
	if e != nil {
		fmt.Fprintln(os.Stderr, "invalid lab request")
		os.Exit(2)
	}
	stopped := func() bool { return checkpoint() != 0 }
	result := run(req.Source, req.State, stopped)
	result.Probes = probe(req.Probes, result.State, stopped)
	data, e := json.Marshal(result)
	if e != nil {
		os.Exit(2)
	}
	if e = os.WriteFile("/control/response.json", data, 0600); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(2)
	}
}

// probe runs each check against a copy of the state, so a check can never
// change the lab or move its clock.
func probe(commands []string, state State, stopped func() bool) []string {
	if len(commands) == 0 || len(commands) > 16 {
		return nil
	}
	out := make([]string, len(commands))
	for i, cmd := range commands {
		copied := State{Files: copyMap(state.Files), Dirs: copyMap(state.Dirs), Vars: copyMap(state.Vars), Cwd: state.Cwd, Funcs: copyMap(state.Funcs), Sim: state.Sim}
		r := run(cmd, copied, stopped)
		if r.Status == 0 {
			out[i] = strings.TrimSpace(r.Stdout)
		}
	}
	return out
}
