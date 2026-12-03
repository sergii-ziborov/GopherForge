package main

// The rest of kubectl: changing objects in place, rollouts, logs, exec,
// port-forward, top, events, wait, labels, nodes, RBAC, patch, config,
// explain and kustomize.
import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// target finds one object from "deploy/web", "deploy web" or "web" (with a
// default kind).
func (s *Shell) target(w *World, ka kubeArgs, defaultKind string) (*Object, []string, error) {
	c := w.Cluster
	pos := ka.pos
	if len(pos) == 0 {
		return nil, nil, fmt.Errorf("error: you must specify a resource")
	}
	var k kindInfo
	var name string
	if kindText, n, ok := strings.Cut(pos[0], "/"); ok {
		found := false
		if k, found = lookupKind(kindText); !found {
			return nil, nil, fmt.Errorf("error: the server doesn't have a resource type %q", kindText)
		}
		name, pos = n, pos[1:]
	} else if kk, found := lookupKind(pos[0]); found && len(pos) > 1 {
		k, name, pos = kk, pos[1], pos[2:]
	} else if defaultKind != "" {
		k, name, pos = kindByName(defaultKind), pos[0], pos[1:]
	} else {
		return nil, nil, fmt.Errorf("error: the server doesn't have a resource type %q", pos[0])
	}
	o := c.find(k.Kind, ka.ns, name)
	if o == nil || o.Deleting > 0 && o.Kind != "Pod" {
		return nil, nil, fmt.Errorf("%s", strings.TrimSuffix(notFound(k, name), "\n"))
	}
	return o, pos, nil
}

// ---- delete

func (s *Shell) kubeDelete(w *World, ka kubeArgs, in *stream) (outcome, error) {
	c := w.Cluster
	var out, errs strings.Builder
	status := 0
	var victims []*Object
	if len(ka.files) > 0 || ka.flags["kustomize"] != "" {
		srcs, err := s.readManifests(ka, in)
		if err != nil {
			return failure("error: " + err.Error())
		}
		for _, src := range srcs {
			docs, err := parseManifest(src)
			if err != nil {
				return failure("error: " + err.Error())
			}
			for _, d := range docs {
				k, _ := lookupKind(asString(d["kind"]))
				name := asString(dig(d, "metadata", "name"))
				ns := firstNonEmpty(asString(dig(d, "metadata", "namespace")), ka.ns)
				if o := c.find(k.Kind, ns, name); o != nil && o.Deleting == 0 {
					victims = append(victims, o)
				} else if ka.flags["ignore-not-found"] != "true" {
					errs.WriteString(fmt.Sprintf("Error from server (NotFound): error when deleting %q: %s", src.name, strings.TrimPrefix(notFound(k, name), "Error from server (NotFound): ")))
					status = 1
				}
			}
		}
	} else {
		refs, err := parseResourceArgs(ka.pos)
		if err != nil {
			return failure("error: " + err.Error())
		}
		sel, err := parseSelector(ka.flags["selector"])
		if err != nil {
			return failure("error: " + err.Error())
		}
		for _, ref := range refs {
			if ref.kind.Kind == "Node" {
				return failure("error: deleting nodes is done with: cluster node remove NAME")
			}
			if len(ref.names) == 0 && ka.flags["selector"] == "" && ka.flags["all"] != "true" {
				return failure("error: resource(s) were provided, but no name was specified")
			}
			ns := ka.ns
			if ka.all {
				ns = ""
			}
			for _, name := range ref.names {
				o := c.find(ref.kind.Kind, ns, name)
				if o == nil || (o.Deleting > 0 && o.Kind != "Pod") {
					if ka.flags["ignore-not-found"] != "true" {
						errs.WriteString(notFound(ref.kind, name))
						status = 1
					}
					continue
				}
				victims = append(victims, o)
			}
			if len(ref.names) == 0 {
				for _, o := range c.list(ref.kind.Kind, ns) {
					if o.Deleting == 0 && matches(sel, o.Labels) && !(o.Kind == "Namespace" && contains([]string{"default", "kube-system", "kube-public", "kube-node-lease"}, o.Name)) {
						victims = append(victims, o)
					}
				}
				if len(victims) == 0 {
					errs.WriteString("No resources found\n")
				}
			}
		}
	}
	force := ka.flags["force"] == "true" || ka.flags["grace-period"] == "0"
	if force && len(victims) > 0 {
		errs.WriteString("Warning: Immediate deletion does not wait for confirmation that the running resource has been terminated. The resource may continue to run on the cluster indefinitely.\n")
	}
	for _, o := range victims {
		if o.Kind == "Namespace" && contains([]string{"default", "kube-system", "kube-public"}, o.Name) {
			errs.WriteString(fmt.Sprintf("Error from server (Forbidden): namespaces %q is forbidden: this namespace may not be deleted\n", o.Name))
			status = 1
			continue
		}
		if o.Kind == "Pod" && force {
			c.deletePod(w, o, 0)
		} else {
			c.deleteObject(w, o)
		}
		label := strings.ToLower(o.Kind)
		if k := kindByName(o.Kind); strings.Contains(k.APIVersion, "/") {
			label += "." + strings.Split(k.APIVersion, "/")[0]
		}
		if force && o.Kind == "Pod" {
			out.WriteString(fmt.Sprintf("pod %q force deleted\n", o.Name))
		} else {
			out.WriteString(fmt.Sprintf("%s %q deleted", label, o.Name))
			if ka.all || ka.flags["namespace"] != "" && o.NS != "" {
				out.WriteString(" from " + o.NS + " namespace")
			}
			out.WriteString("\n")
		}
	}
	// kubectl delete waits for the objects to go away
	if ka.flags["wait"] != "false" && len(victims) > 0 {
		w.until(60, func() bool {
			for _, o := range victims {
				if c.find(o.Kind, o.NS, o.Name) == o {
					return false
				}
			}
			return true
		})
	}
	return outcome{out: out.String(), err: errs.String(), status: status}, nil
}

// ---- run

func (s *Shell) kubeRun(w *World, ka kubeArgs) (outcome, error) {
	c := w.Cluster
	if len(ka.pos) == 0 {
		return failure("error: NAME is required for run")
	}
	name := ka.pos[0]
	image := ka.flags["image"]
	if image == "" {
		return failure("error: required flag(s) \"image\" not set")
	}
	ct := map[string]any{"name": name, "image": image}
	var cmd []any
	for _, a := range ka.after {
		cmd = append(cmd, a)
	}
	if len(cmd) > 0 {
		if ka.flags["command"] == "true" {
			ct["command"] = cmd
		} else {
			ct["args"] = cmd
		}
	}
	if p := ka.flags["port"]; p != "" {
		ct["ports"] = []any{map[string]any{"containerPort": float64(asInt(p, 80))}}
	}
	var env []any
	for _, kv := range ka.repeated("env") {
		k, v, _ := strings.Cut(kv, "=")
		env = append(env, map[string]any{"name": k, "value": v})
	}
	if len(env) > 0 {
		ct["env"] = env
	}
	labels := map[string]any{"run": name}
	if l := ka.flags["labels"]; l != "" {
		labels = map[string]any{}
		for _, kv := range strings.Split(l, ",") {
			k, v, _ := strings.Cut(kv, "=")
			labels[k] = v
		}
	}
	restart := firstNonEmpty(ka.flags["restart"], "Always")
	doc := map[string]any{"apiVersion": "v1", "kind": "Pod", "metadata": map[string]any{"name": name, "namespace": ka.ns, "labels": labels},
		"spec": map[string]any{"containers": []any{ct}, "restartPolicy": restart}}
	interactive := ka.flags["stdin"] == "true" || ka.flags["tty"] == "true"
	if ka.flags["rm"] == "true" && interactive {
		// kubectl run tmp --rm -it --image=busybox -- wget -qO- http://web
		if len(ka.after) == 0 {
			return failure("error: an interactive shell is not available in the lab. Give the command after --, for example:\n  kubectl run tmp --rm -it --image=busybox --restart=Never -- wget -qO- http://web")
		}
		o, err := c.objectFrom(w, doc, ka, "", "create")
		if err != nil {
			return failure(err.Error())
		}
		if b := lookupImage(image, nil, nil, 0); !b.Exists {
			return failure("error: timed out waiting for the condition\n(lab: " + b.PullError + ")")
		}
		c.defaults(w, o)
		o.Pod = &PodRun{Stage: "running", Reason: "Running", Ready: true, IP: "10.244.0.250", Node: c.Nodes[len(c.Nodes)-1].Name, Started: w.Clock}
		res := c.execIn(w, o, ka.after)
		res.out += fmt.Sprintf("pod %q deleted from %s namespace\n", name, ka.ns)
		return res, nil
	}
	if interactive && len(ka.after) == 0 {
		return failure("error: an interactive shell is not available in the lab. Create the pod, then: kubectl exec " + name + " -- COMMAND")
	}
	return s.createDoc(w, ka, doc)
}

// ---- expose

func (s *Shell) kubeExpose(w *World, ka kubeArgs) (outcome, error) {
	o, _, err := s.target(w, ka, "")
	if err != nil {
		return failure(err.Error())
	}
	var selector map[string]any
	var ports []any
	switch o.Kind {
	case "Deployment", "ReplicaSet", "StatefulSet":
		selector = toAnyMap(stringMap(dig(o.Spec, "selector", "matchLabels")))
		for _, ct := range containersOf(podSpecOf(o)) {
			for _, p := range asList(ct["ports"]) {
				ports = append(ports, asMap(p)["containerPort"])
			}
		}
	case "Pod":
		selector = toAnyMap(o.Labels)
		for _, ct := range containersOf(o.Spec) {
			for _, p := range asList(ct["ports"]) {
				ports = append(ports, asMap(p)["containerPort"])
			}
		}
	case "Service":
		selector = asMap(deepCopy(o.Spec["selector"]))
	default:
		return failure("error: cannot expose a " + o.Kind)
	}
	if len(selector) == 0 {
		return failure("error: couldn't retrieve selectors via --selector flag or introspection: the " + strings.ToLower(o.Kind) + " has no labels to select")
	}
	port := ka.flags["port"]
	if port == "" {
		if len(ports) == 0 {
			return failure("error: couldn't find port via --port flag or introspection\nSee 'kubectl expose -h' for help and examples")
		}
		port = asString(ports[0])
	}
	target := firstNonEmpty(ka.flags["target-port"], port)
	name := firstNonEmpty(ka.flags["name"], o.Name)
	pm := map[string]any{"port": float64(asInt(port, 80)), "protocol": "TCP"}
	if n, err := strconv.Atoi(target); err == nil {
		pm["targetPort"] = float64(n)
	} else {
		pm["targetPort"] = target
	}
	spec := map[string]any{"ports": []any{pm}, "selector": selector}
	if t := ka.flags["type"]; t != "" {
		spec["type"] = t
	}
	doc := map[string]any{"apiVersion": "v1", "kind": "Service", "metadata": map[string]any{"name": name, "namespace": ka.ns, "labels": toAnyMap(o.Labels)}, "spec": spec}
	if len(o.Labels) == 0 {
		delete(asMap(doc["metadata"]), "labels")
	}
	r, err := s.createDoc(w, ka, doc)
	r.out = strings.Replace(r.out, " created", " exposed", 1)
	return r, err
}

// ---- scale and autoscale

func (s *Shell) kubeScale(w *World, ka kubeArgs) (outcome, error) {
	o, _, err := s.target(w, ka, "")
	if err != nil {
		return failure(err.Error())
	}
	n, convErr := strconv.Atoi(ka.flags["replicas"])
	if convErr != nil || n < 0 {
		return failure("error: The --replicas=COUNT flag is required, and COUNT must be greater than or equal to 0")
	}
	if !contains([]string{"Deployment", "ReplicaSet", "StatefulSet"}, o.Kind) {
		return failure(fmt.Sprintf("error: no scaler has been implemented for %q", o.Kind))
	}
	if cur := ka.flags["current-replicas"]; cur != "" && asInt(cur, -1) != asInt(o.Spec["replicas"], 1) {
		return failure("error: Expected replicas to be " + cur + ", was " + strconv.Itoa(asInt(o.Spec["replicas"], 1)))
	}
	if asInt(o.Spec["replicas"], 1) != n {
		o.Generation++
	}
	o.Spec["replicas"] = float64(n)
	w.advance(1)
	return outcome{out: resourceName(o.Kind) + "/" + o.Name + " scaled\n"}, nil
}

func (s *Shell) kubeAutoscale(w *World, ka kubeArgs) (outcome, error) {
	o, _, err := s.target(w, ka, "")
	if err != nil {
		return failure(err.Error())
	}
	maxR := asInt(ka.flags["max"], 0)
	if maxR < 1 {
		return failure("error: --max=MAXPODS is required and must be at least 1")
	}
	spec := map[string]any{"scaleTargetRef": map[string]any{"apiVersion": o.APIVersion, "kind": o.Kind, "name": o.Name}, "minReplicas": float64(asInt(ka.flags["min"], 1)), "maxReplicas": float64(maxR)}
	if cpu := ka.flags["cpu-percent"]; cpu != "" {
		spec["metrics"] = []any{map[string]any{"type": "Resource", "resource": map[string]any{"name": "cpu", "target": map[string]any{"type": "Utilization", "averageUtilization": float64(asInt(cpu, 80))}}}}
	} else if cpu := ka.flags["cpu"]; cpu != "" {
		spec["metrics"] = []any{map[string]any{"type": "Resource", "resource": map[string]any{"name": "cpu", "target": map[string]any{"type": "Utilization", "averageUtilization": float64(asInt(strings.TrimSuffix(cpu, "%"), 80))}}}}
	}
	doc := map[string]any{"apiVersion": "autoscaling/v2", "kind": "HorizontalPodAutoscaler", "metadata": map[string]any{"name": firstNonEmpty(ka.flags["name"], o.Name), "namespace": ka.ns}, "spec": spec}
	r, err := s.createDoc(w, ka, doc)
	r.out = strings.Replace(r.out, " created", " autoscaled", 1)
	return r, err
}

// ---- set image / env / resources

func (s *Shell) kubeSet(w *World, ka kubeArgs) (outcome, error) {
	if len(ka.pos) == 0 {
		return failure("error: kubectl set image|env|resources|serviceaccount RESOURCE ...")
	}
	what := ka.pos[0]
	ka.pos = ka.pos[1:]
	o, rest, err := s.target(w, ka, "")
	if err != nil {
		return failure(err.Error())
	}
	spec := podSpecOf(o)
	if spec == nil {
		return failure("error: " + strings.ToLower(o.Kind) + " has no pod template")
	}
	cts := containersOf(spec)
	switch what {
	case "image":
		if len(rest) == 0 {
			return failure("error: kubectl set image " + strings.ToLower(o.Kind) + "/" + o.Name + " CONTAINER=IMAGE")
		}
		for _, kv := range rest {
			name, image, ok := strings.Cut(kv, "=")
			if !ok {
				return failure("error: expected CONTAINER=IMAGE, got " + kv)
			}
			found := false
			for _, ct := range cts {
				if name == "*" || asString(ct["name"]) == name {
					ct["image"] = image
					found = true
				}
			}
			if !found {
				return failure(fmt.Sprintf("error: unable to find container named %q", name))
			}
		}
		o.Generation++
		w.advance(1)
		return outcome{out: resourceName(o.Kind) + "/" + o.Name + " image updated\n"}, nil
	case "env":
		ct := cts[0]
		if name := ka.flags["containers"] + ka.flags["c"]; name != "" {
			for _, x := range cts {
				if asString(x["name"]) == name {
					ct = x
				}
			}
		}
		if ka.flags["list"] == "true" {
			var b strings.Builder
			fmt.Fprintf(&b, "# %s %s, container %s\n", o.Kind, o.Name, asString(ct["name"]))
			for _, e := range asList(ct["env"]) {
				m := asMap(e)
				if from := asMap(m["valueFrom"]); from != nil {
					for _, kind := range []string{"configMapKeyRef", "secretKeyRef"} {
						if r := asMap(from[kind]); r != nil {
							label := map[string]string{"configMapKeyRef": "configmap", "secretKeyRef": "secret"}[kind]
							fmt.Fprintf(&b, "# %s from %s %s\n", asString(m["name"]), label, asString(r["name"]))
						}
					}
					continue
				}
				fmt.Fprintf(&b, "%s=%s\n", asString(m["name"]), asString(m["value"]))
			}
			for _, ef := range asList(ct["envFrom"]) {
				for _, kind := range []string{"configMapRef", "secretRef"} {
					if r := asMap(asMap(ef)[kind]); r != nil {
						fmt.Fprintf(&b, "# envFrom %s %s\n", strings.TrimSuffix(kind, "Ref"), asString(r["name"]))
					}
				}
			}
			return outcome{out: b.String()}, nil
		}
		env := asList(ct["env"])
		for _, kv := range rest {
			if strings.HasSuffix(kv, "-") {
				name := strings.TrimSuffix(kv, "-")
				var kept []any
				for _, e := range env {
					if asString(asMap(e)["name"]) != name {
						kept = append(kept, e)
					}
				}
				env = kept
				continue
			}
			k, v, ok := strings.Cut(kv, "=")
			if !ok {
				return failure("error: expected NAME=VALUE or NAME-, got " + kv)
			}
			replaced := false
			for _, e := range env {
				if asString(asMap(e)["name"]) == k {
					asMap(e)["value"] = v
					replaced = true
				}
			}
			if !replaced {
				env = append(env, map[string]any{"name": k, "value": v})
			}
		}
		if from := ka.flags["from"]; from != "" {
			kind, name, _ := strings.Cut(from, "/")
			k, ok := lookupKind(kind)
			if !ok || (k.Kind != "ConfigMap" && k.Kind != "Secret") {
				return failure("error: --from must be configmap/NAME or secret/NAME")
			}
			src := w.Cluster.find(k.Kind, o.NS, name)
			if src == nil {
				return failure(strings.TrimSuffix(notFound(k, name), "\n"))
			}
			refKey := "configMapKeyRef"
			if k.Kind == "Secret" {
				refKey = "secretKeyRef"
			}
			prefix := ka.flags["prefix"]
			for _, key := range sortedKeys(src.Data) {
				envName := prefix + strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(key))
				entry := map[string]any{"name": envName, "valueFrom": map[string]any{refKey: map[string]any{"name": name, "key": key}}}
				replaced := false
				for i, e := range env {
					if asString(asMap(e)["name"]) == envName {
						env[i] = entry
						replaced = true
					}
				}
				if !replaced {
					env = append(env, entry)
				}
			}
		}
		ct["env"] = env
		if len(env) == 0 {
			delete(ct, "env")
		}
		o.Generation++
		w.advance(1)
		return outcome{out: resourceName(o.Kind) + "/" + o.Name + " env updated\n"}, nil
	case "serviceaccount", "sa":
		if len(rest) != 1 {
			return failure("error: kubectl set serviceaccount " + strings.ToLower(o.Kind) + "/" + o.Name + " SERVICE_ACCOUNT")
		}
		spec["serviceAccountName"] = rest[0]
		o.Generation++
		w.advance(1)
		return outcome{out: resourceName(o.Kind) + "/" + o.Name + " serviceaccount updated\n"}, nil
	case "resources":
		if name := firstNonEmpty(ka.flags["containers"], ka.flags["c"], ka.flags["container"]); name != "" && name != "*" {
			var picked []map[string]any
			for _, ct := range cts {
				if asString(ct["name"]) == name {
					picked = append(picked, ct)
				}
			}
			if len(picked) == 0 {
				return failure(fmt.Sprintf("error: unable to find container named %s", name))
			}
			cts = picked
		}
		for _, ct := range cts {
			res := asMap(ct["resources"])
			if res == nil {
				res = map[string]any{}
				ct["resources"] = res
			}
			for _, kind := range []string{"requests", "limits"} {
				if v := ka.flags[kind]; v != "" {
					m := asMap(res[kind])
					if m == nil {
						m = map[string]any{}
						res[kind] = m
					}
					for _, kv := range strings.Split(v, ",") {
						k, val, _ := strings.Cut(kv, "=")
						m[k] = val
					}
				}
			}
		}
		o.Generation++
		w.advance(1)
		return outcome{out: resourceName(o.Kind) + "/" + o.Name + " resource requirements updated\n"}, nil
	}
	return failure("error: unknown set command " + what)
}

// ---- rollout

func (s *Shell) kubeRollout(w *World, ka kubeArgs) (outcome, error) {
	c := w.Cluster
	if len(ka.pos) == 0 {
		return failure("error: kubectl rollout status|history|undo|restart|pause|resume RESOURCE")
	}
	verb := ka.pos[0]
	ka.pos = ka.pos[1:]
	o, _, err := s.target(w, ka, "")
	if err != nil {
		return failure(err.Error())
	}
	ref := resourceName(o.Kind) + "/" + o.Name
	if !contains([]string{"Deployment", "StatefulSet", "DaemonSet"}, o.Kind) {
		return failure("error: no rollout for " + o.Kind)
	}
	switch verb {
	case "status":
		timeout := 600.0
		if t := ka.flags["timeout"]; t != "" {
			if timeout, err = parseDuration(t); err != nil {
				return failure("error: " + err.Error())
			}
		}
		var lines []string
		last := ""
		note := func(line string) {
			if line != last {
				lines = append(lines, line)
				last = line
			}
		}
		check := func() (bool, string) {
			c.refreshStatus(w)
			replicas := asInt(o.Spec["replicas"], 1)
			switch o.Kind {
			case "Deployment":
				if o.Status["progressing"] == "ProgressDeadlineExceeded" {
					return true, "error: deployment \"" + o.Name + "\" exceeded its progress deadline"
				}
				updated, avail, total := asInt(o.Status["updatedReplicas"], 0), asInt(o.Status["availableReplicas"], 0), asInt(o.Status["replicas"], 0)
				switch {
				case updated < replicas:
					note(fmt.Sprintf("Waiting for deployment %q rollout to finish: %d out of %d new replicas have been updated...", o.Name, updated, replicas))
				case total > updated:
					note(fmt.Sprintf("Waiting for deployment %q rollout to finish: %d old replicas are pending termination...", o.Name, total-updated))
				case avail < updated:
					note(fmt.Sprintf("Waiting for deployment %q rollout to finish: %d of %d updated replicas are available...", o.Name, avail, updated))
				default:
					return true, ""
				}
			default:
				ready, updated := asInt(o.Status["readyReplicas"], 0), asInt(o.Status["updatedReplicas"], 0)
				if o.Kind == "DaemonSet" {
					replicas = asInt(o.Status["desiredNumberScheduled"], 0)
					ready = asInt(o.Status["numberReady"], 0)
				}
				if ready >= replicas && updated >= replicas {
					return true, ""
				}
				if o.Kind == "DaemonSet" {
					note(fmt.Sprintf("Waiting for daemon set %q rollout to finish: %d of %d updated pods are available...", o.Name, ready, replicas))
				} else {
					note(fmt.Sprintf("Waiting for %d pods to be ready...", replicas-ready))
				}
			}
			return false, ""
		}
		var failureText string
		ok, _ := w.until(timeout, func() bool {
			done, msg := check()
			failureText = msg
			return done
		})
		out := strings.Join(lines, "\n")
		if out != "" {
			out += "\n"
		}
		if failureText != "" {
			return outcome{out: out, err: failureText + "\n", status: 1}, nil
		}
		if !ok {
			return outcome{out: out, err: "error: timed out waiting for the condition\n", status: 1}, nil
		}
		if o.Kind == "Deployment" {
			return outcome{out: out + fmt.Sprintf("deployment %q successfully rolled out\n", o.Name)}, nil
		}
		if o.Kind == "DaemonSet" {
			return outcome{out: out + fmt.Sprintf("daemon set %q successfully rolled out\n", o.Name)}, nil
		}
		return outcome{out: out + fmt.Sprintf("statefulset rolling update complete %d pods at revision %s-%s...\n", asInt(o.Spec["replicas"], 1), o.Name, templateHashOf(o))}, nil
	case "history":
		if o.Kind != "Deployment" {
			return outcome{out: ref + "\nREVISION  CHANGE-CAUSE\n1         <none>\n"}, nil
		}
		rss := c.owned(o, "ReplicaSet")
		sort.SliceStable(rss, func(i, j int) bool { return revisionOf(rss[i]) < revisionOf(rss[j]) })
		if r := ka.flags["revision"]; r != "" {
			for _, rs := range rss {
				if strconv.Itoa(revisionOf(rs)) == r {
					var b strings.Builder
					fmt.Fprintf(&b, "%s with revision #%s\nPod Template:\n  Labels:\t%s\n", ref, r, formatLabels(stringMap(dig(rs.Spec, "template", "metadata", "labels"))))
					if cause := rs.Annotations["kubernetes.io/change-cause"]; cause != "" {
						fmt.Fprintf(&b, "  Annotations:\tkubernetes.io/change-cause: %s\n", cause)
					}
					b.WriteString("  Containers:\n")
					for _, ct := range containersOf(podSpecOf(rs)) {
						var ports []string
						for _, p := range asList(ct["ports"]) {
							ports = append(ports, strconv.Itoa(asInt(asMap(p)["containerPort"], 0))+"/TCP")
						}
						fmt.Fprintf(&b, "   %s:\n    Image:\t%s\n    Port:\t%s\n    Host Port:\t0/TCP\n    Environment:\t<none>\n    Mounts:\t<none>\n", asString(ct["name"]), asString(ct["image"]), firstNonEmpty(strings.Join(ports, ", "), "<none>"))
					}
					b.WriteString("  Volumes:\t<none>\n")
					return outcome{out: b.String()}, nil
				}
			}
			return failure("error: unable to find the specified revision")
		}
		t := table{header: []string{"REVISION", "CHANGE-CAUSE"}}
		for _, rs := range rss {
			t.add(strconv.Itoa(revisionOf(rs)), firstNonEmpty(rs.Annotations["kubernetes.io/change-cause"], "<none>"))
		}
		return outcome{out: ref + " \n" + t.render(false) + "\n"}, nil
	case "undo":
		if o.Kind != "Deployment" {
			return failure("error: rollout undo is simulated for Deployments")
		}
		rss := c.owned(o, "ReplicaSet")
		sort.SliceStable(rss, func(i, j int) bool { return revisionOf(rss[i]) > revisionOf(rss[j]) })
		hash := templateHashOf(o)
		var to *Object
		want := ka.flags["to-revision"]
		for _, rs := range rss {
			if want != "" && want != "0" {
				if strconv.Itoa(revisionOf(rs)) == want {
					to = rs
				}
			} else if rs.Labels["pod-template-hash"] != hash {
				to = rs
				break
			}
		}
		if to == nil {
			if want != "" {
				return failure("error: unable to find specified revision " + want + " in history")
			}
			return failure("error: no rollout history found for " + ref)
		}
		tmpl := asMap(deepCopy(to.Spec["template"]))
		labels := asMap(dig(tmpl, "metadata", "labels"))
		delete(labels, "pod-template-hash")
		o.Spec["template"] = tmpl
		o.Generation++
		if cause := to.Annotations["kubernetes.io/change-cause"]; cause != "" {
			if o.Annotations == nil {
				o.Annotations = map[string]string{}
			}
			o.Annotations["kubernetes.io/change-cause"] = cause
		}
		w.advance(1)
		return outcome{out: ref + " rolled back\n"}, nil
	case "restart":
		tmpl := asMap(o.Spec["template"])
		meta := asMap(tmpl["metadata"])
		if meta == nil {
			meta = map[string]any{}
			tmpl["metadata"] = meta
		}
		ann := asMap(meta["annotations"])
		if ann == nil {
			ann = map[string]any{}
			meta["annotations"] = ann
		}
		ann["kubectl.kubernetes.io/restartedAt"] = c.timestamp(w.Clock)
		o.Generation++
		w.advance(1)
		return outcome{out: ref + " restarted\n"}, nil
	case "pause", "resume":
		paused := verb == "pause"
		if (o.Spec["paused"] == true) == paused {
			return failure("error: " + ref + " is already " + map[bool]string{true: "paused", false: "resumed"}[paused])
		}
		o.Spec["paused"] = paused
		if !paused {
			delete(o.Spec, "paused")
		}
		w.advance(1)
		return outcome{out: ref + " " + map[bool]string{true: "paused", false: "resumed"}[paused] + "\n"}, nil
	}
	return failure("error: unknown rollout command " + verb)
}

func indent(text, pad string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for i, l := range lines {
		lines[i] = pad + l
	}
	return strings.Join(lines, "\n") + "\n"
}

// ---- logs

func (s *Shell) podsFor(w *World, ka kubeArgs) ([]*Object, error) {
	c := w.Cluster
	if sel := ka.flags["selector"]; sel != "" {
		reqs, err := parseSelector(sel)
		if err != nil {
			return nil, err
		}
		var pods []*Object
		for _, p := range c.list("Pod", ka.ns) {
			if matches(reqs, p.Labels) && p.Deleting == 0 {
				pods = append(pods, p)
			}
		}
		if len(pods) == 0 {
			return nil, fmt.Errorf("No resources found in %s namespace.", ka.ns)
		}
		return pods, nil
	}
	o, _, err := s.target(w, ka, "Pod")
	if err != nil {
		return nil, err
	}
	if o.Kind == "Pod" {
		return []*Object{o}, nil
	}
	var pods []*Object
	switch o.Kind {
	case "Job":
		pods = c.owned(o, "Pod")
	default:
		pods = c.targetPods(o)
	}
	if len(pods) == 0 {
		return nil, fmt.Errorf("error: no pods for %s/%s", strings.ToLower(o.Kind), o.Name)
	}
	sort.SliceStable(pods, func(i, j int) bool { return pods[i].Name < pods[j].Name })
	return pods[:1], nil
}

func (s *Shell) kubeLogs(w *World, ka kubeArgs) (outcome, error) {
	c := w.Cluster
	pods, err := s.podsFor(w, ka)
	if err != nil {
		return failure(err.Error())
	}
	var out strings.Builder
	for _, p := range pods {
		cts := containersOf(p.Spec)
		name := ka.flags["container"]
		if name == "" {
			if len(cts) > 1 {
				return failure(fmt.Sprintf("error: a container name must be specified for pod %s, choose one of: [%s]", p.Name, strings.Join(containerNames(cts), " ")))
			}
			name = asString(cts[0]["name"])
		} else if !contains(containerNames(cts), name) && !contains(containerNames(c.initContainers(p)), name) {
			return failure(fmt.Sprintf("error: container %s is not valid for pod %s", name, p.Name))
		}
		r := p.Pod
		var lines []string
		if inits := c.initContainers(p); contains(containerNames(inits), name) {
			// an init container's log is what it printed before it exited
			i := slices.Index(containerNames(inits), name)
			b := c.behaviorOf(p, inits[i])
			switch {
			case i < r.InitDone || r.Stage == "running" || r.Stage == "done" || r.Stage == "backoff":
				lines = append(append(lines, b.StartLog...), b.CrashLog...)
			case i == r.InitDone && r.Stage == "init" && strings.HasPrefix(r.Reason, "Init:CrashLoopBackOff"):
				lines = r.LastLog
			case i == r.InitDone && r.Stage == "init":
				lines = b.StartLog
			default:
				return failure(fmt.Sprintf("Error from server (BadRequest): container %q in pod %q is waiting to start: PodInitializing", name, p.Name))
			}
		} else if ka.flags["previous"] == "true" {
			if r.Restarts == 0 {
				return failure(fmt.Sprintf("Error from server (BadRequest): previous terminated container %q in pod %q not found", name, p.Name))
			}
			lines = r.LastLog
		} else {
			switch r.Stage {
			case "pending", "pulling", "pullbackoff", "creating", "init":
				why := "ContainerCreating"
				if r.Reason == "ImagePullBackOff" || r.Reason == "ErrImagePull" {
					why = "trying and failing to pull image"
				} else if r.Reason == "CreateContainerConfigError" {
					why = "CreateContainerConfigError"
				} else if r.Node == "" {
					return failure(fmt.Sprintf("Error from server (BadRequest): container %q in pod %q is waiting to start: pod has not been scheduled", name, p.Name))
				}
				return failure(fmt.Sprintf("Error from server (BadRequest): container %q in pod %q is waiting to start: %s", name, p.Name, why))
			case "backoff", "done":
				lines = r.LastLog
			default:
				lines = r.Log
			}
		}
		if t := ka.flags["tail"]; t != "" && t != "-1" {
			n := asInt(t, 10)
			if len(lines) > n {
				lines = lines[len(lines)-n:]
			}
		}
		// like kubectl, lines from several pods are only labelled with --prefix
		prefix := ""
		if ka.flags["prefix"] == "true" {
			prefix = "[pod/" + p.Name + "/" + name + "] "
		}
		for _, l := range lines {
			if ka.flags["timestamps"] == "true" {
				l = c.timestamp(w.Clock) + " " + l
			}
			out.WriteString(prefix + l + "\n")
		}
	}
	errText := ""
	if ka.flags["follow"] == "true" || ka.flags["f"] == "true" {
		errText = "(lab: -f prints the log so far; run it again after traffic or cluster tick to see more)\n"
	}
	return outcome{out: out.String(), err: errText}, nil
}

func containerNames(cts []map[string]any) []string {
	var out []string
	for _, ct := range cts {
		out = append(out, asString(ct["name"]))
	}
	return out
}

// ---- exec

func (s *Shell) kubeExec(w *World, ka kubeArgs) (outcome, error) {
	pods, err := s.podsFor(w, ka)
	if err != nil {
		return failure(err.Error())
	}
	p := pods[0]
	if len(ka.after) == 0 {
		if ka.flags["stdin"] == "true" {
			return failure("error: an interactive shell is not available in the lab; give a command after --, for example:\n  kubectl exec " + p.Name + " -- env\n  kubectl exec " + p.Name + " -- curl -s http://web")
		}
		return failure("error: you must specify at least one command for the container")
	}
	if p.Pod.Stage == "done" {
		return failure("error: cannot exec into a container in a completed pod; current phase is " + asString(p.Status["phase"]))
	}
	if p.Pod.Stage != "running" {
		return failure(fmt.Sprintf("error: unable to upgrade connection: container not found (%q)", asString(containersOf(p.Spec)[0]["name"])))
	}
	cts := containersOf(p.Spec)
	ct, note := cts[0], ""
	if name := ka.flags["container"]; name != "" {
		ct = nil
		for _, x := range cts {
			if asString(x["name"]) == name {
				ct = x
			}
		}
		if ct == nil {
			return failure(fmt.Sprintf("error: container %s not found in pod %s", name, p.Name))
		}
	} else if len(cts) > 1 {
		note = fmt.Sprintf("Defaulted container %q out of: %s\n", asString(ct["name"]), strings.Join(containerNames(cts), ", "))
	}
	o := w.Cluster.execInContainer(w, p, ct, ka.after)
	o.err = note + o.err
	if o.status != 0 && !strings.Contains(o.err, "command terminated with exit code") && !strings.HasPrefix(o.err, "OCI runtime exec failed") {
		o.err += fmt.Sprintf("command terminated with exit code %d\n", o.status)
	}
	return o, nil
}

// execIn runs a command "inside" a pod's first container.
func (c *Cluster) execIn(w *World, p *Object, argv []string) outcome {
	return c.execInContainer(w, p, containersOf(p.Spec)[0], argv)
}

// execInContainer runs argv in one container of a pod, through the same
// container shell docker exec uses: sh -c scripts with pipes and
// expansions, the image's own files and tools, the container's environment,
// its mounted ConfigMaps and Secrets, and the network as the pod sees it.
func (c *Cluster) execInContainer(w *World, p *Object, ct map[string]any, argv []string) outcome {
	return c.podBox(w, p, ct).exec(argv, "")
}

// podBox describes what commands inside a pod's container can see.
func (c *Cluster) podBox(w *World, p *Object, ct map[string]any) *containerBox {
	env, _ := c.podEnv(p, ct)
	if started, ok := p.Pod.Env[asString(ct["name"])]; ok {
		env = copyMap(started)
	}
	if env == nil {
		env = map[string]string{}
	}
	env["HOSTNAME"] = p.Name
	env["PATH"] = firstNonEmpty(env["PATH"], "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	env["KUBERNETES_SERVICE_HOST"] = "10.96.0.1"
	env["KUBERNETES_SERVICE_PORT"] = "443"
	env["KUBERNETES_SERVICE_PORT_HTTPS"] = "443"
	var main []string
	for _, x := range append(asList(ct["command"]), asList(ct["args"])...) {
		main = append(main, asString(x))
	}
	image := asString(ct["image"])
	if w.Docker != nil {
		image = dockerFamilyImage(w, image)
	}
	sa := firstNonEmpty(asString(p.Spec["serviceAccountName"]), "default")
	token := "eyJhbGciOiJSUzI1NiIsImtpZCI6ImxhYiJ9." + base64.RawURLEncoding.EncodeToString([]byte(`{"aud":["https://kubernetes.default.svc.cluster.local"],"iss":"https://kubernetes.default.svc.cluster.local","sub":"system:serviceaccount:`+p.NS+`:`+sa+`"}`)) + ".bGFiLXNpZ25hdHVyZQ"
	const saDir = "/var/run/secrets/kubernetes.io/serviceaccount"
	box := &containerBox{
		image:    image,
		hostname: p.Name,
		workdir:  asString(ct["workingDir"]),
		main:     strings.Join(main, " "),
		clock:    c.timestamp(w.Clock),
		env:      env,
		files: map[string]string{
			"/etc/hostname":      p.Name + "\n",
			"/etc/resolv.conf":   "search " + p.NS + ".svc.cluster.local svc.cluster.local cluster.local\nnameserver 10.96.0.10\noptions ndots:5\n",
			"/etc/hosts":         "127.0.0.1\tlocalhost\n" + p.Pod.IP + "\t" + p.Name + "\n",
			saDir + "/namespace": p.NS,
			saDir + "/token":     token,
			saDir + "/ca.crt":    "-----BEGIN CERTIFICATE-----\nMIIDBTCCAe2gAwIBAgIIlab...(lab: the cluster CA)\n-----END CERTIFICATE-----\n",
		},
		noShell: strings.Contains(image, "distroless") || image == "scratch",
	}
	if box.main == "" {
		box.main = image
	}
	if w.Docker != nil {
		if img := w.Docker.image(asString(ct["image"])); img != nil {
			if box.main == image {
				box.main = strings.Join(append(append([]string(nil), img.Entrypoint...), img.Cmd...), " ")
			}
			box.noShell = box.noShell || img.Base == "scratch"
		}
	}
	for _, vm := range asList(ct["volumeMounts"]) {
		mount := asMap(vm)
		mp := strings.TrimSuffix(asString(mount["mountPath"]), "/")
		box.masks = append(box.masks, mp)
		files := c.volumeFiles(p, asString(mount["name"]))
		if sub := asString(mount["subPath"]); sub != "" {
			if v, ok := files[sub]; ok {
				box.files[mp] = v
			}
			continue
		}
		for name, v := range files {
			box.files[mp+"/"+name] = v
		}
	}
	box.extra = func(argv []string, stdin string) (outcome, bool) {
		args := argv[1:]
		switch path.Base(argv[0]) {
		case "curl", "wget":
			return c.curlFrom(w, p, path.Base(argv[0]), args), true
		case "nslookup", "host", "dig", "getent":
			return c.podLookup(p, args), true
		case "ps":
			b := c.behaviorOf(p, ct)
			proc := box.main
			if len(b.Ports) > 0 {
				proc += " (listening on " + strings.Join(intsToStrings(b.Ports), ",") + ")"
			}
			return outcome{out: "PID   USER     TIME  COMMAND\n    1 root      0:00 " + proc + "\n   42 root      0:00 " + strings.Join(argv, " ") + "\n"}, true
		case "psql", "mysql":
			if len(args) > 0 && (args[0] == "--version" || args[0] == "-V") {
				return outcome{}, false
			}
			return outcome{out: "(lab: database clients are not simulated; the pod's env shows its connection settings)\n"}, true
		}
		return outcome{}, false
	}
	return box
}

// podLookup answers nslookup and friends from the cluster's DNS.
func (c *Cluster) podLookup(p *Object, args []string) outcome {
	if len(args) == 0 {
		return outcome{err: "usage: nslookup NAME\n", status: 1}
	}
	name := args[len(args)-1]
	o := c.resolveHost(name, p.NS)
	if o == nil {
		return outcome{out: "Server:\t\t10.96.0.10\nAddress:\t10.96.0.10:53\n\n", err: "** server can't find " + name + ": NXDOMAIN\n", status: 1}
	}
	fq, ip := o.Name+"."+o.NS+".svc.cluster.local", asString(o.Spec["clusterIP"])
	if ext := asString(o.Spec["externalName"]); ext != "" {
		return outcome{out: "Server:\t\t10.96.0.10\nAddress:\t10.96.0.10:53\n\n" + fq + "\tcanonical name = " + ext + ".\n(lab: " + ext + " is outside the cluster; there is no internet to resolve it further)\n"}
	}
	if o.Kind == "Pod" {
		fq, ip = o.Name+"."+asString(o.Spec["subdomain"])+"."+o.NS+".svc.cluster.local", o.Pod.IP
	}
	if ip == "None" {
		var ips []string
		for _, ep := range c.endpointsOf(o, false) {
			ips = append(ips, "Name:\t"+fq+"\nAddress: "+ep.Pod.IP)
		}
		return outcome{out: "Server:\t\t10.96.0.10\nAddress:\t10.96.0.10:53\n\n" + strings.Join(ips, "\n") + "\n"}
	}
	return outcome{out: "Server:\t\t10.96.0.10\nAddress:\t10.96.0.10:53\n\nName:\t" + fq + "\nAddress: " + ip + "\n"}
}

func (c *Cluster) volumeFiles(p *Object, volume string) map[string]string {
	files := map[string]string{}
	for _, v := range asList(p.Spec["volumes"]) {
		m := asMap(v)
		if asString(m["name"]) != volume {
			continue
		}
		pick := func(src *Object, items []any) {
			if len(items) == 0 {
				for k, val := range src.Data {
					files[k] = decodeData(src, val)
				}
				return
			}
			for _, it := range items {
				im := asMap(it)
				if val, ok := src.Data[asString(im["key"])]; ok {
					files[firstNonEmpty(asString(im["path"]), asString(im["key"]))] = decodeData(src, val)
				}
			}
		}
		if cm := asMap(m["configMap"]); cm != nil {
			if src := c.find("ConfigMap", p.NS, asString(cm["name"])); src != nil {
				pick(src, asList(cm["items"]))
			}
		}
		if sec := asMap(m["secret"]); sec != nil {
			if src := c.find("Secret", p.NS, asString(sec["secretName"])); src != nil {
				pick(src, asList(sec["items"]))
			}
		}
	}
	return files
}

// ---- port-forward

func (s *Shell) kubePortForward(w *World, ka kubeArgs) (outcome, error) {
	c := w.Cluster
	if ka.flags["stop"] == "true" {
		var kept []*Forward
		var stopped []string
		for _, f := range c.Forwards {
			if len(ka.pos) == 0 || contains(ka.pos, strconv.Itoa(f.Local)) {
				stopped = append(stopped, strconv.Itoa(f.Local))
				continue
			}
			kept = append(kept, f)
		}
		c.Forwards = kept
		if len(stopped) == 0 {
			return failure("error: no port-forward on that port")
		}
		return outcome{out: "Stopped forwarding " + strings.Join(stopped, ", ") + "\n"}, nil
	}
	if len(ka.pos) == 0 {
		if len(c.Forwards) == 0 {
			return failure("error: TYPE/NAME and list of ports are required for port-forward")
		}
		var b strings.Builder
		for _, f := range c.Forwards {
			fmt.Fprintf(&b, "127.0.0.1:%d -> %s/%s:%d (%s)\n", f.Local, strings.ToLower(f.Kind), f.Name, f.Port, f.NS)
		}
		return outcome{out: b.String()}, nil
	}
	o, ports, err := s.target(w, ka, "Pod")
	if err != nil {
		return failure(err.Error())
	}
	if len(ports) == 0 {
		return failure("error: TYPE/NAME and list of ports are required for port-forward")
	}
	var b strings.Builder
	for _, spec := range ports {
		local, remote, ok := strings.Cut(spec, ":")
		if !ok {
			remote = local
		}
		lp, err1 := strconv.Atoi(local)
		if o.Kind == "Service" {
			for _, sp := range asList(o.Spec["ports"]) {
				if asString(asMap(sp)["name"]) == remote {
					remote = strconv.Itoa(asInt(asMap(sp)["port"], 0))
				}
			}
		} else if n := resolvePort(containersOf(podSpecOf(o))[0], remote); n > 0 {
			remote = strconv.Itoa(n)
		}
		if !ok {
			local = remote
			lp, err1 = strconv.Atoi(local)
		}
		rp, err2 := strconv.Atoi(remote)
		if err1 != nil || err2 != nil || lp < 1 || lp > 65535 {
			return failure("error: invalid port spec " + spec)
		}
		shown := rp
		switch o.Kind {
		case "Pod":
			if o.Pod.Stage != "running" {
				return failure("error: unable to forward port because pod is not running. Current status=" + firstNonEmpty(asString(o.Status["phase"]), "Pending"))
			}
		case "Service":
			pods := c.endpointsOf(o, false)
			if len(pods) == 0 {
				return failure("error: unable to forward port because pod is not running. Current status=Pending\n(lab: service " + o.Name + " has no ready pods)")
			}
			if tp, ok := targetPortOf(o, rp, pods[0]); ok {
				shown = tp
			} else {
				return failure(fmt.Sprintf("error: Service %s does not have a service port %d", o.Name, rp))
			}
		case "Deployment":
		default:
			return failure("error: cannot port-forward to a " + o.Kind)
		}
		for i, f := range c.Forwards {
			if f.Local == lp {
				c.Forwards = append(c.Forwards[:i], c.Forwards[i+1:]...)
				break
			}
		}
		c.Forwards = append(c.Forwards, &Forward{Local: lp, NS: o.NS, Kind: o.Kind, Name: o.Name, Port: rp})
		fmt.Fprintf(&b, "Forwarding from 127.0.0.1:%d -> %d\nForwarding from [::1]:%d -> %d\n", lp, shown, lp, shown)
	}
	return outcome{out: b.String(), err: "(lab: the forward stays open in the background; curl http://localhost:PORT. Stop it with kubectl port-forward --stop PORT)\n"}, nil
}

// ---- top

func (s *Shell) kubeTop(w *World, ka kubeArgs) (outcome, error) {
	c := w.Cluster
	if !c.metricsAvailable() {
		return failure("error: Metrics API not available\n(lab: cluster addon enable metrics-server, then wait about 15 seconds)")
	}
	if len(ka.pos) == 0 {
		return failure("error: kubectl top node|pod")
	}
	switch ka.pos[0] {
	case "node", "nodes", "no":
		t := table{header: []string{"NAME", "CPU(cores)", "CPU(%)", "MEMORY(bytes)", "MEMORY(%)"}}
		for _, n := range c.Nodes {
			if !n.Ready {
				t.add(n.Name, "<unknown>", "<unknown>", "<unknown>", "<unknown>")
				continue
			}
			cpu, mem := 80.0, 600
			for _, p := range c.list("Pod", "") {
				if p.Pod != nil && p.Pod.Node == n.Name && p.Pod.Stage == "running" {
					cpu += p.Pod.CPU
					mem += c.podMemory(w, p)
				}
			}
			t.add(n.Name, formatCPU(int(cpu)), fmt.Sprintf("%d%%", int(cpu*100)/max(1, n.CPU)), formatMemory(mem), fmt.Sprintf("%d%%", mem*100/max(1, n.Memory)))
		}
		return outcome{out: t.render(false)}, nil
	case "pod", "pods", "po":
		sel, _ := parseSelector(ka.flags["selector"])
		ns := ka.ns
		if ka.all {
			ns = ""
		}
		t := table{header: []string{"NAME", "CPU(cores)", "MEMORY(bytes)"}}
		if ka.all {
			t.header = append([]string{"NAMESPACE"}, t.header...)
		}
		for _, p := range c.list("Pod", ns) {
			if p.Pod == nil || p.Pod.Stage != "running" || !matches(sel, p.Labels) || (len(ka.pos) > 1 && p.Name != ka.pos[1]) {
				continue
			}
			row := []string{p.Name, formatCPU(int(p.Pod.CPU)), formatMemory(c.podMemory(w, p))}
			if ka.all {
				row = append([]string{p.NS}, row...)
			}
			t.add(row...)
		}
		if len(t.rows) == 0 {
			return outcome{err: "No resources found in " + ka.ns + " namespace.\n"}, nil
		}
		if sortBy := ka.flags["sort-by"]; sortBy == "cpu" || sortBy == "memory" {
			col := len(t.header) - 2
			if sortBy == "memory" {
				col = len(t.header) - 1
			}
			sort.SliceStable(t.rows, func(i, j int) bool {
				a, _ := strconv.Atoi(strings.TrimRight(t.rows[i][col], "mMiG"))
				b, _ := strconv.Atoi(strings.TrimRight(t.rows[j][col], "mMiG"))
				return a > b
			})
		}
		return outcome{out: t.render(false)}, nil
	}
	return failure("error: kubectl top node|pod")
}

func (c *Cluster) podMemory(w *World, p *Object) int {
	total := 0
	for _, ct := range containersOf(p.Spec) {
		b := c.behaviorOf(p, ct)
		total += b.Memory + int(b.Grow*(w.Clock-p.Pod.Started))
	}
	return max(total, 1)
}

// ---- events

func (s *Shell) kubeEvents(w *World, ka kubeArgs) (outcome, error) {
	c := w.Cluster
	var evs []*Event
	forObj := ka.flags["for"]
	if forObj != "" {
		kind, name, _ := strings.Cut(forObj, "/")
		if k, ok := lookupKind(kind); ok {
			forObj = strings.ToLower(k.Kind) + "/" + name
		}
	}
	types := ka.flags["types"]
	fieldOK := func(e *Event) bool {
		for _, part := range strings.Split(ka.flags["field-selector"], ",") {
			if part == "" {
				continue
			}
			neg := strings.Contains(part, "!=")
			k, v, _ := strings.Cut(strings.Replace(part, "!=", "=", 1), "=")
			got := ""
			kind, name, _ := strings.Cut(e.Object, "/")
			switch k {
			case "type":
				got = e.Type
			case "reason":
				got = e.Reason
			case "involvedObject.name":
				got = name
			case "involvedObject.kind":
				got = kindByName(strings.ToUpper(kind[:1]) + kind[1:]).Kind
				if k2, ok := lookupKind(kind); ok {
					got = k2.Kind
				}
			case "involvedObject.namespace", "metadata.namespace":
				got = e.NS
			}
			if (got == v) == neg {
				return false
			}
		}
		return true
	}
	for _, e := range c.Events {
		if !fieldOK(e) {
			continue
		}
		if !ka.all && e.NS != ka.ns && e.NS != "" {
			continue
		}
		if forObj != "" && e.Object != forObj {
			continue
		}
		if types != "" && !strings.Contains(types, e.Type) {
			continue
		}
		evs = append(evs, e)
	}
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].Last < evs[j].Last })
	if len(evs) == 0 {
		if ka.all {
			return outcome{err: "No resources found\n"}, nil
		}
		return outcome{err: "No events found in " + ka.ns + " namespace.\n"}, nil
	}
	if o := ka.flags["output"]; o != "" {
		var items []any
		for _, e := range evs {
			kind, name, _ := strings.Cut(e.Object, "/")
			k, _ := lookupKind(kind)
			items = append(items, map[string]any{"apiVersion": "v1", "kind": "Event", "type": e.Type, "reason": e.Reason, "message": e.Message, "count": float64(e.Count),
				"firstTimestamp": c.timestamp(e.First), "lastTimestamp": c.timestamp(e.Last), "source": map[string]any{"component": e.Source},
				"involvedObject": map[string]any{"kind": k.Kind, "name": name, "namespace": e.NS}, "metadata": map[string]any{"namespace": e.NS, "name": name + "." + fmt.Sprintf("%x", int(e.First*1000))}})
		}
		doc := map[string]any{"apiVersion": "v1", "kind": "List", "items": items}
		switch {
		case o == "yaml":
			return outcome{out: marshalYAML(doc)}, nil
		case o == "json":
			data, _ := json.MarshalIndent(doc, "", "    ")
			return outcome{out: string(data) + "\n"}, nil
		case strings.HasPrefix(o, "jsonpath="):
			text, err := runJSONPath(strings.Trim(strings.TrimPrefix(o, "jsonpath="), "'"), doc)
			if err != nil {
				return failure("error: " + err.Error())
			}
			return outcome{out: text}, nil
		case strings.HasPrefix(o, "custom-columns="):
			t := table{}
			var paths []string
			for _, col := range strings.Split(strings.TrimPrefix(o, "custom-columns="), ",") {
				name, p, _ := strings.Cut(col, ":")
				t.header = append(t.header, name)
				paths = append(paths, p)
			}
			for _, item := range items {
				var row []string
				for _, p := range paths {
					vals := evalPath(p, item)
					v := "<none>"
					if len(vals) > 0 {
						v = jsonText(vals[0])
					}
					row = append(row, v)
				}
				t.add(row...)
			}
			return outcome{out: t.render(ka.flags["no-headers"] == "true")}, nil
		}
	}
	t := table{header: []string{"LAST SEEN", "TYPE", "REASON", "OBJECT", "MESSAGE"}}
	if ka.all {
		t.header = append([]string{"NAMESPACE"}, t.header...)
	}
	for _, e := range evs {
		row := []string{age(w.Clock - e.Last), e.Type, e.Reason, e.Object, e.Message}
		if e.Count > 1 {
			row[0] = fmt.Sprintf("%s (x%d over %s)", age(w.Clock-e.Last), e.Count, age(w.Clock-e.First))
		}
		if ka.all {
			row = append([]string{e.NS}, row...)
		}
		t.add(row...)
	}
	return outcome{out: t.render(false)}, nil
}

// ---- wait

func (s *Shell) kubeWait(w *World, ka kubeArgs) (outcome, error) {
	c := w.Cluster
	cond := ka.flags["for"]
	if cond == "" {
		return failure("error: --for must be set, for example --for=condition=Ready or --for=delete")
	}
	timeout := 30.0
	if t := ka.flags["timeout"]; t != "" {
		var err error
		if timeout, err = parseDuration(t); err != nil {
			return failure("error: " + err.Error())
		}
	}
	var objects []*Object
	if ka.flags["selector"] != "" || ka.flags["all"] == "true" {
		refs, err := parseResourceArgs(ka.pos)
		if err != nil {
			return failure("error: " + err.Error())
		}
		sel, _ := parseSelector(ka.flags["selector"])
		for _, o := range c.list(refs[0].kind.Kind, ka.ns) {
			if matches(sel, o.Labels) && o.Deleting == 0 {
				objects = append(objects, o)
			}
		}
		if len(objects) == 0 {
			return failure("error: no matching resources found")
		}
	} else {
		refs, err := parseResourceArgs(ka.pos)
		if err != nil {
			return failure("error: " + err.Error())
		}
		for _, ref := range refs {
			for _, name := range ref.names {
				o := c.find(ref.kind.Kind, ka.ns, name)
				if o == nil {
					if cond == "delete" {
						continue
					}
					return failure(strings.TrimSuffix(notFound(ref.kind, name), "\n"))
				}
				objects = append(objects, o)
			}
		}
	}
	met := func(o *Object) bool {
		c.refreshStatus(w)
		switch {
		case cond == "delete":
			return c.find(o.Kind, o.NS, o.Name) != o
		case strings.HasPrefix(cond, "condition="):
			want := strings.TrimPrefix(cond, "condition=")
			name, value, hasValue := strings.Cut(want, "=")
			wantTrue := !hasValue || strings.EqualFold(value, "true")
			got := false
			switch o.Kind {
			case "Pod":
				got = (strings.EqualFold(name, "Ready") || strings.EqualFold(name, "ContainersReady")) && o.Pod.Ready || strings.EqualFold(name, "PodScheduled") && o.Pod.Node != ""
			case "Deployment":
				got = strings.EqualFold(name, "Available") && o.Status["available"] == true || strings.EqualFold(name, "Progressing") && o.Status["progressing"] != "ProgressDeadlineExceeded"
			case "Job":
				got = strings.EqualFold(name, asString(o.Status["condition"]))
			case "PersistentVolumeClaim":
				got = o.Status["phase"] == "Bound"
			}
			return got == wantTrue
		case strings.HasPrefix(cond, "jsonpath="):
			spec := strings.TrimPrefix(cond, "jsonpath=")
			path, value, _ := strings.Cut(spec, "=")
			path = strings.Trim(path, "'{}")
			vals := evalPath(path, c.manifest(w, o))
			return len(vals) > 0 && jsonText(vals[0]) == strings.Trim(value, "'\"")
		}
		return false
	}
	var out strings.Builder
	for _, o := range objects {
		ok, _ := w.until(timeout, func() bool { return met(o) })
		ref := resourceName(o.Kind) + "/" + o.Name
		if !ok {
			return outcome{out: out.String(), err: fmt.Sprintf("error: timed out waiting for the condition on %s/%s\n", kindByName(o.Kind).Plural, o.Name), status: 1}, nil
		}
		if cond == "delete" {
			out.WriteString(ref + " condition met\n")
		} else {
			out.WriteString(ref + " condition met\n")
		}
	}
	return outcome{out: out.String()}, nil
}

// ---- label and annotate

func (s *Shell) kubeLabel(w *World, ka kubeArgs, verb string) (outcome, error) {
	c := w.Cluster
	if len(ka.pos) < 2 {
		return failure("error: kubectl " + verb + " RESOURCE NAME KEY=VALUE [KEY-]")
	}
	var targets []*Object
	var nodes []*Node
	var changes []string
	k, ok := lookupKind(strings.Split(ka.pos[0], "/")[0])
	if !ok {
		return failure("error: the server doesn't have a resource type \"" + ka.pos[0] + "\"")
	}
	rest := ka.pos[1:]
	if strings.Contains(ka.pos[0], "/") {
		_, name, _ := strings.Cut(ka.pos[0], "/")
		rest = append([]string{name}, rest...)
	}
	for _, a := range rest {
		if strings.Contains(a, "=") || strings.HasSuffix(a, "-") {
			changes = append(changes, a)
			continue
		}
		if k.Kind == "Node" {
			n := c.node(a)
			if n == nil {
				return failure(strings.TrimSuffix(notFound(k, a), "\n"))
			}
			nodes = append(nodes, n)
			continue
		}
		o := c.find(k.Kind, ka.ns, a)
		if o == nil {
			return failure(strings.TrimSuffix(notFound(k, a), "\n"))
		}
		targets = append(targets, o)
	}
	if ka.flags["all"] == "true" {
		targets = c.list(k.Kind, ka.ns)
	}
	if sel := ka.flags["selector"]; sel != "" {
		reqs, err := parseSelector(sel)
		if err != nil {
			return failure("error: " + err.Error())
		}
		for _, o := range c.list(k.Kind, ka.ns) {
			if o.Deleting == 0 && matches(reqs, o.Labels) {
				targets = append(targets, o)
			}
		}
		if len(targets) == 0 {
			return outcome{err: "No resources found in " + ka.ns + " namespace.\n"}, nil
		}
	}
	if len(changes) == 0 {
		return failure("error: at least one label update is required")
	}
	apply := func(m map[string]string, name string) (map[string]string, error) {
		if m == nil {
			m = map[string]string{}
		}
		for _, ch := range changes {
			if strings.HasSuffix(ch, "-") && !strings.Contains(ch, "=") {
				delete(m, strings.TrimSuffix(ch, "-"))
				continue
			}
			key, v, _ := strings.Cut(ch, "=")
			if old, exists := m[key]; exists && old != v && ka.flags["overwrite"] != "true" {
				return nil, fmt.Errorf("error: '%s' already has a value (%s), and --overwrite is false", key, old)
			}
			m[key] = v
		}
		return m, nil
	}
	var out strings.Builder
	past := map[string]string{"label": "labeled", "annotate": "annotated"}[verb]
	for _, n := range nodes {
		m, err := apply(n.Labels, n.Name)
		if err != nil {
			return failure(err.Error())
		}
		n.Labels = m
		out.WriteString("node/" + n.Name + " " + past + "\n")
	}
	for _, o := range targets {
		var err error
		if verb == "label" {
			o.Labels, err = apply(o.Labels, o.Name)
		} else {
			o.Annotations, err = apply(o.Annotations, o.Name)
		}
		if err != nil {
			return failure(err.Error())
		}
		out.WriteString(resourceName(o.Kind) + "/" + o.Name + " " + past + "\n")
	}
	w.advance(1)
	return outcome{out: out.String()}, nil
}

// ---- nodes: cordon, uncordon, drain, taint

func (s *Shell) kubeCordon(w *World, ka kubeArgs, verb string) (outcome, error) {
	c := w.Cluster
	if len(ka.pos) == 0 {
		return failure("error: USAGE: kubectl " + verb + " NODE")
	}
	n := c.node(strings.TrimPrefix(ka.pos[0], "node/"))
	if n == nil {
		return failure(strings.TrimSuffix(notFound(kindByName("Node"), ka.pos[0]), "\n"))
	}
	switch verb {
	case "cordon":
		if n.Unschedulable {
			return outcome{out: "node/" + n.Name + " already cordoned\n"}, nil
		}
		n.Unschedulable = true
		return outcome{out: "node/" + n.Name + " cordoned\n"}, nil
	case "uncordon":
		if !n.Unschedulable {
			return outcome{out: "node/" + n.Name + " already uncordoned\n"}, nil
		}
		n.Unschedulable = false
		return outcome{out: "node/" + n.Name + " uncordoned\n"}, nil
	}
	// drain
	var out strings.Builder
	if !n.Unschedulable {
		n.Unschedulable = true
		out.WriteString("node/" + n.Name + " cordoned\n")
	}
	var victims, daemons, bare []*Object
	for _, p := range c.list("Pod", "") {
		if p.Pod == nil || p.Pod.Node != n.Name || p.Deleting > 0 || strings.HasPrefix(p.Owner, "Node/") {
			continue
		}
		switch {
		case strings.HasPrefix(p.Owner, "DaemonSet/"):
			daemons = append(daemons, p)
		case p.Owner == "":
			bare = append(bare, p)
		default:
			victims = append(victims, p)
		}
	}
	if len(daemons) > 0 && ka.flags["ignore-daemonsets"] != "true" {
		var names []string
		for _, p := range daemons {
			names = append(names, p.NS+"/"+p.Name)
		}
		return outcome{out: out.String(), err: "error: unable to drain node \"" + n.Name + "\" due to error: cannot delete DaemonSet-managed Pods (use --ignore-daemonsets to ignore): " + strings.Join(names, ", ") + ", continuing command...\nThere are pending nodes to be drained:\n " + n.Name + "\n", status: 1}, nil
	}
	if len(bare) > 0 && ka.flags["force"] != "true" {
		var names []string
		for _, p := range bare {
			names = append(names, p.NS+"/"+p.Name)
		}
		return outcome{out: out.String(), err: "error: unable to drain node \"" + n.Name + "\" due to error: cannot delete Pods that declare no controller (use --force to override): " + strings.Join(names, ", ") + "\n", status: 1}, nil
	}
	if len(daemons) > 0 {
		var names []string
		for _, p := range daemons {
			names = append(names, p.NS+"/"+p.Name)
		}
		out.WriteString("Warning: ignoring DaemonSet-managed Pods: " + strings.Join(names, ", ") + "\n")
	}
	for _, p := range append(victims, bare...) {
		for _, pdb := range c.list("PodDisruptionBudget", p.NS) {
			if matches(selectorFrom(pdb.Spec["selector"], false), p.Labels) && c.allowedDisruptions(w, pdb) <= 0 {
				out.WriteString("evicting pod " + p.NS + "/" + p.Name + "\nerror when evicting pods/\"" + p.Name + "\" -n \"" + p.NS + "\" (will retry after 5s): Cannot evict pod as it would violate the pod's disruption budget.\n")
				w.until(20, func() bool { return c.allowedDisruptions(w, pdb) > 0 })
			}
		}
		out.WriteString("evicting pod " + p.NS + "/" + p.Name + "\n")
		c.deletePod(w, p, 1)
		w.advance(2)
		out.WriteString("pod/" + p.Name + " evicted\n")
	}
	out.WriteString("node/" + n.Name + " drained\n")
	return outcome{out: out.String()}, nil
}

func (s *Shell) kubeTaint(w *World, ka kubeArgs) (outcome, error) {
	c := w.Cluster
	if len(ka.pos) < 3 || !strings.HasPrefix(ka.pos[0], "node") {
		return failure("error: kubectl taint nodes NODE KEY[=VALUE]:EFFECT[-]")
	}
	n := c.node(ka.pos[1])
	if n == nil {
		return failure(strings.TrimSuffix(notFound(kindByName("Node"), ka.pos[1]), "\n"))
	}
	var out strings.Builder
	for _, spec := range ka.pos[2:] {
		remove := strings.HasSuffix(spec, "-")
		spec = strings.TrimSuffix(spec, "-")
		kv, effect, _ := strings.Cut(spec, ":")
		key, value, _ := strings.Cut(kv, "=")
		if remove {
			var kept []Taint
			found := false
			for _, t := range n.Taints {
				if t.Key == key && (effect == "" || t.Effect == effect) {
					found = true
					continue
				}
				kept = append(kept, t)
			}
			if !found {
				return failure("error: taint \"" + key + "\" not found")
			}
			n.Taints = kept
			out.WriteString("node/" + n.Name + " untainted\n")
			continue
		}
		if !contains([]string{"NoSchedule", "PreferNoSchedule", "NoExecute"}, effect) {
			return failure("error: invalid taint effect: " + effect + ", unsupported taint effect")
		}
		n.Taints = append(n.Taints, Taint{Key: key, Value: value, Effect: effect})
		if effect == "NoExecute" {
			for _, p := range c.list("Pod", "") {
				if p.Pod != nil && p.Pod.Node == n.Name && p.Deleting == 0 && !tolerates(p.Spec, []Taint{{Key: key, Value: value, Effect: effect}}, strings.HasPrefix(p.Owner, "DaemonSet/")) && !strings.HasPrefix(p.Owner, "Node/") {
					c.deletePod(w, p, 1)
				}
			}
		}
		out.WriteString("node/" + n.Name + " tainted\n")
	}
	w.advance(1)
	return outcome{out: out.String()}, nil
}

// ---- auth can-i

func (s *Shell) kubeAuth(w *World, ka kubeArgs) (outcome, error) {
	c := w.Cluster
	if len(ka.pos) == 0 {
		return failure("error: kubectl auth can-i VERB RESOURCE | kubectl auth whoami")
	}
	if ka.pos[0] == "whoami" {
		user := firstNonEmpty(ka.flags["as"], "kubernetes-admin")
		return outcome{out: "ATTRIBUTE   VALUE\nUsername    " + user + "\nGroups      [kubeadm:cluster-admins system:authenticated]\n"}, nil
	}
	if ka.pos[0] != "can-i" || len(ka.pos) < 3 {
		return failure("error: kubectl auth can-i VERB RESOURCE [--as=USER]")
	}
	verb, resource := ka.pos[1], ka.pos[2]
	as := ka.flags["as"]
	if as == "" || as == "kubernetes-admin" {
		return outcome{out: "yes\n"}, nil
	}
	plural := resource
	if k, ok := lookupKind(strings.Split(resource, "/")[0]); ok {
		plural = k.Plural
	}
	subjectMatches := func(subj map[string]any, ns string) bool {
		kind, name := asString(subj["kind"]), asString(subj["name"])
		switch kind {
		case "User":
			return name == as
		case "ServiceAccount":
			return as == "system:serviceaccount:"+firstNonEmpty(asString(subj["namespace"]), ns)+":"+name
		case "Group":
			return name == "system:authenticated" || (name == "system:serviceaccounts" && strings.HasPrefix(as, "system:serviceaccount:"))
		}
		return false
	}
	allows := func(rules []any) bool {
		for _, r := range rules {
			rm := asMap(r)
			verbs := stringsOf(asList(rm["verbs"]))
			resources := stringsOf(asList(rm["resources"]))
			if (contains(verbs, verb) || contains(verbs, "*")) && (contains(resources, plural) || contains(resources, "*")) {
				return true
			}
		}
		return false
	}
	for _, rb := range c.list("RoleBinding", ka.ns) {
		for _, subj := range asList(rb.Extra["subjects"]) {
			if !subjectMatches(asMap(subj), rb.NS) {
				continue
			}
			ref := asMap(rb.Extra["roleRef"])
			role := c.find(asString(ref["kind"]), rb.NS, asString(ref["name"]))
			if role != nil && allows(asList(role.Extra["rules"])) {
				return outcome{out: "yes\n"}, nil
			}
		}
	}
	for _, crb := range c.list("ClusterRoleBinding", "") {
		for _, subj := range asList(crb.Extra["subjects"]) {
			if subjectMatches(asMap(subj), "") {
				role := c.find("ClusterRole", "", asString(dig(crb.Extra, "roleRef", "name")))
				if role != nil && allows(asList(role.Extra["rules"])) {
					return outcome{out: "yes\n"}, nil
				}
			}
		}
	}
	return outcome{out: "no\n", status: 1}, nil
}

// ---- patch (merge patch)

func mergePatch(target, patch any) any {
	pm := asMap(patch)
	if pm == nil {
		return patch
	}
	tm := asMap(target)
	if tm == nil {
		tm = map[string]any{}
	}
	for k, v := range pm {
		if v == nil {
			delete(tm, k)
			continue
		}
		tm[k] = mergePatch(tm[k], v)
	}
	return tm
}

func (s *Shell) kubePatch(w *World, ka kubeArgs) (outcome, error) {
	c := w.Cluster
	o, _, err := s.target(w, ka, "")
	if err != nil {
		return failure(err.Error())
	}
	text := ka.flags["patch"]
	if text == "" {
		return failure("error: must specify -p to patch")
	}
	var patch any
	if err := json.Unmarshal([]byte(text), &patch); err != nil {
		docs, yerr := parseYAMLDocuments(text)
		if yerr != nil || len(docs) == 0 {
			return failure("error: unable to parse \"" + text + "\": " + err.Error())
		}
		patch = deepCopy(docs[0])
	}
	if t := ka.flags["type"]; t == "json" {
		return failure("error: --type=json patches are not simulated; use the default merge patch, for example -p '{\"spec\":{\"replicas\":3}}'")
	}
	m := c.manifest(w, o)
	delete(m, "status")
	merged := asMap(mergePatch(m, patch))
	delete(asMap(merged["metadata"]), "uid")
	delete(asMap(merged["metadata"]), "resourceVersion")
	delete(asMap(merged["metadata"]), "creationTimestamp")
	delete(asMap(merged["metadata"]), "generation")
	delete(asMap(merged["metadata"]), "ownerReferences")
	n, err := c.objectFrom(w, merged, kubeArgs{ns: o.NS, flags: map[string]string{}}, "", "apply")
	if err != nil {
		return failure(err.Error())
	}
	n.Owner = o.Owner
	msg, err := c.store(w, n, "apply", "")
	if err != nil {
		return failure(err.Error())
	}
	if msg == "unchanged" {
		msg = "patched (no change)"
	} else {
		msg = "patched"
	}
	w.advance(1)
	return outcome{out: resourceName(o.Kind) + "/" + o.Name + " " + msg + "\n"}, nil
}

// ---- config

func (s *Shell) kubeConfig(w *World, ka kubeArgs) (outcome, error) {
	if len(ka.pos) == 0 {
		return failure("error: kubectl config get-contexts|current-context|use-context|set-context|view")
	}
	c := w.Cluster
	if c == nil {
		if ka.pos[0] == "view" {
			return outcome{out: "apiVersion: v1\nclusters: null\ncontexts: null\ncurrent-context: \"\"\nkind: Config\npreferences: {}\nusers: null\n"}, nil
		}
		return failure("error: current-context is not set\n(lab: kind create cluster creates one)")
	}
	switch ka.pos[0] {
	case "current-context":
		return outcome{out: c.Context + "\n"}, nil
	case "get-contexts":
		t := table{header: []string{"CURRENT", "NAME", "CLUSTER", "AUTHINFO", "NAMESPACE"}}
		for _, ctx := range c.Contexts {
			cur := ""
			if ctx.Name == c.Context {
				cur = "*"
			}
			if ka.flags["output"] == "name" {
				t.add(ctx.Name)
				continue
			}
			t.add(cur, ctx.Name, ctx.Cluster, ctx.User, ctx.Namespace)
		}
		if ka.flags["output"] == "name" {
			t.header = nil
			return outcome{out: t.render(true)}, nil
		}
		return outcome{out: t.render(false)}, nil
	case "get-clusters":
		return outcome{out: "NAME\n" + c.Contexts[0].Cluster + "\n"}, nil
	case "use-context":
		if len(ka.pos) < 2 {
			return failure("error: use-context NAME")
		}
		for _, ctx := range c.Contexts {
			if ctx.Name == ka.pos[1] {
				c.Context = ctx.Name
				return outcome{out: "Switched to context \"" + ctx.Name + "\".\n"}, nil
			}
		}
		return failure("error: no context exists with the name: \"" + ka.pos[1] + "\"")
	case "set-context":
		var ctx *KubeContext
		if ka.flags["current"] == "true" {
			ctx = c.currentContext()
		} else if len(ka.pos) > 1 {
			for _, x := range c.Contexts {
				if x.Name == ka.pos[1] {
					ctx = x
				}
			}
			if ctx == nil {
				ctx = &KubeContext{Name: ka.pos[1], Cluster: c.Contexts[0].Cluster, User: c.Contexts[0].User}
				c.Contexts = append(c.Contexts, ctx)
				if ns, ok := ka.flags["namespace"]; ok {
					ctx.Namespace = ns
				}
				if cl := ka.flags["cluster"]; cl != "" {
					ctx.Cluster = cl
				}
				if u := ka.flags["user"]; u != "" {
					ctx.User = u
				}
				return outcome{out: "Context \"" + ctx.Name + "\" created.\n"}, nil
			}
		} else {
			return failure("error: set-context NAME or set-context --current")
		}
		if ns, ok := ka.flags["namespace"]; ok {
			ctx.Namespace = ns
		}
		if cl := ka.flags["cluster"]; cl != "" {
			ctx.Cluster = cl
		}
		if u := ka.flags["user"]; u != "" {
			ctx.User = u
		}
		return outcome{out: "Context \"" + ctx.Name + "\" modified.\n"}, nil
	case "delete-context":
		if len(ka.pos) < 2 {
			return failure("error: delete-context NAME")
		}
		for i, ctx := range c.Contexts {
			if ctx.Name == ka.pos[1] {
				if ctx.Name == c.Context {
					return failure("error: cannot delete the current context in the lab")
				}
				c.Contexts = append(c.Contexts[:i], c.Contexts[i+1:]...)
				return outcome{out: "deleted context " + ka.pos[1] + " from kubeconfig\n"}, nil
			}
		}
		return failure("error: cannot delete context " + ka.pos[1] + ", not in kubeconfig")
	case "view":
		doc := kubeconfigDoc(c, ka.flags["minify"] == "true")
		if o := ka.flags["output"]; strings.HasPrefix(o, "jsonpath=") {
			text, err := runJSONPath(strings.Trim(strings.TrimPrefix(o, "jsonpath="), "'"), doc)
			if err != nil {
				return failure("error: " + err.Error())
			}
			return outcome{out: text}, nil
		} else if o == "json" {
			data, _ := json.MarshalIndent(doc, "", "    ")
			return outcome{out: string(data) + "\n"}, nil
		}
		return outcome{out: marshalYAML(doc)}, nil
	}
	return failure("error: unknown config command " + ka.pos[0])
}

// ---- explain

func (s *Shell) kustomize(dir string) ([]manifestSource, error) {
	p, err := s.resolve(strings.TrimSuffix(dir, "/"))
	if err != nil {
		return nil, err
	}
	var data string
	for _, name := range []string{"kustomization.yaml", "kustomization.yml", "Kustomization"} {
		if v, ok := s.state.Files[p+"/"+name]; ok {
			data = v
		}
	}
	if data == "" {
		return nil, fmt.Errorf("unable to find one of 'kustomization.yaml', 'kustomization.yml' or 'Kustomization' in directory '%s'", dir)
	}
	docs, err := parseYAMLDocuments(data)
	if err != nil || len(docs) == 0 {
		return nil, fmt.Errorf("kustomization.yaml: %v", err)
	}
	k := asMap(docs[0])
	var out []manifestSource
	for _, r := range asList(k["resources"]) {
		file := path.Clean(p + "/" + asString(r))
		if !safePath(file) {
			return nil, fmt.Errorf("accumulating resources: %s: outside /lab", asString(r))
		}
		var parsed []map[string]any
		if s.state.Dirs[file] {
			sub, err := s.kustomize(file)
			if err != nil {
				return nil, err
			}
			for _, src := range sub {
				docs, err := parseManifest(src)
				if err != nil {
					return nil, err
				}
				parsed = append(parsed, docs...)
			}
		} else {
			v, ok := s.state.Files[file]
			if !ok {
				return nil, fmt.Errorf("accumulating resources: accumulation err='accumulating resources from '%s': open %s: no such file or directory'", asString(r), file)
			}
			docs, err := parseManifest(manifestSource{asString(r), v})
			if err != nil {
				return nil, err
			}
			parsed = docs
		}
		var b strings.Builder
		for i, d := range parsed {
			meta := asMap(d["metadata"])
			if kind := asString(d["kind"]); kind == "ConfigMap" || kind == "Secret" {
				kustomizeOrigin(meta, asString(meta["name"]))
			}
			if prefix := asString(k["namePrefix"]); prefix != "" {
				meta["name"] = prefix + asString(meta["name"])
			}
			if suffix := asString(k["nameSuffix"]); suffix != "" {
				meta["name"] = asString(meta["name"]) + suffix
			}
			if ns := asString(k["namespace"]); ns != "" && kindByName(asString(d["kind"])).Namespaced {
				meta["namespace"] = ns
			}
			for _, field := range []string{"commonLabels", "labels"} {
				labels := asMap(k[field])
				if field == "labels" {
					labels = map[string]any{}
					for _, l := range asList(k["labels"]) {
						for key, val := range asMap(asMap(l)["pairs"]) {
							labels[key] = val
						}
					}
				}
				if len(labels) == 0 {
					continue
				}
				ml := asMap(meta["labels"])
				if ml == nil {
					ml = map[string]any{}
					meta["labels"] = ml
				}
				for key, val := range labels {
					ml[key] = val
					if field == "commonLabels" {
						if sel := asMap(dig(d, "spec", "selector", "matchLabels")); sel != nil {
							sel[key] = val
						}
						if tl := asMap(dig(d, "spec", "template", "metadata", "labels")); tl != nil {
							tl[key] = val
						}
					}
				}
			}
			for _, img := range asList(k["images"]) {
				im := asMap(img)
				for _, ct := range containersOf(asMap(dig(d, "spec", "template", "spec"))) {
					ref := parseImage(asString(ct["image"]))
					base := strings.TrimPrefix(ref.Repo, "library/")
					if base == asString(im["name"]) || asString(ct["image"]) == asString(im["name"]) || strings.HasPrefix(asString(ct["image"]), asString(im["name"])+":") {
						name := firstNonEmpty(asString(im["newName"]), asString(im["name"]))
						tag := firstNonEmpty(asString(im["newTag"]), ref.Tag)
						ct["image"] = name + ":" + tag
					}
				}
			}
			for _, rp := range asList(k["replicas"]) {
				rm := asMap(rp)
				kind := asString(d["kind"])
				if (kind == "Deployment" || kind == "StatefulSet" || kind == "ReplicaSet") && asString(meta["name"]) == asString(k["namePrefix"])+asString(rm["name"])+asString(k["nameSuffix"]) {
					asMap(d["spec"])["replicas"] = rm["count"]
				}
			}
			if i > 0 {
				b.WriteString("---\n")
			}
			b.WriteString(marshalYAML(d))
		}
		out = append(out, manifestSource{strings.TrimPrefix(file, "/lab/"), b.String()})
	}
	generated, err := s.kustomizeGenerators(p, k)
	if err != nil {
		return nil, err
	}
	if err := s.kustomizePatches(p, k, out); err != nil {
		return nil, err
	}
	out = append(generated, out...)
	// references follow the generated and prefixed names
	renames := map[string]string{}
	for _, src := range out {
		docs, _ := parseYAMLDocuments(src.data)
		for _, d := range docs {
			meta := asMap(asMap(d)["metadata"])
			if origin := stringMap(meta["annotations"])[kustomizeOriginKey]; origin != "" {
				renames[asString(asMap(d)["kind"])+"/"+origin] = asString(meta["name"])
			}
		}
	}
	for i := range out {
		out[i].data = kustomizeRenameRefs(out[i].data, renames)
	}
	return out, nil
}

// kustomizeOriginKey remembers a ConfigMap's or Secret's name before
// prefixes and hashes, while a kustomization is built, so references to the
// plain name can be rewritten; kustomizeBuild removes it.
const kustomizeOriginKey = "lab.gopherforge.app/origin-name"

func kustomizeOrigin(meta map[string]any, name string) {
	ann := asMap(meta["annotations"])
	if ann == nil {
		ann = map[string]any{}
		meta["annotations"] = ann
	}
	if ann[kustomizeOriginKey] == nil {
		ann[kustomizeOriginKey] = name
	}
}

// kustomizeBuild renders a kustomization for apply or kubectl kustomize.
func (s *Shell) kustomizeBuild(dir string) ([]manifestSource, error) {
	srcs, err := s.kustomize(dir)
	if err != nil {
		return nil, err
	}
	for i, src := range srcs {
		docs, err := parseYAMLDocuments(src.data)
		if err != nil {
			continue
		}
		var b strings.Builder
		for j, d := range docs {
			meta := asMap(asMap(d)["metadata"])
			if ann := asMap(meta["annotations"]); ann != nil {
				delete(ann, kustomizeOriginKey)
				if len(ann) == 0 {
					delete(meta, "annotations")
				}
			}
			if j > 0 {
				b.WriteString("---\n")
			}
			b.WriteString(marshalYAML(d))
		}
		srcs[i].data = b.String()
	}
	return srcs, nil
}

// kustomizeGenerators builds configMapGenerator and secretGenerator entries.
// Like kustomize, each generated name gets a content hash suffix, and
// workloads that refer to the plain name are rewritten to the hashed one, so
// a config change rolls the pods.
func (s *Shell) kustomizeGenerators(dir string, k map[string]any) ([]manifestSource, error) {
	var out []manifestSource
	noHash := dig(k, "generatorOptions", "disableNameSuffixHash") == true
	for _, kind := range []string{"ConfigMap", "Secret"} {
		field := map[string]string{"ConfigMap": "configMapGenerator", "Secret": "secretGenerator"}[kind]
		for _, g := range asList(k[field]) {
			gm := asMap(g)
			name := asString(k["namePrefix"]) + asString(gm["name"]) + asString(k["nameSuffix"])
			data := map[string]any{}
			for _, lit := range asList(gm["literals"]) {
				key, val, _ := strings.Cut(asString(lit), "=")
				data[key] = val
			}
			for _, f := range asList(gm["files"]) {
				key, file, ok := strings.Cut(asString(f), "=")
				if !ok {
					file, key = key, path.Base(key)
				}
				v, found := s.state.Files[path.Clean(dir+"/"+file)]
				if !found {
					return nil, fmt.Errorf("evalsymlink failure on '%s' : lstat %s: no such file or directory", file, path.Clean(dir+"/"+file))
				}
				data[key] = v
			}
			for _, f := range asList(gm["envs"]) {
				v, found := s.state.Files[path.Clean(dir+"/"+asString(f))]
				if !found {
					return nil, fmt.Errorf("evalsymlink failure on '%s' : no such file or directory", asString(f))
				}
				for _, line := range strings.Split(v, "\n") {
					if key, val, ok := strings.Cut(strings.TrimSpace(line), "="); ok && !strings.HasPrefix(key, "#") {
						data[key] = val
					}
				}
			}
			full := name
			if !noHash && dig(gm, "options", "disableNameSuffixHash") != true {
				full = name + "-" + hashOf("kustomize", kind, marshalYAML(data))[:10]
			}
			meta := map[string]any{"name": full}
			kustomizeOrigin(meta, asString(gm["name"]))
			doc := map[string]any{"apiVersion": "v1", "kind": kind, "metadata": meta}
			if ns := asString(k["namespace"]); ns != "" {
				asMap(doc["metadata"])["namespace"] = ns
			}
			if kind == "Secret" {
				for key, v := range data {
					data[key] = base64.StdEncoding.EncodeToString([]byte(asString(v)))
				}
				doc["type"] = firstNonEmpty(asString(gm["type"]), "Opaque")
			}
			doc["data"] = data
			out = append(out, manifestSource{"kustomization.yaml", marshalYAML(doc)})
		}
	}
	return out, nil
}

// kustomizeRenameRefs points envFrom, env valueFrom and volumes at the
// hashed names of generated ConfigMaps and Secrets.
func kustomizeRenameRefs(data string, renames map[string]string) string {
	docs, err := parseYAMLDocuments(data)
	if err != nil {
		return data
	}
	var b strings.Builder
	for i, d := range docs {
		var walk func(v any)
		walk = func(v any) {
			switch x := v.(type) {
			case map[string]any:
				for key, ref := range map[string]string{"configMapRef": "ConfigMap", "configMapKeyRef": "ConfigMap", "configMap": "ConfigMap", "secretRef": "Secret", "secretKeyRef": "Secret"} {
					if m := asMap(x[key]); m != nil {
						if n, ok := renames[ref+"/"+asString(m["name"])]; ok {
							m["name"] = n
						}
					}
				}
				if m := asMap(x["secret"]); m != nil {
					if n, ok := renames["Secret/"+asString(m["secretName"])]; ok {
						m["secretName"] = n
					}
				}
				for _, val := range x {
					walk(val)
				}
			case []any:
				for _, val := range x {
					walk(val)
				}
			}
		}
		walk(d)
		if i > 0 {
			b.WriteString("---\n")
		}
		b.WriteString(marshalYAML(d))
	}
	return b.String()
}

// kustomizePatches applies patches (path or inline, with an optional
// target) and patchesStrategicMerge as strategic merge patches: maps merge,
// and lists of named items (containers, env, ports) merge by name.
func (s *Shell) kustomizePatches(dir string, k map[string]any, out []manifestSource) error {
	type patch struct {
		doc    map[string]any
		target map[string]any
	}
	var patches []patch
	load := func(file string) ([]map[string]any, error) {
		v, ok := s.state.Files[path.Clean(dir+"/"+file)]
		if !ok {
			return nil, fmt.Errorf("trouble configuring builtin PatchTransformer: failed to get the patch file from path(%s): open %s: no such file or directory", file, path.Clean(dir+"/"+file))
		}
		return parseManifest(manifestSource{file, v})
	}
	for _, p := range asList(k["patchesStrategicMerge"]) {
		docs, err := load(asString(p))
		if err != nil {
			return err
		}
		for _, d := range docs {
			patches = append(patches, patch{doc: d})
		}
	}
	for _, p := range asList(k["patches"]) {
		pm := asMap(p)
		var docs []map[string]any
		var err error
		if file := asString(pm["path"]); file != "" {
			docs, err = load(file)
		} else if inline := asString(pm["patch"]); inline != "" {
			docs, err = parseManifest(manifestSource{"patch", inline})
		}
		if err != nil {
			return err
		}
		for _, d := range docs {
			if _, isJSONPatch := any(d).(map[string]any)["op"]; isJSONPatch {
				return fmt.Errorf("lab: JSON 6902 patches (op: replace) are not simulated; use a strategic merge patch")
			}
			patches = append(patches, patch{doc: d, target: asMap(pm["target"])})
		}
	}
	if len(patches) == 0 {
		return nil
	}
	for i := range out {
		docs, err := parseYAMLDocuments(out[i].data)
		if err != nil {
			return err
		}
		var b strings.Builder
		for j, d := range docs {
			dm := asMap(d)
			for _, p := range patches {
				kind, name := asString(dm["kind"]), asString(dig(dm, "metadata", "name"))
				if t := p.target; t != nil {
					if (t["kind"] != nil && asString(t["kind"]) != kind) || (t["name"] != nil && asString(t["name"]) != name) {
						continue
					}
					if sel := asString(t["labelSelector"]); sel != "" {
						reqs, err := parseSelector(sel)
						if err != nil || !matches(reqs, stringMap(dig(dm, "metadata", "labels"))) {
							continue
						}
					}
				} else if asString(p.doc["kind"]) != kind || asString(dig(p.doc, "metadata", "name")) != name {
					continue
				}
				patchDoc := asMap(deepCopy(p.doc))
				if p.target != nil {
					delete(asMap(patchDoc["metadata"]), "name")
				}
				d = strategicMerge(dm, patchDoc)
				dm = asMap(d)
			}
			if j > 0 {
				b.WriteString("---\n")
			}
			b.WriteString(marshalYAML(d))
		}
		out[i].data = b.String()
	}
	return nil
}

// strategicMerge merges patch into target: maps recursively, lists of maps
// with a name key item by item, anything else replaced; a null removes.
func strategicMerge(target, patch any) any {
	pm, ok := patch.(map[string]any)
	if !ok {
		if pl, isList := patch.([]any); isList {
			if tl, both := target.([]any); both && namedList(pl) && namedList(tl) {
				out := append([]any(nil), tl...)
				for _, item := range pl {
					name := asString(asMap(item)["name"])
					merged := false
					for i, existing := range out {
						if asString(asMap(existing)["name"]) == name {
							out[i] = strategicMerge(existing, item)
							merged = true
						}
					}
					if !merged {
						out = append(out, item)
					}
				}
				return out
			}
		}
		return patch
	}
	tm, ok := target.(map[string]any)
	if !ok {
		tm = map[string]any{}
	}
	out := map[string]any{}
	for key, v := range tm {
		out[key] = v
	}
	for key, v := range pm {
		if v == nil {
			delete(out, key)
			continue
		}
		out[key] = strategicMerge(tm[key], v)
	}
	return out
}

func namedList(l []any) bool {
	for _, item := range l {
		if m, ok := item.(map[string]any); !ok || m["name"] == nil {
			return false
		}
	}
	return len(l) > 0
}

// kubeconfigDoc is the kubeconfig as kubectl config view shows it.
func kubeconfigDoc(c *Cluster, minify bool) map[string]any {
	var contexts []any
	clusters := map[string]bool{}
	users := map[string]bool{}
	for _, ctx := range c.Contexts {
		if minify && ctx.Name != c.Context {
			continue
		}
		entry := map[string]any{"cluster": ctx.Cluster, "user": ctx.User}
		if ctx.Namespace != "" {
			entry["namespace"] = ctx.Namespace
		}
		contexts = append(contexts, map[string]any{"context": entry, "name": ctx.Name})
		clusters[ctx.Cluster] = true
		users[ctx.User] = true
	}
	var cl, us []any
	for _, name := range sortedKeys(clusters) {
		cl = append(cl, map[string]any{"cluster": map[string]any{"certificate-authority-data": "DATA+OMITTED", "server": "https://127.0.0.1:6443"}, "name": name})
	}
	for _, name := range sortedKeys(users) {
		us = append(us, map[string]any{"name": name, "user": map[string]any{"client-certificate-data": "DATA+OMITTED", "client-key-data": "DATA+OMITTED"}})
	}
	return map[string]any{"apiVersion": "v1", "kind": "Config", "clusters": cl, "contexts": contexts, "current-context": c.Context, "preferences": map[string]any{}, "users": us}
}
