package main

// docker compose over the simulated engine: a compose.yaml's services become
// containers named PROJECT-SERVICE-1 on a PROJECT_default network.
import (
	"fmt"
	"path"
	"sort"
	"strings"
)

type composeService struct {
	name    string
	image   string
	build   string
	ports   []string
	env     map[string]string
	depends []string
	volumes []string
	command []string
}

func (s *Shell) composeFile(file string) (map[string]any, string, error) {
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
				return nil, "", fmt.Errorf("yaml: %v", err)
			}
			if len(docs) == 0 {
				return nil, "", fmt.Errorf("empty compose file")
			}
			return asMap(docs[0]), path.Dir(p), nil
		}
	}
	return nil, "", fmt.Errorf("no configuration file provided: not found")
}

func composeServices(doc map[string]any) ([]composeService, error) {
	svcs := asMap(doc["services"])
	if len(svcs) == 0 {
		return nil, fmt.Errorf("services must be a mapping")
	}
	var out []composeService
	for _, name := range sortedKeys(svcs) {
		m := asMap(svcs[name])
		cs := composeService{name: name, image: asString(m["image"]), env: map[string]string{}}
		switch b := m["build"].(type) {
		case string:
			cs.build = b
		case map[string]any:
			cs.build = firstNonEmpty(asString(b["context"]), ".")
		}
		if cs.image == "" && cs.build == "" {
			return nil, fmt.Errorf("service %q has neither an image nor a build context specified: invalid compose project", name)
		}
		for _, p := range asList(m["ports"]) {
			cs.ports = append(cs.ports, asString(p))
		}
		switch e := m["environment"].(type) {
		case map[string]any:
			for k, v := range e {
				cs.env[k] = asString(v)
			}
		case []any:
			for _, kv := range e {
				k, v, _ := strings.Cut(asString(kv), "=")
				cs.env[k] = v
			}
		}
		switch d := m["depends_on"].(type) {
		case []any:
			for _, x := range d {
				cs.depends = append(cs.depends, asString(x))
			}
		case map[string]any:
			cs.depends = sortedKeys(d)
		}
		for _, v := range asList(m["volumes"]) {
			cs.volumes = append(cs.volumes, asString(v))
		}
		switch c := m["command"].(type) {
		case string:
			cs.command = strings.Fields(c)
		case []any:
			for _, x := range c {
				cs.command = append(cs.command, asString(x))
			}
		}
		out = append(out, cs)
	}
	// dependencies first
	names := map[string]bool{}
	for _, cs := range out {
		names[cs.name] = true
	}
	for _, cs := range out {
		for _, d := range cs.depends {
			if !names[d] {
				return nil, fmt.Errorf("service %q depends on undefined service %q: invalid compose project", cs.name, d)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return contains(out[j].depends, out[i].name) })
	return out, nil
}

func (s *Shell) dockerCompose(w *World, args []string) (outcome, error) {
	d := w.docker()
	project, file := "", ""
	var rest []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case (a == "-p" || a == "--project-name") && i+1 < len(args):
			project = args[i+1]
			i++
		case (a == "-f" || a == "--file") && i+1 < len(args):
			file = args[i+1]
			i++
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) == 0 {
		return failure("docker compose: up | down | ps | logs | exec | config")
	}
	doc, dir, err := s.composeFile(file)
	if project == "" {
		project = path.Base(s.state.Cwd)
		if project == "lab" || project == "." {
			project = "lab"
		}
		if n := asString(doc["name"]); n != "" {
			project = n
		}
	}
	if err != nil {
		return failure(err.Error())
	}
	services, err := composeServices(doc)
	if err != nil {
		return failure(err.Error())
	}
	sub, subArgs := rest[0], rest[1:]
	flags, pos := splitFlags(subArgs)
	switch sub {
	case "config":
		if flags["quiet"] == "true" || flags["q"] == "true" {
			return outcome{}, nil
		}
		return outcome{out: "name: " + project + "\n" + marshalYAML(doc)}, nil
	case "up":
		var b strings.Builder
		network := project + "_default"
		if !contains(d.Networks, network) {
			d.Networks = append(d.Networks, network)
			fmt.Fprintf(&b, " Network %s  Created\n", network)
		}
		for _, svc := range services {
			name := project + "-" + svc.name + "-1"
			image := svc.image
			if svc.build != "" {
				if image == "" {
					image = project + "-" + svc.name
				}
				if d.image(image) == nil || flags["build"] == "true" {
					ctx := path.Join(strings.TrimPrefix(dir, "/lab"), svc.build)
					ctx = strings.TrimPrefix(ctx, "/")
					if ctx == "" {
						ctx = "."
					}
					ctxPath := "/lab/" + ctx
					if ctx == "." {
						ctxPath = dir
					}
					r, _ := s.dockerBuild(w, []string{"-t", image, ctxPath}, nil)
					if r.status != 0 {
						return outcome{out: b.String(), err: r.err, status: r.status}, nil
					}
					fmt.Fprintf(&b, " Service %s  Built\n", svc.name)
				}
			}
			if old := d.container(name); old != nil {
				d.removeContainer(old)
			}
			args := []string{"-d", "--name", name, "--network", network}
			for k, v := range svc.env {
				args = append(args, "-e", k+"="+v)
			}
			for _, p := range svc.ports {
				args = append(args, "-p", p)
			}
			for _, v := range svc.volumes {
				args = append(args, "-v", v)
				if vol, _, ok := strings.Cut(v, ":"); ok && !strings.HasPrefix(vol, ".") && !strings.HasPrefix(vol, "/") {
					full := project + "_" + vol
					if !contains(d.Volumes, full) {
						d.Volumes = append(d.Volumes, full)
						fmt.Fprintf(&b, " Volume \"%s\"  Created\n", full)
					}
				}
			}
			args = append(args, image)
			args = append(args, svc.command...)
			r, _ := s.dockerRun(w, args, project, svc.name)
			if r.status != 0 {
				return outcome{out: b.String(), err: r.err, status: r.status}, nil
			}
			fmt.Fprintf(&b, " Container %s  Started\n", name)
		}
		w.Clock += 2
		if flags["d"] != "true" && flags["detach"] != "true" {
			b.WriteString("(lab: attached logs are not streamed; the project keeps running. docker compose logs shows them.)\n")
		}
		return outcome{err: b.String()}, nil
	case "ps":
		t := table{header: []string{"NAME", "IMAGE", "COMMAND", "SERVICE", "CREATED", "STATUS", "PORTS"}}
		for _, c := range d.Containers {
			if c.Project != project {
				continue
			}
			status, code, since := w.containerState(c)
			text := "Up " + humanSince(w.Clock-since)
			if status == "exited" {
				text = fmt.Sprintf("Exited (%d) %s ago", code, humanSince(w.Clock-since))
			}
			var ports []string
			for _, p := range c.Ports {
				ports = append(ports, fmt.Sprintf("%s:%d->%d/tcp", firstNonEmpty(p.HostIP, "0.0.0.0"), p.Host, p.Container))
			}
			t.add(c.Name, strings.TrimSuffix(c.Image, ":latest"), "\"…\"", c.Service, humanSince(w.Clock-c.Created)+" ago", text, strings.Join(ports, ", "))
		}
		return outcome{out: t.render(false)}, nil
	case "logs":
		var b strings.Builder
		width := 0
		for _, c := range d.Containers {
			if c.Project == project {
				width = max(width, len(c.Service))
			}
		}
		for _, c := range d.Containers {
			if c.Project != project || (len(pos) > 0 && !contains(pos, c.Service)) {
				continue
			}
			lines := w.containerLogs(c)
			if t := flags["tail"]; t != "" {
				if n := asInt(t, 0); len(lines) > n {
					lines = lines[len(lines)-n:]
				}
			}
			for _, l := range lines {
				fmt.Fprintf(&b, "%-*s  | %s\n", width, c.Service, l)
			}
		}
		return outcome{out: b.String()}, nil
	case "exec":
		if len(pos) < 2 {
			return failure("docker compose exec SERVICE COMMAND")
		}
		return s.dockerExec(w, append([]string{project + "-" + pos[0] + "-1"}, pos[1:]...))
	case "down", "stop":
		var b strings.Builder
		var kept []*DContainer
		for _, c := range d.Containers {
			if c.Project == project {
				fmt.Fprintf(&b, " Container %s  Removed\n", c.Name)
				continue
			}
			kept = append(kept, c)
		}
		if sub == "down" {
			d.Containers = kept
			var nets []string
			for _, n := range d.Networks {
				if n != project+"_default" {
					nets = append(nets, n)
				} else {
					fmt.Fprintf(&b, " Network %s  Removed\n", n)
				}
			}
			d.Networks = nets
			if flags["v"] == "true" || flags["volumes"] == "true" {
				var vols []string
				for _, v := range d.Volumes {
					if !strings.HasPrefix(v, project+"_") {
						vols = append(vols, v)
					} else {
						fmt.Fprintf(&b, " Volume %s  Removed\n", v)
					}
				}
				d.Volumes = vols
			}
		}
		return outcome{err: b.String()}, nil
	}
	return failure("docker compose: unknown command " + sub)
}
