package main

// The simulated world behind kubectl, cluster, traffic and curl: a cluster
// that exists only as data in the lab's state. Nothing here is a container,
// a socket or a process. Time is virtual: it follows the wall clock between
// prompts (scaled by the cluster's speed) and jumps when a command waits.
import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxSim = 768 * 1024
const maxObjects = 400
const maxEvents = 150

// now is replaced by tests so the clock is deterministic.
var now = time.Now

type World struct {
	Version int       `json:"v"`
	Clock   float64   `json:"clock"`
	Wall    int64     `json:"wall"`
	Seed    uint64    `json:"seed"`
	Cluster *Cluster  `json:"cluster,omitempty"`
	Docker  *Docker   `json:"docker,omitempty"`
	Git     *GitWorld `json:"git,omitempty"`
	Systemd *Systemd  `json:"systemd,omitempty"`
	Helm    *Helm     `json:"helm,omitempty"`
}

type Cluster struct {
	Name      string             `json:"name"`
	Version   string             `json:"version"`
	Context   string             `json:"context"`
	Contexts  []*KubeContext     `json:"contexts"`
	Config    ClusterConfig      `json:"config"`
	Nodes     []*Node            `json:"nodes"`
	Objects   []*Object          `json:"objects"`
	Events    []*Event           `json:"events,omitempty"`
	Loads     []*Load            `json:"loads,omitempty"`
	Forwards  []*Forward         `json:"forwards,omitempty"`
	NextIP    int                `json:"nextIP"`
	NextPort  int                `json:"nextPort"`
	Serial    int                `json:"serial"`
	Created   float64            `json:"created"`
	Epoch     int64              `json:"epoch"`
	Stats     map[string]*Window `json:"stats,omitempty"`
	LastScale map[string]float64 `json:"lastScale,omitempty"`
	world     *World
}

type KubeContext struct {
	Name      string `json:"name"`
	Cluster   string `json:"cluster"`
	Namespace string `json:"namespace"`
	User      string `json:"user"`
}

// ClusterConfig is what `cluster config` changes.
type ClusterConfig struct {
	Speed        float64 `json:"speed"`        // virtual seconds per wall second between prompts
	PullSeconds  float64 `json:"pullSeconds"`  // first pull of an image on a node
	StartSeconds float64 `json:"startSeconds"` // container create + start
	Eviction     float64 `json:"eviction"`     // seconds a NotReady node keeps its pods
	LatencyMs    float64 `json:"latencyMs"`    // base network latency per hop
	ChaosPerMin  float64 `json:"chaos"`        // random pod kills per minute
	PodsPerNode  int     `json:"podsPerNode"`
}

func defaultConfig() ClusterConfig {
	return ClusterConfig{Speed: 1, PullSeconds: 3, StartSeconds: 2, Eviction: 30, LatencyMs: 2, PodsPerNode: 30}
}

type Node struct {
	Name          string            `json:"name"`
	Role          string            `json:"role"`
	CPU           int               `json:"cpu"` // millicores
	Memory        int               `json:"memory"`
	Ready         bool              `json:"ready"`
	Unschedulable bool              `json:"unschedulable,omitempty"`
	Labels        map[string]string `json:"labels"`
	Taints        []Taint           `json:"taints,omitempty"`
	IP            string            `json:"ip"`
	Images        []string          `json:"images,omitempty"`
	Since         float64           `json:"since"`
	Created       float64           `json:"created"`
}

type Taint struct {
	Key    string `json:"key"`
	Value  string `json:"value,omitempty"`
	Effect string `json:"effect"`
}

type Event struct {
	Type    string  `json:"type"`
	Reason  string  `json:"reason"`
	Object  string  `json:"object"` // kind/name
	NS      string  `json:"ns"`
	Message string  `json:"message"`
	First   float64 `json:"first"`
	Last    float64 `json:"last"`
	Count   int     `json:"count"`
	Source  string  `json:"source"`
}

// Window is one service's (or pod's) traffic over the last minute, kept per
// virtual second.
type Window struct {
	Requests []float64 `json:"r"`
	Errors   []float64 `json:"e"`
	LatP50   []float64 `json:"p50"`
	LatP99   []float64 `json:"p99"`
	Start    float64   `json:"start"`
}

// loadWorld reads the simulated world and lets the time that passed since
// the last prompt pass inside it too.
func (s *Shell) world() (*World, error) {
	if s.sim != nil {
		return s.sim, nil
	}
	w := &World{Version: 1}
	if s.state.Sim != "" {
		if err := json.Unmarshal([]byte(s.state.Sim), w); err != nil {
			return nil, errors.New("the simulated cluster state is unreadable; run cluster reset")
		}
	}
	if w.Cluster != nil {
		w.Cluster.world = w
	}
	if w.Seed == 0 {
		w.Seed = uint64(now().UnixNano()) | 1
	}
	wall := now().UnixMilli()
	if w.Wall > 0 && w.Cluster != nil && wall > w.Wall {
		elapsed := float64(wall-w.Wall) / 1000 * w.Cluster.Config.Speed
		w.advance(math.Min(elapsed, 300))
	}
	w.Wall = wall
	s.sim = w
	// Bind mounts read the lab's files live, so curl sees an edited page
	// without a docker command having run first in this prompt.
	if w.Docker != nil {
		w.Docker.labFiles = s.state.Files
	}
	return w, nil
}

// saveWorld writes the world back into the state, if a command loaded it.
func (s *Shell) saveWorld() error {
	if s.sim == nil || (s.sim.Cluster == nil && s.sim.Docker == nil && s.sim.Git == nil && s.sim.Systemd == nil && s.sim.Helm == nil && s.state.Sim == "") {
		return nil
	}
	s.sim.Wall = now().UnixMilli()
	data, err := json.Marshal(s.sim)
	if err != nil {
		return err
	}
	if len(data) > maxSim {
		return errors.New("the simulated cluster grew past its 768 KiB budget; delete some objects")
	}
	s.state.Sim = string(data)
	return nil
}

// random is a small deterministic generator so chaos and latency vary
// without making runs unrepeatable in tests.
func (w *World) random() float64 {
	w.Seed ^= w.Seed << 13
	w.Seed ^= w.Seed >> 7
	w.Seed ^= w.Seed << 17
	return float64(w.Seed%1_000_000) / 1_000_000
}

// advance runs the cluster forward by seconds of virtual time, one second at
// a time for the first minutes and coarser after that.
func (w *World) advance(seconds float64) {
	if w.Cluster == nil || seconds <= 0 {
		w.Clock += math.Max(seconds, 0)
		return
	}
	target := w.Clock + seconds
	for w.Clock < target {
		step := 1.0
		if target-w.Clock > 600 {
			step = 5
		}
		step = math.Min(step, target-w.Clock)
		w.Clock += step
		w.Cluster.tick(w, step)
	}
}

// until advances time until done() holds or the timeout passes. It reports
// whether the condition was met and how long it took.
func (w *World) until(timeout float64, done func() bool) (bool, float64) {
	start := w.Clock
	for {
		if done() {
			return true, w.Clock - start
		}
		if w.Clock-start >= timeout {
			return false, w.Clock - start
		}
		w.advance(1)
	}
}

func (c *Cluster) event(w *World, kind, name, ns, typ, reason, message, source string) {
	object := strings.ToLower(kind) + "/" + name
	for _, e := range c.Events {
		if e.Object == object && e.NS == ns && e.Reason == reason && e.Message == message {
			if w.Clock-e.Last >= 10 {
				e.Count++
				e.Last = w.Clock
			}
			return
		}
	}
	c.Events = append(c.Events, &Event{Type: typ, Reason: reason, Object: object, NS: ns, Message: message, First: w.Clock, Last: w.Clock, Count: 1, Source: source})
	if len(c.Events) > maxEvents {
		sort.SliceStable(c.Events, func(i, j int) bool { return c.Events[i].Last < c.Events[j].Last })
		c.Events = c.Events[len(c.Events)-maxEvents:]
	}
}

// age prints a duration the way kubectl does: 45s, 3m12s, 15m, 5h, 2d.
func age(seconds float64) string {
	s := int(seconds)
	if s < 0 {
		s = 0
	}
	switch {
	case s < 120:
		return strconv.Itoa(s) + "s"
	case s < 600:
		if s%60 == 0 {
			return strconv.Itoa(s/60) + "m"
		}
		return fmt.Sprintf("%dm%ds", s/60, s%60)
	case s < 3*3600:
		if s < 3600 || (s/60)%60 == 0 {
			return strconv.Itoa(s/60) + "m"
		}
		return fmt.Sprintf("%dh%dm", s/3600, (s/60)%60)
	case s < 48*3600:
		return strconv.Itoa(s/3600) + "h"
	}
	return strconv.Itoa(s/86400) + "d"
}

// parseCPU reads 250m, 0.5, 2 as millicores.
func parseCPU(v any) (int, error) {
	text := strings.TrimSpace(fmt.Sprint(v))
	if v == nil || text == "" {
		return 0, nil
	}
	if strings.HasSuffix(text, "m") {
		n, err := strconv.Atoi(strings.TrimSuffix(text, "m"))
		if err != nil || n < 0 {
			return 0, fmt.Errorf("invalid CPU quantity %q", text)
		}
		return n, nil
	}
	f, err := strconv.ParseFloat(text, 64)
	if err != nil || f < 0 {
		return 0, fmt.Errorf("invalid CPU quantity %q", text)
	}
	return int(math.Round(f * 1000)), nil
}

// parseMemory reads 128Mi, 1Gi, 500M, 2G or bytes as MiB.
func parseMemory(v any) (int, error) {
	text := strings.TrimSpace(fmt.Sprint(v))
	if v == nil || text == "" {
		return 0, nil
	}
	units := []struct {
		suffix string
		mib    float64
	}{{"Ki", 1.0 / 1024}, {"Mi", 1}, {"Gi", 1024}, {"Ti", 1024 * 1024}, {"k", 1000.0 / 1048576}, {"K", 1000.0 / 1048576}, {"M", 1e6 / 1048576}, {"G", 1e9 / 1048576}, {"T", 1e12 / 1048576}}
	for _, u := range units {
		if strings.HasSuffix(text, u.suffix) {
			f, err := strconv.ParseFloat(strings.TrimSuffix(text, u.suffix), 64)
			if err != nil || f < 0 {
				return 0, fmt.Errorf("invalid memory quantity %q", text)
			}
			return int(math.Ceil(f * u.mib)), nil
		}
	}
	f, err := strconv.ParseFloat(text, 64)
	if err != nil || f < 0 {
		return 0, fmt.Errorf("invalid memory quantity %q", text)
	}
	return int(math.Ceil(f / 1048576)), nil
}

func formatCPU(m int) string { return strconv.Itoa(m) + "m" }
func formatMemory(mi int) string {
	if mi >= 1024 && mi%1024 == 0 {
		return strconv.Itoa(mi/1024) + "Gi"
	}
	return strconv.Itoa(mi) + "Mi"
}

// parseDuration reads 30s, 2m, 1h, 90 (seconds).
func parseDuration(text string) (float64, error) {
	if text == "" {
		return 0, errors.New("empty duration")
	}
	if n, err := strconv.ParseFloat(text, 64); err == nil {
		return n, nil
	}
	d, err := time.ParseDuration(text)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("invalid duration %q (use 30s, 2m, 1h)", text)
	}
	return d.Seconds(), nil
}
