package main

// docker compose over the simulated engine: a compose.yaml's services become
// containers named PROJECT-SERVICE-1 on a PROJECT_default network. Variables
// interpolate from the shell and the project's .env file, depends_on waits
// for the conditions it names, and healthchecks are run like the engine's.
import (
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
)

type composeService struct {
	name       string
	image      string
	build      string // context directory, absolute
	dockerfile string
	buildArgs  map[string]string
	target     string
	ports      []string
	env        map[string]string
	depends    map[string]string // service -> condition
	volumes    []string
	command    []string
	entrypoint []string
	health     *DHealth
	networks   []string
	restart    string
	container  string // container_name
	workdir    string
	user       string
	labels     map[string]string
	hash       string
}

// composeProject is a parsed compose file.
type composeProject struct {
	name     string
	file     string
	dir      string
	doc      map[string]any
	services []composeService
	networks map[string]string // compose name -> engine name
	external map[string]bool
	volumes  map[string]string // compose name -> engine name
	warnings []string
}

func (s *Shell) composeFile(file string) (map[string]any, string, string, error) {
	candidates := []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"}
	if file != "" {
		candidates = []string{file}
	}
	for _, name := range candidates {
		p, err := s.resolve(name)
		if err != nil {
			continue
		}
		if data, ok := s.state.Files[p]; ok {
			docs, err := parseYAMLDocuments(data)
			if err != nil {
				return nil, "", "", fmt.Errorf("yaml: %v", err)
			}
			if len(docs) == 0 || asMap(docs[0]) == nil {
				return nil, "", "", fmt.Errorf("empty compose file")
			}
			return asMap(docs[0]), path.Dir(p), p, nil
		}
	}
	if file != "" {
		return nil, "", "", fmt.Errorf("open %s: no such file or directory", file)
	}
	return nil, "", "", fmt.Errorf("no configuration file provided: not found")
}

// composeInterpolate replaces ${VAR}, ${VAR:-default}, ${VAR-default},
// ${VAR:?error}, ${VAR?error}, $VAR and $$ in every string of the file.
func composeInterpolate(v any, vars map[string]string, warn map[string]bool) (any, error) {
	switch x := v.(type) {
	case string:
		return composeExpand(x, vars, warn)
	case map[string]any:
		out := map[string]any{}
		for k, val := range x {
			e, err := composeInterpolate(val, vars, warn)
			if err != nil {
				return nil, err
			}
			out[k] = e
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			e, err := composeInterpolate(val, vars, warn)
			if err != nil {
				return nil, err
			}
			out[i] = e
		}
		return out, nil
	}
	return v, nil
}

func composeExpand(text string, vars map[string]string, warn map[string]bool) (string, error) {
	var b strings.Builder
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if ch != '$' || i+1 >= len(text) {
			b.WriteByte(ch)
			continue
		}
		if text[i+1] == '$' {
			b.WriteByte('$')
			i++
			continue
		}
		var name, op, word string
		if text[i+1] == '{' {
			end := strings.IndexByte(text[i:], '}')
			if end < 0 {
				return "", fmt.Errorf("invalid interpolation format for %q: missing closing brace", text)
			}
			expr := text[i+2 : i+end]
			i += end
			name = expr
			for _, sep := range []string{":-", ":?", ":+", "-", "?", "+"} {
				if k := strings.Index(expr, sep); k > 0 {
					name, op, word = expr[:k], sep, expr[k+len(sep):]
					break
				}
			}
		} else {
			j := i + 1
			for j < len(text) && (text[j] == '_' || text[j] >= 'a' && text[j] <= 'z' || text[j] >= 'A' && text[j] <= 'Z' || j > i+1 && text[j] >= '0' && text[j] <= '9') {
				j++
			}
			if j == i+1 {
				b.WriteByte(ch)
				continue
			}
			name = text[i+1 : j]
			i = j - 1
		}
		val, set := vars[name]
		switch op {
		case ":-":
			if val == "" {
				val, _ = composeExpand(word, vars, warn)
			}
		case "-":
			if !set {
				val, _ = composeExpand(word, vars, warn)
			}
		case ":?", "?":
			if !set || op == ":?" && val == "" {
				msg := word
				if msg == "" {
					msg = "required variable " + name + " is missing a value"
				}
				return "", fmt.Errorf("required variable %s is missing a value: %s", name, msg)
			}
		case ":+", "+":
			if set && (op == "+" || val != "") {
				val, _ = composeExpand(word, vars, warn)
			} else {
				val = ""
			}
		default:
			if !set && warn != nil {
				warn[name] = true
			}
		}
		b.WriteString(val)
	}
	return b.String(), nil
}

// composeLoad reads and interpolates the compose file and its services.
func (s *Shell) composeLoad(file, project, envFile string) (*composeProject, error) {
	doc, dir, filePath, err := s.composeFile(file)
	if err != nil {
		return nil, err
	}
	vars := map[string]string{}
	envPath := path.Join(dir, ".env")
	if envFile != "" {
		if envPath, err = s.resolve(envFile); err != nil {
			return nil, err
		}
	}
	if data, ok := s.state.Files[envPath]; ok {
		vars = dockerEnvFile(data)
	} else if envFile != "" {
		return nil, fmt.Errorf("couldn't find env file: %s", envPath)
	}
	for k, v := range s.state.Vars {
		vars[k] = v
	}
	warn := map[string]bool{}
	expanded, err := composeInterpolate(doc, vars, warn)
	if err != nil {
		return nil, err
	}
	p := &composeProject{doc: asMap(expanded), dir: dir, file: filePath, networks: map[string]string{}, volumes: map[string]string{}, external: map[string]bool{}}
	for _, name := range sortedKeys(warn) {
		p.warnings = append(p.warnings, fmt.Sprintf("WARN[0000] The %q variable is not set. Defaulting to a blank string.", name))
	}
	p.name = project
	if p.name == "" {
		p.name = firstNonEmpty(asString(p.doc["name"]), vars["COMPOSE_PROJECT_NAME"], path.Base(dir))
		if p.name == "lab" || p.name == "." || p.name == "/" {
			p.name = "lab"
		}
	}
	p.name = strings.ToLower(p.name)
	for name, def := range asMap(p.doc["networks"]) {
		m := asMap(def)
		if ext, _ := m["external"].(bool); ext || asString(m["external"]) == "true" {
			p.networks[name] = firstNonEmpty(asString(m["name"]), name)
			p.external[name] = true
			continue
		}
		p.networks[name] = firstNonEmpty(asString(m["name"]), p.name+"_"+name)
	}
	if _, ok := p.networks["default"]; !ok {
		p.networks["default"] = p.name + "_default"
	}
	for name, def := range asMap(p.doc["volumes"]) {
		m := asMap(def)
		if ext, _ := m["external"].(bool); ext {
			p.volumes[name] = firstNonEmpty(asString(m["name"]), name)
			continue
		}
		p.volumes[name] = firstNonEmpty(asString(m["name"]), p.name+"_"+name)
	}
	if p.services, err = s.composeServices(p); err != nil {
		return nil, err
	}
	return p, nil
}

func composeList(v any) []string {
	switch x := v.(type) {
	case string:
		f, err := syntaxFields(x)
		if err != nil {
			return strings.Fields(x)
		}
		return f
	case []any:
		var out []string
		for _, e := range x {
			out = append(out, asString(e))
		}
		return out
	}
	return nil
}

func (s *Shell) composeServices(p *composeProject) ([]composeService, error) {
	svcs := asMap(p.doc["services"])
	if len(svcs) == 0 {
		return nil, fmt.Errorf("services must be a mapping")
	}
	var out []composeService
	for _, name := range sortedKeys(svcs) {
		m := asMap(svcs[name])
		if m == nil {
			return nil, fmt.Errorf("services.%s must be a mapping", name)
		}
		cs := composeService{name: name, image: asString(m["image"]), env: map[string]string{}, depends: map[string]string{}, buildArgs: map[string]string{}, labels: map[string]string{}}
		cs.container, cs.restart, cs.workdir, cs.user = asString(m["container_name"]), asString(m["restart"]), asString(m["working_dir"]), asString(m["user"])
		switch b := m["build"].(type) {
		case string:
			cs.build = path.Join(p.dir, b)
		case map[string]any:
			cs.build = path.Join(p.dir, firstNonEmpty(asString(b["context"]), "."))
			cs.dockerfile, cs.target = asString(b["dockerfile"]), asString(b["target"])
			switch a := b["args"].(type) {
			case map[string]any:
				for k, v := range a {
					cs.buildArgs[k] = asString(v)
				}
			case []any:
				for _, kv := range a {
					k, v, _ := strings.Cut(asString(kv), "=")
					cs.buildArgs[k] = v
				}
			}
		}
		if strings.HasPrefix(asString(m["build"]), "/") {
			cs.build = asString(m["build"])
		}
		if cs.image == "" && cs.build == "" {
			return nil, fmt.Errorf("service %q has neither an image nor a build context specified: invalid compose project", name)
		}
		for _, pt := range asList(m["ports"]) {
			if pm := asMap(pt); pm != nil {
				spec := asString(pm["target"])
				if pub := asString(pm["published"]); pub != "" {
					spec = pub + ":" + spec
					if ip := asString(pm["host_ip"]); ip != "" {
						spec = ip + ":" + spec
					}
				}
				cs.ports = append(cs.ports, spec)
				continue
			}
			cs.ports = append(cs.ports, asString(pt))
		}
		// env_file first; environment wins
		var envFiles []any
		switch e := m["env_file"].(type) {
		case string:
			envFiles = []any{e}
		case []any:
			envFiles = e
		}
		for _, ef := range envFiles {
			file, required := asString(ef), true
			if em := asMap(ef); em != nil {
				file = asString(em["path"])
				if r, ok := em["required"].(bool); ok {
					required = r
				}
			}
			full := path.Join(p.dir, file)
			if strings.HasPrefix(file, "/") {
				full = file
			}
			data, ok := s.state.Files[full]
			if !ok {
				if required {
					return nil, fmt.Errorf("env file %s not found: stat %s: no such file or directory", full, full)
				}
				continue
			}
			for k, v := range dockerEnvFile(data) {
				cs.env[k] = v
			}
		}
		switch e := m["environment"].(type) {
		case map[string]any:
			for k, v := range e {
				if v == nil {
					if sv, ok := s.state.Vars[k]; ok {
						cs.env[k] = sv
					}
					continue
				}
				cs.env[k] = asString(v)
			}
		case []any:
			for _, kv := range e {
				k, v, ok := strings.Cut(asString(kv), "=")
				if !ok {
					if sv, set := s.state.Vars[k]; set {
						cs.env[k] = sv
					}
					continue
				}
				cs.env[k] = v
			}
		}
		switch d := m["depends_on"].(type) {
		case []any:
			for _, x := range d {
				cs.depends[asString(x)] = "service_started"
			}
		case map[string]any:
			for k, v := range d {
				cs.depends[k] = firstNonEmpty(asString(asMap(v)["condition"]), "service_started")
			}
		}
		for _, v := range asList(m["volumes"]) {
			if vm := asMap(v); vm != nil {
				spec := asString(vm["source"]) + ":" + asString(vm["target"])
				if ro, _ := vm["read_only"].(bool); ro {
					spec += ":ro"
				}
				if asString(vm["source"]) == "" {
					spec = asString(vm["target"])
				}
				cs.volumes = append(cs.volumes, spec)
				continue
			}
			cs.volumes = append(cs.volumes, asString(v))
		}
		cs.command = composeList(m["command"])
		cs.entrypoint = composeList(m["entrypoint"])
		if hc := asMap(m["healthcheck"]); hc != nil {
			h := &DHealth{}
			if dis, _ := hc["disable"].(bool); dis {
				h.Test = []string{"NONE"}
			} else {
				switch t := hc["test"].(type) {
				case string:
					h.Test = []string{"CMD-SHELL", t}
				case []any:
					for _, x := range t {
						h.Test = append(h.Test, asString(x))
					}
				}
				if len(h.Test) == 0 {
					return nil, fmt.Errorf("services.%s.healthcheck: test is required", name)
				}
				if h.Test[0] != "CMD" && h.Test[0] != "CMD-SHELL" && h.Test[0] != "NONE" {
					return nil, fmt.Errorf("services.%s.healthcheck.test must start with CMD, CMD-SHELL or NONE", name)
				}
			}
			h.Interval, _ = parseDuration(asString(hc["interval"]))
			h.Timeout, _ = parseDuration(asString(hc["timeout"]))
			h.Start, _ = parseDuration(asString(hc["start_period"]))
			h.Retries = asInt(hc["retries"], 0)
			cs.health = h
		}
		switch n := m["networks"].(type) {
		case []any:
			for _, x := range n {
				cs.networks = append(cs.networks, asString(x))
			}
		case map[string]any:
			cs.networks = sortedKeys(n)
		}
		if len(cs.networks) == 0 {
			cs.networks = []string{"default"}
		}
		for _, n := range cs.networks {
			if _, ok := p.networks[n]; !ok {
				return nil, fmt.Errorf("service %q refers to undefined network %s: invalid compose project", name, n)
			}
		}
		switch l := m["labels"].(type) {
		case map[string]any:
			for k, v := range l {
				cs.labels[k] = asString(v)
			}
		case []any:
			for _, kv := range l {
				k, v, _ := strings.Cut(asString(kv), "=")
				cs.labels[k] = v
			}
		}
		cs.hash = hashOf("svc", marshalYAML(m))[:16]
		out = append(out, cs)
	}
	names := map[string]bool{}
	for _, cs := range out {
		names[cs.name] = true
	}
	for _, cs := range out {
		for d := range cs.depends {
			if !names[d] {
				return nil, fmt.Errorf("service %q depends on undefined service %q: invalid compose project", cs.name, d)
			}
		}
	}
	return composeOrder(out)
}

// composeOrder puts dependencies before the services that need them.
func composeOrder(svcs []composeService) ([]composeService, error) {
	byName := map[string]composeService{}
	for _, s := range svcs {
		byName[s.name] = s
	}
	var out []composeService
	state := map[string]int{} // 1 visiting, 2 done
	var visit func(name string, trail []string) error
	visit = func(name string, trail []string) error {
		switch state[name] {
		case 2:
			return nil
		case 1:
			return fmt.Errorf("dependency cycle detected: %s", strings.Join(append(trail, name), " -> "))
		}
		state[name] = 1
		for _, d := range sortedKeys(byName[name].depends) {
			if err := visit(d, append(trail, name)); err != nil {
				return err
			}
		}
		state[name] = 2
		out = append(out, byName[name])
		return nil
	}
	for _, s := range svcs {
		if err := visit(s.name, nil); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (p *composeProject) containerName(svc composeService) string {
	return firstNonEmpty(svc.container, p.name+"-"+svc.name+"-1")
}

func (p *composeProject) imageName(svc composeService) string {
	return firstNonEmpty(svc.image, p.name+"-"+svc.name)
}

func (p *composeProject) service(name string) *composeService {
	for i := range p.services {
		if p.services[i].name == name {
			return &p.services[i]
		}
	}
	return nil
}

// composeProgress prints compose's progress block: "[+] Running n/n" and
// one ✔ line per resource, names aligned.
type composeProgress struct {
	lines [][2]string
}

// add records a resource's status; a later status for the same resource
// replaces the earlier one, as compose updates its lines in place.
func (cp *composeProgress) add(what, status string) {
	for i := range cp.lines {
		if cp.lines[i][0] == what {
			cp.lines[i][1] = status
			return
		}
	}
	cp.lines = append(cp.lines, [2]string{what, status})
}

func (cp *composeProgress) String() string {
	if len(cp.lines) == 0 {
		return ""
	}
	width := 0
	for _, l := range cp.lines {
		width = max(width, len(l[0]))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[+] Running %d/%d\n", len(cp.lines), len(cp.lines))
	for i, l := range cp.lines {
		mark := "✔"
		if strings.HasPrefix(l[1], "Error") || l[1] == "Unhealthy" {
			mark = "✘"
		}
		fmt.Fprintf(&b, " %s %-*s  %-9s %4.1fs\n", mark, width, l[0], l[1], 0.1+float64(i)*0.2)
	}
	return b.String()
}

func (s *Shell) dockerCompose(w *World, args []string) (outcome, error) {
	d := w.docker()
	project, file, envFile := "", "", ""
	var rest []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case (a == "-p" || a == "--project-name") && i+1 < len(args):
			project = args[i+1]
			i++
		case (a == "-f" || a == "--file") && i+1 < len(args):
			file = args[i+1]
			i++
		case a == "--env-file" && i+1 < len(args):
			envFile = args[i+1]
			i++
		case (a == "--project-directory" || a == "--profile" || a == "--progress" || a == "--ansi") && i+1 < len(args):
			i++
		case strings.HasPrefix(a, "--project-name="):
			project = strings.TrimPrefix(a, "--project-name=")
		case strings.HasPrefix(a, "--file="):
			file = strings.TrimPrefix(a, "--file=")
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) == 0 {
		return failure("Usage:  docker compose [OPTIONS] COMMAND\n\nCommands: build config down exec images logs ls ps pull restart run start stop up version")
	}
	sub, subArgs := rest[0], rest[1:]
	switch sub {
	case "version":
		return outcome{out: "Docker Compose version v2.36.0\n"}, nil
	case "ls":
		return s.composeLs(w)
	}
	p, err := s.composeLoad(file, project, envFile)
	if err != nil {
		return failure(err.Error())
	}
	warnings := ""
	if len(p.warnings) > 0 {
		warnings = strings.Join(p.warnings, "\n") + "\n"
	}
	flags, pos := dockerFlags(subArgs, []string{"tail", "n", "e", "env", "u", "user", "w", "workdir", "format", "timeout", "t", "rmi", "index", "since", "scale"})
	if contains([]string{"up", "create", "ps", "logs", "build", "pull", "stop", "start", "restart", "kill", "pause", "unpause", "rm", "images"}, sub) {
		for _, name := range pos {
			if p.service(name) == nil {
				return failure("no such service: " + name)
			}
		}
	}
	selected := func(svc composeService) bool { return len(pos) == 0 || contains(pos, svc.name) }
	var o outcome
	switch sub {
	case "config":
		o, err = s.composeConfig(p, flags)
	case "up", "create":
		o, err = s.composeUp(w, p, sub, flags, pos)
	case "ps":
		o, err = s.composePs(w, p, flags, pos)
	case "logs":
		o, err = s.composeLogs(w, p, flags, pos)
	case "exec":
		o, err = s.composeExec(w, p, subArgs)
	case "run":
		o, err = s.composeRun(w, p, subArgs)
	case "build":
		var b strings.Builder
		for _, svc := range p.services {
			if svc.build == "" || !selected(svc) {
				continue
			}
			r, _ := s.composeBuild(w, p, svc)
			if r.status != 0 {
				return outcome{out: b.String(), err: r.err, status: r.status}, nil
			}
			b.WriteString(r.out)
			fmt.Fprintf(&b, " ✔ Service %s  Built\n", svc.name)
		}
		o = outcome{out: b.String()}
	case "pull":
		var cp composeProgress
		for _, svc := range p.services {
			if !selected(svc) || svc.image == "" {
				continue
			}
			if !s.pullable(w, svc.image) && d.image(svc.image) == nil {
				if svc.build != "" {
					cp.add(svc.name, "Skipped - No image to be pulled")
					continue
				}
				return outcome{err: cp.String() + "Error response from daemon: " + lookupImage(svc.image, nil, nil, 0).PullError + "\n", status: 18}, nil
			}
			s.pullImage(w, svc.image)
			cp.add(svc.name, "Pulled")
		}
		o = outcome{err: cp.String()}
	case "stop", "start", "restart", "kill", "pause", "unpause":
		var cp composeProgress
		order := p.services
		if sub == "stop" || sub == "kill" {
			order = composeReverse(p.services)
		}
		for _, svc := range order {
			c := d.container(p.containerName(svc))
			if c == nil || c.Project != p.name || !selected(svc) {
				continue
			}
			if _, err := s.dockerLifecycle(w, map[string]string{"restart": "restart", "start": "start", "stop": "stop", "kill": "kill", "pause": "pause", "unpause": "unpause"}[sub], []string{c.Name}); err != nil {
				return outcome{}, err
			}
			cp.add("Container "+c.Name, map[string]string{"stop": "Stopped", "kill": "Killed", "start": "Started", "restart": "Started", "pause": "Paused", "unpause": "Unpaused"}[sub])
		}
		o = outcome{err: cp.String()}
	case "down", "rm":
		o, err = s.composeDown(w, p, sub, flags)
	case "images":
		var rows [][]string
		for _, svc := range p.services {
			c := d.container(p.containerName(svc))
			if c == nil || c.Project != p.name {
				continue
			}
			ref := normalizeRef(c.Image)
			i := strings.LastIndex(ref, ":")
			id := ""
			size := ""
			if img := d.image(ref); img != nil {
				id, size = shortID(img.ID), dockerSize(img.SizeMB)
			}
			rows = append(rows, []string{c.Name, ref[:i], ref[i+1:], id, size})
		}
		o = outcome{out: dockerTableText([]string{"CONTAINER", "REPOSITORY", "TAG", "IMAGE ID", "SIZE"}, rows)}
	case "port":
		if len(pos) < 2 {
			return failure("Usage:  docker compose port [OPTIONS] SERVICE PRIVATE_PORT")
		}
		c := d.container(p.containerName(*p.service(pos[0])))
		if c != nil {
			for _, pt := range c.Ports {
				if strconv.Itoa(pt.Container) == strings.TrimSuffix(pos[1], "/tcp") {
					return outcome{out: fmt.Sprintf("%s:%d\n", firstNonEmpty(pt.HostIP, "0.0.0.0"), pt.Host)}, nil
				}
			}
		}
		return failure("no port " + pos[1] + " for container " + p.name + "-" + pos[0] + "-1")
	default:
		return failure("unknown docker command: \"compose " + sub + "\"")
	}
	o.err = warnings + o.err
	return o, err
}

func composeReverse(svcs []composeService) []composeService {
	out := make([]composeService, len(svcs))
	for i, s := range svcs {
		out[len(svcs)-1-i] = s
	}
	return out
}

func (s *Shell) composeBuild(w *World, p *composeProject, svc composeService) (outcome, error) {
	args := []string{"-t", p.imageName(svc)}
	if svc.dockerfile != "" {
		args = append(args, "-f", path.Join(svc.build, svc.dockerfile))
	}
	for _, k := range sortedKeys(svc.buildArgs) {
		args = append(args, "--build-arg", k+"="+svc.buildArgs[k])
	}
	if svc.target != "" {
		args = append(args, "--target", svc.target)
	}
	return s.dockerBuild(w, append(args, svc.build), nil)
}

// composeUp creates the networks and volumes, then starts each service
// after the services it depends on meet their conditions.
func (s *Shell) composeUp(w *World, p *composeProject, sub string, flags map[string]string, only []string) (outcome, error) {
	d := w.docker()
	var cp composeProgress
	fail := func(msg string, status int) (outcome, error) {
		return outcome{err: cp.String() + msg, status: status}, nil
	}
	for _, name := range sortedKeys(p.networks) {
		engine := p.networks[name]
		used := false
		for _, svc := range p.services {
			used = used || contains(svc.networks, name)
		}
		if !used {
			continue
		}
		if p.external[name] {
			if !contains(d.Networks, engine) {
				return fail("network "+engine+" declared as external, but could not be found\n", 1)
			}
			continue
		}
		if !contains(d.Networks, engine) {
			d.Networks = append(d.Networks, engine)
			cp.add("Network "+engine, "Created")
		}
	}
	for _, name := range sortedKeys(p.volumes) {
		if engine := p.volumes[name]; !contains(d.Volumes, engine) {
			d.Volumes = append(d.Volumes, engine)
			cp.add("Volume \""+engine+"\"", "Created")
		}
	}
	// a service named on the command line brings its dependencies along
	want := map[string]bool{}
	var need func(string)
	need = func(name string) {
		if want[name] {
			return
		}
		want[name] = true
		if svc := p.service(name); svc != nil && flags["no-deps"] != "true" {
			for dep := range svc.depends {
				need(dep)
			}
		}
	}
	for _, svc := range p.services {
		if len(only) == 0 || contains(only, svc.name) {
			need(svc.name)
		}
	}
	var started []*DContainer
	var builds strings.Builder
	for _, svc := range p.services {
		if !want[svc.name] {
			continue
		}
		name := p.containerName(svc)
		image := p.imageName(svc)
		if svc.build != "" && (d.image(image) == nil || flags["build"] == "true") && flags["no-build"] != "true" {
			r, _ := s.composeBuild(w, p, svc)
			if r.status != 0 {
				return fail(r.err, r.status)
			}
			builds.WriteString(r.out)
			cp.add("Service "+svc.name, "Built")
		}
		old := d.container(name)
		reuse := old != nil && old.Project == p.name && old.Labels["com.docker.compose.config-hash"] == svc.hash && flags["force-recreate"] != "true"
		if reuse {
			if st, _, _ := w.containerState(old); st == "running" {
				cp.add("Container "+name, "Running")
				started = append(started, old)
				continue
			}
		}
		for _, dep := range sortedKeys(svc.depends) {
			if msg := s.composeWait(w, p, dep, svc.depends[dep], &cp); msg != "" {
				return fail(msg, 1)
			}
		}
		if reuse {
			old.Started, old.Stopped, old.Ran = w.Clock, 0, true
			cp.add("Container "+name, "Started")
			started = append(started, old)
			continue
		}
		status := "Started"
		if old != nil {
			if old.Project != p.name {
				return fail(fmt.Sprintf("Error response from daemon: Conflict. The container name \"/%s\" is already in use by container \"%s\". You have to remove (or rename) that container to be able to reuse that name.\n", name, old.ID), 1)
			}
			d.removeContainer(old)
			status = "Recreated"
		}
		args := []string{"-d", "--name", name, "--network", p.networks[svc.networks[0]]}
		for _, k := range sortedKeys(svc.env) {
			args = append(args, "-e", k+"="+svc.env[k])
		}
		for _, pt := range svc.ports {
			args = append(args, "-p", pt)
		}
		for _, v := range svc.volumes {
			src, dst, ok := strings.Cut(v, ":")
			switch {
			case !ok:
			case strings.HasPrefix(src, ".") || strings.HasPrefix(src, "~"):
				v = path.Join(p.dir, src) + ":" + dst
			case !strings.HasPrefix(src, "/"):
				engine, declared := p.volumes[src]
				if !declared {
					return fail(fmt.Sprintf("service %q refers to undefined volume %s: invalid compose project\n", svc.name, src), 15)
				}
				v = engine + ":" + dst
			}
			args = append(args, "-v", v)
		}
		if svc.restart != "" {
			args = append(args, "--restart", svc.restart)
		}
		if svc.workdir != "" {
			args = append(args, "-w", svc.workdir)
		}
		if svc.user != "" {
			args = append(args, "-u", svc.user)
		}
		if len(svc.entrypoint) > 0 {
			args = append(args, "--entrypoint", strings.Join(svc.entrypoint, " "))
		}
		args = append(args, image)
		args = append(args, svc.command...)
		r, _ := s.dockerRun(w, args, p.name, svc.name, nil)
		if r.status != 0 {
			return fail(strings.TrimPrefix(r.err, "docker: "), r.status)
		}
		c := d.container(name)
		if c == nil {
			return fail("container "+name+" could not be created\n", 1)
		}
		if svc.health != nil {
			c.Health = svc.health
		}
		for _, n := range svc.networks[1:] {
			c.Nets = append(c.Nets, p.networks[n])
		}
		if c.Labels == nil {
			c.Labels = map[string]string{}
		}
		for k, v := range svc.labels {
			c.Labels[k] = v
		}
		c.Labels["com.docker.compose.config-hash"] = svc.hash
		c.Labels["com.docker.compose.project.config_files"] = p.file
		cp.add("Container "+name, status)
		started = append(started, c)
	}
	if flags["wait"] == "true" {
		for _, c := range started {
			if msg := s.composeWait(w, p, c.Service, "service_healthy_if_any", &cp); msg != "" {
				return fail(msg, 1)
			}
		}
	}
	w.advance(1)
	out := builds.String()
	if sub == "create" {
		for i := range cp.lines {
			if cp.lines[i][1] == "Started" {
				cp.lines[i][1] = "Created"
			}
		}
		for _, c := range started {
			c.Ran = false
		}
		return outcome{out: out, err: cp.String()}, nil
	}
	if flags["d"] != "true" && flags["detach"] != "true" && flags["wait"] != "true" {
		var names []string
		for _, c := range started {
			names = append(names, strings.TrimPrefix(c.Name, p.name+"-"))
		}
		// attached: progress, then the logs, in the order a terminal shows them
		logs, _ := s.composeLogs(w, p, map[string]string{}, nil)
		return outcome{out: out + cp.String() + "Attaching to " + strings.Join(names, ", ") + "\n" + logs.out, err: "(lab: attached logs are printed once; the project keeps running. docker compose logs shows more, docker compose down stops it.)\n"}, nil
	}
	return outcome{out: out, err: cp.String()}, nil
}

// composeWait lets virtual time pass until a dependency meets its
// condition. It returns the error compose prints when it never does.
func (s *Shell) composeWait(w *World, p *composeProject, dep, condition string, cp *composeProgress) string {
	svc := p.service(dep)
	if svc == nil {
		return ""
	}
	c := w.docker().container(p.containerName(*svc))
	if c == nil {
		return ""
	}
	switch condition {
	case "service_healthy", "service_healthy_if_any":
		if w.dockerHealthOf(c) == nil {
			if condition == "service_healthy_if_any" {
				return ""
			}
			return "dependency failed to start: container " + c.Name + " has no healthcheck configured\n"
		}
		for i := 0; i < 600; i++ {
			switch health, _, _ := s.dockerHealth(w, c); health {
			case "healthy":
				cp.add("Container "+c.Name, "Healthy")
				return ""
			case "unhealthy":
				cp.add("Container "+c.Name, "Error")
				return "dependency failed to start: container " + c.Name + " is unhealthy\n"
			}
			w.advance(1)
		}
		return "dependency failed to start: container " + c.Name + " is still starting\n"
	case "service_completed_successfully":
		for i := 0; i < 600; i++ {
			if st, code, _ := w.containerState(c); st == "exited" {
				if code != 0 {
					return fmt.Sprintf("service %q didn't complete successfully: exit %d\n", dep, code)
				}
				cp.add("Container "+c.Name, "Exited")
				return ""
			}
			w.advance(1)
		}
		return fmt.Sprintf("service %q is still running; it never completed\n", dep)
	}
	return ""
}

func (s *Shell) composeContainers(w *World, p *composeProject) []*DContainer {
	var out []*DContainer
	for _, svc := range p.services {
		if c := w.docker().container(p.containerName(svc)); c != nil && c.Project == p.name {
			out = append(out, c)
		}
	}
	return out
}

func (s *Shell) composePs(w *World, p *composeProject, flags map[string]string, only []string) (outcome, error) {
	if flags["services"] == "true" {
		var names []string
		for _, svc := range p.services {
			if c := w.docker().container(p.containerName(svc)); c != nil {
				if st, _, _ := w.containerState(c); st == "running" || flags["a"] == "true" || flags["all"] == "true" {
					names = append(names, svc.name)
				}
			}
		}
		sort.Strings(names)
		if len(names) == 0 {
			return outcome{}, nil
		}
		return outcome{out: strings.Join(names, "\n") + "\n"}, nil
	}
	var rows []map[string]any
	cs := s.composeContainers(w, p)
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].Name < cs[j].Name })
	for _, c := range cs {
		st, _, _ := w.containerState(c)
		if st != "running" && st != "restarting" && st != "paused" && flags["a"] != "true" && flags["all"] != "true" {
			continue
		}
		if len(only) > 0 && !contains(only, c.Service) {
			continue
		}
		row := s.dockerPsRow(w, c, false)
		row["Name"], row["Service"], row["Project"] = c.Name, c.Service, c.Project
		rows = append(rows, row)
	}
	if flags["q"] == "true" || flags["quiet"] == "true" {
		var b strings.Builder
		for _, r := range rows {
			b.WriteString(r["ID"].(string) + "\n")
		}
		return outcome{out: b.String()}, nil
	}
	return dockerRender(firstNonEmpty(flags["format"], "table {{.Name}}\t{{.Image}}\t{{.Command}}\t{{.Service}}\t{{.RunningFor}}\t{{.Status}}\t{{.Ports}}"), rows, nil)
}

func (s *Shell) composeLogs(w *World, p *composeProject, flags map[string]string, only []string) (outcome, error) {
	var b strings.Builder
	cs := s.composeContainers(w, p)
	width := 0
	for _, c := range cs {
		width = max(width, len(strings.TrimPrefix(c.Name, p.name+"-")))
	}
	for _, c := range cs {
		if len(only) > 0 && !contains(only, c.Service) {
			continue
		}
		lines := w.containerLogs(c)
		if t := firstNonEmpty(flags["tail"], flags["n"]); t != "" && t != "all" {
			if n := asInt(t, 0); len(lines) > n {
				lines = lines[len(lines)-n:]
			}
		}
		label := strings.TrimPrefix(c.Name, p.name+"-")
		for i, l := range lines {
			if flags["t"] == "true" || flags["timestamps"] == "true" {
				l = dockerTime(c.Started+float64(i)*0.001) + " " + l
			}
			if flags["no-log-prefix"] == "true" {
				fmt.Fprintf(&b, "%s\n", l)
				continue
			}
			fmt.Fprintf(&b, "%-*s| %s\n", width+2, label, l)
		}
	}
	note := ""
	if flags["f"] == "true" || flags["follow"] == "true" {
		note = "(lab: --follow prints what is logged so far and returns; run it again for more)\n"
	}
	return outcome{out: b.String(), err: note}, nil
}

// composeExec runs a command in a service's container: exec [-T] [-it]
// [-e K=V] [-u USER] [-w DIR] SERVICE COMMAND...
func (s *Shell) composeExec(w *World, p *composeProject, args []string) (outcome, error) {
	var opts []string
	i := 0
	for ; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			break
		}
		switch a {
		case "-T", "--no-TTY", "-d", "--detach", "--privileged":
		case "-e", "--env", "-u", "--user", "-w", "--workdir":
			if i+1 < len(args) {
				opts = append(opts, a, args[i+1])
				i++
			}
		case "--index":
			i++
		default:
			if strings.Contains(a, "i") {
				opts = append(opts, "-i")
			}
		}
	}
	if len(args)-i < 2 {
		return failure("Usage:  docker compose exec [OPTIONS] SERVICE COMMAND [ARGS...]")
	}
	svc := p.service(args[i])
	if svc == nil {
		return failure("service \"" + args[i] + "\" is not running")
	}
	c := w.docker().container(p.containerName(*svc))
	if c == nil {
		return failure("service \"" + args[i] + "\" is not running")
	}
	if st, _, _ := w.containerState(c); st != "running" {
		return failure("service \"" + args[i] + "\" is not running")
	}
	return s.dockerExec(w, append(append(opts, c.Name), args[i+1:]...), text(""))
}

// composeRun starts a one-off container for a service: run [--rm] SERVICE CMD.
func (s *Shell) composeRun(w *World, p *composeProject, args []string) (outcome, error) {
	rm := false
	var extra []string
	i := 0
	for ; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			break
		}
		switch a {
		case "--rm":
			rm = true
		case "-e", "--env", "-u", "--user", "-w", "--workdir", "--entrypoint", "-p", "--publish":
			if i+1 < len(args) {
				extra = append(extra, a, args[i+1])
				i++
			}
		}
	}
	if i >= len(args) {
		return failure("Usage:  docker compose run [OPTIONS] SERVICE [COMMAND] [ARGS...]")
	}
	svc := p.service(args[i])
	if svc == nil {
		return failure("no such service: " + args[i])
	}
	var cp composeProgress
	for dep, cond := range svc.depends {
		if c := w.docker().container(p.containerName(*p.service(dep))); c == nil {
			r, err := s.composeUp(w, p, "up", map[string]string{"d": "true"}, []string{dep})
			if r.status != 0 || err != nil {
				return r, err
			}
		}
		if msg := s.composeWait(w, p, dep, cond, &cp); msg != "" {
			return outcome{err: msg, status: 1}, nil
		}
	}
	image := p.imageName(*svc)
	if svc.build != "" && w.docker().image(image) == nil {
		if r, _ := s.composeBuild(w, p, *svc); r.status != 0 {
			return r, nil
		}
	}
	name := p.name + "-" + svc.name + "-run-" + shortID(hashOf("run", svc.name, strconv.Itoa(w.docker().Serial)))
	runArgs := []string{"--name", name, "--network", p.networks[svc.networks[0]]}
	if rm {
		runArgs = append(runArgs, "--rm")
	}
	for _, k := range sortedKeys(svc.env) {
		runArgs = append(runArgs, "-e", k+"="+svc.env[k])
	}
	runArgs = append(append(runArgs, extra...), image)
	cmd := args[i+1:]
	if len(cmd) == 0 {
		cmd = svc.command
	}
	r, err := s.dockerRun(w, append(runArgs, cmd...), p.name, svc.name, nil)
	r.err = cp.String() + r.err
	return r, err
}

func (s *Shell) composeDown(w *World, p *composeProject, sub string, flags map[string]string) (outcome, error) {
	d := w.docker()
	var cp composeProgress
	for _, svc := range composeReverse(p.services) {
		c := d.container(p.containerName(svc))
		if c == nil || c.Project != p.name {
			continue
		}
		if sub == "rm" {
			if st, _, _ := w.containerState(c); st == "running" && flags["s"] != "true" && flags["stop"] != "true" {
				continue
			}
		}
		d.removeContainer(c)
		cp.add("Container "+c.Name, "Removed")
	}
	// one-off containers from compose run
	var kept []*DContainer
	for _, c := range d.Containers {
		if c.Project == p.name && strings.Contains(c.Name, "-run-") && sub == "down" {
			cp.add("Container "+c.Name, "Removed")
			continue
		}
		kept = append(kept, c)
	}
	d.Containers = kept
	if sub == "rm" {
		return outcome{err: cp.String()}, nil
	}
	for _, name := range sortedKeys(p.networks) {
		engine := p.networks[name]
		if p.external[name] || !contains(d.Networks, engine) {
			continue
		}
		inUse := false
		for _, c := range d.Containers {
			if contains(w.containerNetworks(c), engine) {
				inUse = true
			}
		}
		if !inUse {
			d.Networks = dockerRemove(d.Networks, engine)
			cp.add("Network "+engine, "Removed")
		}
	}
	if flags["v"] == "true" || flags["volumes"] == "true" {
		for _, name := range sortedKeys(p.volumes) {
			engine := p.volumes[name]
			if contains(d.Volumes, engine) && len(d.volumeUsers(engine)) == 0 {
				d.Volumes = dockerRemove(d.Volumes, engine)
				delete(d.VolFiles, engine)
				cp.add("Volume "+engine, "Removed")
			}
		}
	}
	if rmi := flags["rmi"]; rmi == "all" || rmi == "local" {
		for _, svc := range p.services {
			if rmi == "local" && svc.image != "" {
				continue
			}
			image := p.imageName(svc)
			if img := d.image(image); img != nil {
				if r, _ := s.dockerRmi(w, []string{image}); r.status == 0 {
					cp.add("Image "+normalizeRef(image), "Removed")
				}
			}
		}
	}
	return outcome{err: cp.String()}, nil
}

func (s *Shell) composeLs(w *World) (outcome, error) {
	type proj struct {
		running, total int
		file           string
	}
	projects := map[string]*proj{}
	for _, c := range w.docker().Containers {
		if c.Project == "" {
			continue
		}
		pr := projects[c.Project]
		if pr == nil {
			pr = &proj{file: c.Labels["com.docker.compose.project.config_files"]}
			projects[c.Project] = pr
		}
		pr.total++
		if st, _, _ := w.containerState(c); st == "running" {
			pr.running++
		}
	}
	var rows [][]string
	for _, name := range sortedKeys(projects) {
		pr := projects[name]
		status := fmt.Sprintf("running(%d)", pr.running)
		if pr.running < pr.total {
			status += fmt.Sprintf(", exited(%d)", pr.total-pr.running)
		}
		if pr.running == 0 {
			status = fmt.Sprintf("exited(%d)", pr.total)
		}
		rows = append(rows, []string{name, status, pr.file})
	}
	return outcome{out: dockerTableText([]string{"NAME", "STATUS", "CONFIG FILES"}, rows)}, nil
}

// ---- config

// composeKV keeps keys in the order compose prints them.
type composeKV struct {
	k string
	v any
}
type composeMap []composeKV

func (s *Shell) composeConfig(p *composeProject, flags map[string]string) (outcome, error) {
	if flags["services"] == "true" {
		var names []string
		for _, svc := range p.services {
			names = append(names, svc.name)
		}
		return outcome{out: strings.Join(names, "\n") + "\n"}, nil
	}
	if flags["volumes"] == "true" {
		return outcome{out: strings.Join(sortedKeys(p.volumes), "\n") + map[bool]string{true: "\n", false: ""}[len(p.volumes) > 0]}, nil
	}
	if flags["quiet"] == "true" || flags["q"] == "true" {
		return outcome{}, nil
	}
	services := composeMap{}
	names := make([]string, 0, len(p.services))
	for _, svc := range p.services {
		names = append(names, svc.name)
	}
	sort.Strings(names)
	usedNets := map[string]bool{}
	for _, name := range names {
		svc := *p.service(name)
		out := composeMap{}
		if svc.build != "" {
			b := composeMap{{"context", svc.build}, {"dockerfile", firstNonEmpty(svc.dockerfile, "Dockerfile")}}
			if len(svc.buildArgs) > 0 {
				b = append(b, composeKV{"args", toAnyMap(svc.buildArgs)})
			}
			if svc.target != "" {
				b = append(b, composeKV{"target", svc.target})
			}
			out = append(out, composeKV{"build", b})
		}
		if len(svc.command) > 0 {
			out = append(out, composeKV{"command", anyList(svc.command)})
		}
		if svc.container != "" {
			out = append(out, composeKV{"container_name", svc.container})
		}
		if len(svc.depends) > 0 {
			deps := composeMap{}
			for _, d := range sortedKeys(svc.depends) {
				deps = append(deps, composeKV{d, composeMap{{"condition", svc.depends[d]}, {"required", true}}})
			}
			out = append(out, composeKV{"depends_on", deps})
		}
		if len(svc.entrypoint) > 0 {
			out = append(out, composeKV{"entrypoint", anyList(svc.entrypoint)})
		}
		if len(svc.env) > 0 {
			out = append(out, composeKV{"environment", toAnyMap(svc.env)})
		}
		if h := svc.health; h != nil {
			hc := composeMap{{"test", anyList(h.Test)}}
			if h.Timeout > 0 {
				hc = append(hc, composeKV{"timeout", composeDuration(h.Timeout)})
			}
			if h.Interval > 0 {
				hc = append(hc, composeKV{"interval", composeDuration(h.Interval)})
			}
			if h.Retries > 0 {
				hc = append(hc, composeKV{"retries", h.Retries})
			}
			if h.Start > 0 {
				hc = append(hc, composeKV{"start_period", composeDuration(h.Start)})
			}
			out = append(out, composeKV{"healthcheck", hc})
		}
		if svc.image != "" {
			out = append(out, composeKV{"image", svc.image})
		}
		nets := composeMap{}
		for _, n := range svc.networks {
			nets = append(nets, composeKV{n, nil})
			usedNets[n] = true
		}
		out = append(out, composeKV{"networks", nets})
		if len(svc.ports) > 0 {
			var ports []any
			for _, pt := range svc.ports {
				parts := strings.Split(strings.TrimSuffix(pt, "/tcp"), ":")
				entry := composeMap{{"mode", "ingress"}}
				switch len(parts) {
				case 1:
					entry = append(entry, composeKV{"target", asInt(parts[0], 0)})
				case 2:
					entry = append(entry, composeKV{"target", asInt(parts[1], 0)}, composeKV{"published", parts[0]})
				default:
					entry = append(entry, composeKV{"host_ip", parts[0]}, composeKV{"target", asInt(parts[2], 0)}, composeKV{"published", parts[1]})
				}
				ports = append(ports, append(entry, composeKV{"protocol", "tcp"}))
			}
			out = append(out, composeKV{"ports", ports})
		}
		if svc.restart != "" {
			out = append(out, composeKV{"restart", svc.restart})
		}
		if len(svc.volumes) > 0 {
			var vols []any
			for _, v := range svc.volumes {
				src, dst, _ := strings.Cut(v, ":")
				typ := "volume"
				if strings.HasPrefix(src, ".") || strings.HasPrefix(src, "/") {
					typ = "bind"
					src = path.Join(p.dir, src)
				}
				ro := strings.HasSuffix(dst, ":ro")
				entry := composeMap{{"type", typ}, {"source", src}, {"target", strings.TrimSuffix(dst, ":ro")}}
				if ro {
					entry = append(entry, composeKV{"read_only", true})
				}
				if typ == "volume" {
					entry = append(entry, composeKV{"volume", composeMap{}})
				} else {
					entry = append(entry, composeKV{"bind", composeMap{}})
				}
				vols = append(vols, entry)
			}
			out = append(out, composeKV{"volumes", vols})
		}
		if svc.workdir != "" {
			out = append(out, composeKV{"working_dir", svc.workdir})
		}
		services = append(services, composeKV{name, out})
	}
	top := composeMap{{"name", p.name}, {"services", services}}
	nets := composeMap{}
	for _, n := range sortedKeys(p.networks) {
		if !usedNets[n] && n == "default" {
			continue
		}
		entry := composeMap{{"name", p.networks[n]}}
		if p.external[n] {
			entry = append(entry, composeKV{"external", true})
		}
		nets = append(nets, composeKV{n, entry})
	}
	top = append(top, composeKV{"networks", nets})
	if len(p.volumes) > 0 {
		vols := composeMap{}
		for _, v := range sortedKeys(p.volumes) {
			vols = append(vols, composeKV{v, composeMap{{"name", p.volumes[v]}}})
		}
		top = append(top, composeKV{"volumes", vols})
	}
	var b strings.Builder
	composeWrite(&b, top, 0)
	return outcome{out: b.String()}, nil
}

func composeDuration(secs float64) string {
	if secs >= 60 && int(secs)%60 == 0 {
		return strconv.Itoa(int(secs)/60) + "m0s"
	}
	return strconv.FormatFloat(secs, 'f', -1, 64) + "s"
}

// composeWrite emits YAML the way compose does: two-space indentation with
// list items indented under their key.
func composeWrite(b *strings.Builder, v any, indent int) {
	pad := strings.Repeat(" ", indent)
	switch x := v.(type) {
	case composeMap:
		for _, kv := range x {
			b.WriteString(pad + yamlKey(kv.k) + ":")
			composeChild(b, kv.v, indent)
		}
	case map[string]any:
		for _, k := range sortedKeys(x) {
			b.WriteString(pad + yamlKey(k) + ":")
			composeChild(b, x[k], indent)
		}
	case []any:
		for _, item := range x {
			b.WriteString(pad + "  - ")
			switch it := item.(type) {
			case composeMap:
				var inner strings.Builder
				composeWrite(&inner, it, indent+4)
				b.WriteString(strings.TrimPrefix(inner.String(), strings.Repeat(" ", indent+4)))
			default:
				b.WriteString(composeScalar(item) + "\n")
			}
		}
	}
}

func composeChild(b *strings.Builder, v any, indent int) {
	switch x := v.(type) {
	case composeMap:
		if len(x) == 0 {
			b.WriteString(" {}\n")
			return
		}
		b.WriteString("\n")
		composeWrite(b, x, indent+2)
	case map[string]any:
		if len(x) == 0 {
			b.WriteString(" {}\n")
			return
		}
		b.WriteString("\n")
		composeWrite(b, x, indent+2)
	case []any:
		if len(x) == 0 {
			b.WriteString(" []\n")
			return
		}
		b.WriteString("\n")
		composeWrite(b, x, indent)
	default:
		b.WriteString(" " + composeScalar(v) + "\n")
	}
}

func composeScalar(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	s := asString(v)
	if s == "" || isNumber(s) || s == "true" || s == "false" || s == "null" || strings.ContainsAny(s[:1], "!&*-?{}[]|>'\"%@`#,: ") || strings.Contains(s, ": ") || strings.Contains(s, " #") || strings.HasSuffix(s, ":") {
		return strconv.Quote(s)
	}
	return s
}
