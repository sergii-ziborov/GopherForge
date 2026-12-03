package main

// Helm against the simulated cluster: charts from the lab's files (or a
// small built-in repository), rendered with Go templates and a subset of the
// sprig functions charts use, installed as releases with revisions,
// upgrades, rollbacks and uninstalls.
import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
	"text/template"
)

type HelmRelease struct {
	Name     string         `json:"name"`
	NS       string         `json:"ns"`
	Revision int            `json:"revision"`
	Status   string         `json:"status"`
	Chart    string         `json:"chart"` // name-version
	App      string         `json:"app"`
	Values   map[string]any `json:"values"`
	Manifest string         `json:"manifest"`
	Updated  float64        `json:"updated"`
	Notes    string         `json:"notes,omitempty"`
	Source   string         `json:"source"` // chart reference used
	Desc     string         `json:"desc"`
}

type Helm struct {
	Repos    map[string]string `json:"repos,omitempty"`
	Releases []*HelmRelease    `json:"releases,omitempty"` // every revision
}

func (w *World) helm() *Helm {
	if w.Helm == nil {
		w.Helm = &Helm{}
	}
	if w.Helm.Repos == nil {
		w.Helm.Repos = map[string]string{}
	}
	return w.Helm
}

type chartFiles struct {
	name, version, appVersion, description string
	values                                 map[string]any
	templates                              map[string]string
	meta                                   map[string]any // Chart.yaml
	valuesText, readme                     string
	subcharts                              []*chartFiles // charts/NAME directories
}

// builtinCharts are what "helm repo add lab https://charts.lab.example" offers.
var builtinCharts = map[string]map[string]string{
	"lab/web": {
		"Chart.yaml":                "apiVersion: v2\nname: web\ndescription: A Go web service on Kubernetes\ntype: application\nversion: 0.3.0\nappVersion: \"v1\"\n",
		"values.yaml":               "replicaCount: 2\nimage:\n  repository: gopherforge/web\n  tag: \"\"\nservice:\n  type: ClusterIP\n  port: 80\nresources:\n  requests:\n    cpu: 100m\n    memory: 64Mi\n",
		"templates/_helpers.tpl":    "{{- define \"web.fullname\" -}}\n{{- if contains .Chart.Name .Release.Name }}{{ .Release.Name | trunc 63 | trimSuffix \"-\" }}{{- else }}{{ printf \"%s-%s\" .Release.Name .Chart.Name | trunc 63 | trimSuffix \"-\" }}{{- end }}\n{{- end }}\n{{- define \"web.labels\" -}}\napp.kubernetes.io/name: {{ .Chart.Name }}\napp.kubernetes.io/instance: {{ .Release.Name }}\n{{- end }}\n",
		"templates/deployment.yaml": "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: {{ include \"web.fullname\" . }}\n  labels:\n    {{- include \"web.labels\" . | nindent 4 }}\nspec:\n  replicas: {{ .Values.replicaCount }}\n  selector:\n    matchLabels:\n      {{- include \"web.labels\" . | nindent 6 }}\n  template:\n    metadata:\n      labels:\n        {{- include \"web.labels\" . | nindent 8 }}\n    spec:\n      containers:\n      - name: web\n        image: \"{{ .Values.image.repository }}:{{ .Values.image.tag | default .Chart.AppVersion }}\"\n        ports:\n        - name: http\n          containerPort: 8080\n        readinessProbe:\n          httpGet:\n            path: /readyz\n            port: http\n        resources:\n          {{- toYaml .Values.resources | nindent 10 }}\n",
		"templates/service.yaml":    "apiVersion: v1\nkind: Service\nmetadata:\n  name: {{ include \"web.fullname\" . }}\n  labels:\n    {{- include \"web.labels\" . | nindent 4 }}\nspec:\n  type: {{ .Values.service.type }}\n  selector:\n    {{- include \"web.labels\" . | nindent 4 }}\n  ports:\n  - port: {{ .Values.service.port }}\n    targetPort: http\n",
		"templates/NOTES.txt":       "The web service is running as {{ include \"web.fullname\" . }}.\n  kubectl port-forward svc/{{ include \"web.fullname\" . }} 8080:{{ .Values.service.port }}\n  curl http://localhost:8080/\n",
	},
	"lab/redis": {
		"Chart.yaml":                 "apiVersion: v2\nname: redis\ndescription: A single Redis instance\nversion: 1.0.0\nappVersion: \"7.4\"\n",
		"values.yaml":                "image:\n  tag: \"\"\nport: 6379\n",
		"templates/statefulset.yaml": "apiVersion: apps/v1\nkind: StatefulSet\nmetadata:\n  name: {{ .Release.Name }}-redis\nspec:\n  serviceName: {{ .Release.Name }}-redis\n  replicas: 1\n  selector:\n    matchLabels:\n      app.kubernetes.io/instance: {{ .Release.Name }}\n  template:\n    metadata:\n      labels:\n        app.kubernetes.io/instance: {{ .Release.Name }}\n    spec:\n      containers:\n      - name: redis\n        image: redis:{{ .Values.image.tag | default .Chart.AppVersion }}\n        ports:\n        - containerPort: {{ .Values.port }}\n",
		"templates/service.yaml":     "apiVersion: v1\nkind: Service\nmetadata:\n  name: {{ .Release.Name }}-redis\nspec:\n  clusterIP: None\n  selector:\n    app.kubernetes.io/instance: {{ .Release.Name }}\n  ports:\n  - port: {{ .Values.port }}\n",
	},
}

func (s *Shell) loadChart(w *World, ref string) (*chartFiles, error) {
	files := map[string]string{}
	if dir, err := s.resolve(ref); err == nil && s.state.Dirs[dir] {
		for p, v := range s.state.Files {
			if strings.HasPrefix(p, dir+"/") {
				files[strings.TrimPrefix(p, dir+"/")] = v
			}
		}
		if files["Chart.yaml"] == "" {
			return nil, fmt.Errorf("Chart.yaml file is missing")
		}
	} else if archive, ok := s.state.Files[dir]; err == nil && ok && strings.HasSuffix(ref, ".tgz") {
		// a packaged chart: the lab keeps it as a manifest of its files
		var packed map[string]string
		if json.Unmarshal([]byte(strings.TrimPrefix(archive, helmArchiveMagic)), &packed) != nil || !strings.HasPrefix(archive, helmArchiveMagic) {
			return nil, fmt.Errorf("file '%s' does not appear to be a gzipped archive; got 'application/octet-stream'", ref)
		}
		files = packed
	} else if b, ok := builtinCharts[ref]; ok {
		repo := strings.Split(ref, "/")[0]
		if w.helm().Repos[repo] == "" {
			return nil, fmt.Errorf("repo %s not found (lab: helm repo add %s https://charts.lab.example)", repo, repo)
		}
		files = b
	} else if strings.HasPrefix(ref, "./") || strings.HasPrefix(ref, "/") || strings.HasPrefix(ref, "../") || !strings.Contains(ref, "/") {
		return nil, fmt.Errorf("path %q not found", ref)
	} else {
		return nil, fmt.Errorf("non-absolute URLs should be in form of repo_name/path_to_chart, got: %s", ref)
	}
	return chartFromFiles(files)
}

// chartFromFiles reads a chart, and the subcharts unpacked under charts/.
func chartFromFiles(files map[string]string) (*chartFiles, error) {
	meta := map[string]any{}
	if docs, err := parseYAMLDocuments(files["Chart.yaml"]); err == nil && len(docs) > 0 {
		meta = asMap(docs[0])
	} else if err != nil {
		return nil, fmt.Errorf("Chart.yaml: %v", err)
	}
	c := &chartFiles{name: asString(meta["name"]), version: asString(meta["version"]), appVersion: asString(meta["appVersion"]), description: asString(meta["description"]), templates: map[string]string{}, values: map[string]any{}, meta: meta, valuesText: files["values.yaml"], readme: files["README.md"]}
	if c.name == "" || c.version == "" {
		return nil, fmt.Errorf("validation: chart.metadata.name and version are required")
	}
	if v := files["values.yaml"]; v != "" {
		docs, err := parseYAMLDocuments(v)
		if err != nil {
			return nil, fmt.Errorf("values.yaml: %v", err)
		}
		if len(docs) > 0 {
			c.values = asMap(deepCopy(docs[0]))
		}
	}
	sub := map[string]map[string]string{}
	for p, v := range files {
		if strings.HasPrefix(p, "templates/") {
			c.templates[strings.TrimPrefix(p, "templates/")] = v
		}
		if name, ok := strings.CutPrefix(p, "charts/"); ok && strings.HasSuffix(name, ".tgz") && strings.HasPrefix(v, helmArchiveMagic) {
			var packed map[string]string
			if json.Unmarshal([]byte(strings.TrimPrefix(v, helmArchiveMagic)), &packed) == nil {
				sub[strings.TrimSuffix(name, ".tgz")] = packed
			}
			continue
		}
		if rest, ok := strings.CutPrefix(p, "charts/"); ok {
			if name, file, ok := strings.Cut(rest, "/"); ok {
				if sub[name] == nil {
					sub[name] = map[string]string{}
				}
				sub[name][file] = v
			}
		}
	}
	for _, name := range sortedKeys(sub) {
		if sub[name]["Chart.yaml"] == "" {
			continue
		}
		sc, err := chartFromFiles(sub[name])
		if err != nil {
			return nil, fmt.Errorf("charts/%s: %v", name, err)
		}
		c.subcharts = append(c.subcharts, sc)
	}
	return c, nil
}

func helmFuncs(tpl **template.Template) template.FuncMap {
	return template.FuncMap{
		"toYaml": func(v any) string { return strings.TrimSuffix(marshalYAML(deepCopy(v)), "\n") },
		"toJson": func(v any) string { b, _ := json.Marshal(v); return string(b) },
		"nindent": func(n int, s string) string {
			pad := strings.Repeat(" ", n)
			return "\n" + pad + strings.ReplaceAll(s, "\n", "\n"+pad)
		},
		"indent": func(n int, s string) string {
			pad := strings.Repeat(" ", n)
			return pad + strings.ReplaceAll(s, "\n", "\n"+pad)
		},
		"quote":  func(v any) string { return strconv.Quote(fmt.Sprint(v)) },
		"squote": func(v any) string { return "'" + fmt.Sprint(v) + "'" },
		"default": func(d any, v ...any) any {
			if len(v) == 0 || v[0] == nil || v[0] == "" || v[0] == false || v[0] == 0.0 {
				return d
			}
			return v[0]
		},
		"required": func(msg string, v any) (any, error) {
			if v == nil || v == "" {
				return nil, fmt.Errorf("%s", msg)
			}
			return v, nil
		},
		"trunc": func(n int, s string) string {
			if len(s) > n {
				return s[:n]
			}
			return s
		},
		"trimSuffix": func(suffix, s string) string { return strings.TrimSuffix(s, suffix) },
		"trimPrefix": func(prefix, s string) string { return strings.TrimPrefix(s, prefix) },
		"trim":       strings.TrimSpace,
		"upper":      strings.ToUpper,
		"lower":      strings.ToLower,
		"title":      func(s string) string { return strings.ToUpper(s[:min(1, len(s))]) + s[min(1, len(s)):] },
		"replace":    func(old, new, s string) string { return strings.ReplaceAll(s, old, new) },
		"contains":   func(sub, s string) bool { return strings.Contains(s, sub) },
		"hasPrefix":  func(p, s string) bool { return strings.HasPrefix(s, p) },
		"b64enc":     func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) },
		"sha256sum":  func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) },
		"int":        func(v any) int { return asInt(v, 0) },
		"toString":   func(v any) string { return fmt.Sprint(v) },
		"empty": func(v any) bool {
			return v == nil || v == "" || v == false || (asMap(v) != nil && len(asMap(v)) == 0) || (asList(v) != nil && len(asList(v)) == 0)
		},
		"include": func(name string, data any) (string, error) {
			var b strings.Builder
			if err := (*tpl).ExecuteTemplate(&b, name, data); err != nil {
				return "", err
			}
			return b.String(), nil
		},
	}
}

func setValue(values map[string]any, key, raw string) {
	parts := strings.Split(key, ".")
	m := values
	for _, p := range parts[:len(parts)-1] {
		next := asMap(m[p])
		if next == nil {
			next = map[string]any{}
			m[p] = next
		}
		m = next
	}
	var v any = raw
	switch raw {
	case "true":
		v = true
	case "false":
		v = false
	default:
		if n, err := strconv.ParseFloat(raw, 64); err == nil && !strings.HasPrefix(raw, "0") || raw == "0" {
			v = n
		}
	}
	m[parts[len(parts)-1]] = v
}

func mergeValues(dst, src map[string]any) map[string]any {
	for k, v := range src {
		if sm := asMap(v); sm != nil {
			if dm := asMap(dst[k]); dm != nil {
				dst[k] = mergeValues(dm, sm)
				continue
			}
		}
		dst[k] = v
	}
	return dst
}

// render produces the release manifest and NOTES.
// render renders the chart and its subcharts. A subchart sees its own
// defaults overridden by the parent's values under its name, plus global.
func (c *chartFiles) render(release, ns string, revision int, values map[string]any) (string, string, error) {
	manifest, notes, err := c.renderOwn(release, ns, revision, values, c.name)
	if err != nil {
		return "", "", err
	}
	for _, sc := range c.subcharts {
		if cond := helmDependencyCondition(c.meta, sc.name); cond != "" {
			if v := dig(values, strings.Split(cond, ".")...); v == false {
				continue
			}
		}
		sv := mergeValues(asMap(deepCopy(sc.values)), asMap(deepCopy(asMap(values[sc.name]))))
		if g := asMap(values["global"]); g != nil {
			sv["global"] = deepCopy(g)
		}
		m, _, err := sc.renderOwn(release, ns, revision, sv, c.name+"/charts/"+sc.name)
		if err != nil {
			return "", "", err
		}
		manifest += m
	}
	return manifest, notes, nil
}

func (c *chartFiles) renderOwn(release, ns string, revision int, values map[string]any, source string) (string, string, error) {
	var tpl *template.Template
	tpl = template.New(c.name).Funcs(helmFuncs(&tpl)).Option("missingkey=zero")
	names := sortedKeys(c.templates)
	for _, n := range names {
		if _, err := tpl.New(n).Parse(c.templates[n]); err != nil {
			return "", "", fmt.Errorf("parse error at (%s/templates/%s): %v", source, n, cleanTemplateError(err))
		}
	}
	data := map[string]any{
		"Values":       values,
		"Release":      map[string]any{"Name": release, "Namespace": ns, "Revision": revision, "Service": "Helm", "IsInstall": revision == 1, "IsUpgrade": revision > 1},
		"Chart":        map[string]any{"Name": c.name, "Version": c.version, "AppVersion": c.appVersion, "Description": c.description},
		"Capabilities": map[string]any{"KubeVersion": map[string]any{"Version": kubeVersion}},
	}
	var manifest strings.Builder
	notes := ""
	for _, n := range names {
		if strings.HasPrefix(path.Base(n), "_") {
			continue
		}
		var b strings.Builder
		if err := tpl.ExecuteTemplate(&b, n, data); err != nil {
			return "", "", fmt.Errorf("template: %s/templates/%s: %v", source, n, cleanTemplateError(err))
		}
		out := strings.ReplaceAll(b.String(), "<no value>", "")
		if n == "NOTES.txt" {
			notes = out
			continue
		}
		if strings.TrimSpace(out) == "" {
			continue
		}
		fmt.Fprintf(&manifest, "---\n# Source: %s/templates/%s\n%s\n", source, n, strings.Trim(out, "\n"))
	}
	return manifest.String(), notes, nil
}

func cleanTemplateError(err error) string {
	msg := err.Error()
	if i := strings.Index(msg, ": executing"); i >= 0 {
		return strings.TrimSpace(msg[i+1:])
	}
	return msg
}

func (s *Shell) helmCmd(cmd string, args []string, in *stream) (outcome, error) {
	w, err := s.world()
	if err != nil {
		return failure("Error: " + err.Error())
	}
	h := w.helm()
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" {
		return outcome{out: helmHelp}, nil
	}
	var sets []string
	var valueFiles []string
	var rest []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--set" && i+1 < len(args):
			sets = append(sets, strings.Split(args[i+1], ",")...)
			i++
		case strings.HasPrefix(a, "--set="):
			sets = append(sets, strings.Split(strings.TrimPrefix(a, "--set="), ",")...)
		case (a == "-f" || a == "--values") && i+1 < len(args):
			valueFiles = append(valueFiles, args[i+1])
			i++
		default:
			rest = append(rest, a)
		}
	}
	flags, pos := dockerFlags(rest, []string{"n", "namespace", "version", "o", "output", "revision", "timeout", "kube-context", "s", "show-only", "description", "repo", "d", "destination", "untardir", "name-template"})
	ns := firstNonEmpty(flags["n"], flags["namespace"])
	if len(pos) == 0 {
		return outcome{out: helmHelp}, nil
	}
	sub, pos := pos[0], pos[1:]
	switch sub {
	case "version":
		return outcome{out: "version.BuildInfo{Version:\"v3.17.1\", GitCommit:\"lab\", GoVersion:\"go1.27.3\"}\n"}, nil
	case "repo":
		if len(pos) == 0 {
			return failure("Error: helm repo add|list|update|remove")
		}
		switch pos[0] {
		case "add":
			if len(pos) < 3 {
				return failure("Error: \"helm repo add\" requires 2 arguments")
			}
			h.Repos[pos[1]] = pos[2]
			return outcome{out: "\"" + pos[1] + "\" has been added to your repositories\n"}, nil
		case "list", "ls":
			if len(h.Repos) == 0 {
				return failure("Error: no repositories to show")
			}
			t := table{header: []string{"NAME", "URL"}}
			for _, n := range sortedKeys(h.Repos) {
				t.add(n, h.Repos[n])
			}
			return outcome{out: t.render(false)}, nil
		case "update":
			var b strings.Builder
			b.WriteString("Hang tight while we grab the latest from your chart repositories...\n")
			for _, n := range sortedKeys(h.Repos) {
				b.WriteString("...Successfully got an update from the \"" + n + "\" chart repository\n")
			}
			b.WriteString("Update Complete. ⎈Happy Helming!⎈\n")
			return outcome{out: b.String()}, nil
		case "remove", "rm":
			for _, n := range pos[1:] {
				delete(h.Repos, n)
			}
			return outcome{out: "\"" + strings.Join(pos[1:], ", ") + "\" has been removed from your repositories\n"}, nil
		}
	case "search":
		t := table{header: []string{"NAME", "CHART VERSION", "APP VERSION", "DESCRIPTION"}}
		for _, ref := range sortedKeys(builtinCharts) {
			repo := strings.Split(ref, "/")[0]
			if h.Repos[repo] == "" || (len(pos) > 1 && !strings.Contains(ref, pos[1])) {
				continue
			}
			c, _ := s.loadChart(w, ref)
			t.add(ref, c.version, c.appVersion, c.description)
		}
		if len(t.rows) == 0 {
			return outcome{out: "No results found\n"}, nil
		}
		return outcome{out: t.render(false)}, nil
	case "create":
		if len(pos) == 0 {
			return failure("Error: \"helm create\" requires 1 argument")
		}
		return s.helmCreate(pos[0])
	case "dependency", "dep", "dependencies":
		return s.helmDependency(w, pos)
	case "package":
		return s.helmPackage(w, pos, flags)
	case "pull", "fetch":
		return s.helmPull(w, pos, flags)
	case "show", "inspect":
		if len(pos) < 2 {
			return failure("Error: helm show values|chart CHART")
		}
		c, err := s.loadChart(w, pos[1])
		if err != nil {
			return failure("Error: " + err.Error())
		}
		switch pos[0] {
		case "values":
			if c.valuesText != "" {
				return outcome{out: c.valuesText}, nil
			}
			return outcome{out: marshalYAML(c.values)}, nil
		case "readme":
			return outcome{out: c.readme}, nil
		case "all":
			return outcome{out: marshalYAML(c.meta) + "---\n" + firstNonEmpty(c.valuesText, marshalYAML(c.values))}, nil
		}
		return outcome{out: marshalYAML(c.meta)}, nil
	case "lint":
		ref := "."
		if len(pos) > 0 {
			ref = pos[0]
		}
		c, err := s.loadChart(w, ref)
		if err != nil {
			return outcome{out: "==> Linting " + ref + "\n[ERROR] " + err.Error() + "\n\nError: 1 chart(s) linted, 1 chart(s) failed\n", status: 1}, nil
		}
		if _, _, err := c.render("release-name", "default", 1, c.values); err != nil {
			return outcome{out: "==> Linting " + ref + "\n[ERROR] templates/: " + err.Error() + "\n\nError: 1 chart(s) linted, 1 chart(s) failed\n", status: 1}, nil
		}
		return outcome{out: "==> Linting " + ref + "\n[INFO] Chart.yaml: icon is recommended\n\n1 chart(s) linted, 0 chart(s) failed\n"}, nil
	}
	c := w.Cluster
	if c == nil {
		return failure("Error: Kubernetes cluster unreachable: Get \"http://localhost:8080/version\": dial tcp [::1]:8080: connect: connection refused\n(lab: kind create cluster first)")
	}
	if ns == "" {
		ns = firstNonEmpty(c.currentContext().Namespace, "default")
	}
	latest := func(name string) *HelmRelease {
		var out *HelmRelease
		for _, r := range h.Releases {
			if r.Name == name && r.NS == ns && (out == nil || r.Revision > out.Revision) {
				out = r
			}
		}
		return out
	}
	switch sub {
	case "install", "upgrade", "template":
		generate := flags["generate-name"] == "true" || flags["g"] == "true"
		if len(pos) == 1 && sub == "template" && !generate {
			pos = []string{"release-name", pos[0]}
		}
		if len(pos) < 2 && !(sub != "upgrade" && generate && len(pos) == 1) {
			return failure("Error: \"helm " + sub + "\" requires 2 arguments\n\nUsage:  helm " + sub + " [NAME] [CHART] [flags]")
		}
		name, ref := pos[0], pos[len(pos)-1]
		if generate {
			name = strings.TrimSuffix(path.Base(ref), ".tgz") + "-" + strconv.Itoa(1764504000+int(w.Clock))
		}
		prev := latest(name)
		if sub == "install" && prev != nil && prev.Status != "uninstalled" {
			return failure("Error: INSTALLATION FAILED: cannot re-use a name that is still in use")
		}
		if sub == "upgrade" && prev == nil && flags["install"] != "true" {
			return failure("Error: UPGRADE FAILED: \"" + name + "\" has no deployed releases")
		}
		chart, err := s.loadChart(w, ref)
		if err != nil {
			return failure("Error: " + strings.ToUpper(sub[:1]) + sub[1:] + " failed: " + err.Error())
		}
		values := asMap(deepCopy(chart.values))
		user := map[string]any{}
		if sub == "upgrade" && prev != nil && flags["reuse-values"] == "true" {
			user = asMap(deepCopy(prev.Values))
		}
		for _, f := range valueFiles {
			p, err := s.resolve(f)
			data, ok := s.state.Files[p]
			if err != nil || !ok {
				return failure("Error: open " + f + ": no such file or directory")
			}
			docs, err := parseYAMLDocuments(data)
			if err != nil {
				return failure("Error: failed to parse " + f + ": " + err.Error())
			}
			if len(docs) > 0 {
				mergeValues(user, asMap(deepCopy(docs[0])))
			}
		}
		for _, kv := range sets {
			k, v, ok := strings.Cut(kv, "=")
			if !ok {
				return failure("Error: failed parsing --set data: key \"" + kv + "\" has no value")
			}
			setValue(user, k, v)
		}
		mergeValues(values, user)
		revision := 1
		if prev != nil {
			revision = prev.Revision + 1
		}
		manifest, notes, err := chart.render(name, ns, revision, values)
		if err != nil {
			return failure("Error: " + map[string]string{"install": "INSTALLATION", "upgrade": "UPGRADE", "template": "template"}[sub] + " FAILED: " + err.Error())
		}
		if only := firstNonEmpty(flags["s"], flags["show-only"]); only != "" {
			if manifest, err = helmShowOnly(chart.name, manifest, only); err != nil {
				return failure("Error: " + err.Error())
			}
		}
		if sub == "template" {
			return outcome{out: manifest}, nil
		}
		if dry := flags["dry-run"]; dry != "" && dry != "false" {
			status := map[bool]string{true: "pending-install", false: "pending-upgrade"}[prev == nil || sub == "install"]
			var b strings.Builder
			fmt.Fprintf(&b, "NAME: %s\nLAST DEPLOYED: %s\nNAMESPACE: %s\nSTATUS: %s\nREVISION: %d\nTEST SUITE: None\nHOOKS:\nMANIFEST:\n%s", name, helmTime(w.Clock), ns, status, revision, manifest)
			if notes != "" {
				b.WriteString("\nNOTES:\n" + notes)
			}
			return outcome{out: b.String()}, nil
		}
		if flags["create-namespace"] == "true" && c.find("Namespace", "", ns) == nil {
			_, _ = c.store(w, &Object{Kind: "Namespace", Name: ns, Labels: map[string]string{"kubernetes.io/metadata.name": ns}}, "create", "")
		}
		action := map[bool]string{true: "INSTALLATION", false: "UPGRADE"}[prev == nil || prev.Status == "uninstalled"]
		if errText := s.helmApply(w, name, ns, manifest, prev); errText != "" {
			return failure("Error: " + action + " FAILED: " + errText)
		}
		var b strings.Builder
		if sub == "upgrade" && prev == nil {
			b.WriteString("Release \"" + name + "\" does not exist. Installing it now.\n")
		}
		desc := "Install complete"
		if revision > 1 {
			desc = "Upgrade complete"
		}
		rel := &HelmRelease{Name: name, NS: ns, Revision: revision, Status: "pending-" + strings.ToLower(strings.TrimSuffix(action, "ATION")), Chart: chart.name + "-" + chart.version, App: chart.appVersion, Values: user, Manifest: manifest, Updated: w.Clock, Notes: notes, Source: ref, Desc: desc}
		h.Releases = append(h.Releases, rel)
		atomic := flags["atomic"] == "true" || flags["rollback-on-failure"] == "true"
		if flags["wait"] == "true" || atomic {
			timeout := 300.0
			if t := flags["timeout"]; t != "" {
				if d, err := parseDuration(t); err == nil && d > 0 {
					timeout = d
				}
			}
			// the release that was deployed stays deployed until the new
			// one is ready; a failure leaves it in place
			if ok, _ := w.until(timeout, func() bool { return s.helmReady(w, rel) }); !ok {
				return s.helmFailed(w, rel, action, atomic)
			}
		} else {
			w.advance(1)
		}
		for _, r := range h.Releases {
			if r.Name == name && r.NS == ns && r.Status == "deployed" {
				r.Status = "superseded"
			}
		}
		rel.Status = "deployed"
		if sub == "upgrade" && prev != nil {
			b.WriteString("Release \"" + name + "\" has been upgraded. Happy Helming!\n")
		}
		fmt.Fprintf(&b, "NAME: %s\nLAST DEPLOYED: %s\nNAMESPACE: %s\nSTATUS: deployed\nREVISION: %d\nTEST SUITE: None\n", name, helmTime(w.Clock), ns, revision)
		if notes != "" {
			b.WriteString("NOTES:\n" + notes)
		}
		return outcome{out: b.String()}, nil
	case "list", "ls":
		t := table{header: []string{"NAME", "NAMESPACE", "REVISION", "UPDATED", "STATUS", "CHART", "APP VERSION"}}
		seen := map[string]bool{}
		rels := append([]*HelmRelease(nil), h.Releases...)
		sort.SliceStable(rels, func(i, j int) bool { return rels[i].Revision > rels[j].Revision })
		for _, r := range rels {
			key := r.NS + "/" + r.Name
			if seen[key] || (r.NS != ns && flags["A"] != "true" && flags["all-namespaces"] != "true") {
				continue
			}
			seen[key] = true
			if r.Status == "uninstalled" {
				continue
			}
			t.add(r.Name, r.NS, strconv.Itoa(r.Revision), helmListTime(r.Updated), r.Status, r.Chart, r.App)
		}
		sort.SliceStable(t.rows, func(i, j int) bool { return t.rows[i][0] < t.rows[j][0] })
		return outcome{out: t.render(false)}, nil
	case "history", "hist":
		if len(pos) == 0 {
			return failure("Error: \"helm history\" requires 1 argument")
		}
		t := table{header: []string{"REVISION", "UPDATED", "STATUS", "CHART", "APP VERSION", "DESCRIPTION"}}
		for _, r := range h.Releases {
			if r.Name == pos[0] && r.NS == ns {
				t.add(strconv.Itoa(r.Revision), helmTime(r.Updated), r.Status, r.Chart, r.App, r.Desc)
			}
		}
		if len(t.rows) == 0 {
			return failure("Error: release: not found")
		}
		return outcome{out: t.render(false)}, nil
	case "status":
		if len(pos) == 0 {
			return failure("Error: \"helm status\" requires 1 argument")
		}
		r := latest(pos[0])
		if r == nil || r.Status == "uninstalled" {
			return failure("Error: release: not found")
		}
		out := fmt.Sprintf("NAME: %s\nLAST DEPLOYED: %s\nNAMESPACE: %s\nSTATUS: %s\nREVISION: %d\nTEST SUITE: None\n", r.Name, helmTime(r.Updated), r.NS, r.Status, r.Revision)
		if r.Notes != "" {
			out += "NOTES:\n" + r.Notes
		}
		return outcome{out: out}, nil
	case "get":
		if len(pos) < 2 {
			return failure("Error: helm get values|manifest|notes RELEASE")
		}
		r := latest(pos[1])
		if r == nil || r.Status == "uninstalled" {
			return failure("Error: release: not found")
		}
		switch pos[0] {
		case "values":
			if flags["all"] == "true" || flags["a"] == "true" {
				chart, _ := s.loadChart(w, r.Source)
				all := map[string]any{}
				if chart != nil {
					all = asMap(deepCopy(chart.values))
				}
				return outcome{out: "COMPUTED VALUES:\n" + marshalYAML(mergeValues(all, asMap(deepCopy(r.Values))))}, nil
			}
			if len(r.Values) == 0 {
				return outcome{out: "USER-SUPPLIED VALUES:\nnull\n"}, nil
			}
			return outcome{out: "USER-SUPPLIED VALUES:\n" + marshalYAML(r.Values)}, nil
		case "manifest":
			return outcome{out: r.Manifest}, nil
		case "notes":
			return outcome{out: "NOTES:\n" + r.Notes}, nil
		}
	case "rollback":
		if len(pos) == 0 {
			return failure("Error: \"helm rollback\" requires at least 1 argument")
		}
		cur := latest(pos[0])
		if cur == nil {
			return failure("Error: release: not found")
		}
		want := cur.Revision - 1
		if len(pos) > 1 {
			want = asInt(pos[1], 0)
		}
		var target *HelmRelease
		for _, r := range h.Releases {
			if r.Name == pos[0] && r.NS == ns && r.Revision == want {
				target = r
			}
		}
		if target == nil || want < 1 {
			return failure(fmt.Sprintf("Error: release has no %d version", want))
		}
		if errText := s.helmApply(w, cur.Name, ns, target.Manifest, cur); errText != "" {
			return failure("Error: " + errText)
		}
		for _, r := range h.Releases {
			if r.Name == cur.Name && r.NS == ns && r.Status == "deployed" {
				r.Status = "superseded"
			}
		}
		rel := *target
		rel.Revision, rel.Status, rel.Updated, rel.Desc = cur.Revision+1, "deployed", w.Clock, fmt.Sprintf("Rollback to %d", want)
		h.Releases = append(h.Releases, &rel)
		w.advance(1)
		return outcome{out: "Rollback was a success! Happy Helming!\n"}, nil
	case "uninstall", "delete", "del":
		if len(pos) == 0 {
			return failure("Error: \"helm uninstall\" requires at least 1 argument")
		}
		r := latest(pos[0])
		if r == nil || r.Status == "uninstalled" {
			return failure("Error: uninstall: Release not loaded: " + pos[0] + ": release: not found")
		}
		s.helmApply(w, r.Name, ns, "", r)
		for _, x := range h.Releases {
			if x.Name == r.Name && x.NS == ns {
				x.Status = "uninstalled"
			}
		}
		if flags["keep-history"] != "true" {
			var kept []*HelmRelease
			for _, x := range h.Releases {
				if !(x.Name == r.Name && x.NS == ns) {
					kept = append(kept, x)
				}
			}
			h.Releases = kept
		}
		w.advance(2)
		return outcome{out: "release \"" + r.Name + "\" uninstalled\n"}, nil
	}
	return failure("Error: unknown command \"" + sub + "\" for \"helm\"")
}

const helmHelp = `helm against the lab's simulated cluster.

  repo add lab https://charts.lab.example · repo list|update · search repo lab
  create NAME · lint DIR · show values|chart|readme|all CHART · package DIR · pull lab/web [--untar]
  template [NAME] CHART [-f values.yaml] [--set k=v] [-s templates/x.yaml]
  install NAME CHART [-n NS] [--create-namespace] [-f FILE] [--set k=v] [--wait] [--atomic]
          [--timeout 5m] [--dry-run] [--generate-name]
  upgrade [--install] NAME CHART [--reuse-values] · rollback NAME [REVISION] · uninstall NAME
  list [-A] · history NAME · status NAME · get values [--all]|manifest|notes NAME
  dependency list|update|build CHART   (dependencies from lab repos or file://../chart)

CHART is a chart directory in /lab (Chart.yaml, values.yaml, templates/) or lab/web, lab/redis.
Templates use Go text/template with .Values, .Release, .Chart and include, toYaml, nindent,
indent, quote, default, required, trunc, trimSuffix, printf, b64enc.
`

// helmApply converges the cluster on a release's manifest: objects in it are
// applied, objects of the previous revision that are gone are deleted.
func (s *Shell) helmApply(w *World, release, ns, manifest string, prev *HelmRelease) string {
	c := w.Cluster
	keep := map[string]bool{}
	if manifest != "" {
		docs, err := parseYAMLDocuments(manifest)
		if err != nil {
			return err.Error()
		}
		ka := kubeArgs{ns: ns, flags: map[string]string{}}
		var objects []*Object
		for _, d := range docs {
			m := asMap(deepCopy(d))
			if m == nil {
				continue
			}
			o, err := c.objectFrom(w, m, ka, release, "apply")
			if err != nil {
				return err.Error()
			}
			if o.Labels == nil {
				o.Labels = map[string]string{}
			}
			o.Labels["app.kubernetes.io/managed-by"] = "Helm"
			if o.Annotations == nil {
				o.Annotations = map[string]string{}
			}
			o.Annotations["meta.helm.sh/release-name"] = release
			o.Annotations["meta.helm.sh/release-namespace"] = ns
			if existing := c.find(o.Kind, o.NS, o.Name); existing != nil && existing.Annotations["meta.helm.sh/release-name"] != release {
				return fmt.Sprintf("rendered manifests contain a resource that already exists. Unable to continue with install: %s %q in namespace %q exists and cannot be imported into the current release: invalid ownership metadata; annotation validation error: missing key \"meta.helm.sh/release-name\": must be set to %q", o.Kind, o.Name, o.NS, release)
			}
			objects = append(objects, o)
		}
		for _, o := range objects {
			if _, err := c.store(w, o, "apply", release); err != nil {
				return err.Error()
			}
			keep[o.Kind+"/"+o.NS+"/"+o.Name] = true
		}
	}
	if prev != nil {
		docs, _ := parseYAMLDocuments(prev.Manifest)
		for _, d := range docs {
			m := asMap(d)
			k, _ := lookupKind(asString(m["kind"]))
			name := asString(dig(m, "metadata", "name"))
			objNS := ""
			if k.Namespaced {
				objNS = firstNonEmpty(asString(dig(m, "metadata", "namespace")), ns)
			}
			if !keep[k.Kind+"/"+objNS+"/"+name] {
				if o := c.find(k.Kind, objNS, name); o != nil {
					c.deleteObject(w, o)
				}
			}
		}
	}
	return ""
}

func (s *Shell) helmReady(w *World, r *HelmRelease) bool {
	c := w.Cluster
	c.refreshStatus(w)
	docs, _ := parseYAMLDocuments(r.Manifest)
	for _, d := range docs {
		m := asMap(d)
		k, _ := lookupKind(asString(m["kind"]))
		o := c.find(k.Kind, r.NS, asString(dig(m, "metadata", "name")))
		if o == nil {
			return false
		}
		switch o.Kind {
		case "Deployment":
			// every replica must run the new template, not just any ready pod
			want := asInt(o.Spec["replicas"], 1)
			if asInt(o.Status["updatedReplicas"], 0) < want || asInt(o.Status["availableReplicas"], 0) < want || asInt(o.Status["replicas"], 0) > want {
				return false
			}
		case "StatefulSet":
			if asInt(o.Status["readyReplicas"], 0) < asInt(o.Spec["replicas"], 1) {
				return false
			}
		case "Job":
			if asInt(o.Status["succeeded"], 0) < asInt(o.Spec["completions"], 1) {
				return false
			}
		}
	}
	return true
}

func (s *Shell) helmCreate(name string) (outcome, error) {
	dir, err := s.resolve(name)
	if err != nil {
		return failure("Error: " + err.Error())
	}
	if s.state.Dirs[dir] {
		return failure("Error: file '" + dir + "' already exists")
	}
	for _, d := range []string{dir, dir + "/templates", dir + "/charts"} {
		s.state.Dirs[d] = true
	}
	base := path.Base(dir)
	files := map[string]string{
		"Chart.yaml":                "apiVersion: v2\nname: " + base + "\ndescription: A Helm chart for Kubernetes\ntype: application\nversion: 0.1.0\nappVersion: \"1.27.3\"\n",
		"values.yaml":               "replicaCount: 1\n\nimage:\n  repository: nginx\n  pullPolicy: IfNotPresent\n  tag: \"\"\n\nservice:\n  type: ClusterIP\n  port: 80\n\nresources: {}\n",
		"templates/_helpers.tpl":    "{{- define \"" + base + ".fullname\" -}}\n{{- if contains .Chart.Name .Release.Name }}{{ .Release.Name | trunc 63 | trimSuffix \"-\" }}{{- else }}{{ printf \"%s-%s\" .Release.Name .Chart.Name | trunc 63 | trimSuffix \"-\" }}{{- end }}\n{{- end }}\n\n{{- define \"" + base + ".selectorLabels\" -}}\napp.kubernetes.io/name: {{ .Chart.Name }}\napp.kubernetes.io/instance: {{ .Release.Name }}\n{{- end }}\n",
		"templates/deployment.yaml": "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: {{ include \"" + base + ".fullname\" . }}\nspec:\n  replicas: {{ .Values.replicaCount }}\n  selector:\n    matchLabels:\n      {{- include \"" + base + ".selectorLabels\" . | nindent 6 }}\n  template:\n    metadata:\n      labels:\n        {{- include \"" + base + ".selectorLabels\" . | nindent 8 }}\n    spec:\n      containers:\n      - name: {{ .Chart.Name }}\n        image: \"{{ .Values.image.repository }}:{{ .Values.image.tag | default .Chart.AppVersion }}\"\n        imagePullPolicy: {{ .Values.image.pullPolicy }}\n        ports:\n        - name: http\n          containerPort: 80\n        readinessProbe:\n          httpGet:\n            path: /\n            port: http\n        resources:\n          {{- toYaml .Values.resources | nindent 10 }}\n",
		"templates/service.yaml":    "apiVersion: v1\nkind: Service\nmetadata:\n  name: {{ include \"" + base + ".fullname\" . }}\nspec:\n  type: {{ .Values.service.type }}\n  ports:\n  - port: {{ .Values.service.port }}\n    targetPort: http\n    name: http\n  selector:\n    {{- include \"" + base + ".selectorLabels\" . | nindent 4 }}\n",
		"templates/NOTES.txt":       "Get the application URL by running:\n  kubectl port-forward svc/{{ include \"" + base + ".fullname\" . }} 8080:{{ .Values.service.port }}\n  curl http://localhost:8080/\n",
		".helmignore":               ".git/\n*.swp\n",
	}
	for _, f := range sortedKeys(files) {
		if err := s.store(dir+"/"+f, files[f]); err != nil {
			return failure("Error: " + err.Error())
		}
	}
	return outcome{out: "Creating " + name + "\n"}, nil
}
