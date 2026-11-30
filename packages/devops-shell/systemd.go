package main

// systemd as data: units from .service files under /lab (and the go-api
// example the DevOps course uses), their state, a journal, and the
// processes ps, kill and lsof show. curl reaches a running unit's port.
import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Unit struct {
	Name    string   `json:"name"`
	Active  string   `json:"active"` // active, inactive, failed, activating
	Sub     string   `json:"sub"`    // running, dead, failed
	Enabled bool     `json:"enabled,omitempty"`
	PID     int      `json:"pid,omitempty"`
	Since   float64  `json:"since"`
	Result  string   `json:"result,omitempty"`
	Journal []string `json:"journal,omitempty"`
}

type Systemd struct {
	Units  map[string]*Unit `json:"units"`
	NextPID int             `json:"nextPID"`
}

const demoUnit = `[Unit]
Description=Go API
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=go-api
ExecStart=/usr/local/bin/go-api -config /etc/go-api/config.json
Environment=ADDR=:8080
Restart=on-failure
RestartSec=2s
TimeoutStopSec=20s

[Install]
WantedBy=multi-user.target
`

func (w *World) systemd() *Systemd {
	if w.Systemd == nil {
		w.Systemd = &Systemd{}
	}
	if w.Systemd.Units == nil {
		w.Systemd.Units = map[string]*Unit{}
	}
	if w.Systemd.NextPID == 0 {
		w.Systemd.NextPID = 1180
	}
	return w.Systemd
}

// unitFile finds a unit's text: a file named NAME anywhere under /lab, or
// the course's go-api example.
func (s *Shell) unitFile(name string) (string, string, bool) {
	if !strings.Contains(name, ".") {
		name += ".service"
	}
	var paths []string
	for p := range s.state.Files {
		if strings.HasSuffix(p, "/"+name) {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	if len(paths) > 0 {
		return s.state.Files[paths[0]], paths[0], true
	}
	if name == "go-api.service" {
		return demoUnit, "/etc/systemd/system/go-api.service", true
	}
	return "", "", false
}

func unitDirective(text, key string) string {
	for _, line := range strings.Split(text, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && k == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func unitPort(text string) int {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Environment=") {
			for _, kv := range strings.Fields(strings.TrimPrefix(line, "Environment=")) {
				k, v, _ := strings.Cut(strings.Trim(kv, `"`), "=")
				if k == "PORT" {
					return asInt(v, 0)
				}
				if k == "ADDR" || k == "LISTEN_ADDR" {
					return asInt(v[strings.LastIndex(v, ":")+1:], 0)
				}
			}
		}
		if strings.HasPrefix(line, "ExecStart=") {
			fields := strings.Fields(line)
			for i, f := range fields {
				if (f == "-addr" || f == "--addr" || f == "-port" || f == "--port") && i+1 < len(fields) {
					return asInt(fields[i+1][strings.LastIndex(fields[i+1], ":")+1:], 0)
				}
			}
		}
	}
	return 8080
}

func (w *World) journalTime(t float64) string {
	return time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC).Add(time.Duration(t * float64(time.Second))).Format("Jan 02 15:04:05")
}

func (w *World) jlog(u *Unit, source, msg string) {
	u.Journal = append(u.Journal, w.journalTime(w.Clock)+" lab "+source+": "+msg)
	if len(u.Journal) > 60 {
		u.Journal = u.Journal[len(u.Journal)-60:]
	}
}

func (s *Shell) startUnit(w *World, name string) (*Unit, error) {
	text, _, ok := s.unitFile(name)
	if !ok {
		return nil, fmt.Errorf("Failed to start %s: Unit %s not found.", name, name)
	}
	sd := w.systemd()
	u := sd.Units[name]
	if u == nil {
		u = &Unit{Name: name}
		sd.Units[name] = u
	}
	if u.Active == "active" {
		return u, nil
	}
	desc := unitDirective(text, "Description")
	exec := strings.Fields(unitDirective(text, "ExecStart"))
	w.jlog(u, "systemd[1]", "Starting "+name+" - "+desc+"...")
	bin := ""
	if len(exec) > 0 {
		bin = strings.TrimPrefix(exec[0], "-")
	}
	binOK := bin == "/usr/local/bin/go-api" || (strings.HasPrefix(bin, "/lab/") && s.state.Files[bin] != "") || bin == "/bin/sleep" || bin == "/usr/bin/sleep"
	if !binOK {
		u.Active, u.Sub, u.Result, u.PID = "failed", "failed", "exit-code", 0
		u.Since = w.Clock
		sd.NextPID++
		w.jlog(u, fmt.Sprintf("(%s)[%d]", strings.TrimSuffix(name, ".service"), sd.NextPID), fmt.Sprintf("%s: Unable to locate executable '%s': No such file or directory", name, bin))
		w.jlog(u, "systemd[1]", fmt.Sprintf("%s: Main process exited, code=exited, status=203/EXEC", name))
		w.jlog(u, "systemd[1]", fmt.Sprintf("%s: Failed with result 'exit-code'.", name))
		w.jlog(u, "systemd[1]", "Failed to start "+name+" - "+desc+".")
		return u, fmt.Errorf("Job for %s failed because the control process exited with error code.\nSee \"systemctl status %s\" and \"journalctl -xeu %s\" for details.", name, name, name)
	}
	sd.NextPID++
	u.Active, u.Sub, u.Result, u.PID, u.Since = "active", "running", "", sd.NextPID, w.Clock
	w.jlog(u, "systemd[1]", "Started "+name+" - "+desc+".")
	short := strings.TrimSuffix(name, ".service")
	if strings.Contains(bin, "sleep") {
		return u, nil
	}
	w.jlog(u, fmt.Sprintf("%s[%d]", short, u.PID), fmt.Sprintf(`{"time":"2026-11-30T12:00:00Z","level":"INFO","msg":"listening","addr":":%d"}`, unitPort(text)))
	return u, nil
}

func (s *Shell) stopUnit(w *World, u *Unit, signal string) {
	if u.Active != "active" {
		return
	}
	_, _, _ = s.unitFile(u.Name)
	short := strings.TrimSuffix(u.Name, ".service")
	w.jlog(u, "systemd[1]", "Stopping "+u.Name+"...")
	w.jlog(u, fmt.Sprintf("%s[%d]", short, u.PID), `{"level":"INFO","msg":"shutting down","signal":"`+strings.ToLower(signal)+`"}`)
	w.jlog(u, fmt.Sprintf("%s[%d]", short, u.PID), `{"level":"INFO","msg":"server stopped","drained":true}`)
	w.jlog(u, "systemd[1]", u.Name+": Deactivated successfully.")
	w.jlog(u, "systemd[1]", "Stopped "+u.Name+".")
	u.Active, u.Sub, u.PID, u.Since = "inactive", "dead", 0, w.Clock
}

func (s *Shell) systemctl(cmd string, args []string, in *stream) (outcome, error) {
	w, err := s.world()
	if err != nil {
		return failure("systemctl: " + err.Error())
	}
	sd := w.systemd()
	var flags = map[string]string{}
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-p" || a == "--property":
			if i+1 < len(args) {
				flags["p"] += "," + args[i+1]
				i++
			}
		case strings.HasPrefix(a, "--property="):
			flags["p"] += "," + strings.TrimPrefix(a, "--property=")
		case strings.HasPrefix(a, "-"):
			k, v, ok := strings.Cut(strings.TrimLeft(a, "-"), "=")
			if !ok {
				v = "true"
			}
			flags[k] = v
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) == 0 {
		pos = []string{"list-units"}
	}
	verb, names := pos[0], pos[1:]
	norm := func(n string) string {
		if !strings.Contains(n, ".") {
			return n + ".service"
		}
		return n
	}
	switch verb {
	case "daemon-reload":
		return outcome{}, nil
	case "list-units", "list-unit-files":
		t := table{header: []string{"  UNIT", "LOAD", "ACTIVE", "SUB", "DESCRIPTION"}}
		for _, name := range sortedKeys(sd.Units) {
			u := sd.Units[name]
			text, _, _ := s.unitFile(name)
			t.add("  "+name, "loaded", u.Active, u.Sub, unitDirective(text, "Description"))
		}
		return outcome{out: t.render(false) + fmt.Sprintf("\n%d loaded units listed.\n", len(t.rows))}, nil
	}
	if len(names) == 0 {
		return failure("Too few arguments.")
	}
	var b strings.Builder
	status := 0
	for _, raw := range names {
		name := norm(raw)
		text, path, ok := s.unitFile(name)
		u := sd.Units[name]
		switch verb {
		case "start", "restart", "reload", "try-restart":
			if !ok {
				return outcome{err: "Failed to " + verb + " " + name + ": Unit " + name + " not found.\n", status: 5}, nil
			}
			if verb != "start" && u != nil {
				s.stopUnit(w, u, "TERM")
			}
			if _, err := s.startUnit(w, name); err != nil {
				return outcome{err: err.Error() + "\n", status: 1}, nil
			}
		case "stop":
			if u != nil {
				s.stopUnit(w, u, "TERM")
			}
		case "enable", "disable":
			if !ok {
				return outcome{err: "Failed to " + verb + " unit: Unit file " + name + " does not exist.\n", status: 1}, nil
			}
			if u == nil {
				u = &Unit{Name: name, Active: "inactive", Sub: "dead"}
				sd.Units[name] = u
			}
			u.Enabled = verb == "enable"
			if verb == "enable" {
				b.WriteString("Created symlink /etc/systemd/system/multi-user.target.wants/" + name + " → " + path + ".\n")
				if flags["now"] == "true" {
					if _, err := s.startUnit(w, name); err != nil {
						return outcome{out: b.String(), err: err.Error() + "\n", status: 1}, nil
					}
				}
			} else {
				b.WriteString("Removed \"/etc/systemd/system/multi-user.target.wants/" + name + "\".\n")
			}
		case "is-active":
			state := "inactive"
			if u != nil {
				state = u.Active
			}
			b.WriteString(state + "\n")
			if state != "active" {
				status = 3
			}
		case "is-enabled":
			if u != nil && u.Enabled {
				b.WriteString("enabled\n")
			} else {
				b.WriteString("disabled\n")
				status = 1
			}
		case "cat":
			if !ok {
				return outcome{err: "No files found for " + name + ".\n", status: 1}, nil
			}
			b.WriteString("# " + path + "\n" + text)
		case "show":
			if u == nil {
				u = &Unit{Name: name, Active: "inactive", Sub: "dead"}
			}
			props := map[string]string{"MainPID": strconv.Itoa(u.PID), "ActiveState": u.Active, "SubState": u.Sub, "Result": firstNonEmpty(u.Result, "success"),
				"Id": name, "Description": unitDirective(text, "Description"), "ExecMainStatus": "0", "NRestarts": "0", "LoadState": map[bool]string{true: "loaded", false: "not-found"}[ok],
				"UnitFileState": map[bool]string{true: "enabled", false: "disabled"}[u.Enabled], "Restart": firstNonEmpty(unitDirective(text, "Restart"), "no"), "User": unitDirective(text, "User")}
			want := strings.Split(strings.TrimPrefix(flags["p"], ","), ",")
			if flags["p"] == "" {
				want = sortedKeys(props)
			}
			for _, k := range want {
				if flags["value"] == "true" {
					b.WriteString(props[k] + "\n")
				} else {
					b.WriteString(k + "=" + props[k] + "\n")
				}
			}
		case "status":
			if !ok {
				return outcome{err: "Unit " + name + " could not be found.\n", status: 4}, nil
			}
			if u == nil {
				u = &Unit{Name: name, Active: "inactive", Sub: "dead"}
			}
			dot := "●"
			active := u.Active + " (" + u.Sub + ")"
			if u.Active == "active" {
				active += " since " + time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC).Add(time.Duration(u.Since)*time.Second).Format("Mon 2006-01-02 15:04:05 UTC") + "; " + age(w.Clock-u.Since) + " ago"
			} else if u.Active == "failed" {
				active = "failed (Result: " + u.Result + ")"
			}
			enabled := "disabled"
			if u.Enabled {
				enabled = "enabled"
			}
			fmt.Fprintf(&b, "%s %s - %s\n     Loaded: loaded (%s; %s; preset: enabled)\n     Active: %s\n", dot, name, unitDirective(text, "Description"), path, enabled, active)
			if u.PID > 0 {
				short := strings.TrimSuffix(name, ".service")
				fmt.Fprintf(&b, "   Main PID: %d (%s)\n      Tasks: 9 (limit: 4596)\n     Memory: 8.4M (peak: 9.1M)\n        CPU: 41ms\n     CGroup: /system.slice/%s\n             └─%d %s\n", u.PID, short, name, u.PID, unitDirective(text, "ExecStart"))
			}
			b.WriteString("\n")
			lines := u.Journal
			if len(lines) > 10 {
				lines = lines[len(lines)-10:]
			}
			for _, l := range lines {
				b.WriteString(l + "\n")
			}
			if u.Active != "active" {
				status = 3
			}
		default:
			return failure("Unknown command verb '" + verb + "'.")
		}
	}
	return outcome{out: b.String(), status: status}, nil
}

func (s *Shell) journalctl(cmd string, args []string, in *stream) (outcome, error) {
	w, err := s.world()
	if err != nil {
		return failure("journalctl: " + err.Error())
	}
	sd := w.systemd()
	var units []string
	n := -1
	follow := false
	since := -1.0
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch {
		case a == "-u" || a == "--unit":
			units = append(units, next())
		case strings.HasPrefix(a, "--unit="):
			units = append(units, strings.TrimPrefix(a, "--unit="))
		case a == "-n" || a == "--lines":
			n = asInt(next(), 10)
		case strings.HasPrefix(a, "-n"):
			n = asInt(a[2:], 10)
		case a == "-f" || a == "--follow":
			follow = true
		case a == "--since":
			v := next()
			if strings.HasSuffix(v, "ago") {
				f := strings.Fields(v)
				if len(f) >= 2 {
					mult := 60.0
					if strings.HasPrefix(f[1], "hour") {
						mult = 3600
					} else if strings.HasPrefix(f[1], "sec") {
						mult = 1
					}
					since = w.Clock - float64(asInt(f[0], 10))*mult
				}
			}
		case a == "-xeu" || a == "-xe" || a == "-eu":
			if strings.HasSuffix(a, "u") {
				units = append(units, next())
			}
		}
	}
	var lines []string
	for _, name := range units {
		if !strings.Contains(name, ".") {
			name += ".service"
		}
		if u := sd.Units[name]; u != nil {
			lines = append(lines, u.Journal...)
		}
	}
	if len(units) == 0 {
		for _, name := range sortedKeys(sd.Units) {
			lines = append(lines, sd.Units[name].Journal...)
		}
	}
	if since >= 0 {
		var kept []string
		for _, l := range lines {
			if t, err := time.Parse("Jan 02 15:04:05", l[:15]); err == nil {
				secs := float64(t.Hour()*3600+t.Minute()*60+t.Second()) - 12*3600
				if secs >= since {
					kept = append(kept, l)
				}
			}
		}
		lines = kept
	}
	if n >= 0 && len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	if len(lines) == 0 {
		return outcome{out: "-- No entries --\n"}, nil
	}
	out := strings.Join(lines, "\n") + "\n"
	errText := ""
	if follow {
		errText = "(lab: -f prints the journal so far; it does not keep following)\n"
	}
	return outcome{out: out, err: errText}, nil
}

// ---- processes

func (s *Shell) psCmd(cmd string, args []string, in *stream) (outcome, error) {
	w, err := s.world()
	if err != nil {
		return failure("ps: " + err.Error())
	}
	sd := w.systemd()
	pid := -1
	format := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-p":
			if i+1 < len(args) {
				pid = asInt(args[i+1], -1)
				i++
			}
		case "-o":
			if i+1 < len(args) {
				format = args[i+1]
				i++
			}
		}
	}
	type proc struct {
		pid           int
		etime, args   string
	}
	procs := []proc{{1, "01:00:00", "/sbin/init"}, {42, age(w.Clock), "-bash"}}
	for _, name := range sortedKeys(sd.Units) {
		u := sd.Units[name]
		if u.Active == "active" && u.PID > 0 {
			text, _, _ := s.unitFile(name)
			e := int(w.Clock - u.Since)
			procs = append(procs, proc{u.PID, fmt.Sprintf("%02d:%02d", e/60, e%60), unitDirective(text, "ExecStart")})
		}
	}
	var b strings.Builder
	status := 1
	if format != "" {
		cols := strings.Split(format, ",")
		var header []string
		for _, c := range cols {
			header = append(header, strings.ToUpper(c))
		}
		b.WriteString(strings.Join(header, " ") + "\n")
	} else {
		b.WriteString("    PID TTY          TIME CMD\n")
	}
	for _, p := range procs {
		if pid >= 0 && p.pid != pid {
			continue
		}
		status = 0
		if format != "" {
			var cells []string
			for _, c := range strings.Split(format, ",") {
				switch c {
				case "pid":
					cells = append(cells, fmt.Sprintf("%7d", p.pid))
				case "etime":
					cells = append(cells, fmt.Sprintf("%11s", p.etime))
				case "args", "cmd", "command":
					cells = append(cells, p.args)
				case "comm":
					cells = append(cells, strings.Fields(p.args)[0])
				}
			}
			b.WriteString(strings.Join(cells, " ") + "\n")
		} else {
			fmt.Fprintf(&b, "%7d ?        00:00:00 %s\n", p.pid, strings.Fields(p.args)[0])
		}
	}
	if pid < 0 {
		status = 0
	}
	return outcome{out: b.String(), status: status}, nil
}

func (s *Shell) killCmd(cmd string, args []string, in *stream) (outcome, error) {
	w, err := s.world()
	if err != nil {
		return failure("kill: " + err.Error())
	}
	signal := "TERM"
	var pids []string
	for _, a := range args {
		switch {
		case a == "-0":
			signal = "0"
		case strings.HasPrefix(a, "-"):
			signal = strings.TrimPrefix(strings.TrimPrefix(a, "-"), "SIG")
			if signal == "9" {
				signal = "KILL"
			} else if signal == "15" {
				signal = "TERM"
			}
		default:
			pids = append(pids, a)
		}
	}
	if len(pids) == 0 {
		return failure("kill: usage: kill [-s sigspec | -signum] pid")
	}
	sd := w.systemd()
	for _, p := range pids {
		pid := asInt(p, -1)
		var target *Unit
		for _, u := range sd.Units {
			if u.PID == pid && u.Active == "active" {
				target = u
			}
		}
		if pid == 1 || pid == 42 {
			if signal == "0" {
				continue
			}
			return outcome{err: "kill: (" + p + ") - Operation not permitted\n", status: 1}, nil
		}
		if target == nil {
			return outcome{err: "kill: (" + p + ") - No such process\n", status: 1}, nil
		}
		if signal == "0" {
			continue
		}
		text, _, _ := s.unitFile(target.Name)
		if signal == "KILL" {
			short := strings.TrimSuffix(target.Name, ".service")
			w.jlog(target, "systemd[1]", target.Name+": Main process exited, code=killed, status=9/KILL")
			target.Active, target.Sub, target.Result, target.PID = "failed", "failed", "signal", 0
			_ = short
		} else {
			s.stopUnit(w, target, signal)
		}
		if r := unitDirective(text, "Restart"); r == "always" || (r == "on-failure" && signal == "KILL") {
			w.jlog(target, "systemd[1]", target.Name+": Scheduled restart job, restart counter is at 1.")
			target.Active = ""
			_, _ = s.startUnit(w, target.Name)
		}
	}
	return outcome{}, nil
}

func (s *Shell) lsofCmd(cmd string, args []string, in *stream) (outcome, error) {
	w, err := s.world()
	if err != nil {
		return failure("lsof: " + err.Error())
	}
	port := 0
	for _, a := range args {
		if strings.HasPrefix(a, "-iTCP:") {
			port = asInt(strings.TrimPrefix(a, "-iTCP:"), 0)
		} else if strings.HasPrefix(a, "-i:") {
			port = asInt(strings.TrimPrefix(a, "-i:"), 0)
		}
	}
	var b strings.Builder
	for _, name := range sortedKeys(w.systemd().Units) {
		u := w.systemd().Units[name]
		if u.Active != "active" {
			continue
		}
		text, _, _ := s.unitFile(name)
		p := unitPort(text)
		if port != 0 && p != port {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("COMMAND   PID   USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME\n")
		}
		fmt.Fprintf(&b, "%-9s %-5d %-6s 3u  IPv6 0x%x      0t0  TCP *:%d (LISTEN)\n", truncate(strings.TrimSuffix(name, ".service"), 9), u.PID, firstNonEmpty(unitDirective(text, "User"), "root"), 0x6a3f1c2b+u.PID, p)
	}
	if w.Docker != nil {
		for _, c := range w.Docker.Containers {
			if st, _, _ := w.containerState(c); st != "running" {
				continue
			}
			for _, dp := range c.Ports {
				if port != 0 && dp.Host != port {
					continue
				}
				if b.Len() == 0 {
					b.WriteString("COMMAND   PID   USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME\n")
				}
				fmt.Fprintf(&b, "%-9s %-5d %-6s 3u  IPv4 0x%x      0t0  TCP *:%d (LISTEN)\n", "docker-pr", 2000+dp.Host%1000, "root", 0x5b2e1d00+dp.Host, dp.Host)
			}
		}
	}
	if b.Len() == 0 {
		return outcome{status: 1}, nil
	}
	return outcome{out: b.String()}, nil
}

// unitRequest answers curl http://localhost:PORT from a running unit.
func (s *Shell) unitRequest(w *World, port int, path string) (response, bool) {
	if w.Systemd == nil {
		return response{}, false
	}
	for _, name := range sortedKeys(w.Systemd.Units) {
		u := w.Systemd.Units[name]
		text, _, _ := s.unitFile(name)
		if unitPort(text) != port {
			continue
		}
		if u.Active != "active" {
			return response{Err: fmt.Sprintf("Failed to connect to localhost port %d after 0 ms: Couldn't connect to server\n(lab: %s is %s; systemctl status %s)", port, name, u.Active, name), Exit: 7}, true
		}
		body := "hello from " + strings.TrimSuffix(name, ".service")
		switch path {
		case "/healthz", "/readyz", "/health":
			body = "ok"
		}
		w.jlog(u, fmt.Sprintf("%s[%d]", strings.TrimSuffix(name, ".service"), u.PID), fmt.Sprintf(`{"level":"INFO","msg":"request","method":"GET","path":"%s","status":200}`, path))
		return response{Code: 200, Body: body, Latency: 1}, true
	}
	return response{}, false
}
