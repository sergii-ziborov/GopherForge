package main

// How the engine prints: tables padded like the docker CLI's, Go templates
// for --format (table and plain), and inspect documents with their fields in
// the order docker prints them.
import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"text/template"
)

// dockerTableText renders rows the way docker's formatter does: columns
// at least 10 wide, three spaces apart.
func dockerTableText(header []string, rows [][]string) string {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 10, 1, 3, ' ', 0)
	if header != nil {
		fmt.Fprintln(tw, strings.Join(header, "\t"))
	}
	for _, r := range rows {
		fmt.Fprintln(tw, strings.Join(r, "\t"))
	}
	tw.Flush()
	lines := strings.Split(b.String(), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

var dockerFuncs = template.FuncMap{
	"json": func(v any) string {
		b, _ := json.Marshal(v)
		return string(b)
	},
	"upper": strings.ToUpper, "lower": strings.ToLower,
	"title": func(s string) string {
		if s == "" {
			return s
		}
		return strings.ToUpper(s[:1]) + s[1:]
	},
	"split": strings.Split,
	"join": func(v any, sep string) string {
		var parts []string
		switch x := v.(type) {
		case []string:
			parts = x
		case []any:
			for _, e := range x {
				parts = append(parts, fmt.Sprint(e))
			}
		default:
			return fmt.Sprint(v)
		}
		return strings.Join(parts, sep)
	},
	"truncate": func(s string, n int) string {
		if len(s) <= n {
			return s
		}
		return s[:n]
	},
	"pad": func(s string, before, after int) string {
		return strings.Repeat(" ", before) + s + strings.Repeat(" ", after)
	},
	"println": func(v ...any) string { return fmt.Sprintln(v...) },
}

// dockerTemplate executes a --format template over one document.
func dockerTemplate(format string, doc any) (string, error) {
	format = strings.NewReplacer(`\t`, "\t", `\n`, "\n").Replace(format)
	tpl, err := template.New("").Funcs(dockerFuncs).Option("missingkey=error").Parse(format)
	if err != nil {
		return "", fmt.Errorf("template parsing error: %v", err)
	}
	var b strings.Builder
	if err := tpl.Execute(&b, doc); err != nil {
		msg := err.Error()
		msg = strings.Replace(msg, `template: :`, `template: :`, 1)
		if m := regexp.MustCompile(`map has no entry for key "(\w+)"`).FindStringSubmatch(msg); m != nil {
			hint := m[1] + " is not set on this object"
			if m[1] == "Health" {
				hint = "this container has no healthcheck (HEALTHCHECK in the Dockerfile or --health-cmd)"
			}
			msg += "\n(lab: " + hint + ")"
		}
		return "", fmt.Errorf("template parsing error: %s", msg)
	}
	return strings.ReplaceAll(b.String(), "<no value>", "<no value>"), nil
}

// dockerHeaders names the columns of a table template's fields.
var dockerHeaders = map[string]string{
	"ID": "CONTAINER ID", "Names": "NAMES", "Image": "IMAGE", "Command": "COMMAND", "CreatedAt": "CREATED AT", "RunningFor": "CREATED",
	"Ports": "PORTS", "State": "STATE", "Status": "STATUS", "Size": "SIZE", "Labels": "LABELS", "Mounts": "MOUNTS", "Networks": "NETWORKS",
	"Repository": "REPOSITORY", "Tag": "TAG", "Digest": "DIGEST", "CreatedSince": "CREATED", "Containers": "CONTAINERS",
	"Name": "NAME", "Driver": "DRIVER", "Scope": "SCOPE", "Mountpoint": "MOUNTPOINT", "CreatedBy": "CREATED BY", "Comment": "COMMENT",
	"Container": "CONTAINER", "CPUPerc": "CPU %", "MemUsage": "MEM USAGE / LIMIT", "MemPerc": "MEM %", "NetIO": "NET I/O", "BlockIO": "BLOCK I/O", "PIDs": "PIDS",
	"Type": "TYPE", "TotalCount": "TOTAL", "Active": "ACTIVE", "Reclaimable": "RECLAIMABLE", "Service": "SERVICE", "Project": "PROJECT",
}

var dockerFieldRef = regexp.MustCompile(`\{\{[^}]*?\.(\w+)[^}]*\}\}`)

// dockerRender prints rows with a --format: "table ..." gets a header and
// aligned columns, "json" one JSON object per line, anything else a line
// per row. headers override dockerHeaders for this listing.
func dockerRender(format string, rows []map[string]any, headers map[string]string) (outcome, error) {
	if format == "json" || format == "{{json .}}" {
		var b strings.Builder
		for _, r := range rows {
			data, _ := json.Marshal(r)
			b.Write(data)
			b.WriteString("\n")
		}
		return outcome{out: b.String()}, nil
	}
	table := strings.HasPrefix(format, "table")
	body := strings.TrimSpace(strings.TrimPrefix(format, "table"))
	if table && body == "" {
		return failure("template parsing error: a table format needs fields, for example 'table {{.Names}}\\t{{.Status}}'")
	}
	var lines []string
	for _, r := range rows {
		line, err := dockerTemplate(body, r)
		if err != nil {
			return failure(err.Error())
		}
		lines = append(lines, line)
	}
	if !table {
		if len(lines) == 0 {
			return outcome{}, nil
		}
		return outcome{out: strings.Join(lines, "\n") + "\n"}, nil
	}
	header := dockerFieldRef.ReplaceAllStringFunc(body, func(ref string) string {
		name := dockerFieldRef.FindStringSubmatch(ref)[1]
		if h, ok := headers[name]; ok {
			return h
		}
		if h, ok := dockerHeaders[name]; ok {
			return h
		}
		return strings.ToUpper(name)
	})
	header = strings.NewReplacer(`\t`, "\t", `\n`, "\n").Replace(header)
	var cells [][]string
	for _, l := range lines {
		cells = append(cells, strings.Split(l, "\t"))
	}
	return outcome{out: dockerTableText(strings.Split(header, "\t"), cells)}, nil
}

// dockerPrintDocs prints inspect documents as indented JSON, or through a
// --format template, one line per document.
func dockerPrintDocs(docs []any, format string) (outcome, error) {
	if format == "" {
		if docs == nil {
			docs = []any{}
		}
		return outcome{out: dockerJSON(docs, "") + "\n"}, nil
	}
	var b strings.Builder
	for _, doc := range docs {
		out, err := dockerTemplate(format, doc)
		if err != nil {
			return failure(err.Error())
		}
		b.WriteString(out + "\n")
	}
	return outcome{out: b.String()}, nil
}

// dockerKeyOrder lists inspect fields in the order docker prints them;
// fields not listed follow alphabetically.
var dockerKeyOrder = map[string]int{}

func init() {
	for i, k := range strings.Fields(`Id RepoTags RepoDigests Parent Comment Created Path Args State Status Running Paused Restarting OOMKilled Dead Pid ExitCode Error StartedAt FinishedAt Health FailingStreak Log Start End Output
		Image ResolvConfPath HostnamePath HostsPath LogPath Name RestartCount Driver Platform DockerVersion Author Architecture Os Size
		HostConfig Binds NetworkMode PortBindings RestartPolicy MaximumRetryCount AutoRemove Mounts Type Source Destination Mode RW Propagation
		Config Hostname Domainname User AttachStdin AttachStdout AttachStderr ExposedPorts Tty OpenStdin Env Cmd Healthcheck Test Interval Timeout StartPeriod Retries WorkingDir Entrypoint OnBuild Labels
		NetworkSettings Bridge SandboxID Ports SandboxKey Networks IPAMConfig Links Aliases MacAddress DriverOpts NetworkID EndpointID Gateway IPAddress IPPrefixLen DNSNames
		Scope EnableIPv4 EnableIPv6 IPAM Options Internal Attachable Ingress ConfigFrom ConfigOnly Containers IPv4Address IPv6Address CreatedAt Mountpoint HostIp HostPort Subnet`) {
		dockerKeyOrder[k] = i
	}
}

// dockerNetworkOrder is how docker network inspect orders its fields.
var dockerNetworkOrder = map[string]int{}

func init() {
	for i, k := range strings.Fields(`Name Id Created Scope Driver EnableIPv4 EnableIPv6 IPAM Internal Attachable Ingress ConfigFrom ConfigOnly Containers Options Labels`) {
		dockerNetworkOrder[k] = i
	}
}

// dockerJSON indents like docker inspect: four spaces, fields in docker's
// order, no HTML escaping. Volumes list their fields alphabetically.
func dockerJSON(v any, indent string) string {
	order := dockerKeyOrder
	if m, ok := v.(map[string]any); ok {
		if _, isNet := m["IPAM"]; isNet {
			order = dockerNetworkOrder
		} else if _, isVol := m["Mountpoint"]; isVol {
			order = map[string]int{}
		}
	}
	return dockerJSONWith(v, indent, order)
}

func dockerJSONWith(v any, indent string, order map[string]int) string {
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 0 {
			return "{}"
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.SliceStable(keys, func(i, j int) bool {
			a, aok := order[keys[i]]
			b, bok := order[keys[j]]
			switch {
			case aok && bok:
				return a < b
			case aok != bok:
				return aok
			}
			return keys[i] < keys[j]
		})
		var b strings.Builder
		b.WriteString("{\n")
		for i, k := range keys {
			key, _ := json.Marshal(k)
			b.WriteString(indent + "    " + string(key) + ": " + dockerJSONWith(x[k], indent+"    ", order))
			if i < len(keys)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		return b.String() + indent + "}"
	case []any:
		if len(x) == 0 {
			return "[]"
		}
		var b strings.Builder
		b.WriteString("[\n")
		for i, e := range x {
			b.WriteString(indent + "    " + dockerJSON(e, indent+"    "))
			if i < len(x)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		return b.String() + indent + "]"
	case []string:
		list := make([]any, len(x))
		for i, s := range x {
			list[i] = s
		}
		if x == nil {
			return "null"
		}
		return dockerJSON(list, indent)
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSuffix(b.String(), "\n")
}

func anyStrings(xs []string) any {
	if xs == nil {
		return nil
	}
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

func anyMap(m map[string]string) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

// dockerTrunc shortens a COMMAND the way docker ps does, with an ellipsis.
func dockerTrunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// ---- ps

func (s *Shell) dockerPs(w *World, args []string) (outcome, error) {
	flags, _ := dockerFlags(args, []string{"filter", "f", "format", "n", "last"})
	d := w.docker()
	all := flags["a"] == "true" || flags["all"] == "true"
	var filters []string
	for _, f := range strings.Split(firstNonEmpty(flags["filter"], flags["f"]), ",") {
		if f != "" {
			filters = append(filters, f)
		}
	}
	containers := sortContainers(d.Containers)
	if n := asInt(firstNonEmpty(flags["n"], flags["last"]), 0); n > 0 || flags["l"] == "true" || flags["latest"] == "true" {
		if n == 0 {
			n = 1
		}
		all = true
		if len(containers) > n {
			containers = containers[:n]
		}
	}
	var rows []map[string]any
	for _, c := range containers {
		status, code, _ := w.containerState(c)
		if !all && status != "running" && status != "restarting" && status != "paused" {
			continue
		}
		health, _, _ := s.dockerHealth(w, c)
		keep := true
		for _, f := range filters {
			k, v, _ := strings.Cut(f, "=")
			switch k {
			case "name":
				keep = keep && strings.Contains(c.Name, v)
			case "status":
				keep = keep && status == v
			case "ancestor":
				keep = keep && (c.Image == normalizeRef(v) || strings.HasPrefix(c.Image, v+":"))
			case "id":
				keep = keep && strings.HasPrefix(c.ID, v)
			case "label":
				lk, lv, hasValue := strings.Cut(v, "=")
				got, ok := c.Labels[lk]
				keep = keep && ok && (!hasValue || got == lv)
			case "network":
				keep = keep && contains(w.containerNetworks(c), v)
			case "health":
				keep = keep && health == v
			case "exited":
				keep = keep && status == "exited" && strconv.Itoa(code) == v
			case "volume":
				found := false
				for _, m := range c.Mounts {
					if mt := parseDockerMount(m); mt.src == v || mt.dst == v {
						found = true
					}
				}
				keep = keep && found
			}
		}
		if !keep {
			continue
		}
		rows = append(rows, s.dockerPsRow(w, c, flags["no-trunc"] == "true"))
	}
	if flags["q"] == "true" || flags["quiet"] == "true" {
		var b strings.Builder
		for _, r := range rows {
			b.WriteString(r["ID"].(string) + "\n")
		}
		return outcome{out: b.String()}, nil
	}
	format := flags["format"]
	if format == "" {
		format = "table {{.ID}}\t{{.Image}}\t{{.Command}}\t{{.RunningFor}}\t{{.Status}}\t{{.Ports}}\t{{.Names}}"
		if flags["s"] == "true" || flags["size"] == "true" {
			format += "\t{{.Size}}"
		}
	}
	return dockerRender(format, rows, nil)
}

func (s *Shell) dockerPsRow(w *World, c *DContainer, noTrunc bool) map[string]any {
	status, _, _ := w.containerState(c)
	var ports []string
	for _, p := range c.Ports {
		ports = append(ports, fmt.Sprintf("%s:%d->%d/tcp", firstNonEmpty(p.HostIP, "0.0.0.0"), p.Host, p.Container))
		if p.HostIP == "" {
			ports = append(ports, fmt.Sprintf("[::]:%d->%d/tcp", p.Host, p.Container))
		}
	}
	if len(c.Ports) == 0 && status == "running" {
		exposed := w.behaviorOfImage(c.Image, c.Cmd, c.Env).Ports
		if img := w.docker().image(c.Image); img != nil && len(img.Ports) > 0 {
			exposed = img.Ports
		}
		for _, p := range exposed {
			ports = append(ports, fmt.Sprintf("%d/tcp", p))
		}
	}
	command := strings.Join(append(append([]string(nil), c.Entrypoint...), c.Cmd...), " ")
	if command == "" {
		if img := w.docker().image(c.Image); img != nil {
			command = strings.Join(append(append([]string(nil), img.Entrypoint...), img.Cmd...), " ")
		}
	}
	if command == "" {
		switch imageKey(parseImage(dockerFamilyImage(w, c.Image))) {
		case "library/nginx", "nginx-slim", "library/postgres", "library/mysql", "library/mariadb", "library/mongo", "library/redis", "library/rabbitmq", "library/node", "library/python", "library/httpd":
			command = map[string]string{"library/nginx": "/docker-entrypoint.sh nginx -g 'daemon off;'", "nginx-slim": "nginx -g 'daemon off;'", "library/postgres": "docker-entrypoint.sh postgres",
				"library/mysql": "docker-entrypoint.sh mysqld", "library/mariadb": "docker-entrypoint.sh mariadbd", "library/mongo": "docker-entrypoint.sh mongod",
				"library/redis": "docker-entrypoint.sh redis-server", "library/rabbitmq": "docker-entrypoint.sh rabbitmq-server", "library/node": "docker-entrypoint.sh node",
				"library/python": "python3", "library/httpd": "httpd-foreground"}[imageKey(parseImage(dockerFamilyImage(w, c.Image)))]
		case "library/hello-world":
			command = "/hello"
		default:
			command = "/bin/sh"
		}
	}
	quoted := strconv.Quote(command)
	if !noTrunc {
		quoted = strconv.Quote(dockerTrunc(command, 20))
	}
	id := shortID(c.ID)
	if noTrunc {
		id = c.ID
	}
	var labels []string
	for _, k := range sortedKeys(c.Labels) {
		labels = append(labels, k+"="+c.Labels[k])
	}
	var mounts []string
	for _, m := range c.Mounts {
		mounts = append(mounts, parseDockerMount(m).src)
	}
	return map[string]any{"ID": id, "Image": strings.TrimSuffix(c.Image, ":latest"), "Command": quoted, "CreatedAt": strings.Replace(dockerTime(c.Created)[:19], "T", " ", 1) + " +0000 UTC",
		"RunningFor": humanSince(w.Clock-c.Created) + " ago", "Ports": strings.Join(ports, ", "), "State": status, "Status": s.dockerStatusText(w, c), "Size": "0B (virtual " + dockerSize(w.dockerImageSize(c.Image)) + ")",
		"Names": c.Name, "Labels": strings.Join(labels, ","), "Mounts": strings.Join(mounts, ","), "Networks": strings.Join(w.containerNetworks(c), ","), "LocalVolumes": "0"}
}

func (w *World) dockerImageSize(ref string) float64 {
	if img := w.docker().image(ref); img != nil {
		return img.SizeMB
	}
	return 0
}

// ---- images

func (s *Shell) dockerImages(w *World, args []string) (outcome, error) {
	flags, pos := dockerFlags(args, []string{"format", "filter", "f"})
	type row struct {
		repo, tag string
		img       *DImage
	}
	var rows []row
	dangling := strings.Contains(firstNonEmpty(flags["filter"], flags["f"]), "dangling=true")
	reference := ""
	if f := firstNonEmpty(flags["filter"], flags["f"]); strings.HasPrefix(f, "reference=") {
		reference = strings.TrimPrefix(f, "reference=")
	}
	for _, img := range w.docker().Images {
		for _, r := range img.Refs {
			i := strings.LastIndex(r, ":")
			repo, tag := r[:i], r[i+1:]
			if dangling && repo != "<none>" {
				continue
			}
			if len(pos) > 0 {
				want, wantTag, hasTag := strings.Cut(pos[0], ":")
				if repo != want && strings.TrimPrefix(repo, "docker.io/library/") != want || hasTag && tag != wantTag {
					continue
				}
			}
			if reference != "" && !globMatch(reference, repo) && !globMatch(reference, repo+":"+tag) {
				continue
			}
			rows = append(rows, row{repo, tag, img})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].img.Created > rows[j].img.Created })
	if flags["q"] == "true" || flags["quiet"] == "true" {
		var b strings.Builder
		seen := map[string]bool{}
		for _, r := range rows {
			if !seen[r.img.ID] {
				b.WriteString(shortID(r.img.ID) + "\n")
				seen[r.img.ID] = true
			}
		}
		return outcome{out: b.String()}, nil
	}
	var docs []map[string]any
	for _, r := range rows {
		containers := 0
		for _, c := range w.docker().Containers {
			if w.docker().image(c.Image) == r.img {
				containers++
			}
		}
		id := shortID(r.img.ID)
		if flags["no-trunc"] == "true" {
			id = r.img.ID
		}
		digest := "<none>"
		if contains(w.docker().Registry, r.repo+":"+r.tag) || r.img.App == "" && r.repo != "<none>" {
			digest = "sha256:" + hashOf("digest", r.repo+":"+r.tag)
		}
		docs = append(docs, map[string]any{"Repository": r.repo, "Tag": r.tag, "ID": id, "Digest": digest, "CreatedSince": ageWords(w.Clock - r.img.Created),
			"CreatedAt": strings.Replace(dockerTime(r.img.Created)[:19], "T", " ", 1) + " +0000 UTC", "Size": dockerSize(r.img.SizeMB), "Containers": strconv.Itoa(containers)})
	}
	format := flags["format"]
	if format == "" {
		format = "table {{.Repository}}\t{{.Tag}}\t{{.ID}}\t{{.CreatedSince}}\t{{.Size}}"
		if flags["digests"] == "true" {
			format = "table {{.Repository}}\t{{.Tag}}\t{{.Digest}}\t{{.ID}}\t{{.CreatedSince}}\t{{.Size}}"
		}
	}
	return dockerRender(format, docs, map[string]string{"ID": "IMAGE ID"})
}

// ---- inspect

func (s *Shell) dockerInspect(w *World, args []string, kind string) (outcome, error) {
	flags, pos := dockerFlags(args, []string{"format", "f", "type"})
	format := firstNonEmpty(flags["format"], flags["f"])
	kind = firstNonEmpty(kind, flags["type"])
	if len(pos) == 0 {
		return failure("\"docker inspect\" requires at least 1 argument.\nUsage:  docker inspect [OPTIONS] NAME|ID [NAME|ID...]")
	}
	d := w.docker()
	var docs []any
	for _, name := range pos {
		var doc map[string]any
		if c := d.container(name); c != nil && (kind == "" || kind == "container") {
			doc = s.dockerContainerDoc(w, c)
		} else if img := d.image(name); img != nil && (kind == "" || kind == "image") {
			doc = w.dockerImageDoc(img)
		} else if (kind == "" || kind == "network") && (contains(d.Networks, name) || name == "bridge" || name == "host" || name == "none") {
			doc = w.dockerNetworkDoc(name)
		} else if (kind == "" || kind == "volume") && contains(d.Volumes, name) {
			doc = dockerVolumeDoc(name)
		} else {
			what := "object"
			if kind != "" {
				what = kind
			}
			if kind == "image" {
				name = normalizeRef(name)
			}
			o, _ := dockerPrintDocs(docs, format)
			if format == "" {
				o.out = "[]\n"
				if len(docs) > 0 {
					o, _ = dockerPrintDocs(docs, "")
				}
			}
			o.err += "Error response from daemon: No such " + what + ": " + name + "\n"
			o.status = 1
			return o, nil
		}
		docs = append(docs, doc)
	}
	return dockerPrintDocs(docs, format)
}

func (s *Shell) dockerContainerDoc(w *World, c *DContainer) map[string]any {
	d := w.docker()
	status, code, since := w.containerState(c)
	img := d.image(c.Image)
	var mounts []any
	var binds []any
	for _, m := range c.Mounts {
		mt := parseDockerMount(m)
		mode := ""
		if mt.ro {
			mode = "ro"
		}
		if mt.bind {
			mounts = append(mounts, map[string]any{"Type": "bind", "Source": mt.src, "Destination": mt.dst, "Mode": mode, "RW": !mt.ro, "Propagation": "rprivate"})
			binds = append(binds, mt.src+":"+mt.dst)
		} else {
			mounts = append(mounts, map[string]any{"Type": "volume", "Name": mt.src, "Source": "/var/lib/docker/volumes/" + mt.src + "/_data", "Destination": mt.dst, "Driver": "local", "Mode": firstNonEmpty(mode, "z"), "RW": !mt.ro, "Propagation": ""})
			binds = append(binds, mt.src+":"+mt.dst)
		}
	}
	if mounts == nil {
		mounts = []any{}
	}
	var env []any
	for _, k := range sortedKeys(c.Env) {
		env = append(env, k+"="+c.Env[k])
	}
	if env == nil {
		env = []any{}
	}
	bindings := map[string]any{}
	ports := map[string]any{}
	for _, p := range c.Ports {
		key := strconv.Itoa(p.Container) + "/tcp"
		bindings[key] = []any{map[string]any{"HostIp": p.HostIP, "HostPort": strconv.Itoa(p.Host)}}
		if status == "running" {
			list := []any{map[string]any{"HostIp": firstNonEmpty(p.HostIP, "0.0.0.0"), "HostPort": strconv.Itoa(p.Host)}}
			if p.HostIP == "" {
				list = append(list, map[string]any{"HostIp": "::", "HostPort": strconv.Itoa(p.Host)})
			}
			ports[key] = list
		}
	}
	exposed := map[string]any{}
	if img != nil {
		for _, p := range img.Ports {
			exposed[strconv.Itoa(p)+"/tcp"] = map[string]any{}
			if _, ok := ports[strconv.Itoa(p)+"/tcp"]; !ok && status == "running" {
				ports[strconv.Itoa(p)+"/tcp"] = nil
			}
		}
	}
	networks := map[string]any{}
	topIP, topGW, topMAC := "", "", ""
	for _, n := range w.containerNetworks(c) {
		ip := ""
		gw := ""
		if status == "running" {
			ip = w.dockerIP(c, n)
			_, gw = d.dockerSubnet(n)
		}
		mac := ""
		if ip != "" {
			mac = dockerMAC(ip)
		}
		var aliases any
		var dns any
		if dockerUserNetwork(n) {
			a := []any{}
			if c.Service != "" {
				a = append(a, c.Name, c.Service)
			}
			if len(a) > 0 {
				aliases = a
			}
			dns = []any{c.Name, shortID(c.ID)}
		}
		prefix := 0
		if ip != "" {
			prefix = 16
		}
		networks[n] = map[string]any{"IPAMConfig": nil, "Links": nil, "Aliases": aliases, "MacAddress": mac, "DriverOpts": nil, "NetworkID": hashOf("net", n), "EndpointID": hashOf("endpoint", c.ID, n),
			"Gateway": gw, "IPAddress": ip, "IPPrefixLen": prefix, "DNSNames": dns}
		if n == "bridge" {
			topIP, topGW, topMAC = ip, gw, mac
		}
	}
	argv := append(append([]string(nil), c.Entrypoint...), c.Cmd...)
	var entrypoint, cmd any
	if len(c.Entrypoint) > 0 {
		entrypoint = anyStrings(c.Entrypoint)
	}
	if len(c.Cmd) > 0 {
		cmd = anyStrings(c.Cmd)
	}
	labels := map[string]any{}
	user, workdir := c.User, c.Workdir
	var healthcheck any
	if img != nil {
		if len(argv) == 0 {
			argv = append(append([]string(nil), img.Entrypoint...), img.Cmd...)
		}
		if entrypoint == nil && len(img.Entrypoint) > 0 {
			entrypoint = anyStrings(img.Entrypoint)
		}
		if cmd == nil && len(img.Cmd) > 0 {
			cmd = anyStrings(img.Cmd)
		}
		for k, v := range img.Labels {
			labels[k] = v
		}
		user, workdir = firstNonEmpty(user, img.User), firstNonEmpty(workdir, img.Workdir)
	}
	if key := imageKey(parseImage(dockerFamilyImage(w, c.Image))); key == "library/nginx" {
		labels["maintainer"] = "NGINX Docker Maintainers <docker-maint@nginx.com>"
	}
	if h := w.dockerHealthOf(c); h != nil {
		healthcheck = map[string]any{"Test": anyStrings(h.Test), "Interval": int64(h.Interval * 1e9), "Timeout": int64(h.Timeout * 1e9), "StartPeriod": int64(h.Start * 1e9), "Retries": h.Retries}
	}
	for k, v := range c.Labels {
		labels[k] = v
	}
	if c.Project != "" {
		labels["com.docker.compose.project"] = c.Project
		labels["com.docker.compose.service"] = c.Service
		labels["com.docker.compose.container-number"] = "1"
	}
	pathCmd, args := "", []any{}
	if len(argv) > 0 {
		pathCmd = argv[0]
		for _, a := range argv[1:] {
			args = append(args, a)
		}
	}
	finished := "0001-01-01T00:00:00Z"
	if status == "exited" {
		finished = dockerTime(since)
	}
	state := map[string]any{"Status": status, "Running": status == "running" || status == "paused", "Paused": status == "paused", "Restarting": status == "restarting", "OOMKilled": code == 137 && !c.Killed && c.Output == nil, "Dead": false,
		"Pid": 0, "ExitCode": code, "Error": "", "StartedAt": dockerTime(c.Started), "FinishedAt": finished}
	if status == "running" || status == "paused" {
		state["Pid"] = 4000 + len(c.Name)*37%900
	}
	if !c.Ran {
		state["StartedAt"] = "0001-01-01T00:00:00Z"
	}
	if health, streak, probes := s.dockerHealth(w, c); health != "" {
		log := []any{}
		for _, p := range probes {
			log = append(log, map[string]any{"Start": dockerTime(p.start), "End": dockerTime(p.end), "ExitCode": p.code, "Output": p.output})
		}
		state["Health"] = map[string]any{"Status": health, "FailingStreak": streak, "Log": log}
	}
	imageID := "sha256:" + hashOf("image", c.Image)
	if img != nil {
		imageID = img.ID
	}
	return map[string]any{"Id": c.ID, "Created": dockerTime(c.Created), "Path": pathCmd, "Args": args, "State": state, "Image": imageID,
		"ResolvConfPath": "/var/lib/docker/containers/" + c.ID + "/resolv.conf", "HostnamePath": "/var/lib/docker/containers/" + c.ID + "/hostname", "HostsPath": "/var/lib/docker/containers/" + c.ID + "/hosts",
		"LogPath": "/var/lib/docker/containers/" + c.ID + "/" + c.ID + "-json.log", "Name": "/" + c.Name, "RestartCount": 0, "Driver": "overlayfs", "Platform": "linux",
		"HostConfig": map[string]any{"Binds": binds, "NetworkMode": firstNonEmpty(c.Network, "bridge"), "PortBindings": bindings, "RestartPolicy": map[string]any{"Name": firstNonEmpty(c.Restart, "no"), "MaximumRetryCount": 0}, "AutoRemove": c.AutoRm},
		"Mounts":     mounts,
		"Config": map[string]any{"Hostname": firstNonEmpty(c.Hostname, shortID(c.ID)), "Domainname": "", "User": user, "AttachStdin": false, "AttachStdout": false, "AttachStderr": false, "ExposedPorts": exposed, "Tty": false, "OpenStdin": false,
			"Env": env, "Cmd": cmd, "Healthcheck": healthcheck, "Image": strings.TrimSuffix(c.Image, ":latest"), "WorkingDir": workdir, "Entrypoint": entrypoint, "OnBuild": nil, "Labels": labels},
		"NetworkSettings": map[string]any{"Bridge": "", "SandboxID": hashOf("sandbox", c.ID), "Ports": ports, "SandboxKey": "/var/run/docker/netns/" + shortID(hashOf("sandbox", c.ID)),
			"Gateway": topGW, "IPAddress": topIP, "IPPrefixLen": map[bool]int{true: 16, false: 0}[topIP != ""], "MacAddress": topMAC, "Networks": networks}}
}

func (w *World) dockerImageDoc(img *DImage) map[string]any {
	var digests []any
	for _, r := range img.Refs {
		if contains(w.docker().Registry, r) || img.App == "" && r != "<none>:<none>" {
			digests = append(digests, r[:strings.LastIndex(r, ":")]+"@sha256:"+hashOf("digest", r))
		}
	}
	if digests == nil {
		digests = []any{}
	}
	ports := map[string]any{}
	for _, p := range img.Ports {
		ports[strconv.Itoa(p)+"/tcp"] = map[string]any{}
	}
	var env []any
	for _, k := range sortedKeys(img.Env) {
		env = append(env, k+"="+img.Env[k])
	}
	if env == nil {
		env = []any{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"}
	}
	var entry, cmd, health any
	if len(img.Entrypoint) > 0 {
		entry = anyStrings(img.Entrypoint)
	}
	if len(img.Cmd) > 0 {
		cmd = anyStrings(img.Cmd)
	}
	if img.Health != nil {
		health = map[string]any{"Test": anyStrings(img.Health.Test), "Interval": int64(img.Health.Interval * 1e9), "Timeout": int64(img.Health.Timeout * 1e9), "StartPeriod": int64(img.Health.Start * 1e9), "Retries": img.Health.Retries}
	}
	var labels any
	if len(img.Labels) > 0 {
		labels = anyMap(img.Labels)
	}
	var tags []any
	for _, r := range img.Refs {
		if r != "<none>:<none>" {
			tags = append(tags, r)
		}
	}
	if tags == nil {
		tags = []any{}
	}
	return map[string]any{"Id": img.ID, "RepoTags": tags, "RepoDigests": digests, "Parent": "", "Comment": "buildkit.dockerfile.v0", "Created": dockerTime(img.Created), "DockerVersion": "", "Author": "",
		"Architecture": strings.TrimPrefix(img.Platforms0(), "linux/"), "Os": "linux", "Size": int(img.SizeMB * 1e6),
		"Config": map[string]any{"User": img.User, "ExposedPorts": ports, "Env": env, "Entrypoint": entry, "Cmd": cmd, "Healthcheck": health, "WorkingDir": img.Workdir, "Labels": labels, "OnBuild": nil}}
}

func (img *DImage) Platforms0() string {
	if len(img.Platforms) == 0 {
		return "linux/arm64"
	}
	return img.Platforms[0]
}

// ---- history, top, stats, system df

func (s *Shell) dockerHistory(w *World, args []string) (outcome, error) {
	flags, pos := dockerFlags(args, []string{"format"})
	if len(pos) == 0 {
		return failure("\"docker history\" requires exactly 1 argument.\nUsage:  docker history [OPTIONS] IMAGE")
	}
	img := w.docker().image(pos[0])
	if img == nil {
		return failure("Error response from daemon: No such image: " + normalizeRef(pos[0]))
	}
	steps := img.History
	if len(steps) == 0 {
		switch containerFamily(img.Base) {
		case "alpine":
			steps = []string{"ADD alpine-minirootfs-3.20.3-aarch64.tar.gz / # buildkit", `CMD ["/bin/sh"]`}
		case "busybox":
			steps = []string{"BusyBox 1.37.0 (glibc), Debian 12", `CMD ["sh"]`}
		default:
			steps = []string{"# debian.sh --arch 'arm64' out/ 'bookworm' '@1733097600'", `CMD ["bash"]`}
		}
		if imageKey(parseImage(img.Base)) == "library/nginx" {
			steps = append(steps, "ENV NGINX_VERSION=1.27.3", "COPY docker-entrypoint.sh / # buildkit", `ENTRYPOINT ["/docker-entrypoint.sh"]`, "EXPOSE map[80/tcp:{}]", "STOPSIGNAL SIGQUIT", `CMD ["nginx" "-g" "daemon off;"]`)
		}
	}
	var rows []map[string]any
	for i := len(steps) - 1; i >= 0; i-- {
		id := "<missing>"
		if i == len(steps)-1 {
			id = shortID(img.ID)
		}
		size := "0B"
		if strings.HasPrefix(steps[i], "RUN") || strings.HasPrefix(steps[i], "COPY") || strings.HasPrefix(steps[i], "ADD") || i == 0 && len(img.History) == 0 {
			size = dockerBytes(1000 + int(hashOf("size", steps[i])[0])*4096)
		}
		by := steps[i]
		if flags["no-trunc"] != "true" {
			by = dockerTrunc(by, 45)
		}
		created := ageWords(w.Clock - img.Created)
		rows = append(rows, map[string]any{"ID": id, "CreatedSince": created, "CreatedBy": by, "Size": size, "Comment": map[bool]string{true: "buildkit.dockerfile.v0", false: ""}[len(img.History) > 0]})
	}
	if flags["q"] == "true" || flags["quiet"] == "true" {
		var b strings.Builder
		for _, r := range rows {
			b.WriteString(r["ID"].(string) + "\n")
		}
		return outcome{out: b.String()}, nil
	}
	return dockerRender(firstNonEmpty(flags["format"], "table {{.ID}}\t{{.CreatedSince}}\t{{.CreatedBy}}\t{{.Size}}\t{{.Comment}}"), rows, map[string]string{"ID": "IMAGE"})
}

func (s *Shell) dockerTop(w *World, args []string) (outcome, error) {
	if len(args) == 0 {
		return failure("\"docker top\" requires at least 1 argument.\nUsage:  docker top CONTAINER [ps OPTIONS]")
	}
	c := w.docker().container(args[0])
	if c == nil {
		return failure("Error response from daemon: No such container: " + args[0])
	}
	if st, _, _ := w.containerState(c); st != "running" && st != "paused" {
		return failure("Error response from daemon: container " + c.ID + " is not running")
	}
	box := s.dockerBox(w, c)
	pid := 4000 + len(c.Name)*37%900
	user := firstNonEmpty(box.user, "root")
	if uid, err := strconv.Atoi(strings.Split(user, ":")[0]); err == nil {
		user = strconv.Itoa(uid)
	}
	rows := [][]string{{user, strconv.Itoa(pid), strconv.Itoa(pid - 21), "0", "12:00", "?", "00:00:00", box.main}}
	if strings.HasPrefix(box.main, "nginx: master") {
		rows[0][0] = "root"
		for i := 0; i < 4; i++ {
			rows = append(rows, []string{"101", strconv.Itoa(pid + 30 + i), strconv.Itoa(pid), "0", "12:00", "?", "00:00:00", "nginx: worker process"})
		}
	}
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 20, 1, 3, ' ', 0)
	fmt.Fprintln(tw, "UID\tPID\tPPID\tC\tSTIME\tTTY\tTIME\tCMD")
	for _, r := range rows {
		fmt.Fprintln(tw, strings.Join(r, "\t"))
	}
	tw.Flush()
	return outcome{out: b.String()}, nil
}

func (s *Shell) dockerStats(w *World, args []string) (outcome, error) {
	flags, pos := dockerFlags(args, []string{"format"})
	var rows []map[string]any
	for _, c := range sortContainers(w.docker().Containers) {
		if status, _, _ := w.containerState(c); status != "running" && status != "paused" {
			continue
		}
		if len(pos) > 0 && !contains(pos, c.Name) && !contains(pos, shortID(c.ID)) {
			continue
		}
		b := w.behaviorOfImage(c.Image, c.Cmd, c.Env)
		rows = append(rows, map[string]any{"ID": shortID(c.ID), "Container": shortID(c.ID), "Name": c.Name, "CPUPerc": fmt.Sprintf("%.2f%%", 0.05+float64(len(c.Log))*0.01),
			"MemUsage": fmt.Sprintf("%.2fMiB / 7.65GiB", float64(b.Memory)), "MemPerc": fmt.Sprintf("%.2f%%", float64(b.Memory)/78.3), "NetIO": "1.2kB / 0B", "BlockIO": "0B / 0B", "PIDs": "8"})
	}
	o, err := dockerRender(firstNonEmpty(flags["format"], "table {{.ID}}\t{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.MemPerc}}\t{{.NetIO}}\t{{.BlockIO}}\t{{.PIDs}}"), rows, nil)
	if flags["no-stream"] != "true" && o.status == 0 {
		o.err = "(lab: docker stats prints one sample here, as with --no-stream)\n"
	}
	return o, err
}

func (s *Shell) dockerSystemDf(w *World) (outcome, error) {
	d := w.docker()
	activeImages, used := 0, 0.0
	for _, img := range d.Images {
		for _, c := range d.Containers {
			if d.image(c.Image) == img {
				activeImages++
				used += img.SizeMB
				break
			}
		}
	}
	running := 0
	for _, c := range d.Containers {
		if st, _, _ := w.containerState(c); st == "running" {
			running++
		}
	}
	activeVolumes := 0
	for _, v := range d.Volumes {
		if len(d.volumeUsers(v)) > 0 {
			activeVolumes++
		}
	}
	total := d.totalSize()
	pct := func(part, whole float64) string {
		if whole == 0 {
			return "0B"
		}
		return fmt.Sprintf("%s (%d%%)", dockerSize(part), int(part/whole*100+0.5))
	}
	volBytes := 0
	for _, files := range d.VolFiles {
		for _, data := range files {
			volBytes += len(data)
		}
	}
	rows := [][]string{
		{"Images", strconv.Itoa(len(d.Images)), strconv.Itoa(activeImages), dockerSize(total), pct(total-used, total)},
		{"Containers", strconv.Itoa(len(d.Containers)), strconv.Itoa(running), "0B", "0B"},
		{"Local Volumes", strconv.Itoa(len(d.Volumes)), strconv.Itoa(activeVolumes), dockerBytes(volBytes), "0B"},
		{"Build Cache", strconv.Itoa(d.Cache), "0", dockerSize(float64(d.Cache) * 0.8), dockerSize(float64(d.Cache) * 0.8)},
	}
	return outcome{out: dockerTableText([]string{"TYPE", "TOTAL", "ACTIVE", "SIZE", "RECLAIMABLE"}, rows)}, nil
}
