package main

// kubectl commands learners reach for when they move from imperative
// commands to manifests: diff before apply, kustomize to render a directory,
// get --raw for the health endpoints, and api-resources in its other
// output formats.
import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// kubeDiff compares what `kubectl apply -f` would send with the live
// objects, like kubectl diff: a unified diff of the two manifests per object,
// exit status 1 when anything differs and 0 when nothing would change.
func (s *Shell) kubeDiff(w *World, ka kubeArgs, in *stream) (outcome, error) {
	c := w.Cluster
	if len(ka.files) == 0 && ka.flags["kustomize"] == "" {
		return outcome{err: "error: must specify one of -f and -k\n", status: 2}, nil
	}
	srcs, err := s.readManifests(ka, in)
	if err != nil {
		return outcome{err: "error: " + err.Error() + "\n", status: 2}, nil
	}
	var out, errs strings.Builder
	for _, src := range srcs {
		docs, err := parseManifest(src)
		if err != nil {
			return outcome{err: "error: " + err.Error() + "\n", status: 2}, nil
		}
		for _, doc := range docs {
			o, err := c.objectFrom(w, doc, ka, src.name, "apply")
			if err != nil {
				return outcome{out: out.String(), err: err.Error() + "\n", status: 2}, nil
			}
			live, merged := "", ""
			existing := c.find(o.Kind, o.NS, o.Name)
			if existing != nil {
				live = marshalYAML(withoutStatus(c.manifest(w, existing)))
				merged = marshalYAML(withoutStatus(c.manifest(w, c.mergedForDiff(existing, o))))
			} else {
				o.UID, o.APIVersion = "", kindByName(o.Kind).APIVersion
				m := c.manifest(w, o)
				meta := asMap(m["metadata"])
				delete(meta, "uid")
				delete(meta, "resourceVersion")
				meta["creationTimestamp"] = c.timestamp(w.Clock)
				merged = marshalYAML(withoutStatus(m))
			}
			if live == merged {
				continue
			}
			out.WriteString(kubeDiffText(c, w, o, live, merged))
		}
	}
	if out.Len() == 0 {
		return outcome{err: errs.String()}, nil
	}
	return outcome{out: out.String(), err: errs.String(), status: 1}, nil
}

// mergedForDiff is the object as it would be stored after an apply: the
// manifest's spec, data and metadata over the live identity and status.
func (c *Cluster) mergedForDiff(existing, desired *Object) *Object {
	merged := *existing
	merged.Labels, merged.Annotations = desired.Labels, desired.Annotations
	if desired.Spec != nil || existing.Kind != "ConfigMap" && existing.Kind != "Secret" {
		merged.Spec = asMap(deepCopy(desired.Spec))
	}
	merged.Data = desired.Data
	if desired.Extra != nil {
		merged.Extra = desired.Extra
	}
	if merged.Spec != nil {
		if existing.Kind == "Service" {
			// the server keeps the allocated address and node ports
			merged.Spec["clusterIP"] = existing.Spec["clusterIP"]
			if merged.Spec["type"] == nil {
				merged.Spec["type"] = existing.Spec["type"]
			}
			for i, p := range asList(merged.Spec["ports"]) {
				if i < len(asList(existing.Spec["ports"])) {
					old := asMap(asList(existing.Spec["ports"])[i])
					pm := asMap(p)
					for _, key := range []string{"nodePort", "protocol", "targetPort"} {
						if pm[key] == nil && old[key] != nil {
							pm[key] = old[key]
						}
					}
				}
			}
		}
		if existing.Kind == "Deployment" {
			for _, key := range []string{"strategy", "replicas"} {
				if merged.Spec[key] == nil {
					merged.Spec[key] = existing.Spec[key]
				}
			}
		}
		if existing.Kind == "Pod" {
			for _, key := range []string{"nodeName", "restartPolicy"} {
				if merged.Spec[key] == nil {
					merged.Spec[key] = existing.Spec[key]
				}
			}
		}
	}
	if !equalValues(existing.Spec, merged.Spec) {
		merged.Generation++
	}
	return &merged
}

func withoutStatus(m map[string]any) map[string]any {
	delete(m, "status")
	return m
}

// kubeDiffText renders one object's difference the way kubectl diff runs
// diff -u -N over two temporary directories.
func kubeDiffText(c *Cluster, w *World, o *Object, live, merged string) string {
	k := kindByName(o.Kind)
	group, version := "", k.APIVersion
	if g, v, ok := strings.Cut(k.APIVersion, "/"); ok {
		group, version = g+".", v
	}
	file := group + version + "." + o.Kind + "." + firstNonEmpty(o.NS, "") + "." + o.Name
	if o.NS == "" {
		file = group + version + "." + o.Kind + "." + o.Name
	}
	stamp := strings.Replace(strings.TrimSuffix(c.timestamp(w.Clock), "Z"), "T", " ", 1) + ".000000000 +0000"
	livePath, mergedPath := "/tmp/LIVE-2364879812/"+file, "/tmp/MERGED-1897362214/"+file
	body := unified(file, live, merged, "0000000", "1111111", false)
	if i := strings.Index(body, "\n@@"); i >= 0 {
		body = body[i+1:]
	}
	return "diff -u -N " + livePath + " " + mergedPath + "\n--- " + livePath + "\t" + stamp + "\n+++ " + mergedPath + "\t" + stamp + "\n" + body
}

// kubeKustomize renders a kustomization directory like kubectl kustomize.
func (s *Shell) kubeKustomize(dir string) (outcome, error) {
	if dir == "" {
		dir = "."
	}
	srcs, err := s.kustomizeBuild(dir)
	if err != nil {
		return failure("error: " + err.Error())
	}
	var docs []map[string]any
	for _, src := range srcs {
		parsed, err := parseManifest(src)
		if err != nil {
			return failure("error: " + err.Error())
		}
		docs = append(docs, parsed...)
	}
	// kustomize emits namespaces first, then everything else by kind and name
	order := func(d map[string]any) string {
		kind := asString(d["kind"])
		rank := "5"
		switch kind {
		case "Namespace":
			rank = "0"
		case "ServiceAccount", "Role", "ClusterRole", "RoleBinding", "ClusterRoleBinding":
			rank = "1"
		case "ConfigMap", "Secret":
			rank = "2"
		case "Service":
			rank = "3"
		}
		return rank + kind + "/" + asString(dig(d, "metadata", "name"))
	}
	sort.SliceStable(docs, func(i, j int) bool { return order(docs[i]) < order(docs[j]) })
	var b strings.Builder
	for i, d := range docs {
		if i > 0 {
			b.WriteString("---\n")
		}
		b.WriteString(marshalYAML(d))
	}
	return outcome{out: b.String()}, nil
}

// kubeRaw answers kubectl get --raw for the API server's plain endpoints.
func kubeRaw(c *Cluster, path string) (outcome, error) {
	switch strings.TrimSuffix(path, "/") {
	case "/healthz", "/readyz", "/livez":
		return outcome{out: "ok"}, nil
	case "/readyz?verbose", "/healthz?verbose", "/livez?verbose":
		return outcome{out: "[+]ping ok\n[+]log ok\n[+]etcd ok\n[+]poststarthook/start-apiserver-admission-initializer ok\n" + strings.TrimPrefix(path, "/")[:5] + " check passed\n"}, nil
	case "/version":
		minor := strings.Split(strings.TrimPrefix(c.Version, "v"), ".")
		return outcome{out: fmt.Sprintf("{\n  \"major\": \"1\",\n  \"minor\": %q,\n  \"emulationMajor\": \"1\",\n  \"emulationMinor\": %q,\n  \"gitVersion\": %q,\n  \"goVersion\": \"go1.24.6\",\n  \"compiler\": \"gc\",\n  \"platform\": \"linux/arm64\"\n}", minor[1], minor[1], c.Version)}, nil
	case "/api":
		return outcome{out: `{"kind":"APIVersions","versions":["v1"],"serverAddressByClientCIDRs":[{"clientCIDR":"0.0.0.0/0","serverAddress":"172.18.0.2:6443"}]}`}, nil
	}
	return outcome{err: "Error from server (NotFound): the server could not find the requested resource\n", status: 1}, nil
}

// apiResources prints kubectl api-resources, including -o name and -o wide.
func apiResources(ka kubeArgs) outcome {
	var kinds []kindInfo
	for _, k := range kindTable {
		if k.Kind == "Event" || k.Kind == "Endpoints" {
			continue
		}
		if ns := ka.flags["namespaced"]; ns != "" && ns != strconv.FormatBool(k.Namespaced) {
			continue
		}
		if g, set := ka.flags["api-group"]; set && (g == "" && strings.Contains(k.APIVersion, "/") || g != "" && !strings.HasPrefix(k.APIVersion, g+"/")) {
			continue
		}
		kinds = append(kinds, k)
	}
	if ka.flags["sort-by"] == "name" {
		sort.SliceStable(kinds, func(i, j int) bool { return kinds[i].Plural < kinds[j].Plural })
	}
	switch ka.flags["output"] {
	case "name":
		var b strings.Builder
		for _, k := range kinds {
			name := k.Plural
			if g, _, ok := strings.Cut(k.APIVersion, "/"); ok {
				name += "." + g
			}
			b.WriteString(name + "\n")
		}
		return outcome{out: b.String()}
	case "wide":
		t := table{header: []string{"NAME", "SHORTNAMES", "APIVERSION", "NAMESPACED", "KIND", "VERBS", "CATEGORIES"}}
		for _, k := range kinds {
			verbs := "create,delete,deletecollection,get,list,patch,update,watch"
			if k.ReadOnly {
				verbs = "get,list,watch"
			}
			category := ""
			switch k.Kind {
			case "Pod", "Service", "Deployment", "ReplicaSet", "StatefulSet", "DaemonSet", "Job", "CronJob", "HorizontalPodAutoscaler", "ReplicationController":
				category = "all"
			}
			t.add(k.Plural, strings.Join(k.Short, ","), k.APIVersion, strconv.FormatBool(k.Namespaced), k.Kind, "["+strings.ReplaceAll(verbs, ",", " ")+"]", category)
		}
		return outcome{out: t.render(ka.flags["no-headers"] == "true")}
	}
	t := table{header: []string{"NAME", "SHORTNAMES", "APIVERSION", "NAMESPACED", "KIND"}}
	for _, k := range kinds {
		t.add(k.Plural, strings.Join(k.Short, ","), k.APIVersion, strconv.FormatBool(k.Namespaced), k.Kind)
	}
	return outcome{out: t.render(ka.flags["no-headers"] == "true")}
}
