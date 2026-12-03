package main

// The parts of helm around a release's life: --wait/--atomic failures and
// their rollback, template --show-only, chart dependencies, package and
// pull. A packaged chart is a lab text file standing in for the .tgz: the
// lab's files are text, so the archive keeps the chart's files as JSON
// behind a marker line.
import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"
)

const helmArchiveMagic = "GopherForge lab chart archive (stands in for a .tgz)\n"

var helmEpoch = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

// helmTime is how helm status and history print a time (time.ANSIC).
func helmTime(t float64) string {
	return helmEpoch.Add(time.Duration(t) * time.Second).Format(time.ANSIC)
}

// helmListTime is how helm list prints one (Go's time.Time String).
func helmListTime(t float64) string {
	return helmEpoch.Add(time.Duration(t*1e6) * time.Microsecond).String()
}

// helmFailed records a release that did not become ready in time. With
// --atomic an install is uninstalled and an upgrade rolled back, as helm does.
func (s *Shell) helmFailed(w *World, rel *HelmRelease, action string, atomic bool) (outcome, error) {
	h := w.helm()
	rel.Status = "failed"
	rel.Desc = map[string]string{"INSTALLATION": "Release", "UPGRADE": "Upgrade"}[action] + " \"" + rel.Name + "\" failed: context deadline exceeded"
	if !atomic {
		return failure("Error: " + action + " FAILED: context deadline exceeded")
	}
	// roll back to the newest revision that succeeded
	var good *HelmRelease
	for _, r := range h.Releases {
		if r.Name == rel.Name && r.NS == rel.NS && (r.Status == "deployed" || r.Status == "superseded") && (good == nil || r.Revision > good.Revision) {
			good = r
		}
	}
	if good == nil {
		s.helmApply(w, rel.Name, rel.NS, "", rel)
		var kept []*HelmRelease
		for _, r := range h.Releases {
			if !(r.Name == rel.Name && r.NS == rel.NS) {
				kept = append(kept, r)
			}
		}
		h.Releases = kept
		return failure("Error: " + action + " FAILED: release " + rel.Name + " failed, and has been uninstalled due to atomic being set: context deadline exceeded")
	}
	s.helmApply(w, rel.Name, rel.NS, good.Manifest, rel)
	for _, r := range h.Releases {
		if r.Name == rel.Name && r.NS == rel.NS && r.Status == "deployed" {
			r.Status = "superseded"
		}
	}
	back := *good
	back.Revision, back.Status, back.Updated, back.Desc = rel.Revision+1, "deployed", w.Clock, fmt.Sprintf("Rollback to %d", good.Revision)
	h.Releases = append(h.Releases, &back)
	w.advance(1)
	return failure("Error: " + action + " FAILED: release " + rel.Name + " failed, and has been rolled back due to atomic being set: context deadline exceeded")
}

// helmShowOnly keeps the rendered documents of one template, for
// helm template -s templates/service.yaml.
func helmShowOnly(chart, manifest, only string) (string, error) {
	var kept []string
	for _, doc := range strings.Split(manifest, "---\n") {
		source := strings.TrimPrefix(strings.SplitN(doc, "\n", 2)[0], "# Source: ")
		if source == chart+"/"+only || source == only {
			kept = append(kept, doc)
		}
	}
	if len(kept) == 0 {
		return "", fmt.Errorf("could not find template %s in chart", only)
	}
	return "---\n" + strings.Join(kept, "---\n"), nil
}

// helmDependencyCondition returns the condition a Chart.yaml dependency
// is enabled by, such as redis.enabled.
func helmDependencyCondition(meta map[string]any, name string) string {
	for _, d := range asList(meta["dependencies"]) {
		dm := asMap(d)
		if firstNonEmpty(asString(dm["alias"]), asString(dm["name"])) == name {
			return asString(dm["condition"])
		}
	}
	return ""
}

// helmDependency runs helm dependency list|update|build CHART.
func (s *Shell) helmDependency(w *World, pos []string) (outcome, error) {
	if len(pos) == 0 {
		return failure("Error: helm dependency list|update|build CHART")
	}
	verb, chartDir := pos[0], "."
	if len(pos) > 1 {
		chartDir = pos[1]
	}
	dir, err := s.resolve(chartDir)
	chartYAML, ok := s.state.Files[dir+"/Chart.yaml"]
	if err != nil || !ok {
		return failure("Error: could not find Chart.yaml in " + chartDir)
	}
	docs, err := parseYAMLDocuments(chartYAML)
	if err != nil || len(docs) == 0 {
		return failure("Error: cannot load Chart.yaml: " + fmt.Sprint(err))
	}
	deps := asList(asMap(docs[0])["dependencies"])
	switch verb {
	case "list", "ls":
		if len(deps) == 0 {
			return outcome{out: "WARNING: no dependencies at " + path.Join(chartDir, "charts") + "\n"}, nil
		}
		t := table{header: []string{"NAME", "VERSION", "REPOSITORY", "STATUS"}}
		for _, d := range deps {
			dm := asMap(d)
			status := "missing"
			for f := range s.state.Files {
				archived, ok := strings.CutPrefix(f, dir+"/charts/"+asString(dm["name"])+"-")
				if ok && strings.HasSuffix(archived, ".tgz") && helmVersionMatches(asString(dm["version"]), strings.TrimSuffix(archived, ".tgz")) {
					status = "ok"
				}
			}
			if status == "missing" && s.state.Dirs[dir+"/charts/"+asString(dm["name"])] {
				status = "unpacked"
			}
			t.add(asString(dm["name"]), asString(dm["version"]), asString(dm["repository"]), status)
		}
		return outcome{out: t.render(false) + "\n"}, nil
	case "update", "up", "build":
	default:
		return failure("Error: unknown command \"" + verb + "\" for \"helm dependency\"")
	}
	h := w.helm()
	var b strings.Builder
	if verb != "build" {
		b.WriteString("Hang tight while we grab the latest from your chart repositories...\n")
		for _, n := range sortedKeys(h.Repos) {
			b.WriteString("...Successfully got an update from the \"" + n + "\" chart repository\n")
		}
		b.WriteString("Update Complete. ⎈Happy Helming!⎈\n")
	}
	fmt.Fprintf(&b, "Saving %d charts\n", len(deps))
	var lock []any
	for _, d := range deps {
		dm := asMap(d)
		name, version, repoURL := asString(dm["name"]), asString(dm["version"]), asString(dm["repository"])
		files, err := s.helmDependencyFiles(w, dir, name, version, repoURL)
		if err != nil {
			return outcome{out: b.String(), err: "Error: " + err.Error() + "\n", status: 1}, nil
		}
		c, err := chartFromFiles(files)
		if err != nil {
			return outcome{out: b.String(), err: "Error: " + err.Error() + "\n", status: 1}, nil
		}
		if strings.HasPrefix(repoURL, "file://") {
			b.WriteString("Dependency " + name + " did not declare a repository. Assuming it exists in the charts directory\n")
		} else {
			b.WriteString("Downloading " + name + " from repo " + repoURL + "\n")
		}
		if err := s.helmWriteArchive(dir+"/charts", c.name+"-"+c.version+".tgz", files); err != nil {
			return outcome{out: b.String(), err: "Error: " + err.Error() + "\n", status: 1}, nil
		}
		lock = append(lock, map[string]any{"name": name, "repository": repoURL, "version": c.version})
	}
	b.WriteString("Deleting outdated charts\n")
	lockDoc := map[string]any{"dependencies": lock, "digest": "sha256:" + hashOf("chart.lock", chartYAML), "generated": helmEpoch.Add(time.Duration(w.Clock) * time.Second).Format(time.RFC3339Nano)}
	if err := s.store(dir+"/Chart.lock", marshalYAML(lockDoc)); err != nil {
		return failure("Error: " + err.Error())
	}
	return outcome{out: b.String()}, nil
}

// helmDependencyFiles finds a dependency's chart: in an added repository
// of the lab's built-in charts, or a local file:// chart directory.
func (s *Shell) helmDependencyFiles(w *World, dir, name, version, repoURL string) (map[string]string, error) {
	if local, ok := strings.CutPrefix(repoURL, "file://"); ok {
		p, err := s.resolve(path.Join(dir, local))
		if err != nil || !s.state.Dirs[p] {
			return nil, fmt.Errorf("directory %s not found", path.Join(dir, local))
		}
		files := map[string]string{}
		for f, v := range s.state.Files {
			if strings.HasPrefix(f, p+"/") {
				files[strings.TrimPrefix(f, p+"/")] = v
			}
		}
		return files, nil
	}
	repo := ""
	for n, url := range w.helm().Repos {
		if url == repoURL || strings.TrimSuffix(url, "/") == strings.TrimSuffix(repoURL, "/") || repoURL == "@"+n || repoURL == "alias:"+n {
			repo = n
		}
	}
	if repo == "" {
		return nil, fmt.Errorf("no repository definition for %s. Please add the missing repos via 'helm repo add'", repoURL)
	}
	files, ok := builtinCharts[repo+"/"+name]
	if !ok {
		return nil, fmt.Errorf("can't get a valid version for 1 subchart(s): \"%s\" (repository %q, version %q)", name, repoURL, version)
	}
	c, err := chartFromFiles(files)
	if err != nil {
		return nil, err
	}
	if !helmVersionMatches(version, c.version) {
		return nil, fmt.Errorf("can't get a valid version for 1 subchart(s): \"%s\" (repository %q, version %q)", name, repoURL, version)
	}
	return files, nil
}

// helmVersionMatches accepts an exact version, an x wildcard, ~ and ^
// ranges, and >= lower bounds: the constraints charts commonly use.
func helmVersionMatches(constraint, version string) bool {
	constraint = strings.TrimSpace(constraint)
	if constraint == "" || constraint == "*" || constraint == version {
		return true
	}
	parts := func(v string) []string { return strings.Split(strings.TrimPrefix(v, "v"), ".") }
	have := parts(version)
	switch {
	case strings.HasPrefix(constraint, ">="):
		want := parts(strings.TrimSpace(strings.TrimPrefix(constraint, ">=")))
		for i := 0; i < len(want) && i < len(have); i++ {
			a, b := asInt(have[i], 0), asInt(want[i], 0)
			if a != b {
				return a > b
			}
		}
		return true
	case strings.HasPrefix(constraint, "^"):
		return parts(constraint[1:])[0] == have[0]
	case strings.HasPrefix(constraint, "~"):
		want := parts(constraint[1:])
		return want[0] == have[0] && (len(want) < 2 || len(have) < 2 || want[1] == have[1])
	}
	want := parts(constraint)
	for i, p := range want {
		if p == "x" || p == "*" {
			return true
		}
		if i >= len(have) || p != have[i] {
			return false
		}
	}
	return true
}

// helmWriteArchive saves chart files as a lab chart archive.
func (s *Shell) helmWriteArchive(dir, name string, files map[string]string) error {
	if !s.state.Dirs[dir] {
		if err := s.mkdirAll(dir); err != nil {
			return err
		}
	}
	data, err := json.Marshal(files)
	if err != nil {
		return err
	}
	return s.store(dir+"/"+name, helmArchiveMagic+string(data)+"\n")
}

// helmPackage writes CHART-VERSION.tgz for a chart directory.
func (s *Shell) helmPackage(w *World, pos []string, flags map[string]string) (outcome, error) {
	if len(pos) == 0 {
		return failure("Error: need at least one argument, the path to the chart")
	}
	var out strings.Builder
	for _, ref := range pos {
		dir, err := s.resolve(ref)
		if err != nil || !s.state.Dirs[dir] {
			return failure("Error: stat " + ref + ": no such file or directory")
		}
		files := map[string]string{}
		for p, v := range s.state.Files {
			if strings.HasPrefix(p, dir+"/") {
				files[strings.TrimPrefix(p, dir+"/")] = v
			}
		}
		c, err := chartFromFiles(files)
		if err != nil {
			return failure("Error: " + err.Error())
		}
		version := firstNonEmpty(flags["version"], c.version)
		if flags["version"] != "" || flags["app-version"] != "" {
			c.meta["version"] = version
			if v := flags["app-version"]; v != "" {
				c.meta["appVersion"] = v
			}
			files["Chart.yaml"] = marshalYAML(c.meta)
		}
		dest := s.state.Cwd
		if d := firstNonEmpty(flags["d"], flags["destination"]); d != "" {
			if dest, err = s.resolve(d); err != nil {
				return failure("Error: " + err.Error())
			}
		}
		name := c.name + "-" + version + ".tgz"
		if err := s.helmWriteArchive(dest, name, files); err != nil {
			return failure("Error: " + err.Error())
		}
		out.WriteString("Successfully packaged chart and saved it to: " + dest + "/" + name + "\n")
	}
	return outcome{out: out.String()}, nil
}

// helmPull downloads a repository chart as an archive, or unpacks it with
// --untar.
func (s *Shell) helmPull(w *World, pos []string, flags map[string]string) (outcome, error) {
	if len(pos) == 0 {
		return failure("Error: \"helm pull\" requires at least 1 argument")
	}
	files, ok := builtinCharts[pos[0]]
	repo := strings.Split(pos[0], "/")[0]
	if !ok || w.helm().Repos[repo] == "" {
		if !ok && w.helm().Repos[repo] != "" {
			return failure("Error: chart \"" + strings.TrimPrefix(pos[0], repo+"/") + "\" not found in " + repo + " index. (try 'helm repo update')")
		}
		return failure("Error: repo " + repo + " not found")
	}
	c, err := chartFromFiles(files)
	if err != nil {
		return failure("Error: " + err.Error())
	}
	if v := flags["version"]; v != "" && !helmVersionMatches(v, c.version) {
		return failure("Error: chart \"" + c.name + "\" matching " + v + " not found in " + repo + " index. (try 'helm repo update'). no chart version found for " + c.name + "-" + v)
	}
	dest := s.state.Cwd
	if d := firstNonEmpty(flags["d"], flags["destination"], flags["untardir"]); d != "" {
		if dest, err = s.resolve(d); err != nil {
			return failure("Error: " + err.Error())
		}
	}
	if flags["untar"] != "true" {
		if err := s.helmWriteArchive(dest, c.name+"-"+c.version+".tgz", files); err != nil {
			return failure("Error: " + err.Error())
		}
		return outcome{}, nil
	}
	root := dest + "/" + c.name
	if s.state.Dirs[root] {
		return failure("Error: failed to untar: a file or directory with the name " + root + " already exists")
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		p := root + "/" + n
		if err := s.mkdirAll(path.Dir(p)); err != nil {
			return failure("Error: " + err.Error())
		}
		if err := s.store(p, files[n]); err != nil {
			return failure("Error: " + err.Error())
		}
	}
	return outcome{}, nil
}
