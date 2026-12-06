package main

// The traffic emulator and curl/wget from the terminal.
import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// trafficTarget turns svc/web, web, ingress/app or a URL into a URL the
// cluster can route, as seen from outside (via the service directly).
func (c *Cluster) trafficTarget(target, ns, path string) (string, string, *Object, error) {
	if strings.Contains(target, "://") {
		return target, "", nil, nil
	}
	kindText, name, hasKind := strings.Cut(target, "/")
	if !hasKind {
		kindText, name = "svc", target
	}
	if strings.Contains(name, ".") && !hasKind {
		// a host name: an ingress host
		return "http://" + name, name, nil, nil
	}
	k, ok := lookupKind(kindText)
	if !ok {
		return "", "", nil, fmt.Errorf("unknown target %q (use svc/NAME, ingress/NAME or a URL)", target)
	}
	switch k.Kind {
	case "Service":
		svc := c.find("Service", ns, name)
		if svc == nil {
			return "", "", nil, fmt.Errorf("services %q not found in namespace %s", name, ns)
		}
		port := 80
		if ports := asList(svc.Spec["ports"]); len(ports) > 0 {
			port = asInt(asMap(ports[0])["port"], 80)
		}
		return fmt.Sprintf("http://%s.%s:%d", name, ns, port), "", svc, nil
	case "Ingress":
		ing := c.find("Ingress", ns, name)
		if ing == nil {
			return "", "", nil, fmt.Errorf("ingresses %q not found in namespace %s", name, ns)
		}
		host := ""
		if rules := asList(ing.Spec["rules"]); len(rules) > 0 {
			host = asString(asMap(rules[0])["host"])
		}
		return "http://localhost", host, nil, nil
	case "Pod":
		p := c.find("Pod", ns, name)
		if p == nil || p.Pod == nil {
			return "", "", nil, fmt.Errorf("pods %q not found", name)
		}
		port := 80
		for _, ct := range containersOf(p.Spec) {
			for _, cp := range asList(ct["ports"]) {
				port = asInt(asMap(cp)["containerPort"], port)
			}
		}
		return fmt.Sprintf("http://%s:%d", p.Pod.IP, port), "", nil, nil
	}
	return "", "", nil, fmt.Errorf("traffic goes to a Service, an Ingress, a Pod or a URL, not a %s", k.Kind)
}

// the load generator sends from a pod-less client inside the cluster
// (like a load-test job), so cluster DNS names resolve.
var loadClient = &Object{Kind: "Pod", Name: "lab-traffic", NS: "default", Labels: map[string]string{"app": "lab-traffic"}, Pod: &PodRun{IP: "10.244.0.254", Stage: "running"}}

func (s *Shell) traffic(cmd string, args []string, in *stream) (outcome, error) {
	w, err := s.world()
	if err != nil {
		return failure("traffic: " + err.Error())
	}
	c := w.Cluster
	if c == nil {
		return failure("traffic: there is no cluster. Create one: kind create cluster")
	}
	flags, pos := splitFlags(args)
	if len(pos) == 0 {
		pos = []string{"status"}
	}
	ns := firstNonEmpty(flags["n"], flags["namespace"], c.currentContext().Namespace, "default")
	switch pos[0] {
	case "run", "start":
		if len(pos) < 2 {
			return failure("traffic: usage: traffic " + pos[0] + " svc/NAME [--rps 100] [--duration 30s] [--path /] [--host HOST]")
		}
		rps := 50.0
		if v := flags["rps"]; v != "" {
			if rps, err = strconv.ParseFloat(v, 64); err != nil || rps <= 0 || rps > 20000 {
				return failure("traffic: --rps takes 1 to 20000")
			}
		}
		path := firstNonEmpty(flags["path"], "/")
		url, host, _, err := c.trafficTarget(pos[1], ns, path)
		if err != nil {
			return failure("traffic: " + err.Error())
		}
		host = firstNonEmpty(flags["host"], flags["H"], host)
		client := *loadClient
		client.NS = ns
		probe := c.request(w, &client, url+path, host)
		from := "pod:" + client.Name
		if strings.HasPrefix(url, "http://localhost") || strings.Contains(url, "172.18.") {
			from = "outside"
			probe = c.request(w, nil, url+path, host)
		}
		_ = probe
		load := &Load{Target: url, NS: ns, RPS: rps, Path: path, Host: host, Source: from, Start: w.Clock}
		if pos[0] == "start" {
			load.ID = len(c.Loads) + 1
			for _, l := range c.Loads {
				load.ID = max(load.ID, l.ID+1)
			}
			if d := flags["duration"]; d != "" {
				dur, err := parseDuration(d)
				if err != nil {
					return failure("traffic: " + err.Error())
				}
				load.Until = w.Clock + dur
			}
			c.Loads = append(c.Loads, load)
			return outcome{out: fmt.Sprintf("Traffic #%d: %g req/s to %s%s in the background. traffic status shows how it goes; traffic stop %d ends it.\n", load.ID, rps, pos[1], path, load.ID)}, nil
		}
		dur := 30.0
		if d := flags["duration"]; d != "" {
			if dur, err = parseDuration(d); err != nil || dur <= 0 || dur > 600 {
				return failure("traffic: --duration takes 1s to 10m")
			}
		}
		return outcome{out: c.runTraffic(w, load, pos[1], dur)}, nil
	case "stop":
		if len(c.Loads) == 0 {
			return failure("traffic: nothing is running")
		}
		var kept []*Load
		var stopped []string
		for _, l := range c.Loads {
			if len(pos) < 2 || pos[1] == "all" || pos[1] == strconv.Itoa(l.ID) {
				stopped = append(stopped, "#"+strconv.Itoa(l.ID))
				continue
			}
			kept = append(kept, l)
		}
		c.Loads = kept
		if len(stopped) == 0 {
			return failure("traffic: no load with id " + pos[1])
		}
		return outcome{out: "Stopped traffic " + strings.Join(stopped, ", ") + ".\n"}, nil
	case "status", "ls", "list", "report":
		if len(c.Loads) == 0 {
			return outcome{out: "No background traffic. Start some: traffic start svc/web --rps 100\n(foreground: traffic run svc/web --rps 100 --duration 30s)\n"}, nil
		}
		var b strings.Builder
		for _, l := range c.Loads {
			state := "running"
			if l.Until > 0 && w.Clock > l.Until {
				state = "finished"
			}
			okPct := 100.0
			if l.Sent > 0 {
				okPct = 100 * l.OK / l.Sent
			}
			fmt.Fprintf(&b, "#%d  %s%s  %g req/s  %s for %s\n    sent %d · ok %.1f%% · %s\n", l.ID, l.Target, l.Path, l.RPS, state, age(w.Clock-l.Start), int(l.Sent), okPct, latencySummary(l))
			b.WriteString(codeSummary(l))
			b.WriteString(podBars(l, "    "))
		}
		return outcome{out: b.String()}, nil
	}
	return failure("traffic: usage: traffic run|start|stop|status ...  (help traffic)")
}

func latencySummary(l *Load) string {
	if len(l.Lat) == 0 {
		return "no latency yet"
	}
	recent := l.Lat
	recent99 := l.P99
	if len(recent) > 10 {
		recent, recent99 = recent[len(recent)-10:], recent99[len(recent99)-10:]
	}
	p50 := 0.0
	for _, v := range recent {
		p50 += v
	}
	p50 /= float64(len(recent))
	p99 := 0.0
	for _, v := range recent99 {
		p99 = math.Max(p99, v)
	}
	return fmt.Sprintf("p50 %s · p99 %s (last 10s)", ms(p50), ms(p99))
}

func ms(v float64) string {
	if v >= 1000 {
		return fmt.Sprintf("%.1fs", v/1000)
	}
	return fmt.Sprintf("%dms", int(math.Round(v)))
}

func codeSummary(l *Load) string {
	if len(l.Codes) == 0 {
		return ""
	}
	keys := sortedKeys(l.Codes)
	var parts []string
	for _, k := range keys {
		label := k
		switch k {
		case "0", "error":
			label = "refused"
		}
		parts = append(parts, fmt.Sprintf("%s %d", label, int(math.Round(l.Codes[k]))))
	}
	return "    responses: " + strings.Join(parts, " · ") + "\n"
}

func podBars(l *Load, pad string) string {
	if len(l.Pods) == 0 {
		return ""
	}
	names := sortedKeys(l.Pods)
	total := 0.0
	width := 0
	for _, n := range names {
		total += l.Pods[n]
		width = max(width, len(n))
	}
	var b strings.Builder
	for _, n := range names {
		share := l.Pods[n] / math.Max(total, 1)
		bar := strings.Repeat("█", int(math.Round(share*30)))
		fmt.Fprintf(&b, "%s%-*s %s %d (%d%%)\n", pad, width, n, bar, int(math.Round(l.Pods[n])), int(math.Round(share*100)))
	}
	return b.String()
}

// runTraffic sends a load in the foreground: virtual time passes second by
// second, the controllers keep working, and a line is printed per interval.
func (c *Cluster) runTraffic(w *World, l *Load, label string, dur float64) string {
	var b strings.Builder
	shown := label
	if l.Path != "/" && l.Path != "" {
		shown += " " + l.Path
	}
	fmt.Fprintf(&b, "Sending %g req/s to %s for %s (virtual time; the cluster keeps running)\n", l.RPS, shown, age(dur))
	t := table{header: []string{"  TIME", "REQ/S", "OK", "5XX", "FAILED", "P50", "P99", "READY PODS"}}
	l.ID = -1
	c.Loads = append(c.Loads, l)
	defer func() {
		for i, x := range c.Loads {
			if x == l {
				c.Loads = append(c.Loads[:i], c.Loads[i+1:]...)
				break
			}
		}
	}()
	step := math.Max(1, math.Round(dur/10))
	var lastSent, lastOK, last5xx float64
	for elapsed := 0.0; elapsed < dur; {
		chunk := math.Min(step, dur-elapsed)
		w.advance(chunk)
		elapsed += chunk
		sent := l.Sent - lastSent
		ok := l.OK - lastOK
		five := l.Codes["500"] + l.Codes["503"] - last5xx
		failed := sent - ok - five
		lastSent, lastOK, last5xx = l.Sent, l.OK, l.Codes["500"]+l.Codes["503"]
		p50, p99 := 0.0, 0.0
		n := int(math.Min(chunk, float64(len(l.Lat))))
		for i := len(l.Lat) - n; i < len(l.Lat); i++ {
			p50 += l.Lat[i] / float64(max(n, 1))
			p99 = math.Max(p99, l.P99[i])
		}
		t.add("  +"+age(elapsed), strconv.Itoa(int(math.Round(sent/chunk))), strconv.Itoa(int(math.Round(ok))), strconv.Itoa(int(math.Round(five))), strconv.Itoa(int(math.Round(math.Max(failed, 0)))), ms(p50), ms(p99), c.readyBehind(l))
	}
	b.WriteString(t.render(false))
	okPct := 0.0
	if l.Sent > 0 {
		okPct = 100 * l.OK / l.Sent
	}
	fmt.Fprintf(&b, "Total %d requests · %.1f%% ok\n", int(l.Sent), okPct)
	b.WriteString(codeSummary(l))
	if len(l.Pods) > 0 {
		b.WriteString("Requests per pod:\n")
		b.WriteString(podBars(l, "  "))
	}
	if okPct < 99 {
		b.WriteString(diagnose(c, w, l))
	}
	return b.String()
}

func (c *Cluster) readyBehind(l *Load) string {
	u, err := parseRequestURL(l.Target)
	if err != nil {
		return "-"
	}
	o := c.resolveHost(u.Host, l.NS)
	if o == nil || o.Kind != "Service" {
		if ing := c.ingressFor(l.Host, l.Path); ing != nil {
			for _, r := range asList(ing.Spec["rules"]) {
				for _, p := range asList(dig(r, "http", "paths")) {
					o = c.liveService(asString(dig(p, "backend", "service", "name")), ing.NS)
				}
			}
		}
	}
	if o == nil || o.Kind != "Service" {
		return "-"
	}
	all := c.endpointsOf(o, true)
	ready := c.endpointsOf(o, false)
	return fmt.Sprintf("%d/%d", len(ready), len(all))
}

func diagnose(c *Cluster, w *World, l *Load) string {
	var hints []string
	if l.Codes["error"] > 0 {
		hints = append(hints, "connections were refused: check kubectl get endpoints and the Service's targetPort")
	}
	if l.Codes["timeout"] > 0 {
		hints = append(hints, "requests timed out: a NetworkPolicy may block them, or a pod is stuck (liveness probe?)")
	}
	if l.Codes["503"] > 0 {
		hints = append(hints, "503: pods were overloaded or had no ready endpoints; kubectl top pods, scale up or add an HPA")
	}
	if l.Codes["500"] > 0 {
		hints = append(hints, "500: the application returned errors; kubectl logs and kubectl rollout undo if a new version broke it")
	}
	if l.Codes["404"] > 0 {
		hints = append(hints, "404: the path is not served; check the Ingress paths or the request path")
	}
	if len(hints) == 0 {
		return ""
	}
	return "Hints: " + strings.Join(hints, "\n       ") + "\n"
}

// ---- curl and wget from the terminal (outside the cluster)

func (s *Shell) curl(cmd string, args []string, in *stream) (outcome, error) {
	w, err := s.world()
	if err != nil {
		return failure(cmd + ": " + err.Error())
	}
	if w.Cluster == nil {
		target := ""
		for _, a := range args {
			if !strings.HasPrefix(a, "-") {
				target = a
			}
		}
		if u, err := parseRequestURL(target); err == nil && (u.Host == "localhost" || u.Host == "127.0.0.1") {
			_, unitOK := s.unitRequest(w, u.Port, u.Path)
			if _, ok := w.dockerRequest(u.Port, u.Path, ""); ok || unitOK {
				w.Cluster = &Cluster{world: w, Config: defaultConfig()}
				r, err := s.curlWith(w, nil, cmd, args)
				w.Cluster = nil
				return r, err
			}
			return outcome{err: fmt.Sprintf("curl: (7) Failed to connect to localhost port %d after 0 ms: Couldn't connect to server\n", u.Port), status: 7}, nil
		}
		target = ""
		for _, a := range args {
			if !strings.HasPrefix(a, "-") {
				target = a
			}
		}
		u, _ := parseRequestURL(target)
		host := firstNonEmpty(u.Host, target)
		return outcome{err: fmt.Sprintf("curl: (6) Could not resolve host: %s\n(lab: there is no internet here. With a simulated cluster (kind create cluster), curl reaches its Services through port-forward, NodePort, LoadBalancer or Ingress)\n", host), status: 6}, nil
	}
	return s.curlWith(w, nil, cmd, args)
}

func (c *Cluster) curlFrom(w *World, p *Object, cmd string, args []string) outcome {
	sh := &Shell{sim: w}
	o, _ := sh.curlWith(w, p, cmd, args)
	return o
}

func (s *Shell) curlWith(w *World, from *Object, cmd string, args []string) (outcome, error) {
	c := w.Cluster
	var target, host, writeOut, outFile, method string
	maxTime := 0.0
	silent, include, head, failFlag, verbose, quietWget, showError := false, false, false, false, false, false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		if strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Contains(a, "S") {
			showError = true
		}
		switch {
		case a == "-s" || a == "--silent" || a == "-sS" || a == "-Ss":
			silent = true
		case a == "--show-error":
			showError = true
		case a == "-i" || a == "--include":
			include = true
		case a == "-I" || a == "--head":
			head = true
		case a == "-f" || a == "--fail" || a == "-fsSL" || a == "-sSf" || a == "-fs" || a == "-sf":
			failFlag, silent = true, silent || a != "-f"
		case a == "-v" || a == "--verbose":
			verbose = true
		case a == "-L" || a == "--location" || a == "-k" || a == "--insecure" || a == "-S" || a == "--show-error" || a == "-sL":
			if a == "-sL" {
				silent = true
			}
		case a == "-H" || a == "--header":
			h := next()
			if k, v, ok := strings.Cut(h, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "host") {
				host = strings.TrimSpace(v)
			}
		case a == "-w" || a == "--write-out":
			writeOut = next()
		case a == "-o" || a == "--output":
			outFile = next()
		case a == "-X" || a == "--request":
			method = next()
		case a == "-m" || a == "--max-time" || a == "--connect-timeout":
			maxTime = asFloat(next())
		case a == "-d" || a == "--data" || a == "-T" || a == "--retry":
			next()
		case a == "-q" || a == "-qO-" || a == "-O-" || a == "-O" || a == "--spider" || a == "-qO":
			quietWget = true
			if a == "-O" || a == "-qO" {
				next()
			}
		case strings.HasPrefix(a, "-"):
			// tolerate other flags
		default:
			target = a
		}
	}
	_ = method
	if target == "" {
		return outcome{err: cmd + ": no URL specified\n", status: 2}, nil
	}
	var r response
	if u, err := parseRequestURL(target); from == nil && err == nil && (u.Host == "localhost" || u.Host == "127.0.0.1") {
		if ur, ok := s.unitRequest(w, u.Port, u.Path); ok {
			if dr, dok := w.dockerRequest(u.Port, u.Path, host); dok {
				ur = dr
			}
			r = ur
		} else {
			r = c.request(w, from, target, host)
		}
	} else {
		r = c.request(w, from, target, host)
	}
	if cmd == "wget" {
		if r.Err != "" {
			msg := strings.SplitN(r.Err, "\n", 2)[0]
			return outcome{err: "wget: " + strings.ToLower(msg) + "\n", status: 1}, nil
		}
		if r.Code >= 400 {
			return outcome{err: fmt.Sprintf("wget: server returned error: HTTP/1.1 %d %s\n", r.Code, statusText(r.Code)), status: 1}, nil
		}
		if !quietWget {
			return outcome{out: r.Body + "\n", err: "Connecting to " + target + "\nsaving to 'index.html'\n"}, nil
		}
		return outcome{out: r.Body + "\n"}, nil
	}
	if r.Err != "" && r.Exit == 28 && maxTime > 0 {
		ms := int(maxTime * 1000)
		r.Err = fmt.Sprintf("Connection timed out after %d milliseconds", ms+1) + strings.TrimPrefix(r.Err, strings.SplitN(r.Err, "\n", 2)[0])
	}
	if r.Err != "" {
		errText := ""
		if !silent || showError {
			lines := strings.SplitN(r.Err, "\n", 2)
			errText = fmt.Sprintf("curl: (%d) %s\n", r.Exit, lines[0])
			if len(lines) > 1 && (from == nil || verbose) {
				errText += lines[1] + "\n"
			}
		}
		out := ""
		if writeOut != "" {
			out = expandWriteOut(writeOut, 0, r.Latency)
		}
		return outcome{out: out, err: errText, status: r.Exit}, nil
	}
	var b strings.Builder
	headers := fmt.Sprintf("HTTP/1.1 %d %s\nContent-Type: text/plain; charset=utf-8\nContent-Length: %d\nDate: Sun, 30 Nov 2026 12:00:00 GMT\n\n", r.Code, statusText(r.Code), len(r.Body))
	if r.Pod != nil && verbose {
		b.WriteString("*   Trying " + firstNonEmpty(r.Pod.Pod.IP, "") + "...\n* Connected\n> GET / HTTP/1.1\n")
	}
	if include || head {
		b.WriteString(headers)
	}
	body := r.Body
	if body != "" && !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	if failFlag && r.Code >= 400 {
		return outcome{err: fmt.Sprintf("curl: (22) The requested URL returned error: %d\n", r.Code), status: 22}, nil
	}
	if !head {
		if outFile != "" && outFile != "/dev/null" {
			p, err := s.resolve(outFile)
			if err != nil {
				return outcome{err: "curl: (23) Failure writing output to destination\n", status: 23}, nil
			}
			if err := s.store(p, body); err != nil {
				return outcome{err: "curl: (23) Failure writing output to destination: " + err.Error() + "\n", status: 23}, nil
			}
		} else if outFile == "" {
			b.WriteString(body)
		}
	}
	if writeOut != "" {
		b.WriteString(expandWriteOut(writeOut, r.Code, r.Latency))
	}
	return outcome{out: b.String()}, nil
}

func expandWriteOut(format string, code int, latency float64) string {
	format = strings.ReplaceAll(format, "\\n", "\n")
	return strings.NewReplacer("%{http_code}", fmt.Sprintf("%03d", code), "%{response_code}", fmt.Sprintf("%03d", code), "%{time_total}", fmt.Sprintf("%.6f", latency/1000)).Replace(format)
}

func statusText(code int) string {
	switch code {
	case 200:
		return "OK"
	case 404:
		return "Not Found"
	case 500:
		return "Internal Server Error"
	case 503:
		return "Service Unavailable"
	}
	return ""
}

// sorted helper used by status output
func sortedLoads(ls []*Load) []*Load {
	out := append([]*Load(nil), ls...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
