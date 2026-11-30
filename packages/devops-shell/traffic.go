package main

// Traffic in the simulated cluster: how a request finds a pod (port-forward,
// NodePort, LoadBalancer, Ingress, Service, cluster DNS, NetworkPolicy), how
// a pod answers it, and the load generator that sends many of them while the
// controllers keep running. Requests are modelled, not sent: no socket opens.
import (
	"fmt"
	"math"
	"net"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

type Load struct {
	ID     int                `json:"id"`
	Target string             `json:"target"`
	NS     string             `json:"ns"`
	RPS    float64            `json:"rps"`
	Path   string             `json:"path,omitempty"`
	Host   string             `json:"host,omitempty"`
	Until  float64            `json:"until,omitempty"`
	Source string             `json:"source"`
	Sent   float64            `json:"sent"`
	OK     float64            `json:"ok"`
	Fail   float64            `json:"fail"`
	Codes  map[string]float64 `json:"codes,omitempty"`
	Lat    []float64          `json:"lat,omitempty"` // per second p50, last 60 s
	P99    []float64          `json:"p99,omitempty"`
	Start  float64            `json:"start"`
	Pods   map[string]float64 `json:"pods,omitempty"`
	Error  string             `json:"error,omitempty"`
}

type Forward struct {
	Local int    `json:"local"`
	NS    string `json:"ns"`
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Port  int    `json:"port"`
}

type response struct {
	Code    int
	Body    string
	Latency float64
	Pod     *Object
	Err     string // curl-style error text
	Exit    int    // curl exit code for Err
	Via     string
}

// ---- name resolution

// resolveHost finds what a cluster DNS name or IP points at: a Service or a
// Pod. Names resolve as cluster DNS does: web, web.ns, web.ns.svc,
// web.ns.svc.cluster.local and pod-0.service.ns.svc.cluster.local.
func (c *Cluster) resolveHost(host, ns string) *Object {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	for _, o := range c.Objects {
		if o.Kind == "Service" && asString(o.Spec["clusterIP"]) == host {
			return o
		}
		if o.Kind == "Pod" && o.Pod != nil && o.Pod.IP == host && o.Deleting == 0 {
			return o
		}
	}
	parts := strings.Split(strings.TrimSuffix(host, ".cluster.local"), ".")
	if len(parts) >= 3 && parts[len(parts)-1] == "svc" {
		parts = parts[:len(parts)-1]
	}
	switch len(parts) {
	case 1:
		return c.liveService(parts[0], ns)
	case 2:
		if svc := c.liveService(parts[0], parts[1]); svc != nil {
			return svc
		}
		if svc := c.liveService(parts[1], ns); svc != nil {
			return c.podBehind(svc, parts[0])
		}
	case 3:
		if svc := c.liveService(parts[1], parts[2]); svc != nil {
			return c.podBehind(svc, parts[0])
		}
	}
	return nil
}

func (c *Cluster) liveService(name, ns string) *Object {
	if s := c.find("Service", ns, name); s != nil && s.Deleting == 0 {
		return s
	}
	return nil
}

func (c *Cluster) podBehind(svc *Object, hostname string) *Object {
	for _, p := range c.endpointsOf(svc, true) {
		if asString(p.Spec["hostname"]) == hostname || p.Name == hostname {
			return p
		}
	}
	return nil
}

// endpointsOf lists the pods a Service sends to: selector match, running,
// and ready unless publishNotReadyAddresses.
func (c *Cluster) endpointsOf(svc *Object, includeNotReady bool) []*Object {
	sel := selectorFrom(svc.Spec["selector"], true)
	if len(sel) == 0 {
		return nil
	}
	var out []*Object
	for _, p := range c.list("Pod", svc.NS) {
		if p.Deleting > 0 || p.Pod == nil || p.Pod.IP == "" || !matches(sel, p.Labels) {
			continue
		}
		if ports := asList(svc.Spec["ports"]); len(ports) > 0 {
			if tp, ok := targetPortOf(svc, asInt(asMap(ports[0])["port"], 0), p); ok && tp == 0 {
				continue // a named targetPort this pod does not declare
			}
		}
		if p.Pod.Ready || includeNotReady || svc.Spec["publishNotReadyAddresses"] == true {
			out = append(out, p)
		}
	}
	return out
}

// targetPortOf maps a Service port to the pod's port, by number or name.
func targetPortOf(svc *Object, port int, pod *Object) (int, bool) {
	for _, sp := range asList(svc.Spec["ports"]) {
		m := asMap(sp)
		if asInt(m["port"], 0) != port && !(port == 0) {
			continue
		}
		tp := m["targetPort"]
		if tp == nil {
			return asInt(m["port"], 0), true
		}
		if n := asInt(tp, -1); n >= 0 {
			return n, true
		}
		for _, ct := range containersOf(pod.Spec) {
			if n := resolvePort(ct, tp); n > 0 {
				return n, true
			}
		}
		return 0, true
	}
	return 0, false
}

// ---- policies

// allowed applies NetworkPolicies selecting the destination pod.
func (c *Cluster) allowed(from, to *Object, port int) bool {
	var policies []*Object
	for _, np := range c.list("NetworkPolicy", to.NS) {
		types := asList(np.Spec["policyTypes"])
		ingress := len(types) == 0 || contains(stringsOf(types), "Ingress")
		if ingress && matches(selectorFrom(np.Spec["podSelector"], false), to.Labels) {
			policies = append(policies, np)
		}
	}
	if len(policies) == 0 {
		return true
	}
	for _, np := range policies {
		for _, rule := range asList(np.Spec["ingress"]) {
			r := asMap(rule)
			portOK := len(asList(r["ports"])) == 0
			for _, pp := range asList(r["ports"]) {
				want := asMap(pp)["port"]
				if asInt(want, -1) == port || (asInt(want, -1) < 0 && resolvePort(containersOf(to.Spec)[0], want) == port) {
					portOK = true
				}
			}
			if !portOK {
				continue
			}
			froms := asList(r["from"])
			if len(froms) == 0 {
				return true
			}
			for _, f := range froms {
				fm := asMap(f)
				if block := asMap(fm["ipBlock"]); block != nil {
					src := "172.18.0.1" // outside the cluster: the node network
					if from != nil && from.Pod != nil {
						src = from.Pod.IP
					}
					if cidrContains(asString(block["cidr"]), src) {
						excluded := false
						for _, ex := range asList(block["except"]) {
							if cidrContains(asString(ex), src) {
								excluded = true
							}
						}
						if !excluded {
							return true
						}
					}
					continue
				}
				if from == nil {
					continue
				}
				podSel, hasPod := fm["podSelector"]
				nsSel, hasNS := fm["namespaceSelector"]
				nsOK := !hasNS && from.NS == to.NS
				if hasNS {
					nsObj := c.find("Namespace", "", from.NS)
					labels := map[string]string{"kubernetes.io/metadata.name": from.NS}
					if nsObj != nil {
						for k, v := range nsObj.Labels {
							labels[k] = v
						}
					}
					nsOK = matches(selectorFrom(nsSel, false), labels)
				}
				podOK := !hasPod || matches(selectorFrom(podSel, false), from.Labels)
				if nsOK && podOK {
					return true
				}
			}
		}
	}
	return false
}

func stringsOf(l []any) []string {
	out := make([]string, len(l))
	for i, x := range l {
		out[i] = asString(x)
	}
	return out
}

// ---- one request

type parsedURL struct {
	Scheme, Host, Path string
	Port               int
}

func parseRequestURL(raw string) (parsedURL, error) {
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return parsedURL{}, fmt.Errorf("URL rejected: Malformed input to a URL function")
	}
	p := parsedURL{Scheme: u.Scheme, Host: u.Hostname(), Path: u.RequestURI()}
	if p.Path == "" {
		p.Path = "/"
	}
	p.Port = 80
	if u.Scheme == "https" {
		p.Port = 443
	}
	if u.Port() != "" {
		p.Port, _ = strconv.Atoi(u.Port())
	}
	return p, nil
}

// request follows one HTTP request from outside the cluster (from == nil)
// or from a pod, to a pod's answer.
func (c *Cluster) request(w *World, from *Object, raw, hostHeader string) response {
	u, err := parseRequestURL(raw)
	if err != nil {
		return response{Err: err.Error(), Exit: 3}
	}
	host := u.Host
	ns := "default"
	if from != nil {
		ns = from.NS
	}
	if from == nil {
		switch {
		case host == "localhost" || host == "127.0.0.1" || host == "::1":
			if r, ok := w.dockerRequest(u.Port, u.Path, hostHeader); ok {
				return r
			}
			for _, f := range c.Forwards {
				if f.Local == u.Port {
					return c.forwarded(w, f, u.Path, hostHeader)
				}
			}
			if u.Port == 80 || u.Port == 443 {
				return c.viaIngress(w, firstNonEmpty(hostHeader, host), u.Path)
			}
			return response{Err: fmt.Sprintf("Failed to connect to localhost port %d after 0 ms: Couldn't connect to server", u.Port), Exit: 7}
		}
		for _, n := range c.Nodes {
			if n.IP == host {
				for _, svc := range c.list("Service", "") {
					for _, sp := range asList(svc.Spec["ports"]) {
						if asInt(asMap(sp)["nodePort"], 0) == u.Port {
							if !n.Ready {
								return response{Err: fmt.Sprintf("Failed to connect to %s port %d after 3000 ms: Connection timed out", host, u.Port), Exit: 28}
							}
							return c.toService(w, nil, svc, asInt(asMap(sp)["port"], 0), u.Path, hostHeader, "NodePort "+n.Name)
						}
					}
				}
				return response{Err: fmt.Sprintf("Failed to connect to %s port %d after 0 ms: Couldn't connect to server", host, u.Port), Exit: 7}
			}
		}
		for _, svc := range c.list("Service", "") {
			if asString(svc.Status["loadBalancerIP"]) == host {
				return c.toService(w, nil, svc, u.Port, u.Path, hostHeader, "LoadBalancer")
			}
		}
		if c.ingressFor(host, u.Path) != nil {
			return c.viaIngress(w, host, u.Path)
		}
		if strings.HasSuffix(host, ".svc.cluster.local") || strings.HasSuffix(host, ".svc") || c.resolveHost(host, ns) != nil && !strings.Contains(host, ".") {
			return response{Err: "Could not resolve host: " + host + "\n(lab: cluster DNS names resolve inside pods; from your terminal use kubectl port-forward, a NodePort, a LoadBalancer or an Ingress)", Exit: 6}
		}
		return response{Err: "Could not resolve host: " + host + "\n(lab: there is no internet here; the simulated cluster's Services answer through kubectl port-forward, NodePort, LoadBalancer or Ingress)", Exit: 6}
	}
	if host == "localhost" || host == "127.0.0.1" {
		return c.toPod(w, nil, from, u.Port, u.Path, hostHeader)
	}
	target := c.resolveHost(host, ns)
	if target == nil {
		return response{Err: "Could not resolve host: " + host, Exit: 6}
	}
	if target.Kind == "Service" {
		return c.toService(w, from, target, u.Port, u.Path, hostHeader, "Service")
	}
	return c.toPod(w, from, target, u.Port, u.Path, hostHeader)
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

// portForwarder marks requests that arrive through kubectl port-forward: they
// enter the pod's network namespace through the kubelet, so NetworkPolicy
// does not apply to them.
var portForwarder = &Object{Kind: "Pod", Name: "port-forward"}

func (c *Cluster) forwarded(w *World, f *Forward, path, host string) response {
	switch f.Kind {
	case "Service":
		svc := c.liveService(f.Name, f.NS)
		if svc == nil {
			return response{Err: "Recv failure: Connection reset by peer\n(lab: the forwarded service was deleted)", Exit: 56}
		}
		// kubectl port-forward svc/x picks one pod and stays on it
		pods := c.endpointsOf(svc, false)
		if len(pods) == 0 {
			return response{Err: "Recv failure: Connection reset by peer\n(lab: error: unable to forward port because pod is not running)", Exit: 56}
		}
		sort.SliceStable(pods, func(i, j int) bool { return pods[i].Name < pods[j].Name })
		port, _ := targetPortOf(svc, f.Port, pods[0])
		return c.toPod(w, portForwarder, pods[0], port, path, host)
	case "Deployment":
		d := c.find("Deployment", f.NS, f.Name)
		if d == nil {
			return response{Err: "Recv failure: Connection reset by peer", Exit: 56}
		}
		for _, p := range c.targetPods(d) {
			if p.Pod.Ready {
				return c.toPod(w, portForwarder, p, f.Port, path, host)
			}
		}
		return response{Err: "Recv failure: Connection reset by peer", Exit: 56}
	default:
		p := c.find("Pod", f.NS, f.Name)
		if p == nil || p.Deleting > 0 || p.Pod.Stage != "running" {
			return response{Err: "Recv failure: Connection reset by peer\n(lab: the forwarded pod is gone; port-forward does not follow a replacement pod)", Exit: 56}
		}
		return c.toPod(w, portForwarder, p, f.Port, path, host)
	}
}

func (c *Cluster) toService(w *World, from, svc *Object, port int, path, host, via string) response {
	found := false
	for _, sp := range asList(svc.Spec["ports"]) {
		if asInt(asMap(sp)["port"], 0) == port {
			found = true
		}
	}
	if !found {
		return response{Err: fmt.Sprintf("Failed to connect to %s port %d after 1 ms: Couldn't connect to server", svc.Name, port), Exit: 7, Latency: 1}
	}
	pods := c.endpointsOf(svc, false)
	if len(pods) == 0 {
		if via == "Ingress" {
			return response{Code: 503, Body: "<html><center><h1>503 Service Temporarily Unavailable</h1></center><hr><center>nginx</center></html>", Latency: 1}
		}
		return response{Err: fmt.Sprintf("Failed to connect to %s port %d after 1 ms: Connection refused\n(lab: service %s has no ready endpoints; kubectl get endpoints %s)", svc.Name, port, svc.Name, svc.Name), Exit: 7, Latency: 1}
	}
	p := pods[int(w.random()*float64(len(pods)))%len(pods)]
	tp, _ := targetPortOf(svc, port, p)
	r := c.toPod(w, from, p, tp, path, host)
	if r.Err != "" && p.Pod != nil {
		r.Err = strings.Replace(r.Err, fmt.Sprintf("%s port %d", p.Pod.IP, tp), fmt.Sprintf("%s port %d", svc.Name, port), 1)
	}
	r.Latency += c.Config.LatencyMs
	r.Via = via
	return r
}

func (c *Cluster) toPod(w *World, from, p *Object, port int, path, host string) response {
	lat := c.Config.LatencyMs
	if p.Pod == nil || p.Pod.Stage != "running" {
		return response{Err: fmt.Sprintf("Failed to connect to %s port %d after 1 ms: Connection refused", p.Pod.IP, port), Exit: 7, Latency: 1}
	}
	if from != portForwarder && !c.allowed(from, p, port) {
		return response{Err: fmt.Sprintf("Connection timed out after 5001 milliseconds\n(lab: a NetworkPolicy selecting %s does not allow this source)", p.Name), Exit: 28, Latency: 5001}
	}
	for _, ct := range containersOf(p.Spec) {
		b := c.behaviorOf(p, ct)
		if !contains(intsToStrings(b.Ports), strconv.Itoa(port)) {
			continue
		}
		up := w.Clock - p.Pod.Started
		if up < b.Start {
			return response{Err: fmt.Sprintf("Failed to connect to %s port %d after 1 ms: Connection refused\n(lab: %s is still starting)", p.Pod.IP, port, p.Name), Exit: 7, Latency: lat}
		}
		if b.LiveFail > 0 && up >= b.LiveFail {
			return response{Err: "Operation timed out after 5000 milliseconds with 0 bytes received", Exit: 28, Latency: 5000, Pod: p}
		}
		util := c.podUtilization(p, b)
		latency := lat + b.LatencyMs/math.Max(0.08, 1-0.92*math.Min(util, 1))
		if util > 1.2 {
			return response{Code: 503, Body: "upstream overloaded", Latency: latency * 3, Pod: p}
		}
		if b.ErrorRate > 0 && w.random() < b.ErrorRate {
			return response{Code: 500, Body: "internal server error", Latency: latency, Pod: p}
		}
		if !b.serves(port, strings.SplitN(path, "?", 2)[0]) {
			return response{Code: 404, Body: "404 page not found", Latency: latency, Pod: p}
		}
		body := b.Body
		if path == "/version" {
			body = b.Version
		} else if path == "/healthz" || path == "/readyz" {
			body = "ok"
			if path == "/readyz" && b.NeverReady {
				return response{Code: 503, Body: "not ready: cannot reach dependency cache:6379", Latency: latency, Pod: p}
			}
		}
		body = strings.NewReplacer("$HOSTNAME", p.Name, "$POD_IP", p.Pod.IP, "$HOST", firstNonEmpty(host, p.Pod.IP), "$TIME", fmt.Sprintf("2026-11-30 12:%02d:%02d", int(w.Clock/60)%60, int(w.Clock)%60)).Replace(body)
		return response{Code: 200, Body: body, Latency: latency, Pod: p}
	}
	return response{Err: fmt.Sprintf("Failed to connect to %s port %d after 1 ms: Connection refused\n(lab: nothing in %s listens on port %d; check containerPort and the Service's targetPort)", p.Pod.IP, port, p.Name, port), Exit: 7, Latency: 1}
}

// ---- ingress

func (c *Cluster) ingressReady() bool {
	for _, p := range c.list("Pod", "ingress-nginx") {
		if strings.HasPrefix(p.Name, "ingress-nginx-controller") && p.Pod != nil && p.Pod.Ready {
			return true
		}
	}
	return false
}

// ingressPathMatches matches Prefix by whole path segments (/api matches
// /api and /api/x, not /apiv2) and Exact by equality.
func ingressPathMatches(prefix, pathType, path string) bool {
	if prefix == "" {
		prefix = "/"
	}
	if pathType == "Exact" {
		return path == prefix
	}
	if prefix == "/" {
		return true
	}
	p := strings.TrimSuffix(prefix, "/")
	return path == p || strings.HasPrefix(path, p+"/")
}

type ingressRoute struct {
	ing     *Object
	service string
	port    any
	length  int
}

// route picks the backend for a host and path across every Ingress: the
// longest matching path wins, a rule with this host beats one without, and a
// defaultBackend catches the rest.
func (c *Cluster) route(host, path string) *ingressRoute {
	var best *ingressRoute
	var fallback *ingressRoute
	for _, ing := range c.list("Ingress", "") {
		if db := asMap(dig(ing.Spec, "defaultBackend", "service")); db != nil && fallback == nil {
			fallback = &ingressRoute{ing: ing, service: asString(db["name"]), port: db["port"], length: -1}
		}
		for _, rule := range asList(ing.Spec["rules"]) {
			rm := asMap(rule)
			ruleHost := asString(rm["host"])
			if ruleHost != "" && ruleHost != host && !(strings.HasPrefix(ruleHost, "*.") && strings.HasSuffix(host, ruleHost[1:])) {
				continue
			}
			for _, pth := range asList(dig(rm, "http", "paths")) {
				pm := asMap(pth)
				prefix := firstNonEmpty(asString(pm["path"]), "/")
				if !ingressPathMatches(prefix, asString(pm["pathType"]), path) {
					continue
				}
				score := len(prefix)*2 + map[bool]int{true: 1, false: 0}[ruleHost != ""]
				if asString(pm["pathType"]) == "Exact" {
					score += 1000
				}
				if best == nil || score > best.length {
					svc := asMap(dig(pm, "backend", "service"))
					best = &ingressRoute{ing: ing, service: asString(svc["name"]), port: svc["port"], length: score}
				}
			}
		}
	}
	if best == nil {
		return fallback
	}
	return best
}

func (c *Cluster) ingressFor(host, path string) *Object {
	if !c.ingressReady() {
		return nil
	}
	if r := c.route(host, path); r != nil {
		return r.ing
	}
	return nil
}

func (c *Cluster) viaIngress(w *World, host, path string) response {
	if !c.ingressReady() {
		return response{Err: "Failed to connect to " + host + " port 80 after 0 ms: Couldn't connect to server\n(lab: no ingress controller is running; cluster addon enable ingress)", Exit: 7}
	}
	r := c.route(host, strings.SplitN(path, "?", 2)[0])
	if r == nil {
		return response{Code: 404, Body: "<html><center><h1>404 Not Found</h1></center><hr><center>nginx</center></html>", Latency: 1, Via: "Ingress"}
	}
	unavailable := response{Code: 503, Body: "<html><center><h1>503 Service Temporarily Unavailable</h1></center><hr><center>nginx</center></html>", Latency: 1, Via: "Ingress"}
	svc := c.liveService(r.service, r.ing.NS)
	if svc == nil {
		return unavailable
	}
	port := asInt(asMap(r.port)["number"], 0)
	if port == 0 {
		name := asString(asMap(r.port)["name"])
		for _, sp := range asList(svc.Spec["ports"]) {
			if asString(asMap(sp)["name"]) == name {
				port = asInt(asMap(sp)["port"], 0)
			}
		}
	}
	if len(c.endpointsOf(svc, false)) == 0 {
		return unavailable
	}
	var ingressPod *Object
	for _, p := range c.list("Pod", "ingress-nginx") {
		if p.Pod != nil && p.Pod.Ready {
			ingressPod = p
		}
	}
	res := c.toService(w, ingressPod, svc, port, path, host, "Ingress")
	res.Latency++
	if res.Err != "" {
		if res.Exit == 28 {
			return response{Code: 504, Body: "<html><center><h1>504 Gateway Time-out</h1></center><hr><center>nginx</center></html>", Latency: 5000, Via: "Ingress"}
		}
		return response{Code: 502, Body: "<html><center><h1>502 Bad Gateway</h1></center><hr><center>nginx</center></html>", Latency: res.Latency, Via: "Ingress"}
	}
	return res
}

// ---- background load, once per virtual second

func (c *Cluster) podUtilization(p *Object, b behavior) float64 {
	cores := 1.0
	if lim, _ := podLimits(p.Spec); lim > 0 {
		cores = float64(lim) / 1000
	} else if req, _ := podRequests(p.Spec); req > 0 {
		cores = math.Max(float64(req)/1000, 0.25)
	}
	capacity := b.Capacity * math.Max(cores, 0.05)
	if capacity <= 0 {
		return 0
	}
	return math.Max(asFloat(p.Status["rps"]), asFloat(p.Status["prevRps"])) / capacity
}

func (c *Cluster) flowTraffic(w *World, dt float64) {
	// reset per-second load
	for _, p := range c.list("Pod", "") {
		if p.Pod == nil {
			continue
		}
		p.Status["prevRps"] = asFloat(p.Status["rps"])
		p.Status["rps"] = 0.0
		idle := 1.0
		if p.NS == "kube-system" || p.NS == "ingress-nginx" {
			idle = 3
		}
		if p.Pod.Stage == "running" {
			p.Pod.CPU = idle
		} else {
			p.Pod.CPU = 0
		}
	}
	var loads []*Load
	for _, l := range c.Loads {
		if l.Until == 0 || w.Clock <= l.Until {
			loads = append(loads, l)
		}
	}
	// pods whose command is a load loop add their own load
	for _, p := range c.list("Pod", "") {
		if p.Pod == nil || p.Pod.Stage != "running" || p.Deleting > 0 {
			continue
		}
		for _, ct := range containersOf(p.Spec) {
			if b := c.behaviorOf(p, ct); b.LoadTarget != "" {
				loads = append(loads, &Load{Target: "http://" + b.LoadTarget, NS: p.NS, RPS: b.LoadRPS, Source: "pod:" + p.Name})
			}
		}
	}
	for _, l := range loads {
		c.applyLoad(w, l, dt)
	}
}

// applyLoad sends one second of a load: the requests are spread over the
// ready endpoints, and each pod's utilization decides latency and drops.
func (c *Cluster) applyLoad(w *World, l *Load, dt float64) {
	count := l.RPS * dt
	if count <= 0 {
		return
	}
	var from *Object
	if name, ok := strings.CutPrefix(l.Source, "pod:"); ok {
		if name == loadClient.Name {
			client := *loadClient
			client.NS = l.NS
			from = &client
		} else {
			from = c.find("Pod", l.NS, name)
		}
	}
	target := l.Target
	if !strings.Contains(target, "://") {
		target = "http://" + target
	}
	// sample a few requests to learn where they go, then scale
	samples := int(math.Min(math.Max(count, 1), 12))
	if l.Codes == nil {
		l.Codes = map[string]float64{}
	}
	if l.Pods == nil {
		l.Pods = map[string]float64{}
	}
	perPod := map[*Object]float64{}
	codes := map[string]float64{}
	var lats []float64
	for i := 0; i < samples; i++ {
		r := c.request(w, from, target+l.Path, l.Host)
		weight := count / float64(samples)
		key := strconv.Itoa(r.Code)
		if r.Err != "" {
			key = "error"
			if r.Exit == 28 {
				key = "timeout"
			}
		}
		codes[key] += weight
		if r.Pod != nil {
			perPod[r.Pod] += weight
		}
		lats = append(lats, r.Latency)
	}
	for p, n := range perPod {
		p.Status["rps"] = asFloat(p.Status["rps"]) + n/dt
		for _, ct := range containersOf(p.Spec) {
			b := c.behaviorOf(p, ct)
			p.Pod.CPU += n / dt * b.PerReq
			if lim, _ := podLimits(p.Spec); lim > 0 {
				p.Pod.CPU = math.Min(p.Pod.CPU, float64(lim))
			}
			if b.AccessLog && w.random() < 0.5 {
				status := "200"
				if codes["500"] > 0 && w.random() < codes["500"]/count {
					status = "500"
				}
				src := "10.244.0.1"
				if from != nil && from.Pod != nil {
					src = from.Pod.IP
				}
				line := fmt.Sprintf(`%s - - [30/Nov/2026:12:%02d:%02d +0000] "GET %s HTTP/1.1" %s 615 "-" "lab-traffic/1.0"`, src, int(w.Clock/60)%60, int(w.Clock)%60, firstNonEmpty(l.Path, "/"), status)
				p.Pod.Log = append(p.Pod.Log, line)
				if len(p.Pod.Log) > 40 {
					p.Pod.Log = p.Pod.Log[len(p.Pod.Log)-40:]
				}
			}
			break
		}
		p.Pod.Served += n
		l.Pods[p.Name] += n
	}
	l.Sent += count
	for k, v := range codes {
		l.Codes[k] += v
		if k == "200" {
			l.OK += v
		} else {
			l.Fail += v
		}
	}
	sort.Float64s(lats)
	p50 := lats[len(lats)/2]
	p99 := lats[len(lats)-1] * (1.6 + 0.4*w.random())
	l.Lat = append(l.Lat, p50)
	l.P99 = append(l.P99, p99)
	if len(l.Lat) > 60 {
		l.Lat, l.P99 = l.Lat[len(l.Lat)-60:], l.P99[len(l.P99)-60:]
	}
}

func cidrContains(cidr, ip string) bool {
	_, network, err := net.ParseCIDR(cidr)
	addr := net.ParseIP(ip)
	return err == nil && addr != nil && network.Contains(addr)
}
