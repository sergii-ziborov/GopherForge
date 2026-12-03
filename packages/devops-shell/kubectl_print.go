package main

// How kubectl shows objects: the get tables (with -o wide, -A, --show-labels),
// describe, the full manifest for -o yaml/json, and the JSONPath subset that
// scripts use with -o jsonpath and custom-columns.
import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

func (c *Cluster) timestamp(t float64) string {
	return time.Unix(c.Epoch+int64(t-c.Created), 0).UTC().Format(time.RFC3339)
}

// ---- manifests

func (c *Cluster) manifest(w *World, o *Object) map[string]any {
	k := kindByName(o.Kind)
	meta := map[string]any{"name": o.Name, "uid": o.UID, "creationTimestamp": c.timestamp(o.Created), "resourceVersion": strconv.Itoa(1000 + int(o.Created*7) + o.Generation)}
	if k.Namespaced {
		meta["namespace"] = o.NS
	}
	if len(o.Labels) > 0 {
		meta["labels"] = toAnyMap(o.Labels)
	}
	if len(o.Annotations) > 0 {
		meta["annotations"] = toAnyMap(o.Annotations)
	}
	switch o.Kind {
	case "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet", "Job", "CronJob", "HorizontalPodAutoscaler":
		meta["generation"] = float64(o.Generation)
	}
	if o.Deleting > 0 {
		meta["deletionTimestamp"] = c.timestamp(o.Deleting)
	}
	if o.Owner != "" {
		parts := strings.SplitN(o.Owner, "/", 2)
		ownerUID := ""
		if owner := c.find(parts[0], o.NS, parts[1]); owner != nil {
			ownerUID = owner.UID
		}
		meta["ownerReferences"] = []any{map[string]any{"apiVersion": kindByName(parts[0]).APIVersion, "kind": parts[0], "name": parts[1], "uid": ownerUID, "controller": true, "blockOwnerDeletion": true}}
	}
	m := map[string]any{"apiVersion": o.APIVersion, "kind": o.Kind, "metadata": meta}
	if o.Spec != nil {
		spec := asMap(deepCopy(o.Spec))
		m["spec"] = spec
	}
	if o.Data != nil {
		m["data"] = deepCopy(o.Data)
	}
	for key, v := range o.Extra {
		m[key] = deepCopy(v)
	}
	if st := c.statusManifest(w, o); st != nil {
		m["status"] = st
	}
	return m
}

func (c *Cluster) statusManifest(w *World, o *Object) map[string]any {
	st := o.Status
	switch o.Kind {
	case "Pod":
		r := o.Pod
		if r == nil {
			return nil
		}
		out := map[string]any{"phase": st["phase"], "qosClass": qosClass(o.Spec)}
		if r.IP != "" {
			out["podIP"] = r.IP
			out["podIPs"] = []any{map[string]any{"ip": r.IP}}
			out["hostIP"] = st["hostIP"]
		}
		if r.Scheduled > 0 {
			out["startTime"] = c.timestamp(r.Scheduled)
		}
		cond := func(t string, ok bool) map[string]any {
			s := "False"
			if ok {
				s = "True"
			}
			return map[string]any{"type": t, "status": s}
		}
		out["conditions"] = []any{cond("PodScheduled", r.Node != ""), cond("Initialized", r.Stage != "init" && r.Node != ""), cond("ContainersReady", r.Ready), cond("Ready", r.Ready)}
		if msg := asString(st["scheduleMessage"]); msg != "" {
			out["conditions"] = []any{map[string]any{"type": "PodScheduled", "status": "False", "reason": "Unschedulable", "message": msg}}
		}
		var statuses []any
		for _, ct := range containersOf(o.Spec) {
			cs := map[string]any{"name": ct["name"], "image": ct["image"], "ready": r.Ready, "restartCount": float64(r.Restarts), "started": r.Stage == "running"}
			switch r.Stage {
			case "running":
				cs["state"] = map[string]any{"running": map[string]any{"startedAt": c.timestamp(r.Started)}}
			case "done":
				cs["state"] = map[string]any{"terminated": map[string]any{"exitCode": float64(r.LastExit), "reason": r.Reason}}
			default:
				cs["state"] = map[string]any{"waiting": map[string]any{"reason": r.Reason}}
			}
			if r.Restarts > 0 {
				cs["lastState"] = map[string]any{"terminated": map[string]any{"exitCode": float64(r.LastExit), "reason": r.LastReason}}
			}
			statuses = append(statuses, cs)
		}
		out["containerStatuses"] = statuses
		return out
	case "Deployment":
		out := map[string]any{"observedGeneration": float64(o.Generation)}
		for _, key := range []string{"replicas", "updatedReplicas", "readyReplicas", "availableReplicas", "unavailableReplicas"} {
			if v := asInt(st[key], 0); v > 0 {
				out[key] = float64(v)
			}
		}
		avail := "False"
		if st["available"] == true {
			avail = "True"
		}
		prog, reason := "True", asString(st["progressing"])
		if reason == "ProgressDeadlineExceeded" {
			prog = "False"
		}
		out["conditions"] = []any{map[string]any{"type": "Available", "status": avail, "reason": map[bool]string{true: "MinimumReplicasAvailable", false: "MinimumReplicasUnavailable"}[avail == "True"]},
			map[string]any{"type": "Progressing", "status": prog, "reason": reason}}
		return out
	case "ReplicaSet", "StatefulSet", "DaemonSet":
		out := map[string]any{}
		for _, key := range []string{"replicas", "readyReplicas", "availableReplicas", "currentReplicas", "updatedReplicas", "desiredNumberScheduled", "currentNumberScheduled", "numberReady", "numberAvailable", "updatedNumberScheduled"} {
			if v, ok := st[key]; ok {
				out[key] = v
			}
		}
		return out
	case "Job":
		out := map[string]any{}
		for _, key := range []string{"active", "succeeded", "failed"} {
			if v := asInt(st[key], 0); v > 0 {
				out[key] = float64(v)
			}
		}
		if st["startTime"] != nil {
			out["startTime"] = c.timestamp(asFloat(st["startTime"]))
		}
		if st["completionTime"] != nil {
			out["completionTime"] = c.timestamp(asFloat(st["completionTime"]))
		}
		if cond := asString(st["condition"]); cond != "" {
			out["conditions"] = []any{map[string]any{"type": cond, "status": "True"}}
		}
		return out
	case "Service":
		if ip := asString(st["loadBalancerIP"]); ip != "" {
			return map[string]any{"loadBalancer": map[string]any{"ingress": []any{map[string]any{"ip": ip}}}}
		}
		return map[string]any{"loadBalancer": map[string]any{}}
	case "HorizontalPodAutoscaler":
		out := map[string]any{"currentReplicas": st["currentReplicas"], "desiredReplicas": st["desiredReplicas"]}
		if u := st["currentUtilization"]; u != nil {
			out["currentMetrics"] = []any{map[string]any{"type": "Resource", "resource": map[string]any{"name": "cpu", "current": map[string]any{"averageUtilization": u}}}}
		}
		return out
	case "PersistentVolumeClaim":
		out := map[string]any{"phase": firstNonEmpty(asString(st["phase"]), "Pending")}
		if cap := asString(st["capacity"]); cap != "" {
			out["capacity"] = map[string]any{"storage": cap}
			out["accessModes"] = deepCopy(o.Spec["accessModes"])
		}
		return out
	case "PersistentVolume":
		return map[string]any{"phase": firstNonEmpty(asString(st["phase"]), "Bound")}
	case "Namespace":
		if o.Deleting > 0 {
			return map[string]any{"phase": "Terminating"}
		}
		return map[string]any{"phase": "Active"}
	case "Ingress":
		if c.ingressReady() {
			return map[string]any{"loadBalancer": map[string]any{"ingress": []any{map[string]any{"hostname": "localhost"}}}}
		}
		return map[string]any{"loadBalancer": map[string]any{}}
	}
	return nil
}

func nodeManifest(c *Cluster, n *Node) map[string]any {
	labels := toAnyMap(n.Labels)
	ready := "True"
	if !n.Ready {
		ready = "Unknown"
	}
	spec := map[string]any{"podCIDR": "10.244.0.0/24", "providerID": "kind://docker/" + c.Name + "/" + n.Name}
	if n.Unschedulable {
		spec["unschedulable"] = true
	}
	if len(n.Taints) > 0 {
		var taints []any
		for _, t := range n.Taints {
			tm := map[string]any{"key": t.Key, "effect": t.Effect}
			if t.Value != "" {
				tm["value"] = t.Value
			}
			taints = append(taints, tm)
		}
		spec["taints"] = taints
	}
	return map[string]any{"apiVersion": "v1", "kind": "Node", "metadata": map[string]any{"name": n.Name, "labels": labels, "creationTimestamp": c.timestamp(n.Created)},
		"spec": spec,
		"status": map[string]any{"addresses": []any{map[string]any{"type": "InternalIP", "address": n.IP}, map[string]any{"type": "Hostname", "address": n.Name}},
			"capacity":    map[string]any{"cpu": formatCPU(n.CPU), "memory": formatMemory(n.Memory), "pods": "110"},
			"allocatable": map[string]any{"cpu": formatCPU(n.CPU), "memory": formatMemory(n.Memory), "pods": "110"},
			"conditions":  []any{map[string]any{"type": "Ready", "status": ready}},
			"nodeInfo":    map[string]any{"kubeletVersion": c.Version, "containerRuntimeVersion": "containerd://2.1.1", "osImage": "Debian GNU/Linux 12 (bookworm)", "architecture": "arm64"}}}
}

func qosClass(spec map[string]any) string {
	reqCPU, reqMem := podRequests(spec)
	limCPU, limMem := podLimits(spec)
	switch {
	case reqCPU == 0 && reqMem == 0 && limCPU == 0 && limMem == 0:
		return "BestEffort"
	case limCPU > 0 && limMem > 0 && limCPU == reqCPU && limMem == reqMem:
		return "Guaranteed"
	}
	return "Burstable"
}

// ---- get tables

type table struct {
	header []string
	rows   [][]string
}

func (t *table) add(cells ...string) { t.rows = append(t.rows, cells) }

func (t *table) render(noHeaders bool) string {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 8, 3, ' ', 0)
	if !noHeaders {
		fmt.Fprintln(tw, strings.Join(t.header, "\t"))
	}
	for _, r := range t.rows {
		fmt.Fprintln(tw, strings.Join(r, "\t"))
	}
	tw.Flush()
	lines := strings.Split(b.String(), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

func (c *Cluster) podStatusText(w *World, p *Object) string {
	r := p.Pod
	if r == nil {
		return "Unknown"
	}
	if p.Deleting > 0 {
		return "Terminating"
	}
	if n := c.node(r.Node); n != nil && !n.Ready && r.Stage == "running" {
		return "Running"
	}
	return r.Reason
}

func readyCount(p *Object) string {
	n := len(containersOf(p.Spec))
	ready := 0
	if p.Pod != nil && p.Pod.Ready {
		ready = n
	}
	return fmt.Sprintf("%d/%d", ready, n)
}

func (c *Cluster) restartsText(w *World, p *Object) string {
	if p.Pod == nil || p.Pod.Restarts == 0 {
		return "0"
	}
	return fmt.Sprintf("%d (%s ago)", p.Pod.Restarts, age(w.Clock-asFloat(p.Status["exitAt"])))
}

func servicePorts(svc *Object) string {
	var parts []string
	for _, p := range asList(svc.Spec["ports"]) {
		m := asMap(p)
		s := strconv.Itoa(asInt(m["port"], 0))
		if np := asInt(m["nodePort"], 0); np > 0 {
			s += ":" + strconv.Itoa(np)
		}
		parts = append(parts, s+"/"+firstNonEmpty(asString(m["protocol"]), "TCP"))
	}
	if len(parts) == 0 {
		return "<none>"
	}
	return strings.Join(parts, ",")
}

func containerImages(spec map[string]any) (string, string) {
	var names, images []string
	for _, ct := range containersOf(spec) {
		names = append(names, asString(ct["name"]))
		images = append(images, asString(ct["image"]))
	}
	return strings.Join(names, ","), strings.Join(images, ",")
}

// rows produces one kind's table. wide adds kubectl's -o wide columns.
func (c *Cluster) rows(w *World, kind string, objects []*Object, wide bool) table {
	t := table{}
	switch kind {
	case "Pod":
		t.header = []string{"NAME", "READY", "STATUS", "RESTARTS", "AGE"}
		if wide {
			t.header = append(t.header, "IP", "NODE", "NOMINATED NODE", "READINESS GATES")
		}
		for _, p := range objects {
			row := []string{p.Name, readyCount(p), c.podStatusText(w, p), c.restartsText(w, p), age(w.Clock - p.Created)}
			if wide {
				row = append(row, firstNonEmpty(p.Pod.IP, "<none>"), firstNonEmpty(p.Pod.Node, "<none>"), "<none>", "<none>")
			}
			t.add(row...)
		}
	case "Deployment":
		t.header = []string{"NAME", "READY", "UP-TO-DATE", "AVAILABLE", "AGE"}
		if wide {
			t.header = append(t.header, "CONTAINERS", "IMAGES", "SELECTOR")
		}
		for _, d := range objects {
			row := []string{d.Name, fmt.Sprintf("%d/%d", asInt(d.Status["readyReplicas"], 0), asInt(d.Spec["replicas"], 1)), strconv.Itoa(asInt(d.Status["updatedReplicas"], 0)), strconv.Itoa(asInt(d.Status["availableReplicas"], 0)), age(w.Clock - d.Created)}
			if wide {
				names, images := containerImages(podSpecOf(d))
				row = append(row, names, images, formatSelector(selectorFrom(d.Spec["selector"], false)))
			}
			t.add(row...)
		}
	case "ReplicaSet":
		t.header = []string{"NAME", "DESIRED", "CURRENT", "READY", "AGE"}
		if wide {
			t.header = append(t.header, "CONTAINERS", "IMAGES", "SELECTOR")
		}
		for _, rs := range objects {
			row := []string{rs.Name, strconv.Itoa(asInt(rs.Spec["replicas"], 1)), strconv.Itoa(asInt(rs.Status["replicas"], 0)), strconv.Itoa(asInt(rs.Status["readyReplicas"], 0)), age(w.Clock - rs.Created)}
			if wide {
				names, images := containerImages(podSpecOf(rs))
				row = append(row, names, images, formatSelector(selectorFrom(rs.Spec["selector"], false)))
			}
			t.add(row...)
		}
	case "StatefulSet":
		t.header = []string{"NAME", "READY", "AGE"}
		for _, s := range objects {
			t.add(s.Name, fmt.Sprintf("%d/%d", asInt(s.Status["readyReplicas"], 0), asInt(s.Spec["replicas"], 1)), age(w.Clock-s.Created))
		}
	case "DaemonSet":
		t.header = []string{"NAME", "DESIRED", "CURRENT", "READY", "UP-TO-DATE", "AVAILABLE", "NODE SELECTOR", "AGE"}
		for _, d := range objects {
			sel := formatLabels(stringMap(dig(d.Spec, "template", "spec", "nodeSelector")))
			t.add(d.Name, strconv.Itoa(asInt(d.Status["desiredNumberScheduled"], 0)), strconv.Itoa(asInt(d.Status["currentNumberScheduled"], 0)), strconv.Itoa(asInt(d.Status["numberReady"], 0)), strconv.Itoa(asInt(d.Status["updatedNumberScheduled"], 0)), strconv.Itoa(asInt(d.Status["numberAvailable"], 0)), sel, age(w.Clock-d.Created))
		}
	case "Service":
		t.header = []string{"NAME", "TYPE", "CLUSTER-IP", "EXTERNAL-IP", "PORT(S)", "AGE"}
		if wide {
			t.header = append(t.header, "SELECTOR")
		}
		for _, s := range objects {
			external := "<none>"
			switch asString(s.Spec["type"]) {
			case "LoadBalancer":
				external = firstNonEmpty(asString(s.Status["loadBalancerIP"]), "<pending>")
			case "ExternalName":
				external = asString(s.Spec["externalName"])
			}
			clusterIP := firstNonEmpty(asString(s.Spec["clusterIP"]), "None")
			if asString(s.Spec["type"]) == "ExternalName" {
				clusterIP = "<none>"
			}
			row := []string{s.Name, firstNonEmpty(asString(s.Spec["type"]), "ClusterIP"), clusterIP, external, servicePorts(s), age(w.Clock - s.Created)}
			if wide {
				row = append(row, formatLabels(stringMap(s.Spec["selector"])))
			}
			t.add(row...)
		}
	case "Job":
		t.header = []string{"NAME", "STATUS", "COMPLETIONS", "DURATION", "AGE"}
		for _, j := range objects {
			status := "Running"
			if cond := asString(j.Status["condition"]); cond != "" {
				status = cond
			}
			end := w.Clock
			if j.Status["completionTime"] != nil {
				end = asFloat(j.Status["completionTime"])
			}
			start := asFloat(j.Status["startTime"])
			if start == 0 {
				start = j.Created
			}
			t.add(j.Name, status, fmt.Sprintf("%d/%d", asInt(j.Status["succeeded"], 0), asInt(j.Spec["completions"], 1)), age(end-start), age(w.Clock-j.Created))
			if wide {
				names, images := containerImages(asMap(dig(j.Spec, "template", "spec")))
				t.rows[len(t.rows)-1] = append(t.rows[len(t.rows)-1], names, images, "batch.kubernetes.io/controller-uid="+j.UID)
			}
		}
		if wide {
			t.header = append(t.header, "CONTAINERS", "IMAGES", "SELECTOR")
		}
	case "CronJob":
		t.header = []string{"NAME", "SCHEDULE", "TIMEZONE", "SUSPEND", "ACTIVE", "LAST SCHEDULE", "AGE"}
		for _, cj := range objects {
			active := 0
			for _, j := range c.owned(cj, "Job") {
				if j.Status["done"] != true {
					active++
				}
			}
			last := "<none>"
			if cj.Status["lastScheduleTime"] != nil {
				last = age(w.Clock - asFloat(cj.Status["lastScheduleTime"]))
			}
			t.add(cj.Name, asString(cj.Spec["schedule"]), firstNonEmpty(asString(cj.Spec["timeZone"]), "<none>"), strconv.FormatBool(cj.Spec["suspend"] == true), strconv.Itoa(active), last, age(w.Clock-cj.Created))
			if wide {
				names, images := containerImages(asMap(dig(cj.Spec, "jobTemplate", "spec", "template", "spec")))
				t.rows[len(t.rows)-1] = append(t.rows[len(t.rows)-1], names, images, "<none>")
			}
		}
		if wide {
			t.header = append(t.header, "CONTAINERS", "IMAGES", "SELECTOR")
		}
	case "ConfigMap":
		t.header = []string{"NAME", "DATA", "AGE"}
		for _, o := range objects {
			t.add(o.Name, strconv.Itoa(len(o.Data)), age(w.Clock-o.Created))
		}
	case "Secret":
		t.header = []string{"NAME", "TYPE", "DATA", "AGE"}
		for _, o := range objects {
			t.add(o.Name, firstNonEmpty(asString(o.Extra["type"]), "Opaque"), strconv.Itoa(len(o.Data)), age(w.Clock-o.Created))
		}
	case "Namespace":
		t.header = []string{"NAME", "STATUS", "AGE"}
		for _, o := range objects {
			status := "Active"
			if o.Deleting > 0 {
				status = "Terminating"
			}
			t.add(o.Name, status, age(w.Clock-o.Created))
		}
	case "Ingress":
		t.header = []string{"NAME", "CLASS", "HOSTS", "ADDRESS", "PORTS", "AGE"}
		for _, o := range objects {
			var hosts []string
			for _, r := range asList(o.Spec["rules"]) {
				hosts = append(hosts, firstNonEmpty(asString(asMap(r)["host"]), "*"))
			}
			address := ""
			if c.ingressReady() {
				address = "localhost"
			}
			t.add(o.Name, firstNonEmpty(asString(o.Spec["ingressClassName"]), "<none>"), strings.Join(hosts, ","), address, "80", age(w.Clock-o.Created))
		}
	case "HorizontalPodAutoscaler":
		t.header = []string{"NAME", "REFERENCE", "TARGETS", "MINPODS", "MAXPODS", "REPLICAS", "AGE"}
		for _, h := range objects {
			goal, metric := hpaTarget(h)
			current := "<unknown>"
			if u := h.Status["currentUtilization"]; u != nil {
				current = strconv.Itoa(asInt(u, 0)) + "%"
			}
			ref := asMap(h.Spec["scaleTargetRef"])
			t.add(h.Name, asString(ref["kind"])+"/"+asString(ref["name"]), fmt.Sprintf("%s: %s/%d%%", metric, current, goal), strconv.Itoa(asInt(h.Spec["minReplicas"], 1)), strconv.Itoa(asInt(h.Spec["maxReplicas"], 10)), strconv.Itoa(asInt(h.Status["currentReplicas"], 0)), age(w.Clock-h.Created))
		}
	case "PersistentVolumeClaim":
		t.header = []string{"NAME", "STATUS", "VOLUME", "CAPACITY", "ACCESS MODES", "STORAGECLASS", "VOLUMEATTRIBUTESCLASS", "AGE"}
		for _, o := range objects {
			t.add(o.Name, firstNonEmpty(asString(o.Status["phase"]), "Pending"), asString(o.Spec["volumeName"]), asString(o.Status["capacity"]), accessModes(o.Spec["accessModes"]), asString(o.Spec["storageClassName"]), "<unset>", age(w.Clock-o.Created))
		}
	case "PersistentVolume":
		t.header = []string{"NAME", "CAPACITY", "ACCESS MODES", "RECLAIM POLICY", "STATUS", "CLAIM", "STORAGECLASS", "VOLUMEATTRIBUTESCLASS", "REASON", "AGE"}
		for _, o := range objects {
			claim := ""
			if ref := asMap(o.Spec["claimRef"]); ref != nil {
				claim = asString(ref["namespace"]) + "/" + asString(ref["name"])
			}
			t.add(o.Name, asString(dig(o.Spec, "capacity", "storage")), accessModes(o.Spec["accessModes"]), firstNonEmpty(asString(o.Spec["persistentVolumeReclaimPolicy"]), "Delete"), firstNonEmpty(asString(o.Status["phase"]), "Bound"), claim, asString(o.Spec["storageClassName"]), "<unset>", "", age(w.Clock-o.Created))
		}
	case "StorageClass":
		t.header = []string{"NAME", "PROVISIONER", "RECLAIMPOLICY", "VOLUMEBINDINGMODE", "ALLOWVOLUMEEXPANSION", "AGE"}
		for _, o := range objects {
			name := o.Name
			if o.Annotations["storageclass.kubernetes.io/is-default-class"] == "true" {
				name += " (default)"
			}
			t.add(name, asString(o.Extra["provisioner"]), firstNonEmpty(asString(o.Extra["reclaimPolicy"]), "Delete"), firstNonEmpty(asString(o.Extra["volumeBindingMode"]), "Immediate"), "false", age(w.Clock-o.Created))
		}
	case "NetworkPolicy":
		t.header = []string{"NAME", "POD-SELECTOR", "AGE"}
		for _, o := range objects {
			sel := formatSelector(selectorFrom(o.Spec["podSelector"], false))
			t.add(o.Name, firstNonEmpty(sel, "<none>"), age(w.Clock-o.Created))
		}
	case "ServiceAccount":
		t.header = []string{"NAME", "SECRETS", "AGE"}
		for _, o := range objects {
			t.add(o.Name, "0", age(w.Clock-o.Created))
		}
	case "Role", "ClusterRole":
		t.header = []string{"NAME", "CREATED AT"}
		for _, o := range objects {
			t.add(o.Name, c.timestamp(o.Created))
		}
	case "RoleBinding", "ClusterRoleBinding":
		t.header = []string{"NAME", "ROLE", "AGE"}
		if wide {
			t.header = append(t.header, "USERS", "GROUPS", "SERVICEACCOUNTS")
		}
		for _, o := range objects {
			ref := asMap(o.Extra["roleRef"])
			row := []string{o.Name, asString(ref["kind"]) + "/" + asString(ref["name"]), age(w.Clock - o.Created)}
			if wide {
				var users, groups, sas []string
				for _, sub := range asList(o.Extra["subjects"]) {
					sm := asMap(sub)
					switch asString(sm["kind"]) {
					case "User":
						users = append(users, asString(sm["name"]))
					case "Group":
						groups = append(groups, asString(sm["name"]))
					case "ServiceAccount":
						sas = append(sas, asString(sm["namespace"])+"/"+asString(sm["name"]))
					}
				}
				row = append(row, strings.Join(users, ", "), strings.Join(groups, ", "), strings.Join(sas, ", "))
			}
			t.add(row...)
		}
	case "PodDisruptionBudget":
		t.header = []string{"NAME", "MIN AVAILABLE", "MAX UNAVAILABLE", "ALLOWED DISRUPTIONS", "AGE"}
		for _, o := range objects {
			t.add(o.Name, firstNonEmpty(asString(o.Spec["minAvailable"]), "N/A"), firstNonEmpty(asString(o.Spec["maxUnavailable"]), "N/A"), strconv.Itoa(c.allowedDisruptions(w, o)), age(w.Clock-o.Created))
		}
	case "ResourceQuota":
		t.header = []string{"NAME", "AGE", "REQUEST", "LIMIT"}
		for _, o := range objects {
			used := c.quotaUsed(o.NS)
			var req, lim []string
			for _, k := range sortedKeys(asMap(o.Spec["hard"])) {
				part := k + ": " + quotaText(k, used[k]) + "/" + asString(asMap(o.Spec["hard"])[k])
				if strings.HasPrefix(k, "limits.") {
					lim = append(lim, part)
				} else {
					req = append(req, part)
				}
			}
			t.add(o.Name, age(w.Clock-o.Created), strings.Join(req, ", "), strings.Join(lim, ", "))
		}
	case "LimitRange":
		t.header = []string{"NAME", "CREATED AT"}
		for _, o := range objects {
			t.add(o.Name, c.timestamp(o.Created))
		}
	case "IngressClass":
		t.header = []string{"NAME", "CONTROLLER", "PARAMETERS", "AGE"}
		for _, o := range objects {
			t.add(o.Name, asString(dig(o.Extra, "spec", "controller")), "<none>", age(w.Clock-o.Created))
		}
	case "Endpoints":
		t.header = []string{"NAME", "ENDPOINTS", "AGE"}
		for _, svc := range objects {
			t.add(svc.Name, c.endpointText(svc), age(w.Clock-svc.Created))
		}
	case "EndpointSlice":
		t.header = []string{"NAME", "ADDRESSTYPE", "PORTS", "ENDPOINTS", "AGE"}
		for _, svc := range objects {
			var ports, ips []string
			pods := c.endpointsOf(svc, false)
			for _, sp := range asList(svc.Spec["ports"]) {
				tp := asString(asMap(sp)["targetPort"])
				if len(pods) > 0 {
					n, _ := targetPortOf(svc, asInt(asMap(sp)["port"], 0), pods[0])
					tp = strconv.Itoa(n)
				}
				ports = append(ports, tp)
			}
			for _, p := range pods {
				ips = append(ips, p.Pod.IP)
			}
			sort.Strings(ips)
			ep := strings.Join(ips, ",")
			if len(ips) > 3 {
				ep = strings.Join(ips[:3], ",") + fmt.Sprintf(" + %d more...", len(ips)-3)
			}
			t.add(svc.Name+"-"+templateHash(svc.UID)[:5], "IPv4", firstNonEmpty(strings.Join(ports, ","), "<unset>"), firstNonEmpty(ep, "<unset>"), age(w.Clock-svc.Created))
		}
	default:
		t.header = []string{"NAME", "AGE"}
		for _, o := range objects {
			t.add(o.Name, age(w.Clock-o.Created))
		}
	}
	return t
}

func accessModes(v any) string {
	short := map[string]string{"ReadWriteOnce": "RWO", "ReadOnlyMany": "ROX", "ReadWriteMany": "RWX", "ReadWriteOncePod": "RWOP"}
	var out []string
	for _, m := range asList(v) {
		out = append(out, firstNonEmpty(short[asString(m)], asString(m)))
	}
	return strings.Join(out, ",")
}

func (c *Cluster) endpointText(svc *Object) string {
	var eps []string
	for _, p := range c.endpointsOf(svc, false) {
		for _, sp := range asList(svc.Spec["ports"]) {
			tp, _ := targetPortOf(svc, asInt(asMap(sp)["port"], 0), p)
			eps = append(eps, fmt.Sprintf("%s:%d", p.Pod.IP, tp))
		}
	}
	if svc.Name == "kubernetes" && svc.NS == "default" {
		return c.Nodes[0].IP + ":6443"
	}
	if len(eps) == 0 {
		return "<none>"
	}
	sort.Strings(eps)
	if len(eps) > 3 {
		return strings.Join(eps[:3], ",") + fmt.Sprintf(" + %d more...", len(eps)-3)
	}
	return strings.Join(eps, ",")
}

func (c *Cluster) allowedDisruptions(w *World, pdb *Object) int {
	sel := selectorFrom(pdb.Spec["selector"], false)
	healthy, total := 0, 0
	for _, p := range c.list("Pod", pdb.NS) {
		if p.Deleting == 0 && matches(sel, p.Labels) {
			total++
			if p.Pod != nil && p.Pod.Ready {
				healthy++
			}
		}
	}
	if v := pdb.Spec["minAvailable"]; v != nil {
		return max(0, healthy-resolveIntOrPercent(v, total, true, "0"))
	}
	if v := pdb.Spec["maxUnavailable"]; v != nil {
		return max(0, resolveIntOrPercent(v, total, false, "0")-(total-healthy))
	}
	return 0
}

func (c *Cluster) nodeRows(w *World, nodes []*Node, wide bool) table {
	t := table{header: []string{"NAME", "STATUS", "ROLES", "AGE", "VERSION"}}
	if wide {
		t.header = append(t.header, "INTERNAL-IP", "EXTERNAL-IP", "OS-IMAGE", "KERNEL-VERSION", "CONTAINER-RUNTIME")
	}
	for _, n := range nodes {
		status := "Ready"
		if !n.Ready {
			status = "NotReady"
		}
		if n.Unschedulable {
			status += ",SchedulingDisabled"
		}
		role := "<none>"
		if n.Role == "control-plane" {
			role = "control-plane"
		}
		row := []string{n.Name, status, role, age(w.Clock - n.Created), c.Version}
		if wide {
			row = append(row, n.IP, "<none>", "Debian GNU/Linux 12 (bookworm)", "6.10.14-linuxkit", "containerd://2.1.1")
		}
		t.add(row...)
	}
	return t
}

// ---- describe

func (c *Cluster) describe(w *World, o *Object) string {
	var b strings.Builder
	line := func(k, v string) { fmt.Fprintf(&b, "%-*s%s\n", max(20, len(k)+2), k+":", v) }
	labels := func(k string, m map[string]string) {
		if len(m) == 0 {
			line(k, "<none>")
			return
		}
		keys := sortedKeys(m)
		for i, key := range keys {
			if i == 0 {
				line(k, key+"="+m[key])
			} else {
				fmt.Fprintf(&b, "%-20s%s=%s\n", "", key, m[key])
			}
		}
	}
	line("Name", o.Name)
	if kindByName(o.Kind).Namespaced {
		line("Namespace", o.NS)
	}
	switch o.Kind {
	case "Pod":
		r := o.Pod
		line("Priority", "0")
		line("Service Account", firstNonEmpty(asString(o.Spec["serviceAccountName"]), "default"))
		node := "<none>"
		if r.Node != "" {
			node = r.Node + "/" + c.node(r.Node).IP
		}
		line("Node", node)
		if r.Scheduled > 0 {
			line("Start Time", time.Unix(c.Epoch+int64(r.Scheduled-c.Created), 0).UTC().Format("Mon, 02 Jan 2006 15:04:05 -0700"))
		}
		labels("Labels", o.Labels)
		labels("Annotations", o.Annotations)
		line("Status", firstNonEmpty(asString(o.Status["phase"]), "Pending"))
		line("IP", r.IP)
		if o.Owner != "" {
			line("Controlled By", o.Owner)
		}
		b.WriteString("Containers:\n")
		for _, ct := range containersOf(o.Spec) {
			fmt.Fprintf(&b, "  %s:\n", asString(ct["name"]))
			fmt.Fprintf(&b, "    %-18s%s\n", "Image:", asString(ct["image"]))
			var ports []string
			for _, p := range asList(ct["ports"]) {
				ports = append(ports, strconv.Itoa(asInt(asMap(p)["containerPort"], 0))+"/TCP")
			}
			fmt.Fprintf(&b, "    %-18s%s\n", "Port:", firstNonEmpty(strings.Join(ports, ", "), "<none>"))
			switch {
			case r.Node == "":
				fmt.Fprintf(&b, "    %-18s%s\n", "Environment:", "<none>")
				continue
			case r.Stage == "running":
				fmt.Fprintf(&b, "    %-18s%s\n      Started:        %s\n", "State:", "Running", c.timestamp(r.Started))
			case r.Stage == "done":
				fmt.Fprintf(&b, "    %-18s%s\n      Reason:         %s\n      Exit Code:      %d\n", "State:", "Terminated", r.Reason, r.LastExit)
			default:
				fmt.Fprintf(&b, "    %-18s%s\n      Reason:         %s\n", "State:", "Waiting", c.podStatusText(w, o))
			}
			if r.Restarts > 0 {
				fmt.Fprintf(&b, "    %-18s%s\n      Reason:         %s\n      Exit Code:      %d\n", "Last State:", "Terminated", r.LastReason, r.LastExit)
			}
			fmt.Fprintf(&b, "    %-18s%t\n    %-18s%d\n", "Ready:", r.Ready, "Restart Count:", r.Restarts)
			if lim := asMap(dig(ct, "resources", "limits")); lim != nil {
				b.WriteString("    Limits:\n")
				for _, k := range sortedKeys(lim) {
					fmt.Fprintf(&b, "      %s:  %s\n", k, asString(lim[k]))
				}
			}
			if req := asMap(dig(ct, "resources", "requests")); req != nil {
				b.WriteString("    Requests:\n")
				for _, k := range sortedKeys(req) {
					fmt.Fprintf(&b, "      %s:  %s\n", k, asString(req[k]))
				}
			}
			for _, probe := range []string{"livenessProbe", "readinessProbe", "startupProbe"} {
				if pr := asMap(ct[probe]); pr != nil {
					what := "exec"
					if g := asMap(pr["httpGet"]); g != nil {
						what = fmt.Sprintf("http-get http://:%s%s", asString(g["port"]), firstNonEmpty(asString(g["path"]), "/"))
					} else if t := asMap(pr["tcpSocket"]); t != nil {
						what = "tcp-socket :" + asString(t["port"])
					}
					name := strings.ToUpper(probe[:1]) + strings.TrimSuffix(probe[1:], "Probe") + ":"
					fmt.Fprintf(&b, "    %-18s%s delay=%ds timeout=1s period=%ds #success=1 #failure=%d\n", name, what, asInt(pr["initialDelaySeconds"], 0), asInt(pr["periodSeconds"], 10), asInt(pr["failureThreshold"], 3))
				}
			}
			env, _ := c.podEnv(o, ct)
			delete(env, "HOSTNAME")
			if len(asList(ct["env"]))+len(asList(ct["envFrom"])) == 0 {
				fmt.Fprintf(&b, "    %-18s%s\n", "Environment:", "<none>")
			} else {
				b.WriteString("    Environment:\n")
				for _, e := range asList(ct["env"]) {
					m := asMap(e)
					v := asString(m["value"])
					if from := asMap(m["valueFrom"]); from != nil {
						if r := asMap(from["secretKeyRef"]); r != nil {
							v = "<set to the key '" + asString(r["key"]) + "' in secret '" + asString(r["name"]) + "'>"
						} else if r := asMap(from["configMapKeyRef"]); r != nil {
							v = "<set to the key '" + asString(r["key"]) + "' of config map '" + asString(r["name"]) + "'>"
						}
					}
					fmt.Fprintf(&b, "      %s:  %s\n", asString(m["name"]), v)
				}
			}
		}
		b.WriteString("Conditions:\n  Type              Status\n")
		ready := map[bool]string{true: "True", false: "False"}[r.Ready]
		fmt.Fprintf(&b, "  PodScheduled      %s\n  Initialized       %s\n  Ready             %s\n  ContainersReady   %s\n", map[bool]string{true: "True", false: "False"}[r.Node != ""], map[bool]string{true: "True", false: "False"}[r.Stage != "init"], ready, ready)
		if vols := asList(o.Spec["volumes"]); len(vols) > 0 {
			b.WriteString("Volumes:\n")
			for _, v := range vols {
				m := asMap(v)
				fmt.Fprintf(&b, "  %s:\n", asString(m["name"]))
				for _, k := range []string{"configMap", "secret", "persistentVolumeClaim", "emptyDir"} {
					if src := asMap(m[k]); src != nil || m[k] != nil {
						fmt.Fprintf(&b, "    Type:  %s\n", k)
						name := firstNonEmpty(asString(src["name"]), asString(src["secretName"]), asString(src["claimName"]))
						if name != "" {
							fmt.Fprintf(&b, "    Name:  %s\n", name)
						}
					}
				}
			}
		}
		line("QoS Class", qosClass(o.Spec))
		line("Node-Selectors", formatLabels(stringMap(o.Spec["nodeSelector"])))
	case "Deployment":
		line("CreationTimestamp", c.timestamp(o.Created))
		labels("Labels", o.Labels)
		labels("Annotations", o.Annotations)
		line("Selector", formatSelector(selectorFrom(o.Spec["selector"], false)))
		replicas := asInt(o.Spec["replicas"], 1)
		line("Replicas", fmt.Sprintf("%d desired | %d updated | %d total | %d available | %d unavailable", replicas, asInt(o.Status["updatedReplicas"], 0), asInt(o.Status["replicas"], 0), asInt(o.Status["availableReplicas"], 0), asInt(o.Status["unavailableReplicas"], 0)))
		line("StrategyType", firstNonEmpty(asString(dig(o.Spec, "strategy", "type")), "RollingUpdate"))
		line("MinReadySeconds", strconv.Itoa(asInt(o.Spec["minReadySeconds"], 0)))
		if asString(dig(o.Spec, "strategy", "type")) != "Recreate" {
			ru := asMap(dig(o.Spec, "strategy", "rollingUpdate"))
			line("RollingUpdateStrategy", firstNonEmpty(asString(ru["maxUnavailable"]), "25%")+" max unavailable, "+firstNonEmpty(asString(ru["maxSurge"]), "25%")+" max surge")
		}
		b.WriteString("Pod Template:\n")
		labels("  Labels", stringMap(dig(o.Spec, "template", "metadata", "labels")))
		b.WriteString("  Containers:\n")
		for _, ct := range containersOf(podSpecOf(o)) {
			fmt.Fprintf(&b, "   %s:\n    Image:      %s\n", asString(ct["name"]), asString(ct["image"]))
		}
		b.WriteString("Conditions:\n  Type           Status  Reason\n  ----           ------  ------\n")
		avail := map[bool]string{true: "True", false: "False"}[o.Status["available"] == true]
		prog := asString(o.Status["progressing"])
		fmt.Fprintf(&b, "  Available      %-6s  %s\n  Progressing    %-6s  %s\n", avail, map[bool]string{true: "MinimumReplicasAvailable", false: "MinimumReplicasUnavailable"}[avail == "True"], map[bool]string{true: "False", false: "True"}[prog == "ProgressDeadlineExceeded"], prog)
		var old []string
		newRS := asString(o.Status["newRS"])
		for _, rs := range c.owned(o, "ReplicaSet") {
			if rs.Name != newRS && asInt(rs.Spec["replicas"], 0) > 0 {
				old = append(old, fmt.Sprintf("%s (%d/%d replicas created)", rs.Name, asInt(rs.Status["replicas"], 0), asInt(rs.Spec["replicas"], 0)))
			}
		}
		line("OldReplicaSets", firstNonEmpty(strings.Join(old, ", "), "<none>"))
		if rs := c.find("ReplicaSet", o.NS, newRS); rs != nil {
			line("NewReplicaSet", fmt.Sprintf("%s (%d/%d replicas created)", rs.Name, asInt(rs.Status["replicas"], 0), asInt(rs.Spec["replicas"], 0)))
		}
	case "Ingress":
		labels("Labels", o.Labels)
		address := ""
		if c.ingressReady() {
			address = "localhost"
		}
		line("Address", address)
		line("Ingress Class", firstNonEmpty(asString(o.Spec["ingressClassName"]), "<none>"))
		backend := func(svc map[string]any) string {
			name := asString(svc["name"])
			port := firstNonEmpty(asString(dig(svc, "port", "number")), asString(dig(svc, "port", "name")))
			target := c.liveService(name, o.NS)
			eps := "<error: services \"" + name + "\" not found>"
			if target != nil {
				var ips []string
				for _, ep := range c.endpointsOf(target, false) {
					tp, _ := targetPortOf(target, asInt(port, 0), ep)
					ips = append(ips, ep.Pod.IP+":"+strconv.Itoa(tp))
				}
				eps = "(" + firstNonEmpty(strings.Join(ips, ","), "<none>") + ")"
			}
			return name + ":" + port + " " + eps
		}
		line("Default backend", "<default>")
		if db := asMap(dig(o.Spec, "defaultBackend", "service")); db != nil {
			line("Default backend", backend(db))
		}
		for _, tls := range asList(o.Spec["tls"]) {
			tm := asMap(tls)
			b.WriteString("TLS:\n  " + asString(tm["secretName"]) + " terminates " + strings.Join(stringsOf(asList(tm["hosts"])), ",") + "\n")
		}
		b.WriteString("Rules:\n  Host        Path  Backends\n  ----        ----  --------\n")
		for _, r := range asList(o.Spec["rules"]) {
			rm := asMap(r)
			fmt.Fprintf(&b, "  %s  \n", firstNonEmpty(asString(rm["host"]), "*"))
			for _, p := range asList(dig(rm, "http", "paths")) {
				pm := asMap(p)
				fmt.Fprintf(&b, "              %s   %s\n", firstNonEmpty(asString(pm["path"]), "/"), backend(asMap(dig(pm, "backend", "service"))))
			}
		}
		labels("Annotations", o.Annotations)
	case "Service":
		labels("Labels", o.Labels)
		labels("Annotations", o.Annotations)
		line("Selector", formatLabels(stringMap(o.Spec["selector"])))
		line("Type", firstNonEmpty(asString(o.Spec["type"]), "ClusterIP"))
		line("IP Family Policy", "SingleStack")
		line("IP", firstNonEmpty(asString(o.Spec["clusterIP"]), "None"))
		if ip := asString(o.Status["loadBalancerIP"]); ip != "" {
			line("LoadBalancer Ingress", ip)
		}
		for _, p := range asList(o.Spec["ports"]) {
			m := asMap(p)
			name := firstNonEmpty(asString(m["name"]), "<unset>")
			line("Port", fmt.Sprintf("%s  %d/%s", name, asInt(m["port"], 0), firstNonEmpty(asString(m["protocol"]), "TCP")))
			line("TargetPort", firstNonEmpty(asString(m["targetPort"]), asString(m["port"]))+"/"+firstNonEmpty(asString(m["protocol"]), "TCP"))
			if np := asInt(m["nodePort"], 0); np > 0 {
				line("NodePort", fmt.Sprintf("%s  %d/TCP", name, np))
			}
			line("Endpoints", c.endpointText(o))
		}
		line("Session Affinity", firstNonEmpty(asString(o.Spec["sessionAffinity"]), "None"))
	default:
		labels("Labels", o.Labels)
		labels("Annotations", o.Annotations)
		m := c.manifest(w, o)
		for _, key := range []string{"spec", "data", "status", "rules", "roleRef", "subjects"} {
			if v, ok := m[key]; ok && v != nil {
				if key == "data" && o.Kind == "Secret" {
					b.WriteString("\nType:  " + firstNonEmpty(asString(o.Extra["type"]), "Opaque") + "\n\nData\n====\n")
					for _, k := range sortedKeys(o.Data) {
						dec, _ := decodeBase64(asString(o.Data[k]))
						fmt.Fprintf(&b, "%s:  %d bytes\n", k, len(dec))
					}
					continue
				}
				if key == "data" && o.Kind == "ConfigMap" {
					b.WriteString("\nData\n====\n")
					for _, k := range sortedKeys(o.Data) {
						fmt.Fprintf(&b, "%s:\n----\n%s\n\n", k, asString(o.Data[k]))
					}
					b.WriteString("\nBinaryData\n====\n\n")
					continue
				}
				b.WriteString(strings.ToUpper(key[:1]) + key[1:] + ":\n")
				for _, l := range strings.Split(strings.TrimRight(marshalYAML(v), "\n"), "\n") {
					b.WriteString("  " + l + "\n")
				}
			}
		}
	}
	b.WriteString(c.eventsBlock(w, o.Kind, o.Name, o.NS))
	return b.String()
}

func (c *Cluster) describeNode(w *World, n *Node) string {
	var b strings.Builder
	role := "<none>"
	if n.Role == "control-plane" {
		role = "control-plane"
	}
	fmt.Fprintf(&b, "Name:               %s\nRoles:              %s\n", n.Name, role)
	keys := sortedKeys(n.Labels)
	for i, k := range keys {
		label := ""
		if i == 0 {
			label = "Labels:"
		}
		fmt.Fprintf(&b, "%-20s%s=%s\n", label, k, n.Labels[k])
	}
	taints := "<none>"
	if len(n.Taints) > 0 {
		var parts []string
		for _, t := range n.Taints {
			v := t.Key
			if t.Value != "" {
				v += "=" + t.Value
			}
			parts = append(parts, v+":"+t.Effect)
		}
		taints = strings.Join(parts, ", ")
	}
	fmt.Fprintf(&b, "Taints:             %s\nUnschedulable:      %t\n", taints, n.Unschedulable)
	ready := "True    KubeletReady                 kubelet is posting ready status"
	if !n.Ready {
		ready = "Unknown NodeStatusUnknown            Kubelet stopped posting node status."
	}
	pressure := "False   KubeletHasSufficient"
	if !n.Ready {
		pressure = "Unknown NodeStatusUnknown         "
	}
	fmt.Fprintf(&b, "Conditions:\n  Type             Status  Reason                       Message\n  ----             ------  ------                       -------\n  MemoryPressure   %sMemory   kubelet has sufficient memory available\n  DiskPressure     %sDisk     kubelet has no disk pressure\n  PIDPressure      %sPID      kubelet has sufficient PID available\n  Ready            %s\n", pressure, pressure, pressure, ready)
	fmt.Fprintf(&b, "Addresses:\n  InternalIP:  %s\n  Hostname:    %s\nCapacity:\n  cpu:     %s\n  memory:  %s\n  pods:    110\nAllocatable:\n  cpu:     %s\n  memory:  %s\n  pods:    110\n", n.IP, n.Name, formatCPU(n.CPU), formatMemory(n.Memory), formatCPU(n.CPU), formatMemory(n.Memory))
	t := table{header: []string{"  Namespace", "Name", "CPU Requests", "Memory Requests", "Age"}}
	cpuSum, memSum := 0, 0
	for _, p := range c.list("Pod", "") {
		if p.Pod == nil || p.Pod.Node != n.Name || p.Pod.Stage == "done" {
			continue
		}
		pc, pm := podRequests(p.Spec)
		cpuSum += pc
		memSum += pm
		t.add("  "+p.NS, p.Name, fmt.Sprintf("%s (%d%%)", formatCPU(pc), pc*100/max(1, n.CPU)), fmt.Sprintf("%s (%d%%)", formatMemory(pm), pm*100/max(1, n.Memory)), age(w.Clock-p.Created))
	}
	fmt.Fprintf(&b, "Non-terminated Pods:          (%d in total)\n%s", len(t.rows), t.render(false))
	fmt.Fprintf(&b, "Allocated resources:\n  Resource           Requests\n  --------           --------\n  cpu                %s (%d%%)\n  memory             %s (%d%%)\n", formatCPU(cpuSum), cpuSum*100/max(1, n.CPU), formatMemory(memSum), memSum*100/max(1, n.Memory))
	b.WriteString(c.eventsBlock(w, "Node", n.Name, ""))
	return b.String()
}

func (c *Cluster) eventsBlock(w *World, kind, name, ns string) string {
	object := strings.ToLower(kind) + "/" + name
	var evs []*Event
	for _, e := range c.Events {
		if e.Object == object && e.NS == ns {
			evs = append(evs, e)
		}
	}
	if len(evs) == 0 {
		return "Events:             <none>\n"
	}
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].First < evs[j].First })
	t := table{header: []string{"  Type", "Reason", "Age", "From", "Message"}}
	t.add("  ----", "------", "----", "----", "-------")
	for _, e := range evs {
		ageText := age(w.Clock - e.Last)
		if e.Count > 1 {
			ageText = fmt.Sprintf("%s (x%d over %s)", age(w.Clock-e.Last), e.Count, age(w.Clock-e.First))
		}
		t.add("  "+e.Type, e.Reason, ageText, e.Source, e.Message)
	}
	return "Events:\n" + t.render(false)
}

// ---- JSONPath (the subset kubectl scripts use)

type jpNode struct {
	text  string // literal
	path  string // expression
	rng   string // range expression
	end   bool
	quote bool
}

func parseJSONPath(tpl string) ([]jpNode, error) {
	var out []jpNode
	for len(tpl) > 0 {
		i := strings.Index(tpl, "{")
		if i < 0 {
			out = append(out, jpNode{text: tpl})
			break
		}
		if i > 0 {
			out = append(out, jpNode{text: tpl[:i]})
		}
		j := strings.Index(tpl[i:], "}")
		if j < 0 {
			return nil, fmt.Errorf("unclosed action")
		}
		inner := strings.TrimSpace(tpl[i+1 : i+j])
		tpl = tpl[i+j+1:]
		switch {
		case inner == "end":
			out = append(out, jpNode{end: true})
		case strings.HasPrefix(inner, "range "):
			out = append(out, jpNode{rng: strings.TrimSpace(inner[6:])})
		case strings.HasPrefix(inner, "\"") || strings.HasPrefix(inner, "'"):
			s, err := unquote(inner)
			if err != nil {
				return nil, err
			}
			out = append(out, jpNode{text: s, quote: true})
		default:
			out = append(out, jpNode{path: inner})
		}
	}
	return out, nil
}

func runJSONPath(tpl string, data any) (string, error) {
	nodes, err := parseJSONPath(tpl)
	if err != nil {
		return "", fmt.Errorf("error parsing jsonpath %s, %v", tpl, err)
	}
	var b strings.Builder
	_, err = execJSONPath(nodes, data, &b)
	return b.String(), err
}

func execJSONPath(nodes []jpNode, data any, b *strings.Builder) (int, error) {
	for i := 0; i < len(nodes); i++ {
		n := nodes[i]
		switch {
		case n.end:
			return i, nil
		case n.rng != "":
			items := evalPath(n.rng, data)
			// find the matching end
			depth, endAt := 0, len(nodes)
			for k := i + 1; k < len(nodes); k++ {
				if nodes[k].rng != "" {
					depth++
				}
				if nodes[k].end {
					if depth == 0 {
						endAt = k
						break
					}
					depth--
				}
			}
			for _, item := range items {
				if _, err := execJSONPath(nodes[i+1:endAt], item, b); err != nil {
					return 0, err
				}
			}
			i = endAt
		case n.path != "":
			vals := evalPath(n.path, data)
			for k, v := range vals {
				if k > 0 {
					b.WriteString(" ")
				}
				b.WriteString(jsonText(v))
			}
		default:
			b.WriteString(n.text)
		}
	}
	return len(nodes), nil
}

func jsonText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	case map[string]any, []any:
		data, _ := json.Marshal(x)
		return string(data)
	}
	return yamlScalar(v, 0)
}

// evalPath walks .a.b[0].c, [*], ['key'], [?(@.field=="v")] over the data.
func evalPath(expr string, data any) []any {
	expr = strings.TrimPrefix(strings.TrimSpace(expr), "$")
	current := []any{data}
	for len(expr) > 0 {
		var next []any
		switch {
		case strings.HasPrefix(expr, ".."):
			// recursive descent on a name
			expr = expr[2:]
			name := takeName(&expr)
			for _, v := range current {
				next = append(next, descend(v, name)...)
			}
		case expr[0] == '.':
			expr = expr[1:]
			name := takeName(&expr)
			if name == "" {
				continue
			}
			for _, v := range current {
				if m := asMap(v); m != nil {
					if x, ok := m[name]; ok {
						next = append(next, x)
					}
				}
			}
		case expr[0] == '[':
			end := strings.Index(expr, "]")
			if end < 0 {
				return nil
			}
			inner := expr[1:end]
			if strings.HasPrefix(inner, "?(") {
				// filters may contain ] inside quotes; find the closing )]
				if k := strings.Index(expr, ")]"); k > 0 {
					end = k + 1
					inner = expr[1:end]
				}
			}
			expr = expr[end+1:]
			for _, v := range current {
				next = append(next, subscript(v, inner)...)
			}
		default:
			name := takeName(&expr)
			for _, v := range current {
				if m := asMap(v); m != nil {
					if x, ok := m[name]; ok {
						next = append(next, x)
					}
				}
			}
		}
		current = next
	}
	return current
}

func takeName(expr *string) string {
	i := 0
	for i < len(*expr) && (*expr)[i] != '.' && (*expr)[i] != '[' {
		if (*expr)[i] == '\\' && i+1 < len(*expr) {
			i++ // an escaped dot belongs to the key: app\.kubernetes\.io/name
		}
		i++
	}
	name := (*expr)[:i]
	*expr = (*expr)[i:]
	return strings.ReplaceAll(name, "\\.", ".")
}

func descend(v any, name string) []any {
	var out []any
	switch x := v.(type) {
	case map[string]any:
		if y, ok := x[name]; ok {
			out = append(out, y)
		}
		for _, k := range sortedKeys(x) {
			out = append(out, descend(x[k], name)...)
		}
	case []any:
		for _, y := range x {
			out = append(out, descend(y, name)...)
		}
	}
	return out
}

func subscript(v any, inner string) []any {
	inner = strings.TrimSpace(inner)
	switch {
	case inner == "*":
		if l := asList(v); l != nil {
			return l
		}
		if m := asMap(v); m != nil {
			var out []any
			for _, k := range sortedKeys(m) {
				out = append(out, m[k])
			}
			return out
		}
	case strings.HasPrefix(inner, "'") || strings.HasPrefix(inner, "\""):
		key, _ := unquote(inner)
		if m := asMap(v); m != nil {
			if x, ok := m[key]; ok {
				return []any{x}
			}
		}
	case strings.HasPrefix(inner, "?(") && strings.HasSuffix(inner, ")"):
		cond := inner[2 : len(inner)-1]
		var out []any
		for _, item := range asList(v) {
			if filterMatches(cond, item) {
				out = append(out, item)
			}
		}
		return out
	case strings.Contains(inner, ":"):
		l := asList(v)
		parts := strings.SplitN(inner, ":", 2)
		from, to := 0, len(l)
		if parts[0] != "" {
			from, _ = strconv.Atoi(parts[0])
		}
		if parts[1] != "" {
			to, _ = strconv.Atoi(parts[1])
		}
		if from < 0 {
			from += len(l)
		}
		if to < 0 {
			to += len(l)
		}
		from, to = max(0, min(from, len(l))), max(0, min(to, len(l)))
		if from < to {
			return l[from:to]
		}
	default:
		if n, err := strconv.Atoi(inner); err == nil {
			l := asList(v)
			if n < 0 {
				n += len(l)
			}
			if n >= 0 && n < len(l) {
				return []any{l[n]}
			}
		}
	}
	return nil
}

func filterMatches(cond string, item any) bool {
	for _, op := range []string{"==", "!="} {
		if i := strings.Index(cond, op); i > 0 {
			left := strings.TrimSpace(cond[:i])
			right := strings.TrimSpace(cond[i+2:])
			want, err := unquote(right)
			if err != nil {
				want = right
			}
			vals := evalPath(strings.TrimPrefix(left, "@"), item)
			got := ""
			if len(vals) > 0 {
				got = jsonText(vals[0])
			}
			return (got == want) == (op == "==")
		}
	}
	return len(evalPath(strings.TrimPrefix(cond, "@"), item)) > 0
}

func formatPercent(f float64) string { return strconv.Itoa(int(math.Round(f*100))) + "%" }

func (c *Cluster) endpointsManifest(svc *Object) map[string]any {
	var addrs []any
	var notReady []any
	for _, p := range c.endpointsOf(svc, true) {
		a := map[string]any{"ip": p.Pod.IP, "nodeName": p.Pod.Node, "targetRef": map[string]any{"kind": "Pod", "name": p.Name, "namespace": p.NS}}
		if p.Pod.Ready {
			addrs = append(addrs, a)
		} else {
			notReady = append(notReady, a)
		}
	}
	var ports []any
	for _, sp := range asList(svc.Spec["ports"]) {
		m := asMap(sp)
		port := asInt(m["targetPort"], asInt(m["port"], 0))
		if pods := c.endpointsOf(svc, true); len(pods) > 0 {
			port, _ = targetPortOf(svc, asInt(m["port"], 0), pods[0])
		}
		pm := map[string]any{"port": float64(port), "protocol": firstNonEmpty(asString(m["protocol"]), "TCP")}
		if n := asString(m["name"]); n != "" {
			pm["name"] = n
		}
		ports = append(ports, pm)
	}
	subset := map[string]any{"ports": ports}
	if len(addrs) > 0 {
		subset["addresses"] = addrs
	}
	if len(notReady) > 0 {
		subset["notReadyAddresses"] = notReady
	}
	m := map[string]any{"apiVersion": "v1", "kind": "Endpoints", "metadata": map[string]any{"name": svc.Name, "namespace": svc.NS, "labels": toAnyMap(svc.Labels)}}
	if len(addrs)+len(notReady) > 0 {
		m["subsets"] = []any{subset}
	}
	return m
}

func (c *Cluster) sliceManifest(svc *Object) map[string]any {
	var eps []any
	for _, p := range c.endpointsOf(svc, true) {
		eps = append(eps, map[string]any{"addresses": []any{p.Pod.IP}, "conditions": map[string]any{"ready": p.Pod.Ready, "serving": p.Pod.Ready, "terminating": p.Deleting > 0},
			"nodeName": p.Pod.Node, "targetRef": map[string]any{"kind": "Pod", "name": p.Name, "namespace": p.NS}})
	}
	var ports []any
	for _, sp := range asList(svc.Spec["ports"]) {
		m := asMap(sp)
		port := asInt(m["targetPort"], asInt(m["port"], 0))
		if pods := c.endpointsOf(svc, true); len(pods) > 0 {
			port, _ = targetPortOf(svc, asInt(m["port"], 0), pods[0])
		}
		ports = append(ports, map[string]any{"name": asString(m["name"]), "port": float64(port), "protocol": firstNonEmpty(asString(m["protocol"]), "TCP")})
	}
	return map[string]any{"apiVersion": "discovery.k8s.io/v1", "kind": "EndpointSlice", "addressType": "IPv4", "endpoints": eps, "ports": ports,
		"metadata": map[string]any{"name": svc.Name + "-" + templateHash(svc.UID)[:5], "namespace": svc.NS, "labels": map[string]any{"kubernetes.io/service-name": svc.Name}}}
}
