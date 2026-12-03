package main

// kubectl against the simulated cluster. Messages, tables and exit codes
// follow the real client closely enough that what is learned here transfers.
import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func decodeBase64(s string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	return string(b), err
}

var dnsSubdomain = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)
var dnsLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

type kubeArgs struct {
	flags map[string]string
	pos   []string
	after []string // after --
	files []string
	ns    string
	all   bool
}

func (s *Shell) kubectl(cmd string, args []string, in *stream) (outcome, error) {
	w, err := s.world()
	if err != nil {
		return failure("error: " + err.Error())
	}
	ka := kubeArgs{}
	before := args
	for i, a := range args {
		if a == "--" {
			before, ka.after = args[:i], args[i+1:]
			break
		}
	}
	// -f may repeat; collect before generic flag parsing. For logs it means
	// --follow, as in kubectl logs -f deploy/web.
	follow := len(before) > 0 && before[0] == "logs"
	var rest []string
	for i := 0; i < len(before); i++ {
		a := before[i]
		switch {
		case follow && a == "-f":
			rest = append(rest, "--follow")
		case (a == "-f" || a == "--filename") && i+1 < len(before):
			ka.files = append(ka.files, before[i+1])
			i++
		case strings.HasPrefix(a, "--filename="):
			ka.files = append(ka.files, strings.TrimPrefix(a, "--filename="))
		case strings.HasPrefix(a, "-f") && len(a) > 2 && !strings.HasPrefix(a, "--"):
			ka.files = append(ka.files, a[2:])
		case (a == "-p" || a == "--patch") && len(before) > 0 && before[0] == "patch" && i+1 < len(before):
			rest = append(rest, "--patch="+before[i+1])
			i++
		case a == "-it" || a == "-ti":
			rest = append(rest, "--stdin", "--tty")
		case strings.HasPrefix(a, "-o") && len(a) > 2 && !strings.HasPrefix(a, "--"):
			rest = append(rest, "--output="+a[2:])
		case strings.HasPrefix(a, "-n") && len(a) > 2 && !strings.HasPrefix(a, "--"):
			rest = append(rest, "--namespace="+a[2:])
		case strings.HasPrefix(a, "-l") && len(a) > 2 && !strings.HasPrefix(a, "--"):
			rest = append(rest, "--selector="+a[2:])
		case (a == "-k" || a == "-L" || a == "-c") && i+1 < len(before):
			long := map[string]string{"-k": "--kustomize=", "-L": "--label-columns=", "-c": "--container="}[a]
			rest = append(rest, long+before[i+1])
			i++
		default:
			rest = append(rest, a)
		}
	}
	ka.flags, ka.pos = splitFlags(rest)
	for _, name := range []string{"from-literal", "from-file", "env"} {
		var all []string
		for i := 0; i < len(rest); i++ {
			switch a := rest[i]; {
			case a == "--"+name && i+1 < len(rest):
				all = append(all, rest[i+1])
				i++
			case strings.HasPrefix(a, "--"+name+"="):
				all = append(all, strings.TrimPrefix(a, "--"+name+"="))
			}
		}
		if len(all) > 0 {
			ka.flags[name+"__all"] = strings.Join(all, "\x00")
		}
	}
	alias := map[string]string{"n": "namespace", "o": "output", "l": "selector", "A": "all-namespaces", "c": "container", "p": "previous", "w": "watch", "i": "stdin", "t": "tty", "R": "recursive", "L": "label-columns", "k": "kustomize"}
	for short, long := range alias {
		if v, ok := ka.flags[short]; ok {
			ka.flags[long] = v
			delete(ka.flags, short)
		}
	}
	if len(ka.pos) == 0 {
		return outcome{out: kubectlHelp}, nil
	}
	sub := ka.pos[0]
	ka.pos = ka.pos[1:]
	switch sub {
	case "version":
		if ka.flags["client"] == "true" {
			return outcome{out: "Client Version: " + kubeVersion + "\nKustomize Version: v5.7.1\n"}, nil
		}
		if w.Cluster == nil {
			return outcome{out: "Client Version: " + kubeVersion + "\nKustomize Version: v5.7.1\n", err: refused(), status: 1}, nil
		}
		return outcome{out: "Client Version: " + kubeVersion + "\nKustomize Version: v5.7.1\nServer Version: " + w.Cluster.Version + "\n"}, nil
	case "help":
		return outcome{out: kubectlHelp}, nil
	case "config":
		return s.kubeConfig(w, ka)
	case "edit":
		return failure("error: kubectl edit needs an interactive editor. In the lab:\n  kubectl get " + strings.Join(ka.pos, " ") + " -o yaml > obj.yaml\n  nano obj.yaml\n  kubectl apply -f obj.yaml")
	case "proxy":
		return failure("error: kubectl proxy is not simulated; use kubectl port-forward")
	case "kustomize":
		return s.kubeKustomize(firstNonEmpty(append(ka.pos, ka.flags["kustomize"])...))
	case "plugin", "krew", "debug", "attach", "cp", "certificate":
		return failure("error: kubectl " + sub + " is not simulated in the lab cluster")
	}
	c := w.Cluster
	if c == nil {
		return outcome{err: refused(), status: 1}, nil
	}
	if want := ka.flags["context"]; want != "" {
		found := false
		for _, x := range c.Contexts {
			if x.Name == want {
				found = true
			}
		}
		if !found {
			return failure("error: context \"" + want + "\" does not exist")
		}
		saved := c.Context
		c.Context = want
		defer func() { c.Context = saved }()
	}
	c.refreshStatus(w)
	ctx := c.currentContext()
	ka.ns = firstNonEmpty(ka.flags["namespace"], ctx.Namespace, "default")
	ka.all = ka.flags["all-namespaces"] == "true"
	if c.find("Namespace", "", ka.ns) == nil && ka.flags["namespace"] != "" && !contains([]string{"create", "apply", "delete"}, sub) {
		// kubectl itself does not check; a get in a missing namespace finds nothing
	}
	var o outcome
	switch sub {
	case "get":
		if raw, ok := ka.flags["raw"]; ok {
			return kubeRaw(c, firstNonEmpty(strings.TrimPrefix(raw, "true"), firstNonEmpty(ka.pos...)))
		}
		o, err = s.kubeGet(w, ka)
	case "diff":
		o, err = s.kubeDiff(w, ka, in)
	case "describe":
		o, err = s.kubeDescribe(w, ka)
	case "apply", "create", "replace":
		if len(ka.files) > 0 || ka.flags["kustomize"] != "" {
			o, err = s.kubeApplyFiles(w, ka, sub, in)
		} else if sub == "create" {
			o, err = s.kubeCreate(w, ka)
		} else {
			return failure("error: must specify one of -f and -k")
		}
	case "delete":
		o, err = s.kubeDelete(w, ka, in)
	case "run":
		o, err = s.kubeRun(w, ka)
	case "expose":
		o, err = s.kubeExpose(w, ka)
	case "scale":
		o, err = s.kubeScale(w, ka)
	case "autoscale":
		o, err = s.kubeAutoscale(w, ka)
	case "set":
		o, err = s.kubeSet(w, ka)
	case "rollout":
		o, err = s.kubeRollout(w, ka)
	case "logs":
		o, err = s.kubeLogs(w, ka)
	case "exec":
		o, err = s.kubeExec(w, ka)
	case "port-forward":
		o, err = s.kubePortForward(w, ka)
	case "top":
		o, err = s.kubeTop(w, ka)
	case "events":
		o, err = s.kubeEvents(w, ka)
	case "wait":
		o, err = s.kubeWait(w, ka)
	case "label", "annotate":
		o, err = s.kubeLabel(w, ka, sub)
	case "cordon", "uncordon", "drain":
		o, err = s.kubeCordon(w, ka, sub)
	case "taint":
		o, err = s.kubeTaint(w, ka)
	case "auth":
		o, err = s.kubeAuth(w, ka)
	case "patch":
		o, err = s.kubePatch(w, ka)
	case "cluster-info":
		o = outcome{out: "Kubernetes control plane is running at https://127.0.0.1:6443\nCoreDNS is running at https://127.0.0.1:6443/api/v1/namespaces/kube-system/services/kube-dns:dns/proxy\n\nTo further debug and diagnose cluster problems, use 'kubectl cluster-info dump'.\n"}
	case "api-resources":
		o = apiResources(ka)
	case "api-versions":
		o = outcome{out: "apps/v1\nautoscaling/v2\nbatch/v1\nnetworking.k8s.io/v1\npolicy/v1\nrbac.authorization.k8s.io/v1\nstorage.k8s.io/v1\nv1\n"}
	case "explain":
		o, err = explain(ka.pos, ka.flags["recursive"] == "true")
	default:
		return failure("error: unknown command \"" + sub + "\" for \"kubectl\"\nRun 'kubectl help' for usage.")
	}
	c.refreshStatus(w)
	return o, err
}

func refused() string {
	return "The connection to the server localhost:8080 was refused - did you specify the right host or port?\n(lab: no cluster yet. Create the simulated one with: kind create cluster   or   cluster create --workers 2)\n"
}

func (c *Cluster) currentContext() *KubeContext {
	for _, ctx := range c.Contexts {
		if ctx.Name == c.Context {
			return ctx
		}
	}
	if len(c.Contexts) > 0 {
		return c.Contexts[0]
	}
	return &KubeContext{}
}

const kubectlHelp = `kubectl controls the lab's simulated Kubernetes cluster.

Basic:          create · expose · run · set · explain · get · edit (via apply) · delete
Deploy:         rollout · scale · autoscale
Cluster:        cluster-info · top · cordon · uncordon · drain · taint
Troubleshoot:   describe · logs · exec · port-forward · events · wait · auth
Advanced:       diff · apply · patch · replace · kustomize · label · annotate
Settings:       config (get-contexts, use-context, set-context --current --namespace)
Other:          api-resources · api-versions · version

Output:  -o wide|yaml|json|name|jsonpath='{...}'|custom-columns=NAME:.path
Scope:   -n NAMESPACE · -A · -l app=web · --show-labels
Dry run: kubectl create deployment web --image=nginx --dry-run=client -o yaml

The cluster itself: cluster status · cluster config · cluster node fail NAME
Traffic: traffic run svc/web --rps 100 · curl http://localhost:8080 after port-forward
`

// ---- resource arguments: "pods", "pod web", "deploy/web", "deploy,svc"

type resourceRef struct {
	kind  kindInfo
	names []string
}

func parseResourceArgs(pos []string) ([]resourceRef, error) {
	if len(pos) == 0 {
		return nil, fmt.Errorf("You must specify the type of resource to get. Use \"kubectl api-resources\" for a complete list of supported resources.")
	}
	var refs []resourceRef
	if strings.Contains(pos[0], "/") {
		for _, p := range pos {
			kindText, name, ok := strings.Cut(p, "/")
			if !ok {
				return nil, fmt.Errorf("there is no need to specify a resource type as a separate argument when passing arguments in resource/name form (e.g. 'kubectl get resource/<resource_name>' instead of 'kubectl get resource resource/<resource_name>'")
			}
			k, found := lookupKind(kindText)
			if !found {
				return nil, fmt.Errorf("the server doesn't have a resource type %q", kindText)
			}
			refs = append(refs, resourceRef{kind: k, names: []string{name}})
		}
		return refs, nil
	}
	for _, kindText := range strings.Split(pos[0], ",") {
		if kindText == "all" {
			for _, k := range []string{"Pod", "Service", "DaemonSet", "Deployment", "ReplicaSet", "StatefulSet", "HorizontalPodAutoscaler", "CronJob", "Job"} {
				refs = append(refs, resourceRef{kind: kindByName(k)})
			}
			continue
		}
		k, found := lookupKind(kindText)
		if !found {
			return nil, fmt.Errorf("the server doesn't have a resource type %q", kindText)
		}
		refs = append(refs, resourceRef{kind: k, names: pos[1:]})
	}
	return refs, nil
}

func notFound(k kindInfo, name string) string {
	group := ""
	if i := strings.Index(k.APIVersion, "/"); i > 0 {
		group = "." + k.APIVersion[:i]
	}
	return fmt.Sprintf("Error from server (NotFound): %s%s %q not found\n", k.Plural, group, name)
}

// ---- get

func (s *Shell) kubeGet(w *World, ka kubeArgs) (outcome, error) {
	c := w.Cluster
	refs, err := parseResourceArgs(ka.pos)
	if err != nil {
		return failure("error: " + err.Error())
	}
	output := ka.flags["output"]
	sel, err := parseSelector(ka.flags["selector"])
	if err != nil {
		return failure("error: " + err.Error())
	}
	multi := len(refs) > 1 || strings.Contains(strings.Join(ka.pos, " "), "/")
	var out, errs strings.Builder
	var items []any
	var names []string
	status := 0
	for _, ref := range refs {
		k := ref.kind
		if k.Kind == "Node" {
			var nodes []*Node
			for _, n := range c.Nodes {
				if (len(ref.names) == 0 || contains(ref.names, n.Name)) && matches(sel, n.Labels) {
					nodes = append(nodes, n)
				}
			}
			for _, name := range ref.names {
				if c.node(name) == nil {
					errs.WriteString(notFound(k, name))
					status = 1
				}
			}
			for _, n := range nodes {
				items = append(items, nodeManifest(c, n))
				names = append(names, "node/"+n.Name)
			}
			if output == "" || output == "wide" {
				if len(nodes) > 0 {
					t := c.nodeRows(w, nodes, output == "wide")
					if ka.flags["show-labels"] == "true" {
						t.header = append(t.header, "LABELS")
						for i, n := range nodes {
							t.rows[i] = append(t.rows[i], formatLabels(n.Labels))
						}
					}
					out.WriteString(t.render(ka.flags["no-headers"] == "true"))
				}
			}
			continue
		}
		var objects []*Object
		if k.Kind == "Event" {
			return s.kubeEvents(w, ka)
		}
		source := k.Kind
		if k.Kind == "Endpoints" || k.Kind == "EndpointSlice" {
			source = "Service"
		}
		ns := ka.ns
		if ka.all || !k.Namespaced {
			ns = ""
		}
		for _, o := range c.list(source, ns) {
			name := o.Name
			labels := o.Labels
			if k.Kind == "EndpointSlice" {
				name = o.Name + "-" + templateHash(o.UID)[:5]
				labels = map[string]string{"kubernetes.io/service-name": o.Name, "endpointslice.kubernetes.io/managed-by": "endpointslice-controller.k8s.io"}
			}
			if len(ref.names) > 0 && !contains(ref.names, name) {
				continue
			}
			if !matches(sel, labels) {
				continue
			}
			if fs := ka.flags["field-selector"]; fs != "" && !fieldMatches(c, o, fs) {
				continue
			}
			objects = append(objects, o)
		}
		for _, name := range ref.names {
			found := false
			for _, o := range objects {
				if o.Name == name {
					found = true
				}
			}
			if !found {
				errs.WriteString(notFound(k, name))
				status = 1
			}
		}
		if sortBy := ka.flags["sort-by"]; sortBy != "" {
			sort.SliceStable(objects, func(i, j int) bool {
				a := evalPath(sortBy, c.manifest(w, objects[i]))
				b := evalPath(sortBy, c.manifest(w, objects[j]))
				if len(a) == 0 || len(b) == 0 {
					return len(a) < len(b)
				}
				af, aerr := strconv.ParseFloat(jsonText(a[0]), 64)
				bf, berr := strconv.ParseFloat(jsonText(b[0]), 64)
				if aerr == nil && berr == nil {
					return af < bf
				}
				return jsonText(a[0]) < jsonText(b[0])
			})
		}
		for _, o := range objects {
			switch k.Kind {
			case "Endpoints":
				items = append(items, c.endpointsManifest(o))
				names = append(names, "endpoints/"+o.Name)
			case "EndpointSlice":
				items = append(items, c.sliceManifest(o))
				names = append(names, "endpointslice.discovery.k8s.io/"+o.Name+"-"+templateHash(o.UID)[:5])
			default:
				items = append(items, c.manifest(w, o))
				names = append(names, resourceName(o.Kind)+"/"+o.Name)
			}
		}
		if (output == "" || output == "wide") && len(objects) > 0 {
			t := c.rows(w, k.Kind, objects, output == "wide")
			if multi {
				for i, o := range objects {
					t.rows[i][0] = resourceName(o.Kind) + "/" + o.Name
				}
			}
			if ka.all && k.Namespaced {
				t.header = append([]string{"NAMESPACE"}, t.header...)
				for i, o := range objects {
					t.rows[i] = append([]string{o.NS}, t.rows[i]...)
				}
			}
			if ka.flags["show-labels"] == "true" {
				t.header = append(t.header, "LABELS")
				for i, o := range objects {
					t.rows[i] = append(t.rows[i], formatLabels(o.Labels))
				}
			}
			if cols := ka.flags["label-columns"]; cols != "" {
				for _, col := range strings.Split(cols, ",") {
					t.header = append(t.header, strings.ToUpper(col))
					for i, o := range objects {
						t.rows[i] = append(t.rows[i], o.Labels[col])
					}
				}
			}
			if out.Len() > 0 {
				out.WriteString("\n")
			}
			out.WriteString(t.render(ka.flags["no-headers"] == "true"))
		}
	}
	single := len(refs) == 1 && len(refs[0].names) == 1 && len(items) == 1
	switch {
	case output == "" || output == "wide":
		if len(items) == 0 && status == 0 {
			where := " in " + ka.ns + " namespace"
			if ka.all || (len(refs) == 1 && !refs[0].kind.Namespaced) {
				where = ""
			}
			errs.WriteString("No resources found" + where + ".\n")
		}
		if ka.flags["watch"] == "true" {
			errs.WriteString("(lab: --watch does not stream here; run the command again after cluster tick 10s, or use kubectl wait / rollout status)\n")
		}
	case output == "name":
		for _, n := range names {
			out.WriteString(n + "\n")
		}
	case (output == "yaml" || output == "json") && len(items) == 0 && status != 0:
	case output == "yaml" || output == "json":
		var doc any = map[string]any{"apiVersion": "v1", "kind": "List", "items": items, "metadata": map[string]any{"resourceVersion": ""}}
		if single {
			doc = items[0]
		}
		if output == "yaml" {
			out.WriteString(marshalYAML(doc))
		} else {
			data, _ := json.MarshalIndent(doc, "", "    ")
			out.WriteString(string(data) + "\n")
		}
	case strings.HasPrefix(output, "jsonpath="), strings.HasPrefix(output, "jsonpath-as-json="):
		tpl := strings.Trim(strings.SplitN(output, "=", 2)[1], "'")
		var doc any = map[string]any{"apiVersion": "v1", "kind": "List", "items": items}
		if single {
			doc = items[0]
		}
		text, err := runJSONPath(tpl, doc)
		if err != nil {
			return failure("error: " + err.Error())
		}
		out.WriteString(text)
	case strings.HasPrefix(output, "custom-columns="):
		spec := strings.TrimPrefix(output, "custom-columns=")
		t := table{}
		var paths []string
		for _, col := range strings.Split(spec, ",") {
			name, path, ok := strings.Cut(col, ":")
			if !ok {
				return failure("error: custom-columns format specified but no custom columns given; expected NAME:.path")
			}
			t.header = append(t.header, name)
			paths = append(paths, path)
		}
		for _, item := range items {
			var row []string
			for _, p := range paths {
				vals := evalPath(p, item)
				var parts []string
				for _, v := range vals {
					parts = append(parts, jsonText(v))
				}
				row = append(row, firstNonEmpty(strings.Join(parts, ","), "<none>"))
			}
			t.add(row...)
		}
		out.WriteString(t.render(ka.flags["no-headers"] == "true"))
	default:
		return failure("error: unable to match a printer suitable for the output format \"" + output + "\", allowed formats are: custom-columns,json,jsonpath,name,wide,yaml")
	}
	return outcome{out: out.String(), err: errs.String(), status: status}, nil
}

func fieldMatches(c *Cluster, o *Object, fs string) bool {
	for _, part := range strings.Split(fs, ",") {
		neg := strings.Contains(part, "!=")
		k, v, _ := strings.Cut(strings.Replace(part, "!=", "=", 1), "=")
		got := ""
		switch k {
		case "metadata.name":
			got = o.Name
		case "metadata.namespace":
			got = o.NS
		case "status.phase":
			got = asString(o.Status["phase"])
		case "spec.nodeName":
			if o.Pod != nil {
				got = o.Pod.Node
			}
		}
		if (got == v) == neg {
			return false
		}
	}
	return true
}

// ---- describe

func (s *Shell) kubeDescribe(w *World, ka kubeArgs) (outcome, error) {
	c := w.Cluster
	refs, err := parseResourceArgs(ka.pos)
	if err != nil {
		return failure("error: " + err.Error())
	}
	sel, _ := parseSelector(ka.flags["selector"])
	var out strings.Builder
	status := 0
	var errs strings.Builder
	for _, ref := range refs {
		if ref.kind.Kind == "Node" {
			for _, n := range c.Nodes {
				if len(ref.names) == 0 || contains(ref.names, n.Name) {
					if out.Len() > 0 {
						out.WriteString("\n\n")
					}
					out.WriteString(c.describeNode(w, n))
				}
			}
			continue
		}
		ns := ka.ns
		if ka.all {
			ns = ""
		}
		matched := 0
		for _, o := range c.list(ref.kind.Kind, ns) {
			// describe matches name prefixes, as kubectl does
			if len(ref.names) > 0 {
				ok := false
				for _, n := range ref.names {
					if o.Name == n || (len(ref.names) == 1 && strings.HasPrefix(o.Name, n) && c.find(ref.kind.Kind, o.NS, n) == nil) {
						ok = true
					}
				}
				if !ok {
					continue
				}
			}
			if !matches(sel, o.Labels) {
				continue
			}
			matched++
			if out.Len() > 0 {
				out.WriteString("\n\n")
			}
			out.WriteString(c.describe(w, o))
		}
		if matched == 0 && len(ref.names) > 0 {
			errs.WriteString(notFound(ref.kind, ref.names[0]))
			status = 1
		}
	}
	return outcome{out: out.String(), err: errs.String(), status: status}, nil
}

// ---- manifests in: apply, create -f, replace

type manifestSource struct {
	name string
	data string
}

func (s *Shell) readManifests(ka kubeArgs, in *stream) ([]manifestSource, error) {
	var srcs []manifestSource
	for _, f := range ka.files {
		if f == "-" {
			srcs = append(srcs, manifestSource{"STDIN", in.rest()})
			continue
		}
		if strings.HasPrefix(f, "http://") || strings.HasPrefix(f, "https://") {
			return nil, fmt.Errorf("unable to read URL %q, server reported 0 , status code=0 (lab: there is no internet; save the manifest under /lab first)", f)
		}
		p, err := s.resolve(f)
		if err != nil {
			return nil, fmt.Errorf("the path %q does not exist", f)
		}
		if s.state.Dirs[p] {
			var names []string
			for file := range s.state.Files {
				rel := strings.TrimPrefix(file, p+"/")
				if !strings.HasPrefix(file, p+"/") || (strings.Contains(rel, "/") && ka.flags["recursive"] != "true") {
					continue
				}
				if strings.HasSuffix(file, ".yaml") || strings.HasSuffix(file, ".yml") || strings.HasSuffix(file, ".json") {
					names = append(names, file)
				}
			}
			sort.Strings(names)
			for _, n := range names {
				srcs = append(srcs, manifestSource{strings.TrimPrefix(n, "/lab/"), s.state.Files[n]})
			}
			continue
		}
		data, ok := s.state.Files[p]
		if !ok {
			return nil, fmt.Errorf("the path %q does not exist", f)
		}
		srcs = append(srcs, manifestSource{f, data})
	}
	if k := ka.flags["kustomize"]; k != "" {
		ks, err := s.kustomizeBuild(k)
		if err != nil {
			return nil, err
		}
		srcs = append(srcs, ks...)
	}
	return srcs, nil
}

func parseManifest(src manifestSource) ([]map[string]any, error) {
	var docs []any
	trimmed := strings.TrimSpace(src.data)
	if strings.HasPrefix(trimmed, "{") {
		var v any
		if err := json.Unmarshal([]byte(trimmed), &v); err != nil {
			return nil, fmt.Errorf("error parsing %s: %v", src.name, err)
		}
		docs = []any{v}
	} else {
		var err error
		docs, err = parseYAMLDocuments(src.data)
		if err != nil {
			return nil, fmt.Errorf("error parsing %s: error converting YAML to JSON: yaml: %v", src.name, err)
		}
	}
	var out []map[string]any
	for _, d := range docs {
		m := asMap(d)
		if m == nil {
			return nil, fmt.Errorf("error validating %q: error validating data: invalid object to validate", src.name)
		}
		if asString(m["kind"]) == "List" {
			for _, item := range asList(m["items"]) {
				if im := asMap(item); im != nil {
					out = append(out, asMap(deepCopy(im)))
				}
			}
			continue
		}
		out = append(out, asMap(deepCopy(m)))
	}
	return out, nil
}

func (s *Shell) kubeApplyFiles(w *World, ka kubeArgs, verb string, in *stream) (outcome, error) {
	c := w.Cluster
	srcs, err := s.readManifests(ka, in)
	if err != nil {
		return failure("error: " + err.Error())
	}
	dry := strings.HasPrefix(ka.flags["dry-run"], "client") || ka.flags["dry-run"] == "true" || strings.HasPrefix(ka.flags["dry-run"], "server")
	var out, errs strings.Builder
	status := 0
	var printed []any
	for _, src := range srcs {
		docs, err := parseManifest(src)
		if err != nil {
			errs.WriteString("error: " + err.Error() + "\n")
			status = 1
			continue
		}
		if len(docs) == 0 && verb != "delete" {
			errs.WriteString("error: no objects passed to " + verb + "\n")
			status = 1
		}
		for _, doc := range docs {
			o, err := c.objectFrom(w, doc, ka, src.name, verb)
			if err != nil {
				errs.WriteString(err.Error() + "\n")
				status = 1
				continue
			}
			if dry {
				printed = append(printed, doc)
				state := "created"
				if existing := c.find(o.Kind, o.NS, o.Name); existing != nil {
					state = map[string]string{"apply": "configured", "create": "created", "replace": "replaced"}[verb]
					if equalValues(existing.Spec, o.Spec) && equalValues(existing.Data, o.Data) {
						state = "unchanged"
					}
				}
				suffix := " (dry run)"
				if strings.HasPrefix(ka.flags["dry-run"], "server") {
					suffix = " (server dry run)"
				}
				out.WriteString(resourceName(o.Kind) + "/" + o.Name + " " + state + suffix + "\n")
				continue
			}
			msg, err := c.store(w, o, verb, src.name)
			if err != nil {
				errs.WriteString(err.Error() + "\n")
				status = 1
				continue
			}
			out.WriteString(resourceName(o.Kind) + "/" + o.Name + " " + msg + "\n")
		}
	}
	if dry && (ka.flags["output"] == "yaml" || ka.flags["output"] == "json") {
		out.Reset()
		for i, d := range printed {
			if i > 0 {
				out.WriteString("---\n")
			}
			out.WriteString(marshalYAML(d))
		}
	}
	if !dry {
		w.advance(1)
	}
	return outcome{out: out.String(), err: errs.String(), status: status}, nil
}

// objectFrom checks a manifest the way the API server would and turns it
// into an Object. It does not store it.
func (c *Cluster) objectFrom(w *World, doc map[string]any, ka kubeArgs, file, verb string) (*Object, error) {
	kind := asString(doc["kind"])
	apiVersion := asString(doc["apiVersion"])
	meta := asMap(doc["metadata"])
	name := asString(meta["name"])
	where := ""
	if file != "" {
		where = " from \"" + file + "\""
	}
	if kind == "" || apiVersion == "" {
		return nil, fmt.Errorf("error: error validating %q: error validating data: [apiVersion not set, kind not set]; if you choose to ignore these errors, turn validation off with --validate=false", file)
	}
	k, ok := lookupKind(kind)
	if !ok || k.Kind != kind || k.ReadOnly || (k.APIVersion != apiVersion && !(kind == "HorizontalPodAutoscaler" && apiVersion == "autoscaling/v1")) {
		return nil, fmt.Errorf("error: resource mapping not found for name: %q namespace: %q%s: no matches for kind %q in version %q\nensure CRDs are installed first", name, asString(meta["namespace"]), where, kind, apiVersion)
	}
	invalid := func(field, msg string) error {
		return fmt.Errorf("The %s %q is invalid: %s: %s", kind, name, field, msg)
	}
	strict := func(err error) error {
		return fmt.Errorf("Error from server (BadRequest): error when creating %q: %s in version %q cannot be handled as a %s: %v", file, kind, strings.TrimPrefix(apiVersion[strings.LastIndex(apiVersion, "/")+1:], ""), kind, err)
	}
	topAllowed := []string{"apiVersion", "kind", "metadata", "spec", "status", "data", "stringData", "binaryData", "type", "immutable", "rules", "roleRef", "subjects", "provisioner", "reclaimPolicy", "volumeBindingMode", "parameters", "allowVolumeExpansion", "automountServiceAccountToken", "secrets", "imagePullSecrets"}
	for _, key := range sortedKeys(doc) {
		if !contains(topAllowed, key) {
			return nil, strict(fmt.Errorf("strict decoding error: unknown field %q", key))
		}
	}
	if err := checkFields(meta, "metadata", "metadata"); err != nil {
		return nil, strict(err)
	}
	if name == "" {
		if gen := asString(meta["generateName"]); gen != "" && verb == "create" {
			name = gen + w.suffix(5)
		} else {
			return nil, fmt.Errorf("error: error when retrieving current configuration of:\nResource: %q, GroupVersionKind: %q\nName: \"\", Namespace: %q\nfrom server for: %q: resource name may not be empty", k.Plural+"."+strings.Split(k.APIVersion, "/")[0], apiVersion+", Kind="+kind, ka.ns, file)
		}
	}
	if len(name) > 253 || !dnsSubdomain.MatchString(name) {
		return nil, invalid("metadata.name", fmt.Sprintf("Invalid value: %q: a lowercase RFC 1123 subdomain must consist of lower case alphanumeric characters, '-' or '.', and must start and end with an alphanumeric character (e.g. 'example.com', regex used for validation is '[a-z0-9]([-a-z0-9]*[a-z0-9])?(\\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*')", name))
	}
	ns := ""
	if k.Namespaced {
		ns = ka.ns
		if docNS := asString(meta["namespace"]); docNS != "" {
			if ka.flags["namespace"] != "" && docNS != ka.flags["namespace"] {
				return nil, fmt.Errorf("error: the namespace from the provided object %q does not match the namespace %q. You must pass '--namespace=%s' to perform this operation.", docNS, ka.flags["namespace"], docNS)
			}
			ns = docNS
		}
		if c.find("Namespace", "", ns) == nil {
			return nil, fmt.Errorf("Error from server (NotFound): error when creating %q: namespaces %q not found", file, ns)
		}
	}
	o := &Object{Kind: kind, Name: name, NS: ns, Labels: stringMap(meta["labels"]), Annotations: stringMap(meta["annotations"]), Spec: asMap(doc["spec"])}
	if len(o.Labels) == 0 {
		o.Labels = nil
	}
	if len(o.Annotations) == 0 {
		o.Annotations = nil
	}
	if schemaName, ok := specSchema[kind]; ok {
		if err := checkFields(o.Spec, schemaName, "spec"); err != nil {
			return nil, strict(err)
		}
	}
	switch kind {
	case "Pod":
		if err := checkPodSpec(o.Spec, "spec"); err != nil {
			return nil, strict(err)
		}
		if err := validPodSpec(o.Spec, "spec", invalid); err != nil {
			return nil, err
		}
		if asString(o.Spec["restartPolicy"]) == "" {
			o.Spec["restartPolicy"] = "Always"
		}
	case "Deployment", "ReplicaSet", "StatefulSet", "DaemonSet":
		if err := checkFields(asMap(dig(o.Spec, "template", "metadata")), "metadata", "spec.template.metadata"); err != nil {
			return nil, strict(err)
		}
		if err := checkPodSpec(asMap(dig(o.Spec, "template", "spec")), "spec.template.spec"); err != nil {
			return nil, strict(err)
		}
		if o.Spec["selector"] == nil {
			return nil, invalid("spec.selector", "Required value")
		}
		sel := selectorFrom(o.Spec["selector"], false)
		tl := stringMap(dig(o.Spec, "template", "metadata", "labels"))
		if len(sel) == 0 {
			return nil, invalid("spec.selector", "Invalid value: v1.LabelSelector{MatchLabels:map[string]string(nil), MatchExpressions:[]v1.LabelSelectorRequirement(nil)}: empty selector is invalid for deployment")
		}
		if !matches(sel, tl) {
			return nil, invalid("spec.template.metadata.labels", fmt.Sprintf("Invalid value: %s: `selector` does not match template `labels`", goMap(tl)))
		}
		if err := validPodSpec(asMap(dig(o.Spec, "template", "spec")), "spec.template.spec", invalid); err != nil {
			return nil, err
		}
		if _, isText := o.Spec["replicas"].(string); isText {
			return nil, strict(fmt.Errorf("json: cannot unmarshal string into Go struct field %sSpec.spec.replicas of type int32", kind))
		}
		if r := asInt(o.Spec["replicas"], 1); r < 0 {
			return nil, invalid("spec.replicas", fmt.Sprintf("Invalid value: %d: must be greater than or equal to 0", r))
		}
		if p := asMap(dig(o.Spec, "template", "spec")); p != nil && kind == "Deployment" {
			if rp := asString(p["restartPolicy"]); rp != "" && rp != "Always" {
				return nil, invalid("spec.template.spec.restartPolicy", fmt.Sprintf("Unsupported value: %q: supported values: \"Always\"", rp))
			}
		}
	case "Job":
		if err := checkPodSpec(asMap(dig(o.Spec, "template", "spec")), "spec.template.spec"); err != nil {
			return nil, strict(err)
		}
		if err := validPodSpec(asMap(dig(o.Spec, "template", "spec")), "spec.template.spec", invalid); err != nil {
			return nil, err
		}
		if rp := asString(dig(o.Spec, "template", "spec", "restartPolicy")); rp != "Never" && rp != "OnFailure" {
			return nil, invalid("spec.template.spec.restartPolicy", "Required value: valid values: \"OnFailure\", \"Never\"")
		}
	case "CronJob":
		if !validCron(asString(o.Spec["schedule"])) {
			return nil, invalid("spec.schedule", fmt.Sprintf("Invalid value: %q: expected exactly 5 fields, found %d", asString(o.Spec["schedule"]), len(strings.Fields(asString(o.Spec["schedule"])))))
		}
		if rp := asString(dig(o.Spec, "jobTemplate", "spec", "template", "spec", "restartPolicy")); rp != "Never" && rp != "OnFailure" {
			return nil, invalid("spec.jobTemplate.spec.template.spec.restartPolicy", "Required value: valid values: \"OnFailure\", \"Never\"")
		}
	case "Service":
		for i, p := range asList(o.Spec["ports"]) {
			pm := asMap(p)
			if err := checkFields(pm, "servicePort", fmt.Sprintf("spec.ports[%d]", i)); err != nil {
				return nil, strict(err)
			}
			if port := asInt(pm["port"], 0); port < 1 || port > 65535 {
				return nil, invalid(fmt.Sprintf("spec.ports[%d].port", i), fmt.Sprintf("Invalid value: %d: must be between 1 and 65535, inclusive", port))
			}
		}
		typ := firstNonEmpty(asString(o.Spec["type"]), "ClusterIP")
		if !contains([]string{"ClusterIP", "NodePort", "LoadBalancer", "ExternalName"}, typ) {
			return nil, invalid("spec.type", fmt.Sprintf("Unsupported value: %q: supported values: \"ClusterIP\", \"ExternalName\", \"LoadBalancer\", \"NodePort\"", typ))
		}
		if len(asList(o.Spec["ports"])) == 0 && typ != "ExternalName" && asString(o.Spec["clusterIP"]) != "None" {
			return nil, invalid("spec.ports", "Required value")
		}
	case "ConfigMap":
		if doc["immutable"] == true {
			o.Extra = map[string]any{"immutable": true}
		}
		o.Data = map[string]any{}
		for key, v := range asMap(doc["data"]) {
			if _, isString := v.(string); !isString && v != nil {
				return nil, strict(fmt.Errorf("json: cannot unmarshal %s into Go struct field ConfigMap.data of type string (quote it: %s: \"%v\")", jsonKind(v), key, v))
			}
			o.Data[key] = asString(v)
		}
	case "Secret":
		o.Data = map[string]any{}
		for key, v := range asMap(doc["data"]) {
			if _, err := decodeBase64(asString(v)); err != nil {
				return nil, fmt.Errorf("Error from server (BadRequest): error when creating %q: Secret in version \"v1\" cannot be handled as a Secret: illegal base64 data at input byte 0 (data.%s must be base64; use stringData for plain text)", file, key)
			}
			o.Data[key] = asString(v)
		}
		for key, v := range asMap(doc["stringData"]) {
			o.Data[key] = base64.StdEncoding.EncodeToString([]byte(asString(v)))
		}
		o.Extra = map[string]any{"type": firstNonEmpty(asString(doc["type"]), "Opaque")}
		if doc["immutable"] == true {
			o.Extra["immutable"] = true
		}
	case "HorizontalPodAutoscaler":
		if asString(dig(o.Spec, "scaleTargetRef", "name")) == "" {
			return nil, invalid("spec.scaleTargetRef.name", "Required value")
		}
		if maxR, minR := asInt(o.Spec["maxReplicas"], 0), asInt(o.Spec["minReplicas"], 1); maxR < 1 || minR > maxR {
			return nil, invalid("spec.maxReplicas", fmt.Sprintf("Invalid value: %d: must be greater than or equal to `minReplicas`", maxR))
		}
	case "PersistentVolumeClaim":
		if asString(dig(o.Spec, "resources", "requests", "storage")) == "" {
			return nil, invalid("spec.resources[storage]", "Required value")
		}
		if len(asList(o.Spec["accessModes"])) == 0 {
			return nil, invalid("spec.accessModes", "Required value: at least 1 access mode is required")
		}
	case "Ingress":
		for i, r := range asList(o.Spec["rules"]) {
			for j, p := range asList(dig(r, "http", "paths")) {
				if asString(dig(p, "backend", "service", "name")) == "" {
					return nil, invalid(fmt.Sprintf("spec.rules[%d].http.paths[%d].backend", i, j), "Required value: one of `service` or `resource` is required")
				}
				if asString(asMap(p)["pathType"]) == "" {
					return nil, invalid(fmt.Sprintf("spec.rules[%d].http.paths[%d].pathType", i, j), "Required value: pathType must be specified")
				}
			}
		}
	case "Role", "ClusterRole", "RoleBinding", "ClusterRoleBinding", "StorageClass", "ServiceAccount", "IngressClass":
		o.Extra = map[string]any{}
		for _, key := range []string{"rules", "roleRef", "subjects", "provisioner", "reclaimPolicy", "volumeBindingMode", "parameters", "allowVolumeExpansion"} {
			if v, ok := doc[key]; ok {
				o.Extra[key] = v
			}
		}
		if kind == "IngressClass" {
			o.Extra["spec"] = doc["spec"]
			o.Spec = nil
		}
		if (kind == "RoleBinding" || kind == "ClusterRoleBinding") && asString(dig(doc, "roleRef", "name")) == "" {
			return nil, invalid("roleRef.name", "Required value")
		}
	}
	if o.Spec == nil && (kind == "Deployment" || kind == "Pod" || kind == "Service" || kind == "Job") {
		return nil, invalid("spec", "Required value")
	}
	return o, nil
}

func jsonKind(v any) string {
	switch v.(type) {
	case bool:
		return "bool"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	}
	return "number"
}

func goMap(m map[string]string) string {
	keys := sortedKeys(m)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%q:%q", k, m[k])
	}
	return "map[string]string{" + strings.Join(parts, ", ") + "}"
}

func validPodSpec(spec map[string]any, at string, invalid func(string, string) error) error {
	cts := asList(spec["containers"])
	if len(cts) == 0 {
		return invalid(at+".containers", "Required value")
	}
	names := map[string]bool{}
	for i, ct := range cts {
		m := asMap(ct)
		name := asString(m["name"])
		where := fmt.Sprintf("%s.containers[%d]", at, i)
		if name == "" {
			return invalid(where+".name", "Required value")
		}
		if !dnsLabel.MatchString(name) {
			return invalid(where+".name", fmt.Sprintf("Invalid value: %q: a lowercase RFC 1123 label must consist of lower case alphanumeric characters or '-'", name))
		}
		if names[name] {
			return invalid(where+".name", fmt.Sprintf("Duplicate value: %q", name))
		}
		names[name] = true
		if asString(m["image"]) == "" {
			return invalid(where+".image", "Required value")
		}
		for j, p := range asList(m["ports"]) {
			if port := asInt(asMap(p)["containerPort"], 0); port < 1 || port > 65535 {
				return invalid(fmt.Sprintf("%s.ports[%d].containerPort", where, j), fmt.Sprintf("Invalid value: %d: must be between 1 and 65535, inclusive", port))
			}
		}
		for _, kind := range []string{"requests", "limits"} {
			for res, v := range asMap(dig(m, "resources", kind)) {
				var err error
				switch res {
				case "cpu":
					_, err = parseCPU(v)
				case "memory":
					_, err = parseMemory(v)
				}
				if err != nil {
					return invalid(fmt.Sprintf("%s.resources.%s[%s]", where, kind, res), fmt.Sprintf("Invalid value: %q: quantities must match the regular expression '^([+-]?[0-9.]+)([eEinumkKMGTP]*[-+]?[0-9]*)$'", asString(v)))
				}
			}
		}
		reqCPU, _ := parseCPU(dig(m, "resources", "requests", "cpu"))
		limCPU, _ := parseCPU(dig(m, "resources", "limits", "cpu"))
		if limCPU > 0 && reqCPU > limCPU {
			return invalid(where+".resources.requests", fmt.Sprintf("Invalid value: %q: must be less than or equal to cpu limit of %s", asString(dig(m, "resources", "requests", "cpu")), asString(dig(m, "resources", "limits", "cpu"))))
		}
	}
	return nil
}

// store creates or updates an object, enforcing what is immutable.
func (c *Cluster) store(w *World, o *Object, verb, file string) (string, error) {
	existing := c.find(o.Kind, o.NS, o.Name)
	k := kindByName(o.Kind)
	plural := k.Plural
	if i := strings.Index(k.APIVersion, "/"); i > 0 {
		plural += "." + k.APIVersion[:i]
	}
	if existing != nil && existing.Deleting > 0 {
		return "", fmt.Errorf("Error from server (Conflict): error when creating %q: Operation cannot be fulfilled on %s %q: object is being deleted", file, plural, o.Name)
	}
	switch {
	case existing == nil && verb == "replace":
		return "", fmt.Errorf("Error from server (NotFound): error when replacing %q: %s %q not found", file, plural, o.Name)
	case existing != nil && verb == "create":
		return "", fmt.Errorf("Error from server (AlreadyExists): error when creating %q: %s %q already exists", file, plural, o.Name)
	case existing == nil:
		if o.Kind == "Pod" {
			c.applyLimitRanges(o)
			if why := c.quotaProblem(o); why != "" {
				return "", fmt.Errorf("Error from server (Forbidden): error when creating %q: pods %q is forbidden: %s", file, o.Name, why)
			}
		}
		c.defaults(w, o)
		if err := c.add(w, o); err != nil {
			return "", err
		}
		c.afterCreate(w, o)
		return "created", nil
	}
	// update
	if existing.Extra["immutable"] == true && (!equalValues(existing.Data, o.Data) || o.Extra["immutable"] != true) {
		return "", fmt.Errorf("The %s %q is invalid: data: Forbidden: field is immutable when `immutable` is set", o.Kind, o.Name)
	}
	switch o.Kind {
	case "Pod":
		a, b := asMap(deepCopy(existing.Spec)), asMap(deepCopy(o.Spec))
		for _, spec := range []map[string]any{a, b} {
			delete(spec, "nodeName")
			for _, ct := range asList(spec["containers"]) {
				delete(asMap(ct), "image")
			}
		}
		if !equalValues(a, b) && !equalValues(existing.Spec, o.Spec) {
			return "", fmt.Errorf("The Pod %q is invalid: spec: Forbidden: pod updates may not change fields other than `spec.containers[*].image`, `spec.initContainers[*].image`, `spec.activeDeadlineSeconds`, `spec.tolerations` (only additions to existing tolerations) or `spec.terminationGracePeriodSeconds` (allow it to be set to 1 if it was previously negative)\n(lab: delete the pod and create it again, or use a Deployment)", o.Name)
		}
	case "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet":
		if !equalValues(existing.Spec["selector"], o.Spec["selector"]) {
			return "", fmt.Errorf("The %s %q is invalid: spec.selector: Invalid value: %s: field is immutable", o.Kind, o.Name, formatSelector(selectorFrom(o.Spec["selector"], false)))
		}
	case "Job":
		if !equalValues(dig(existing.Spec, "template"), dig(o.Spec, "template")) {
			return "", fmt.Errorf("The Job %q is invalid: spec.template: Invalid value: ...: field is immutable", o.Name)
		}
	case "Service":
		if ip := asString(o.Spec["clusterIP"]); ip != "" && ip != asString(existing.Spec["clusterIP"]) {
			return "", fmt.Errorf("The Service %q is invalid: spec.clusterIP: Invalid value: %q: field is immutable", o.Name, ip)
		}
		o.Spec["clusterIP"] = existing.Spec["clusterIP"]
		c.servicePorts(w, o, existing)
	}
	if o.Kind != "Pod" {
		o.Status = map[string]any{}
		if existing.Status != nil {
			o.Status["loadBalancerIP"] = existing.Status["loadBalancerIP"]
		}
		c.defaults(w, o)
	}
	unchanged := equalValues(existing.Spec, o.Spec) && equalValues(existing.Data, o.Data) && equalValues(toAnyMap(existing.Labels), toAnyMap(o.Labels)) && equalValues(toAnyMap(existing.Annotations), toAnyMap(o.Annotations)) && equalValues(existing.Extra, o.Extra)
	if o.Kind == "Pod" {
		unchanged = unchanged || (equalValues(existing.Spec["containers"], o.Spec["containers"]) && equalValues(toAnyMap(existing.Labels), toAnyMap(o.Labels)))
	}
	if unchanged {
		return "unchanged", nil
	}
	if !equalValues(existing.Spec, o.Spec) {
		existing.Generation++
	}
	if o.Kind == "Pod" {
		for i, ct := range asList(o.Spec["containers"]) {
			if i < len(asList(existing.Spec["containers"])) {
				asMap(asList(existing.Spec["containers"])[i])["image"] = asMap(ct)["image"]
			}
		}
		existing.Pod.Stage, existing.Pod.Reason, existing.Pod.Next = "pulling", "ContainerCreating", w.Clock
		existing.Pod.Restarts++
	} else {
		existing.Spec = o.Spec
		c.defaults(w, existing)
	}
	existing.Labels, existing.Annotations, existing.Data = o.Labels, o.Annotations, o.Data
	if o.Extra != nil {
		existing.Extra = o.Extra
	}
	if verb == "replace" {
		return "replaced", nil
	}
	return "configured", nil
}

// defaults fills what the API server would: cluster IPs, node ports,
// protocols, restart policies.
func (c *Cluster) defaults(w *World, o *Object) {
	switch o.Kind {
	case "Pod":
		if o.Pod == nil {
			o.Pod = &PodRun{Stage: "pending", Reason: "Pending"}
		}
	case "Service":
		if asString(o.Spec["type"]) == "" {
			o.Spec["type"] = "ClusterIP"
		}
		if asString(o.Spec["clusterIP"]) == "" && asString(o.Spec["type"]) != "ExternalName" {
			o.Spec["clusterIP"] = c.nextClusterIP()
		}
		c.servicePorts(w, o, nil)
	case "Deployment":
		if o.Spec["replicas"] == nil {
			o.Spec["replicas"] = float64(1)
		}
		if dig(o.Spec, "strategy", "type") == nil {
			o.Spec["strategy"] = map[string]any{"type": "RollingUpdate", "rollingUpdate": map[string]any{"maxSurge": "25%", "maxUnavailable": "25%"}}
		}
		if o.Status == nil {
			o.Status = map[string]any{}
		}
	case "PersistentVolumeClaim":
		if o.Status == nil {
			o.Status = map[string]any{}
		}
		o.Status["phase"] = firstNonEmpty(asString(o.Status["phase"]), "Pending")
	case "PersistentVolume":
		// A volume an administrator creates by hand waits for a claim, and
		// keeps its data when the claim goes (Retain), unlike provisioned ones.
		if o.Status == nil {
			o.Status = map[string]any{}
		}
		if asString(o.Spec["persistentVolumeReclaimPolicy"]) == "" {
			o.Spec["persistentVolumeReclaimPolicy"] = "Retain"
		}
		if o.Spec["claimRef"] == nil {
			o.Status["phase"] = firstNonEmpty(asString(o.Status["phase"]), "Available")
		}
	}
}

func (c *Cluster) servicePorts(w *World, o *Object, existing *Object) {
	typ := asString(o.Spec["type"])
	for i, p := range asList(o.Spec["ports"]) {
		m := asMap(p)
		if asString(m["protocol"]) == "" {
			m["protocol"] = "TCP"
		}
		if m["targetPort"] == nil {
			m["targetPort"] = m["port"]
		}
		if typ == "NodePort" || typ == "LoadBalancer" {
			if asInt(m["nodePort"], 0) == 0 {
				if existing != nil && i < len(asList(existing.Spec["ports"])) {
					m["nodePort"] = asMap(asList(existing.Spec["ports"])[i])["nodePort"]
				}
				if asInt(m["nodePort"], 0) == 0 {
					m["nodePort"] = float64(c.allocNodePort())
				}
			}
		}
	}
	if typ == "LoadBalancer" && asString(o.Status["loadBalancerIP"]) == "" {
		if o.Status == nil {
			o.Status = map[string]any{}
		}
		if existing != nil && asString(existing.Status["loadBalancerIP"]) != "" {
			o.Status["loadBalancerIP"] = existing.Status["loadBalancerIP"]
		} else {
			n := 0
			for _, s := range c.list("Service", "") {
				if asString(s.Status["loadBalancerIP"]) != "" {
					n++
				}
			}
			o.Status["loadBalancerIP"] = fmt.Sprintf("172.18.255.%d", 200+n)
		}
	}
}

func (c *Cluster) afterCreate(w *World, o *Object) {
	switch o.Kind {
	case "Namespace":
		if o.Labels == nil {
			o.Labels = map[string]string{}
		}
		o.Labels["kubernetes.io/metadata.name"] = o.Name
		_ = c.add(w, &Object{Kind: "ServiceAccount", Name: "default", NS: o.Name})
	case "Job":
		if o.Status == nil {
			o.Status = map[string]any{}
		}
	}
}

// ---- create (imperative)

func (s *Shell) kubeCreate(w *World, ka kubeArgs) (outcome, error) {
	c := w.Cluster
	if len(ka.pos) == 0 {
		return failure("error: must specify one of -f and -k\n\nCreate a resource from a file or from stdin, or: kubectl create deployment|namespace|configmap|secret|service|job|cronjob|serviceaccount|role|rolebinding|ingress NAME ...")
	}
	what := ka.pos[0]
	args := ka.pos[1:]
	if what == "secret" {
		if len(args) > 0 && (args[0] == "tls" || args[0] == "docker-registry") {
			return s.createTypedSecret(w, ka, args[0], args[1:])
		}
		if len(args) == 0 || args[0] != "generic" {
			return failure("error: kubectl create secret generic|tls|docker-registry NAME ...\n  generic NAME --from-literal=KEY=VALUE | --from-file=PATH | --from-env-file=PATH\n  tls NAME --cert=tls.crt --key=tls.key\n  docker-registry NAME --docker-server=S --docker-username=U --docker-password=P")
		}
		what, args = "generic", args[1:]
	}
	if what == "service" || what == "svc" {
		if len(args) == 0 {
			return failure("error: kubectl create service clusterip|nodeport|loadbalancer|externalname NAME --tcp=PORT:TARGET")
		}
		if args[0] == "externalname" {
			if len(args) < 2 || ka.flags["external-name"] == "" {
				return failure("error: kubectl create service externalname NAME --external-name=HOST")
			}
			doc := map[string]any{"apiVersion": "v1", "kind": "Service", "metadata": map[string]any{"name": args[1], "namespace": ka.ns, "labels": map[string]any{"app": args[1]}},
				"spec": map[string]any{"type": "ExternalName", "externalName": ka.flags["external-name"]}}
			return s.createDoc(w, ka, doc)
		}
		what = "service-" + args[0]
		args = args[1:]
	}
	if len(args) == 0 && what != "job" {
		return failure("error: exactly one NAME is required, got 0")
	}
	name := ""
	if len(args) > 0 {
		name = args[0]
	}
	var doc map[string]any
	meta := map[string]any{"name": name}
	if what != "namespace" && what != "ns" && what != "clusterrole" && what != "clusterrolebinding" && (ka.flags["namespace"] != "" || ka.flags["dry-run"] == "") {
		meta["namespace"] = ka.ns
	}
	image := ka.flags["image"]
	var command []any
	for _, a := range ka.after {
		command = append(command, a)
	}
	switch what {
	case "deployment", "deploy":
		if image == "" {
			return failure("error: required flag(s) \"image\" not set")
		}
		replicas := asInt(firstNonEmpty(ka.flags["replicas"], "1"), 1)
		ct := map[string]any{"name": imageName(image), "image": image}
		if len(command) > 0 {
			ct["command"] = command
		}
		if p := ka.flags["port"]; p != "" {
			ct["ports"] = []any{map[string]any{"containerPort": float64(asInt(p, 80))}}
		}
		meta["labels"] = map[string]any{"app": name}
		doc = map[string]any{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": meta, "spec": map[string]any{"replicas": float64(replicas),
			"selector": map[string]any{"matchLabels": map[string]any{"app": name}},
			"template": map[string]any{"metadata": map[string]any{"labels": map[string]any{"app": name}}, "spec": map[string]any{"containers": []any{ct}}}}}
	case "namespace", "ns":
		doc = map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": meta}
	case "configmap", "cm", "generic":
		data := map[string]any{}
		if err := s.literalData(ka, data, false); err != nil {
			return failure("error: " + err.Error())
		}
		if what == "generic" {
			doc = map[string]any{"apiVersion": "v1", "kind": "Secret", "metadata": meta, "type": "Opaque", "data": data}
			for k, v := range data {
				data[k] = base64.StdEncoding.EncodeToString([]byte(asString(v)))
			}
		} else {
			doc = map[string]any{"apiVersion": "v1", "kind": "ConfigMap", "metadata": meta, "data": data}
		}
	case "service-clusterip", "service-nodeport", "service-loadbalancer":
		var ports []any
		for _, spec := range strings.Split(ka.flags["tcp"], ",") {
			if spec == "" {
				continue
			}
			port, target, ok := strings.Cut(spec, ":")
			if !ok {
				target = port
			}
			pm := map[string]any{"name": port + "-" + target, "port": float64(asInt(port, 0)), "protocol": "TCP", "targetPort": float64(asInt(target, 0))}
			if np := ka.flags["node-port"]; np != "" {
				pm["nodePort"] = float64(asInt(np, 0))
			}
			ports = append(ports, pm)
		}
		if len(ports) == 0 {
			return failure("error: at least one port must be specified with --tcp=PORT:TARGETPORT")
		}
		typ := map[string]string{"service-clusterip": "ClusterIP", "service-nodeport": "NodePort", "service-loadbalancer": "LoadBalancer"}[what]
		meta["labels"] = map[string]any{"app": name}
		spec := map[string]any{"type": typ, "ports": ports, "selector": map[string]any{"app": name}}
		if ip := ka.flags["clusterip"]; ip != "" {
			spec["clusterIP"] = ip
		}
		doc = map[string]any{"apiVersion": "v1", "kind": "Service", "metadata": meta, "spec": spec}
	case "job":
		if from := ka.flags["from"]; from != "" {
			_, cjName, _ := strings.Cut(from, "/")
			cj := c.find("CronJob", ka.ns, cjName)
			if cj == nil {
				return failure(strings.TrimSuffix(notFound(kindByName("CronJob"), cjName), "\n"))
			}
			if name == "" {
				return failure("error: exactly one NAME is required, got 0")
			}
			if c.find("Job", ka.ns, name) != nil {
				return failure("Error from server (AlreadyExists): jobs.batch \"" + name + "\" already exists")
			}
			j := c.createJobFrom(w, cj, name)
			if j == nil {
				return failure("error: the lab cluster is full")
			}
			j.Owner = ""
			w.advance(1)
			return outcome{out: "job.batch/" + name + " created\n"}, nil
		}
		if image == "" {
			return failure("error: required flag(s) \"image\" not set")
		}
		ct := map[string]any{"name": name, "image": image}
		if len(command) > 0 {
			ct["command"] = command
		}
		doc = map[string]any{"apiVersion": "batch/v1", "kind": "Job", "metadata": meta, "spec": map[string]any{"template": map[string]any{"spec": map[string]any{"containers": []any{ct}, "restartPolicy": "Never"}}}}
	case "cronjob", "cj":
		if image == "" || ka.flags["schedule"] == "" {
			return failure("error: required flag(s) \"image\", \"schedule\" not set")
		}
		ct := map[string]any{"name": name, "image": image}
		if len(command) > 0 {
			ct["command"] = command
		}
		doc = map[string]any{"apiVersion": "batch/v1", "kind": "CronJob", "metadata": meta, "spec": map[string]any{"schedule": ka.flags["schedule"],
			"jobTemplate": map[string]any{"spec": map[string]any{"template": map[string]any{"spec": map[string]any{"containers": []any{ct}, "restartPolicy": "OnFailure"}}}}}}
	case "serviceaccount", "sa":
		doc = map[string]any{"apiVersion": "v1", "kind": "ServiceAccount", "metadata": meta}
	case "role", "clusterrole":
		var rules []any
		verbs := strings.Split(ka.flags["verb"], ",")
		for _, res := range strings.Split(ka.flags["resource"], ",") {
			if res == "" {
				continue
			}
			k, ok := lookupKind(res)
			plural := res
			group := ""
			if ok {
				plural = k.Plural
				if i := strings.Index(k.APIVersion, "/"); i > 0 {
					group = k.APIVersion[:i]
				}
			}
			rules = append(rules, map[string]any{"apiGroups": []any{group}, "resources": []any{plural}, "verbs": anyList(verbs)})
		}
		if len(rules) == 0 || ka.flags["verb"] == "" {
			return failure("error: --verb and --resource are required")
		}
		kind := map[string]string{"role": "Role", "clusterrole": "ClusterRole"}[what]
		doc = map[string]any{"apiVersion": "rbac.authorization.k8s.io/v1", "kind": kind, "metadata": meta, "rules": rules}
	case "rolebinding", "clusterrolebinding":
		roleKind, roleName := "Role", ka.flags["role"]
		if cr := ka.flags["clusterrole"]; cr != "" {
			roleKind, roleName = "ClusterRole", cr
		}
		var subjects []any
		if u := ka.flags["user"]; u != "" {
			subjects = append(subjects, map[string]any{"apiGroup": "rbac.authorization.k8s.io", "kind": "User", "name": u})
		}
		if sa := ka.flags["serviceaccount"]; sa != "" {
			sns, sname, _ := strings.Cut(sa, ":")
			subjects = append(subjects, map[string]any{"kind": "ServiceAccount", "name": sname, "namespace": sns})
		}
		kind := map[string]string{"rolebinding": "RoleBinding", "clusterrolebinding": "ClusterRoleBinding"}[what]
		doc = map[string]any{"apiVersion": "rbac.authorization.k8s.io/v1", "kind": kind, "metadata": meta, "roleRef": map[string]any{"apiGroup": "rbac.authorization.k8s.io", "kind": roleKind, "name": roleName}, "subjects": subjects}
	case "poddisruptionbudget", "pdb":
		sel := map[string]any{}
		for _, kv := range strings.Split(ka.flags["selector"], ",") {
			if k, v, ok := strings.Cut(kv, "="); ok {
				sel[k] = v
			}
		}
		if len(sel) == 0 {
			return failure("error: a selector must be specified")
		}
		spec := map[string]any{"selector": map[string]any{"matchLabels": sel}}
		if v := ka.flags["min-available"]; v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				spec["minAvailable"] = float64(n)
			} else {
				spec["minAvailable"] = v
			}
		} else if v := ka.flags["max-unavailable"]; v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				spec["maxUnavailable"] = float64(n)
			} else {
				spec["maxUnavailable"] = v
			}
		} else {
			return failure("error: one of min-available or max-unavailable must be specified")
		}
		doc = map[string]any{"apiVersion": "policy/v1", "kind": "PodDisruptionBudget", "metadata": meta, "spec": spec}
	case "ingress", "ing":
		var rules []any
		for _, rule := range strings.Split(ka.flags["rule"], ",") {
			if rule == "" {
				continue
			}
			hostPath, backend, ok := strings.Cut(rule, "=")
			if !ok {
				return failure("error: --rule=host/path=service:port")
			}
			host, path, _ := strings.Cut(hostPath, "/")
			svc, port, _ := strings.Cut(backend, ":")
			pathType := "Exact"
			if strings.HasSuffix(path, "*") {
				pathType = "Prefix"
				path = strings.TrimSuffix(path, "*")
			}
			r := map[string]any{"http": map[string]any{"paths": []any{map[string]any{"path": "/" + path, "pathType": pathType, "backend": map[string]any{"service": map[string]any{"name": svc, "port": map[string]any{"number": float64(asInt(port, 80))}}}}}}}
			if host != "" {
				r["host"] = host
			}
			rules = append(rules, r)
		}
		spec := map[string]any{"rules": rules}
		if cls := ka.flags["class"]; cls != "" {
			spec["ingressClassName"] = cls
		}
		doc = map[string]any{"apiVersion": "networking.k8s.io/v1", "kind": "Ingress", "metadata": meta, "spec": spec}
	default:
		return failure("error: unknown resource type for create: " + what)
	}
	return s.createDoc(w, ka, doc)
}

// createTypedSecret builds the two typed secrets kubectl has generators for:
// a TLS key pair read from lab files, and registry credentials in the
// .dockerconfigjson layout image pulls use.
func (s *Shell) createTypedSecret(w *World, ka kubeArgs, typ string, args []string) (outcome, error) {
	if len(args) != 1 {
		return failure(fmt.Sprintf("error: exactly one NAME is required, got %d", len(args)))
	}
	meta := map[string]any{"name": args[0]}
	if ka.flags["namespace"] != "" || ka.flags["dry-run"] == "" {
		meta["namespace"] = ka.ns
	}
	data := map[string]any{}
	doc := map[string]any{"apiVersion": "v1", "kind": "Secret", "metadata": meta, "data": data}
	b64 := func(v string) string { return base64.StdEncoding.EncodeToString([]byte(v)) }
	if typ == "tls" {
		certPath, keyPath := ka.flags["cert"], ka.flags["key"]
		if certPath == "" || keyPath == "" {
			return failure("error: required flag(s) \"cert\", \"key\" not set")
		}
		var pems [2]string
		for i, name := range []string{certPath, keyPath} {
			p, err := s.resolve(name)
			v, ok := s.state.Files[p]
			if err != nil || !ok {
				return failure("error: open " + name + ": no such file or directory")
			}
			pems[i] = v
		}
		if !strings.Contains(pems[0], "-----BEGIN CERTIFICATE-----") {
			return failure("error: failed to load key pair tls: failed to find any PEM data in certificate input")
		}
		if !strings.Contains(pems[1], "PRIVATE KEY-----") {
			return failure("error: failed to load key pair tls: failed to find any PEM data in key input")
		}
		doc["type"] = "kubernetes.io/tls"
		data["tls.crt"], data["tls.key"] = b64(pems[0]), b64(pems[1])
		return s.createDoc(w, ka, doc)
	}
	user, pass := ka.flags["docker-username"], ka.flags["docker-password"]
	if user == "" || pass == "" {
		return failure("error: missing required flag(s): --docker-username, --docker-password")
	}
	server := firstNonEmpty(ka.flags["docker-server"], "https://index.docker.io/v1/")
	entry := map[string]any{"username": user, "password": pass, "auth": b64(user + ":" + pass)}
	if email := ka.flags["docker-email"]; email != "" {
		entry["email"] = email
	}
	config, _ := json.Marshal(map[string]any{"auths": map[string]any{server: entry}})
	doc["type"] = "kubernetes.io/dockerconfigjson"
	data[".dockerconfigjson"] = b64(string(config))
	return s.createDoc(w, ka, doc)
}

func anyList(xs []string) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

func imageName(image string) string {
	ref := parseImage(image)
	name := ref.Repo[strings.LastIndex(ref.Repo, "/")+1:]
	return strings.ToLower(regexp.MustCompile(`[^a-z0-9-]`).ReplaceAllString(name, "-"))
}

func (s *Shell) literalData(ka kubeArgs, data map[string]any, b64 bool) error {
	// --from-literal and --from-file may repeat; splitFlags kept the last,
	// so read them again from the raw words.
	for _, kv := range ka.repeated("from-literal") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return fmt.Errorf("invalid literal source %s, expected key=value", kv)
		}
		data[k] = v
	}
	for _, spec := range ka.repeated("from-file") {
		key, file, ok := strings.Cut(spec, "=")
		if !ok {
			file = spec
			key = file[strings.LastIndex(file, "/")+1:]
		}
		p, err := s.resolve(file)
		if err != nil {
			return err
		}
		v, exists := s.state.Files[p]
		if !exists {
			return fmt.Errorf("error reading %s: no such file or directory", file)
		}
		data[key] = v
	}
	if file := ka.flags["from-env-file"]; file != "" {
		p, err := s.resolve(file)
		if err != nil {
			return err
		}
		v, exists := s.state.Files[p]
		if !exists {
			return fmt.Errorf("error reading %s: no such file or directory", file)
		}
		for _, line := range strings.Split(v, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if k, val, ok := strings.Cut(line, "="); ok {
				data[k] = val
			}
		}
	}
	return nil
}

// repeated returns every value of a flag that may be given more than once.
func (ka kubeArgs) repeated(name string) []string {
	var out []string
	for _, v := range strings.Split(ka.flags[name+"__all"], "\x00") {
		if v != "" {
			out = append(out, v)
		}
	}
	if len(out) == 0 && ka.flags[name] != "" {
		out = append(out, ka.flags[name])
	}
	return out
}

func (s *Shell) createDoc(w *World, ka kubeArgs, doc map[string]any) (outcome, error) {
	c := w.Cluster
	dry := ka.flags["dry-run"] != "" && ka.flags["dry-run"] != "none" && ka.flags["dry-run"] != "false"
	if dry {
		meta := asMap(doc["metadata"])
		meta["creationTimestamp"] = nil
		if o := ka.flags["output"]; o == "yaml" {
			return outcome{out: marshalYAML(doc)}, nil
		} else if o == "json" {
			data, _ := json.MarshalIndent(doc, "", "    ")
			return outcome{out: string(data) + "\n"}, nil
		}
		return outcome{out: resourceName(asString(doc["kind"])) + "/" + asString(meta["name"]) + " created (dry run)\n"}, nil
	}
	o, err := c.objectFrom(w, doc, ka, "", "create")
	if err != nil {
		return failure(err.Error())
	}
	if c.find(o.Kind, o.NS, o.Name) != nil {
		k := kindByName(o.Kind)
		group := ""
		if i := strings.Index(k.APIVersion, "/"); i > 0 {
			group = "." + k.APIVersion[:i]
		}
		return failure(fmt.Sprintf("error: failed to create %s: %s%s %q already exists", strings.ToLower(o.Kind), k.Plural, group, o.Name))
	}
	if _, err := c.store(w, o, "create", ""); err != nil {
		return failure(err.Error())
	}
	w.advance(1)
	return outcome{out: resourceName(o.Kind) + "/" + o.Name + " created\n"}, nil
}
