package main

// The control loop. Every virtual second each controller looks at the
// objects and moves them one step toward their spec, the way the real
// controllers do: Deployments roll ReplicaSets, ReplicaSets keep pod counts,
// the scheduler places pods on nodes with room, and the kubelet pulls images,
// starts containers, runs probes and restarts what crashes.
import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

func (c *Cluster) tick(w *World, dt float64) {
	c.nodeLifecycle(w)
	c.collectGarbage(w)
	for _, d := range c.list("Deployment", "") {
		if d.Deleting == 0 {
			c.reconcileDeployment(w, d)
		}
	}
	for _, rs := range c.list("ReplicaSet", "") {
		if rs.Deleting == 0 {
			c.reconcileReplicaSet(w, rs)
		}
	}
	for _, s := range c.list("StatefulSet", "") {
		if s.Deleting == 0 {
			c.reconcileStatefulSet(w, s)
		}
	}
	for _, ds := range c.list("DaemonSet", "") {
		if ds.Deleting == 0 {
			c.reconcileDaemonSet(w, ds)
		}
	}
	for _, cj := range c.list("CronJob", "") {
		c.reconcileCronJob(w, cj)
	}
	for _, j := range c.list("Job", "") {
		if j.Deleting == 0 {
			c.reconcileJob(w, j)
		}
	}
	c.bindClaims(w)
	c.schedule(w)
	c.kubelet(w, dt)
	c.flowTraffic(w, dt)
	c.autoscale(w)
	c.chaos(w, dt)
	c.refreshStatus(w)
}

// ---- nodes and garbage

func (c *Cluster) node(name string) *Node {
	for _, n := range c.Nodes {
		if n.Name == name {
			return n
		}
	}
	return nil
}

func (c *Cluster) nodeLifecycle(w *World) {
	for _, n := range c.Nodes {
		unreachable := []Taint{{Key: "node.kubernetes.io/unreachable", Effect: "NoSchedule"}, {Key: "node.kubernetes.io/unreachable", Effect: "NoExecute"}}
		has := false
		var kept []Taint
		for _, t := range n.Taints {
			if t.Key == "node.kubernetes.io/unreachable" {
				has = true
				continue
			}
			kept = append(kept, t)
		}
		switch {
		case !n.Ready && !has:
			n.Taints = append(n.Taints, unreachable...)
		case n.Ready && has:
			n.Taints = kept
		}
		if n.Ready || w.Clock-n.Since < c.Config.Eviction {
			continue
		}
		for _, p := range c.list("Pod", "") {
			if p.Pod != nil && p.Pod.Node == n.Name && p.Deleting == 0 && p.Owner != "" && !strings.HasPrefix(p.Owner, "DaemonSet/") {
				c.event(w, "Pod", p.Name, p.NS, "Normal", "TaintManagerEviction", "Marking for deletion Pod "+p.NS+"/"+p.Name, "taint-eviction-controller")
				c.deletePod(w, p, 0)
			}
		}
	}
}

func (c *Cluster) deletePod(w *World, p *Object, grace float64) {
	if p.Deleting > 0 {
		return
	}
	p.Deleting = w.Clock
	if p.Pod == nil {
		p.Pod = &PodRun{}
	}
	p.Pod.Ready = false
	if p.Pod.Node == "" || (c.node(p.Pod.Node) != nil && !c.node(p.Pod.Node).Ready) {
		grace = 0
	}
	p.Pod.Next = w.Clock + grace
	if p.Pod.Stage != "done" {
		p.Pod.Reason = "Terminating"
	}
	p.Pod.Stage = "terminating"
	if grace > 0 {
		for _, ct := range containersOf(p.Spec) {
			c.event(w, "Pod", p.Name, p.NS, "Normal", "Killing", "Stopping container "+asString(ct["name"]), "kubelet")
		}
	}
}

// deleteObject removes an object the way kubectl delete does: pods go
// through Terminating, owners take what they own with them.
func (c *Cluster) deleteObject(w *World, o *Object) {
	switch o.Kind {
	case "Pod":
		c.deletePod(w, o, math.Min(float64(asInt(o.Spec["terminationGracePeriodSeconds"], 30)), 2))
		return
	case "Namespace":
		o.Deleting = w.Clock
		for _, x := range append([]*Object(nil), c.Objects...) {
			if x.NS == o.Name && x.Deleting == 0 {
				c.deleteObject(w, x)
			}
		}
		return
	}
	o.Deleting = w.Clock
	for _, kind := range []string{"ReplicaSet", "Pod", "Job", "PersistentVolumeClaim"} {
		for _, child := range c.owned(o, kind) {
			if kind == "PersistentVolumeClaim" {
				continue // StatefulSet claims outlive the set
			}
			c.deleteObject(w, child)
		}
	}
	c.remove(o)
}

func (c *Cluster) collectGarbage(w *World) {
	for _, o := range append([]*Object(nil), c.Objects...) {
		if o.Kind == "Pod" && o.Deleting > 0 && w.Clock >= o.Pod.Next {
			// a pod on an unreachable node cannot confirm it stopped: it stays
			// Terminating until the node returns (or is removed)
			if n := c.node(o.Pod.Node); n != nil && !n.Ready {
				continue
			}
			c.remove(o)
			continue
		}
		if o.Kind == "Namespace" && o.Deleting > 0 {
			empty := true
			for _, x := range c.Objects {
				if x.NS == o.Name {
					empty = false
					break
				}
			}
			if empty {
				c.remove(o)
			}
			continue
		}
		if o.Owner != "" && o.Deleting == 0 {
			parts := strings.SplitN(o.Owner, "/", 2)
			if parts[0] == "Node" {
				if c.node(parts[1]) == nil {
					c.remove(o)
				}
				continue
			}
			if len(parts) == 2 && c.find(parts[0], o.NS, parts[1]) == nil {
				c.deleteObject(w, o)
			}
		}
	}
}

// ---- pods from templates

func (c *Cluster) newPod(w *World, owner *Object, name string, template map[string]any, extra map[string]string) *Object {
	meta := asMap(template["metadata"])
	labels := stringMap(meta["labels"])
	for k, v := range extra {
		labels[k] = v
	}
	p := &Object{Kind: "Pod", Name: name, NS: owner.NS, Labels: labels, Annotations: stringMap(meta["annotations"]),
		Spec: asMap(deepCopy(template["spec"])), Owner: owner.Kind + "/" + owner.Name, Pod: &PodRun{Stage: "pending", Reason: "Pending"}}
	if len(p.Annotations) == 0 {
		p.Annotations = nil
	}
	if p.Spec == nil {
		p.Spec = map[string]any{}
	}
	// The API server defaults restartPolicy, so a pod read back with
	// -o yaml and applied again compares equal to the stored one.
	if asString(p.Spec["restartPolicy"]) == "" {
		p.Spec["restartPolicy"] = "Always"
	}
	c.applyLimitRanges(p)
	if why := c.quotaProblem(p); why != "" {
		c.event(w, owner.Kind, owner.Name, owner.NS, "Warning", "FailedCreate", "Error creating: pods \""+name+"\" is forbidden: "+why, strings.ToLower(owner.Kind)+"-controller")
		return nil
	}
	if err := c.add(w, p); err != nil {
		return nil
	}
	return p
}

// applyLimitRanges fills container requests and limits from the namespace's
// LimitRange defaults, as the admission plugin does.
func (c *Cluster) applyLimitRanges(p *Object) {
	for _, lr := range c.list("LimitRange", p.NS) {
		for _, l := range asList(lr.Spec["limits"]) {
			lm := asMap(l)
			if asString(lm["type"]) != "Container" {
				continue
			}
			for _, ct := range containersOf(p.Spec) {
				res := asMap(ct["resources"])
				if res == nil {
					res = map[string]any{}
					ct["resources"] = res
				}
				for field, from := range map[string]string{"requests": "defaultRequest", "limits": "default"} {
					defaults := asMap(lm[from])
					if len(defaults) == 0 {
						continue
					}
					cur := asMap(res[field])
					if cur == nil {
						cur = map[string]any{}
						res[field] = cur
					}
					for k, v := range defaults {
						if _, set := cur[k]; !set {
							cur[k] = v
						}
					}
				}
			}
		}
	}
}

// quotaProblem enforces ResourceQuota hard limits on pods, requests.cpu,
// requests.memory, limits.cpu and limits.memory.
func (c *Cluster) quotaProblem(p *Object) string {
	for _, q := range c.list("ResourceQuota", p.NS) {
		hard := asMap(q.Spec["hard"])
		if len(hard) == 0 {
			continue
		}
		used := c.quotaUsed(p.NS)
		reqCPU, reqMem := podRequests(p.Spec)
		limCPU, limMem := podLimits(p.Spec)
		adds := map[string]float64{"pods": 1, "requests.cpu": float64(reqCPU), "cpu": float64(reqCPU), "requests.memory": float64(reqMem), "memory": float64(reqMem), "limits.cpu": float64(limCPU), "limits.memory": float64(limMem)}
		for _, key := range sortedKeys(hard) {
			add, ok := adds[key]
			if !ok {
				continue
			}
			if (strings.Contains(key, "cpu") || strings.Contains(key, "memory")) && add == 0 {
				return "failed quota: " + q.Name + ": must specify " + key
			}
			limit := quotaValue(key, hard[key])
			if used[key]+add > limit {
				return fmt.Sprintf("exceeded quota: %s, requested: %s=%s, used: %s=%s, limited: %s=%s", q.Name, key, quotaText(key, add), key, quotaText(key, used[key]), key, asString(hard[key]))
			}
		}
	}
	return ""
}

func quotaValue(key string, v any) float64 {
	switch {
	case strings.Contains(key, "cpu"):
		n, _ := parseCPU(v)
		return float64(n)
	case strings.Contains(key, "memory"):
		n, _ := parseMemory(v)
		return float64(n)
	}
	return float64(asInt(v, 0))
}

func quotaText(key string, v float64) string {
	switch {
	case strings.Contains(key, "cpu"):
		return formatCPU(int(v))
	case strings.Contains(key, "memory"):
		return formatMemory(int(v))
	}
	return strconv.Itoa(int(v))
}

func (c *Cluster) quotaUsed(ns string) map[string]float64 {
	used := map[string]float64{}
	for _, p := range c.list("Pod", ns) {
		if p.Deleting > 0 || p.Pod == nil || p.Pod.Stage == "done" {
			continue
		}
		rc, rm := podRequests(p.Spec)
		lc, lm := podLimits(p.Spec)
		used["pods"]++
		used["requests.cpu"] += float64(rc)
		used["cpu"] += float64(rc)
		used["requests.memory"] += float64(rm)
		used["memory"] += float64(rm)
		used["limits.cpu"] += float64(lc)
		used["limits.memory"] += float64(lm)
	}
	return used
}

func livePods(pods []*Object) []*Object {
	var out []*Object
	for _, p := range pods {
		if p.Deleting == 0 && p.Pod != nil && p.Pod.Stage != "done" {
			out = append(out, p)
		}
	}
	return out
}

func (c *Cluster) available(p *Object, minReady float64, w *World) bool {
	if p.Pod == nil || !p.Pod.Ready || p.Deleting > 0 {
		return false
	}
	readySince := asFloat(p.Status["readySince"])
	return w.Clock-readySince >= minReady
}

func asFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	}
	f, _ := strconv.ParseFloat(asString(v), 64)
	return f
}

// ---- Deployments

func resolveIntOrPercent(v any, total int, roundUp bool, fallback string) int {
	text := asString(v)
	if text == "" {
		text = fallback
	}
	if strings.HasSuffix(text, "%") {
		pct, _ := strconv.ParseFloat(strings.TrimSuffix(text, "%"), 64)
		x := pct * float64(total) / 100
		if roundUp {
			return int(math.Ceil(x))
		}
		return int(math.Floor(x))
	}
	n, _ := strconv.Atoi(text)
	return n
}

func revisionOf(o *Object) int { return asInt(o.Annotations["deployment.kubernetes.io/revision"], 0) }

func (c *Cluster) reconcileDeployment(w *World, d *Object) {
	template := asMap(d.Spec["template"])
	hash := templateHashOf(d)
	replicas := asInt(d.Spec["replicas"], 1)
	var newRS *Object
	var old []*Object
	maxRev := 0
	for _, rs := range c.owned(d, "ReplicaSet") {
		if rs.Deleting > 0 {
			continue
		}
		maxRev = max(maxRev, revisionOf(rs))
		if rs.Labels["pod-template-hash"] == hash {
			newRS = rs
		} else {
			old = append(old, rs)
		}
	}
	paused := d.Spec["paused"] == true
	if newRS == nil {
		if paused {
			return
		}
		labels := stringMap(dig(template, "metadata", "labels"))
		labels["pod-template-hash"] = hash
		tmpl := asMap(deepCopy(template))
		tmeta := asMap(tmpl["metadata"])
		if tmeta == nil {
			tmeta = map[string]any{}
			tmpl["metadata"] = tmeta
		}
		tmeta["labels"] = toAnyMap(labels)
		start := 0
		if len(old) == 0 {
			start = replicas
		}
		if dig(d.Spec, "strategy", "type") == "Recreate" {
			start = 0
		}
		sel := asMap(deepCopy(d.Spec["selector"]))
		ml := asMap(sel["matchLabels"])
		if ml == nil {
			ml = map[string]any{}
			sel["matchLabels"] = ml
		}
		ml["pod-template-hash"] = hash
		ann := map[string]string{"deployment.kubernetes.io/revision": strconv.Itoa(maxRev + 1), "deployment.kubernetes.io/desired-replicas": strconv.Itoa(replicas)}
		if cause := d.Annotations["kubernetes.io/change-cause"]; cause != "" {
			ann["kubernetes.io/change-cause"] = cause
		}
		newRS = &Object{Kind: "ReplicaSet", Name: d.Name + "-" + hash, NS: d.NS, Labels: labels, Annotations: ann, Owner: "Deployment/" + d.Name,
			Spec: map[string]any{"replicas": float64(start), "selector": sel, "template": tmpl}}
		if c.add(w, newRS) != nil {
			return
		}
		if start > 0 {
			c.event(w, "Deployment", d.Name, d.NS, "Normal", "ScalingReplicaSet", fmt.Sprintf("Scaled up replica set %s from 0 to %d", newRS.Name, start), "deployment-controller")
		}
		d.Status["progressAt"] = w.Clock
	} else if revisionOf(newRS) < maxRev && !paused {
		// A rollback: the old template becomes the newest revision.
		newRS.Annotations["deployment.kubernetes.io/revision"] = strconv.Itoa(maxRev + 1)
		if cause := d.Annotations["kubernetes.io/change-cause"]; cause != "" {
			newRS.Annotations["kubernetes.io/change-cause"] = cause
		}
		d.Status["progressAt"] = w.Clock
	}
	if cause := d.Annotations["kubernetes.io/change-cause"]; cause != "" && newRS.Annotations["kubernetes.io/change-cause"] != cause {
		newRS.Annotations["kubernetes.io/change-cause"] = cause
	}
	if paused {
		return
	}
	minReady := float64(asInt(d.Spec["minReadySeconds"], 0))
	setReplicas := func(rs *Object, n int) {
		from := asInt(rs.Spec["replicas"], 0)
		if from == n {
			return
		}
		rs.Spec["replicas"] = float64(n)
		rs.Annotations["deployment.kubernetes.io/desired-replicas"] = strconv.Itoa(replicas)
		verb := "up"
		if n < from {
			verb = "down"
		}
		c.event(w, "Deployment", d.Name, d.NS, "Normal", "ScalingReplicaSet", fmt.Sprintf("Scaled %s replica set %s from %d to %d", verb, rs.Name, from, n), "deployment-controller")
		d.Status["progressAt"] = w.Clock
	}
	if dig(d.Spec, "strategy", "type") == "Recreate" {
		running := 0
		for _, rs := range old {
			setReplicas(rs, 0)
			running += len(c.owned(rs, "Pod"))
		}
		if running == 0 {
			setReplicas(newRS, replicas)
		}
	} else {
		ru := asMap(dig(d.Spec, "strategy", "rollingUpdate"))
		surge := resolveIntOrPercent(ru["maxSurge"], replicas, true, "25%")
		unavail := resolveIntOrPercent(ru["maxUnavailable"], replicas, false, "25%")
		if surge == 0 && unavail == 0 {
			unavail = 1
		}
		total := asInt(newRS.Spec["replicas"], 0)
		for _, rs := range old {
			total += asInt(rs.Spec["replicas"], 0)
		}
		cur := asInt(newRS.Spec["replicas"], 0)
		if cur > replicas {
			setReplicas(newRS, replicas)
		} else if cur < replicas {
			if room := replicas + surge - total; room > 0 {
				setReplicas(newRS, min(replicas, cur+room))
			}
		}
		availableAll := 0
		for _, rs := range append([]*Object{newRS}, old...) {
			for _, p := range c.owned(rs, "Pod") {
				if c.available(p, minReady, w) {
					availableAll++
				}
			}
		}
		canRemove := availableAll - (replicas - unavail)
		sort.SliceStable(old, func(i, j int) bool { return revisionOf(old[i]) < revisionOf(old[j]) })
		for _, rs := range old {
			n := asInt(rs.Spec["replicas"], 0)
			if n == 0 {
				continue
			}
			healthy := 0
			for _, p := range c.owned(rs, "Pod") {
				if c.available(p, minReady, w) {
					healthy++
				}
			}
			unhealthy := max(0, n-healthy)
			cut := unhealthy
			if canRemove > 0 {
				extra := min(canRemove, n-unhealthy)
				cut += extra
				canRemove -= extra
			}
			if cut > 0 {
				setReplicas(rs, n-cut)
			}
		}
	}
	// Keep revisionHistoryLimit old, empty ReplicaSets.
	limit := asInt(d.Spec["revisionHistoryLimit"], 10)
	var empty []*Object
	for _, rs := range old {
		if asInt(rs.Spec["replicas"], 0) == 0 && len(c.owned(rs, "Pod")) == 0 {
			empty = append(empty, rs)
		}
	}
	sort.SliceStable(empty, func(i, j int) bool { return revisionOf(empty[i]) < revisionOf(empty[j]) })
	for len(empty) > limit {
		c.remove(empty[0])
		empty = empty[1:]
	}
	d.Status["newRS"] = newRS.Name
}

// ---- ReplicaSets

func (c *Cluster) reconcileReplicaSet(w *World, rs *Object) {
	want := asInt(rs.Spec["replicas"], 1)
	sel := selectorFrom(rs.Spec["selector"], false)
	ref := "ReplicaSet/" + rs.Name
	for _, p := range c.list("Pod", rs.NS) {
		switch {
		case p.Owner == ref && !matches(sel, p.Labels):
			p.Owner = "" // released: the controller no longer counts it
		case p.Owner == "" && p.Deleting == 0 && len(sel) > 0 && matches(sel, p.Labels) && p.Pod != nil && p.Pod.Stage != "done":
			p.Owner = ref // adopted
		}
	}
	pods := livePods(c.owned(rs, "Pod"))
	template := asMap(rs.Spec["template"])
	if len(pods) < want {
		for i := 0; i < min(want-len(pods), 100); i++ {
			p := c.newPod(w, rs, rs.Name+"-"+w.suffix(5), template, nil)
			if p == nil {
				c.event(w, "ReplicaSet", rs.Name, rs.NS, "Warning", "FailedCreate", "Error creating: the lab cluster holds at most 400 objects", "replicaset-controller")
				break
			}
			c.event(w, "ReplicaSet", rs.Name, rs.NS, "Normal", "SuccessfulCreate", "Created pod: "+p.Name, "replicaset-controller")
		}
	} else if len(pods) > want {
		sort.SliceStable(pods, func(i, j int) bool {
			a, b := pods[i].Pod, pods[j].Pod
			if (a.Node == "") != (b.Node == "") {
				return a.Node == ""
			}
			if a.Ready != b.Ready {
				return !a.Ready
			}
			return pods[i].Created > pods[j].Created
		})
		for _, p := range pods[:len(pods)-want] {
			c.deletePod(w, p, 2)
			c.event(w, "ReplicaSet", rs.Name, rs.NS, "Normal", "SuccessfulDelete", "Deleted pod: "+p.Name, "replicaset-controller")
		}
	}
}

// ---- StatefulSets: ordinal names, one at a time, claims per replica

func (c *Cluster) reconcileStatefulSet(w *World, s *Object) {
	want := asInt(s.Spec["replicas"], 1)
	template := asMap(s.Spec["template"])
	hash := templateHashOf(s)
	parallel := s.Spec["podManagementPolicy"] == "Parallel"
	pods := map[int]*Object{}
	for _, p := range c.owned(s, "Pod") {
		if i := strings.LastIndex(p.Name, "-"); i > 0 {
			if n, err := strconv.Atoi(p.Name[i+1:]); err == nil {
				pods[n] = p
			}
		}
	}
	for i := 0; i < want; i++ {
		p := pods[i]
		if p == nil {
			for _, vct := range asList(s.Spec["volumeClaimTemplates"]) {
				claim := asString(dig(vct, "metadata", "name")) + "-" + s.Name + "-" + strconv.Itoa(i)
				if c.find("PersistentVolumeClaim", s.NS, claim) == nil {
					pvc := &Object{Kind: "PersistentVolumeClaim", Name: claim, NS: s.NS, Labels: stringMap(dig(template, "metadata", "labels")), Spec: asMap(deepCopy(asMap(vct)["spec"])), Owner: ""}
					_ = c.add(w, pvc)
				}
			}
			np := c.newPod(w, s, s.Name+"-"+strconv.Itoa(i), template, map[string]string{"controller-revision-hash": s.Name + "-" + hash, "statefulset.kubernetes.io/pod-name": s.Name + "-" + strconv.Itoa(i)})
			if np != nil {
				// each replica mounts its own claim from the templates
				vols := asList(np.Spec["volumes"])
				for _, vct := range asList(s.Spec["volumeClaimTemplates"]) {
					name := asString(dig(vct, "metadata", "name"))
					vols = append(vols, map[string]any{"name": name, "persistentVolumeClaim": map[string]any{"claimName": name + "-" + s.Name + "-" + strconv.Itoa(i)}})
				}
				if len(vols) > 0 {
					np.Spec["volumes"] = vols
				}
				np.Spec["hostname"] = np.Name
				if sn := asString(s.Spec["serviceName"]); sn != "" {
					np.Spec["subdomain"] = sn
				}
				c.event(w, "StatefulSet", s.Name, s.NS, "Normal", "SuccessfulCreate", "create Pod "+np.Name+" in StatefulSet "+s.Name+" successful", "statefulset-controller")
			}
			if !parallel {
				return
			}
			continue
		}
		if !parallel && (p.Pod == nil || !p.Pod.Ready || p.Deleting > 0) {
			return
		}
	}
	// scale down from the highest ordinal
	for n, p := range pods {
		if n >= want && p.Deleting == 0 {
			high := true
			for m, q := range pods {
				if m > n && q.Deleting == 0 {
					high = false
				}
			}
			if high || parallel {
				c.deletePod(w, p, 2)
				c.event(w, "StatefulSet", s.Name, s.NS, "Normal", "SuccessfulDelete", "delete Pod "+p.Name+" in StatefulSet "+s.Name+" successful", "statefulset-controller")
				if !parallel {
					return
				}
			}
		}
	}
	// rolling update from the highest ordinal down
	if dig(s.Spec, "updateStrategy", "type") == "OnDelete" {
		return
	}
	for i := want - 1; i >= 0; i-- {
		p := pods[i]
		if p == nil || p.Deleting > 0 {
			return
		}
		if p.Labels["controller-revision-hash"] != s.Name+"-"+hash {
			c.deletePod(w, p, 2)
			return
		}
		if !p.Pod.Ready {
			return
		}
	}
}

// ---- DaemonSets: one pod per eligible node

func (c *Cluster) reconcileDaemonSet(w *World, ds *Object) {
	template := asMap(ds.Spec["template"])
	spec := asMap(template["spec"])
	hash := templateHashOf(ds)
	have := map[string]*Object{}
	for _, p := range c.owned(ds, "Pod") {
		if p.Deleting == 0 {
			have[asString(p.Spec["nodeName"])] = p
		}
	}
	for _, n := range c.Nodes {
		ok := nodeMatches(n, spec) && tolerates(spec, n.Taints, true)
		p := have[n.Name]
		switch {
		case ok && p == nil:
			np := c.newPod(w, ds, ds.Name+"-"+w.suffix(5), template, map[string]string{"controller-revision-hash": hash})
			if np != nil {
				np.Spec["nodeName"] = n.Name
				c.event(w, "DaemonSet", ds.Name, ds.NS, "Normal", "SuccessfulCreate", "Created pod: "+np.Name, "daemonset-controller")
			}
		case !ok && p != nil:
			c.deletePod(w, p, 2)
		case ok && p != nil && p.Labels["controller-revision-hash"] != hash && dig(ds.Spec, "updateStrategy", "type") != "OnDelete":
			c.deletePod(w, p, 2)
		}
	}
}

func nodeMatches(n *Node, spec map[string]any) bool {
	for k, v := range stringMap(spec["nodeSelector"]) {
		if n.Labels[k] != v {
			return false
		}
	}
	return true
}

func tolerates(spec map[string]any, taints []Taint, daemon bool) bool {
	for _, t := range taints {
		if t.Effect == "PreferNoSchedule" {
			continue
		}
		ok := false
		for _, tol := range asList(spec["tolerations"]) {
			m := asMap(tol)
			key, op, effect := asString(m["key"]), asString(m["operator"]), asString(m["effect"])
			if effect != "" && effect != t.Effect {
				continue
			}
			if (key == "" && op == "Exists") || (key == t.Key && (op == "Exists" || asString(m["value"]) == t.Value)) {
				ok = true
				break
			}
		}
		if daemon && strings.HasPrefix(t.Key, "node.kubernetes.io/") {
			ok = true
		}
		if !ok {
			return false
		}
	}
	return true
}

// ---- Jobs and CronJobs

func (c *Cluster) reconcileJob(w *World, j *Object) {
	if j.Status["done"] == true {
		return
	}
	completions := asInt(j.Spec["completions"], 1)
	parallelism := asInt(j.Spec["parallelism"], 1)
	backoff := asInt(j.Spec["backoffLimit"], 6)
	succeeded, failed, active := 0, 0, 0
	for _, p := range c.owned(j, "Pod") {
		switch {
		case p.Pod.Stage == "done" && p.Pod.LastExit == 0:
			succeeded++
		case p.Pod.Stage == "done":
			failed++
		case p.Deleting == 0:
			active++
		}
		failed += p.Pod.Restarts
	}
	j.Status["succeeded"], j.Status["failed"], j.Status["active"] = float64(succeeded), float64(failed), float64(active)
	if j.Status["startTime"] == nil {
		j.Status["startTime"] = w.Clock
	}
	if succeeded >= completions {
		j.Status["done"] = true
		j.Status["completionTime"] = w.Clock
		j.Status["condition"] = "Complete"
		c.event(w, "Job", j.Name, j.NS, "Normal", "Completed", "Job completed", "job-controller")
		return
	}
	if failed > backoff {
		j.Status["done"] = true
		j.Status["condition"] = "Failed"
		for _, p := range c.owned(j, "Pod") {
			if p.Pod.Stage != "done" {
				c.deletePod(w, p, 0)
			}
		}
		c.event(w, "Job", j.Name, j.NS, "Warning", "BackoffLimitExceeded", "Job has reached the specified backoff limit", "job-controller")
		return
	}
	if dl := asInt(j.Spec["activeDeadlineSeconds"], 0); dl > 0 && w.Clock-asFloat(j.Status["startTime"]) > float64(dl) {
		j.Status["done"] = true
		j.Status["condition"] = "Failed"
		c.event(w, "Job", j.Name, j.NS, "Warning", "DeadlineExceeded", "Job was active longer than specified deadline", "job-controller")
		return
	}
	if failed > 0 {
		var lastFail float64
		for _, p := range c.owned(j, "Pod") {
			if p.Pod.Stage == "done" && p.Pod.LastExit != 0 {
				lastFail = math.Max(lastFail, asFloat(p.Status["exitAt"]))
			}
		}
		if w.Clock-lastFail < math.Min(10*math.Pow(2, float64(failed-1)), 360) {
			return
		}
	}
	for active < parallelism && succeeded+active < completions {
		p := c.newPod(w, j, j.Name+"-"+w.suffix(5), asMap(j.Spec["template"]), map[string]string{"job-name": j.Name, "batch.kubernetes.io/job-name": j.Name})
		if p == nil {
			return
		}
		c.event(w, "Job", j.Name, j.NS, "Normal", "SuccessfulCreate", "Created pod: "+p.Name, "job-controller")
		active++
	}
}

// cronMatches understands the five fields with *, */N, N, N-M and lists,
// plus @hourly, @daily and @every Ns. Virtual minute 0 is cluster creation.
func cronMatches(schedule string, minute int) bool {
	switch schedule {
	case "@hourly":
		schedule = "0 * * * *"
	case "@daily", "@midnight":
		schedule = "0 0 * * *"
	}
	if strings.HasPrefix(schedule, "@every ") {
		d, err := parseDuration(strings.TrimPrefix(schedule, "@every "))
		every := int(math.Max(1, math.Round(d/60)))
		return err == nil && minute%every == 0
	}
	fields := strings.Fields(schedule)
	if len(fields) != 5 {
		return false
	}
	values := []int{minute % 60, (minute / 60) % 24, (minute/1440)%28 + 1, 11, ((minute / 1440) + 0) % 7}
	for i, f := range fields {
		if !cronField(f, values[i]) {
			return false
		}
	}
	return true
}

func cronField(f string, v int) bool {
	for _, part := range strings.Split(f, ",") {
		step := 1
		if i := strings.Index(part, "/"); i >= 0 {
			step, _ = strconv.Atoi(part[i+1:])
			part = part[:i]
			if step <= 0 {
				return false
			}
		}
		lo, hi := 0, 59
		switch {
		case part == "*":
		case strings.Contains(part, "-"):
			r := strings.SplitN(part, "-", 2)
			lo, _ = strconv.Atoi(r[0])
			hi, _ = strconv.Atoi(r[1])
		default:
			n, err := strconv.Atoi(part)
			if err != nil {
				return false
			}
			lo, hi = n, n
			if step > 1 {
				hi = 59
			}
		}
		if v >= lo && v <= hi && (v-lo)%step == 0 {
			return true
		}
	}
	return false
}

func validCron(schedule string) bool {
	if strings.HasPrefix(schedule, "@") {
		return contains([]string{"@hourly", "@daily", "@midnight"}, schedule) || strings.HasPrefix(schedule, "@every ")
	}
	return len(strings.Fields(schedule)) == 5
}

func (c *Cluster) reconcileCronJob(w *World, cj *Object) {
	if cj.Spec["suspend"] == true || cj.Deleting > 0 {
		return
	}
	minute := int((w.Clock - c.Created) / 60)
	if cj.Status["lastMinute"] == nil {
		cj.Status["lastMinute"] = float64(int((cj.Created - c.Created) / 60))
	}
	last := asInt(cj.Status["lastMinute"], -1)
	if minute <= last || !cronMatches(asString(cj.Spec["schedule"]), minute) {
		return
	}
	cj.Status["lastMinute"] = float64(minute)
	if cj.Spec["concurrencyPolicy"] == "Forbid" {
		for _, j := range c.owned(cj, "Job") {
			if j.Status["done"] != true {
				return
			}
		}
	}
	c.createJobFrom(w, cj, fmt.Sprintf("%s-%d", cj.Name, (c.Epoch/60)+int64(minute)))
	cj.Status["lastScheduleTime"] = w.Clock
	// history limits
	keepOK, keepFailed := asInt(cj.Spec["successfulJobsHistoryLimit"], 3), asInt(cj.Spec["failedJobsHistoryLimit"], 1)
	var ok, bad []*Object
	for _, j := range c.owned(cj, "Job") {
		if j.Status["condition"] == "Complete" {
			ok = append(ok, j)
		} else if j.Status["condition"] == "Failed" {
			bad = append(bad, j)
		}
	}
	for len(ok) > keepOK {
		c.deleteObject(w, ok[0])
		ok = ok[1:]
	}
	for len(bad) > keepFailed {
		c.deleteObject(w, bad[0])
		bad = bad[1:]
	}
}

func (c *Cluster) createJobFrom(w *World, cj *Object, name string) *Object {
	spec := asMap(deepCopy(dig(cj.Spec, "jobTemplate", "spec")))
	if spec == nil {
		spec = map[string]any{}
	}
	j := &Object{Kind: "Job", Name: name, NS: cj.NS, Labels: stringMap(dig(cj.Spec, "jobTemplate", "metadata", "labels")), Spec: spec, Status: map[string]any{}}
	if cj.Kind == "CronJob" {
		j.Owner = "CronJob/" + cj.Name
	}
	if c.add(w, j) != nil {
		return nil
	}
	c.event(w, "CronJob", cj.Name, cj.NS, "Normal", "SuccessfulCreate", "Created job "+name, "cronjob-controller")
	return j
}

// ---- storage

func (c *Cluster) bindClaims(w *World) {
	for _, pvc := range c.list("PersistentVolumeClaim", "") {
		if pvc.Status["phase"] == "Bound" || pvc.Deleting > 0 {
			continue
		}
		class, set := pvc.Spec["storageClassName"].(string)
		if !set {
			class = "standard"
			pvc.Spec["storageClassName"] = class
		}
		if pv := c.matchingVolume(pvc, class); pv != nil {
			pv.Spec["claimRef"] = map[string]any{"kind": "PersistentVolumeClaim", "name": pvc.Name, "namespace": pvc.NS, "uid": pvc.UID}
			pv.Status["phase"] = "Bound"
			pvc.Spec["volumeName"] = pv.Name
			pvc.Status["phase"] = "Bound"
			pvc.Status["capacity"] = asString(dig(pv.Spec, "capacity", "storage"))
			continue
		}
		if class == "" || pvc.Spec["volumeName"] != nil || pvc.Spec["selector"] != nil {
			// no dynamic provisioning for these: wait for a matching volume
			pvc.Status["phase"] = "Pending"
			c.event(w, "PersistentVolumeClaim", pvc.Name, pvc.NS, "Normal", "FailedBinding", "no persistent volumes available for this claim and no storage class is set", "persistentvolume-controller")
			continue
		}
		sc := c.find("StorageClass", "", class)
		if sc == nil {
			pvc.Status["phase"] = "Pending"
			c.event(w, "PersistentVolumeClaim", pvc.Name, pvc.NS, "Warning", "ProvisioningFailed", "storageclass.storage.k8s.io \""+class+"\" not found", "persistentvolume-controller")
			continue
		}
		if asString(sc.Extra["volumeBindingMode"]) == "WaitForFirstConsumer" {
			used := false
			for _, p := range c.list("Pod", pvc.NS) {
				for _, v := range asList(p.Spec["volumes"]) {
					if asString(dig(v, "persistentVolumeClaim", "claimName")) == pvc.Name && p.Deleting == 0 {
						used = true
					}
				}
			}
			if !used {
				pvc.Status["phase"] = "Pending"
				c.event(w, "PersistentVolumeClaim", pvc.Name, pvc.NS, "Normal", "WaitForFirstConsumer", "waiting for first consumer to be created before binding", "persistentvolume-controller")
				continue
			}
		}
		size := asString(dig(pvc.Spec, "resources", "requests", "storage"))
		if size == "" {
			size = "1Gi"
		}
		pvName := "pvc-" + pvc.UID
		policy := firstNonEmpty(asString(sc.Extra["reclaimPolicy"]), "Delete")
		pv := &Object{Kind: "PersistentVolume", Name: pvName, Spec: map[string]any{"capacity": map[string]any{"storage": size}, "accessModes": deepCopy(pvc.Spec["accessModes"]),
			"claimRef": map[string]any{"name": pvc.Name, "namespace": pvc.NS}, "storageClassName": class, "persistentVolumeReclaimPolicy": policy,
			"hostPath": map[string]any{"path": "/var/local-path-provisioner/" + pvName + "_" + pvc.NS + "_" + pvc.Name}}, Status: map[string]any{"phase": "Bound"}}
		if c.add(w, pv) == nil {
			pvc.Spec["volumeName"] = pvName
			pvc.Status["phase"] = "Bound"
			pvc.Status["capacity"] = size
			c.event(w, "PersistentVolumeClaim", pvc.Name, pvc.NS, "Normal", "ProvisioningSucceeded", "Successfully provisioned volume "+pvName, "rancher.io/local-path")
		}
	}
	// volumes of deleted claims: Delete removes them, Retain keeps them Released
	for _, pv := range c.list("PersistentVolume", "") {
		ref := asMap(pv.Spec["claimRef"])
		if ref == nil || c.find("PersistentVolumeClaim", asString(ref["namespace"]), asString(ref["name"])) != nil {
			continue
		}
		if pv.Status == nil {
			pv.Status = map[string]any{}
		}
		if asString(pv.Spec["persistentVolumeReclaimPolicy"]) == "Retain" {
			pv.Status["phase"] = "Released"
		} else {
			c.remove(pv)
		}
	}
}

// ---- scheduler

// matchingVolume finds the smallest Available PersistentVolume a claim may
// bind to: same storage class, the access modes it asks for, enough
// capacity, and the volume name or label selector it names.
func (c *Cluster) matchingVolume(pvc *Object, class string) *Object {
	want, _ := parseMemory(asString(dig(pvc.Spec, "resources", "requests", "storage")))
	var best *Object
	bestSize := 0
	for _, pv := range c.list("PersistentVolume", "") {
		if pv.Spec["claimRef"] != nil || pv.Deleting > 0 || asString(pv.Status["phase"]) == "Released" {
			continue
		}
		if asString(pv.Spec["storageClassName"]) != class {
			continue
		}
		if name := asString(pvc.Spec["volumeName"]); name != "" && name != pv.Name {
			continue
		}
		if sel := selectorFrom(pvc.Spec["selector"], false); len(sel) > 0 && !matches(sel, pv.Labels) {
			continue
		}
		modes := stringsOf(asList(pv.Spec["accessModes"]))
		fits := true
		for _, m := range stringsOf(asList(pvc.Spec["accessModes"])) {
			fits = fits && contains(modes, m)
		}
		size, _ := parseMemory(asString(dig(pv.Spec, "capacity", "storage")))
		if !fits || size < want {
			continue
		}
		if best == nil || size < bestSize {
			best, bestSize = pv, size
		}
	}
	return best
}

func (c *Cluster) schedule(w *World) {
	for _, p := range c.list("Pod", "") {
		if p.Deleting > 0 || p.Pod == nil || p.Pod.Node != "" {
			continue
		}
		spec := p.Spec
		if blocked := c.claimProblem(p); blocked != "" {
			p.Pod.Reason = "Pending"
			c.event(w, "Pod", p.Name, p.NS, "Warning", "FailedScheduling", "0/"+strconv.Itoa(len(c.Nodes))+" nodes are available: "+blocked+". preemption: 0/"+strconv.Itoa(len(c.Nodes))+" nodes are available: "+strconv.Itoa(len(c.Nodes))+" Preemption is not helpful for scheduling.", "default-scheduler")
			continue
		}
		cpu, mem := podRequests(spec)
		reasons := map[string]int{}
		var best *Node
		bestScore := math.Inf(1)
		for _, n := range c.Nodes {
			if name := asString(spec["nodeName"]); name != "" && name != n.Name {
				continue
			}
			usedCPU, usedMem, count := c.nodeUsage(n.Name)
			switch {
			case !n.Ready:
				reasons["node(s) had untolerated taint {node.kubernetes.io/unreachable: }"]++
				continue
			case n.Unschedulable && asString(spec["nodeName"]) == "":
				reasons["node(s) were unschedulable"]++
				continue
			case !tolerates(spec, n.Taints, false) && asString(spec["nodeName"]) == "":
				t := n.Taints[0]
				reasons["node(s) had untolerated taint {"+t.Key+": "+t.Value+"}"]++
				continue
			case !nodeMatches(n, spec):
				reasons["node(s) didn't match Pod's node affinity/selector"]++
				continue
			case count >= c.Config.PodsPerNode:
				reasons["Too many pods"]++
				continue
			}
			short := false
			if usedCPU+cpu > n.CPU {
				reasons["Insufficient cpu"]++
				short = true
			}
			if usedMem+mem > n.Memory {
				reasons["Insufficient memory"]++
				short = true
			}
			if short {
				continue
			}
			score := float64(usedCPU+cpu)/float64(n.CPU) + float64(count)*0.01 + c.spreadPenalty(p, n)
			if score < bestScore {
				best, bestScore = n, score
			}
		}
		if best == nil {
			var parts []string
			for reason, n := range reasons {
				parts = append(parts, strconv.Itoa(n)+" "+reason)
			}
			sort.Strings(parts)
			p.Pod.Reason = "Pending"
			short := reasons["Insufficient cpu"] + reasons["Insufficient memory"]
			preempt := strconv.Itoa(len(c.Nodes)) + " Preemption is not helpful for scheduling."
			if short > 0 {
				preempt = ""
				if other := len(c.Nodes) - short; other > 0 {
					preempt = strconv.Itoa(other) + " Preemption is not helpful for scheduling, "
				}
				preempt += strconv.Itoa(short) + " No preemption victims found for incoming pod."
			}
			msg := "0/" + strconv.Itoa(len(c.Nodes)) + " nodes are available: " + strings.Join(parts, ", ") + ". preemption: 0/" + strconv.Itoa(len(c.Nodes)) + " nodes are available: " + preempt
			c.event(w, "Pod", p.Name, p.NS, "Warning", "FailedScheduling", msg, "default-scheduler")
			p.Status["scheduleMessage"] = msg
			continue
		}
		p.Pod.Node = best.Name
		p.Spec["nodeName"] = best.Name
		p.Pod.Scheduled = w.Clock
		c.NextIP++
		idx := 0
		for i, n := range c.Nodes {
			if n == best {
				idx = i
			}
		}
		p.Pod.IP = fmt.Sprintf("10.244.%d.%d", idx, 2+c.NextIP%250)
		if p.Spec["hostNetwork"] == true {
			p.Pod.IP = best.IP
		}
		delete(p.Status, "scheduleMessage")
		c.event(w, "Pod", p.Name, p.NS, "Normal", "Scheduled", "Successfully assigned "+p.NS+"/"+p.Name+" to "+best.Name, "default-scheduler")
		p.Pod.Stage, p.Pod.Reason = "pulling", "ContainerCreating"
		p.Pod.Next = w.Clock
	}
}

// spreadPenalty keeps replicas of one owner apart, as the default topology
// spreading does.
func (c *Cluster) spreadPenalty(p *Object, n *Node) float64 {
	if p.Owner == "" {
		return 0
	}
	same := 0
	for _, q := range c.list("Pod", p.NS) {
		if q.Owner == p.Owner && q.Pod != nil && q.Pod.Node == n.Name && q.Deleting == 0 {
			same++
		}
	}
	return float64(same) * 0.5
}

func (c *Cluster) nodeUsage(node string) (cpu, mem, count int) {
	for _, p := range c.Objects {
		if p.Kind != "Pod" || p.Pod == nil || p.Pod.Node != node || p.Pod.Stage == "done" {
			continue
		}
		pc, pm := podRequests(p.Spec)
		cpu += pc
		mem += pm
		count++
	}
	return
}

func (c *Cluster) claimProblem(p *Object) string {
	for _, v := range asList(p.Spec["volumes"]) {
		claim := asString(dig(v, "persistentVolumeClaim", "claimName"))
		if claim == "" {
			continue
		}
		pvc := c.find("PersistentVolumeClaim", p.NS, claim)
		if pvc == nil {
			return "persistentvolumeclaim \"" + claim + "\" not found"
		}
		if pvc.Status["phase"] != "Bound" {
			return "pod has unbound immediate PersistentVolumeClaims"
		}
	}
	return ""
}

// ---- kubelet

func (c *Cluster) behaviorOf(p *Object, ct map[string]any) behavior {
	env, _ := c.podEnv(p, ct)
	if p.Pod != nil && p.Pod.Env != nil && (p.Pod.Stage == "running" || p.Pod.Stage == "backoff") {
		if started, ok := p.Pod.Env[asString(ct["name"])]; ok {
			env = started
		}
	}
	var cmd []string
	for _, x := range asList(ct["command"]) {
		cmd = append(cmd, asString(x))
	}
	for _, x := range asList(ct["args"]) {
		cmd = append(cmd, asString(x))
	}
	limitMem := 0
	if l := asMap(dig(ct, "resources", "limits")); l != nil {
		limitMem, _ = parseMemory(l["memory"])
	}
	image := asString(ct["image"])
	if c.world != nil && c.world.Docker != nil && c.world.Docker.image(image) != nil {
		b := c.world.behaviorOfImage(image, cmd, env)
		if limitMem > 0 && b.Memory > limitMem && !b.Crash {
			b.Crash, b.CrashAfter, b.ExitCode, b.ExitReason = true, 2, 137, "OOMKilled"
		}
		return b
	}
	return lookupImage(image, cmd, env, limitMem)
}

// podEnv resolves a container's environment from its env and envFrom,
// reporting the first missing ConfigMap, Secret or key.
func (c *Cluster) podEnv(p *Object, ct map[string]any) (map[string]string, string) {
	env := map[string]string{"HOSTNAME": p.Name}
	problem := ""
	for _, ef := range asList(ct["envFrom"]) {
		m := asMap(ef)
		prefix := asString(m["prefix"])
		for _, ref := range []struct{ field, kind string }{{"configMapRef", "ConfigMap"}, {"secretRef", "Secret"}} {
			r := asMap(m[ref.field])
			if r == nil {
				continue
			}
			src := c.find(ref.kind, p.NS, asString(r["name"]))
			if src == nil {
				if r["optional"] != true && problem == "" {
					problem = strings.ToLower(ref.kind) + " \"" + asString(r["name"]) + "\" not found"
				}
				continue
			}
			for k, v := range src.Data {
				env[prefix+k] = decodeData(src, v)
			}
		}
	}
	for _, e := range asList(ct["env"]) {
		m := asMap(e)
		name := asString(m["name"])
		if v, ok := m["value"]; ok {
			env[name] = expandEnvRefs(asString(v), env)
			continue
		}
		from := asMap(m["valueFrom"])
		for _, ref := range []struct{ field, kind string }{{"configMapKeyRef", "ConfigMap"}, {"secretKeyRef", "Secret"}} {
			r := asMap(from[ref.field])
			if r == nil {
				continue
			}
			src := c.find(ref.kind, p.NS, asString(r["name"]))
			key := asString(r["key"])
			switch {
			case src == nil:
				if r["optional"] != true && problem == "" {
					problem = strings.ToLower(ref.kind) + " \"" + asString(r["name"]) + "\" not found"
				}
			case src.Data[key] == nil:
				if r["optional"] != true && problem == "" {
					problem = "couldn't find key " + key + " in " + ref.kind + " " + p.NS + "/" + src.Name
				}
			default:
				env[name] = decodeData(src, src.Data[key])
			}
		}
		if f := asMap(from["fieldRef"]); f != nil {
			switch asString(f["fieldPath"]) {
			case "metadata.name":
				env[name] = p.Name
			case "metadata.namespace":
				env[name] = p.NS
			case "status.podIP":
				if p.Pod != nil {
					env[name] = p.Pod.IP
				}
			case "spec.nodeName":
				if p.Pod != nil {
					env[name] = p.Pod.Node
				}
			}
		}
	}
	return env, problem
}

func expandEnvRefs(v string, env map[string]string) string {
	for k, val := range env {
		v = strings.ReplaceAll(v, "$("+k+")", val)
	}
	return v
}

func decodeData(src *Object, v any) string {
	text := asString(v)
	if src.Kind == "Secret" {
		if b, err := decodeBase64(text); err == nil {
			return b
		}
	}
	return text
}

func (c *Cluster) mountProblem(p *Object) string {
	for _, v := range asList(p.Spec["volumes"]) {
		m := asMap(v)
		if r := asMap(m["configMap"]); r != nil && r["optional"] != true && c.find("ConfigMap", p.NS, asString(r["name"])) == nil {
			return "MountVolume.SetUp failed for volume \"" + asString(m["name"]) + "\" : configmap \"" + asString(r["name"]) + "\" not found"
		}
		if r := asMap(m["secret"]); r != nil && r["optional"] != true && c.find("Secret", p.NS, asString(r["secretName"])) == nil {
			return "MountVolume.SetUp failed for volume \"" + asString(m["name"]) + "\" : secret \"" + asString(r["secretName"]) + "\" not found"
		}
	}
	return ""
}

// backoffDelay is the kubelet's crash backoff: 10s, 20s, 40s ... 5m.
func backoffDelay(restarts int) float64 {
	if restarts <= 0 {
		return 0
	}
	return math.Min(10*math.Pow(2, float64(restarts-1)), 300)
}

func (c *Cluster) kubelet(w *World, dt float64) {
	for _, p := range c.list("Pod", "") {
		r := p.Pod
		if r == nil || p.Deleting > 0 || r.Node == "" {
			continue
		}
		if p.Status == nil {
			p.Status = map[string]any{}
		}
		node := c.node(r.Node)
		if node == nil {
			c.deletePod(w, p, 0)
			continue
		}
		if !node.Ready {
			r.Ready = false
			continue
		}
		cts := containersOf(p.Spec)
		if len(cts) == 0 {
			continue
		}
		switch r.Stage {
		case "pulling", "pullbackoff":
			if w.Clock < r.Next {
				continue
			}
			pullTime := 0.0
			failed := ""
			images := []string{}
			for _, ct := range append(c.initContainers(p), cts...) {
				img := asString(ct["image"])
				policy := asString(ct["imagePullPolicy"])
				if policy == "" {
					policy = "IfNotPresent"
					if tag := parseImage(img).Tag; tag == "latest" {
						policy = "Always"
					}
				}
				onNode := contains(node.Images, img)
				inRegistry := c.behaviorOf(p, ct).PullError == "" && !(c.world != nil && c.world.Docker != nil && c.world.Docker.image(img) != nil && !contains(c.world.Docker.Registry, normalizeRef(img)))
				if c.world != nil && c.world.Docker != nil && contains(c.world.Docker.Registry, normalizeRef(img)) {
					inRegistry = true
				}
				switch {
				case policy == "Never" && !onNode:
					failed = img + "|ErrImageNeverPull: Container image \"" + img + "\" is not present with pull policy of Never"
				case policy != "Always" && onNode:
					continue
				case !inRegistry:
					why := c.behaviorOf(p, ct).PullError
					if why == "" {
						why = "failed to pull and unpack image \"docker.io/" + img + "\": pull access denied, repository does not exist or may require authorization (lab: the image exists only in your local docker; kind load docker-image " + img + ", or docker push it to a registry)"
					}
					failed = img + "|" + why
				default:
					pullTime = math.Max(pullTime, c.Config.PullSeconds)
					images = append(images, img)
					continue
				}
				if failed != "" {
					break
				}
			}
			if failed != "" {
				parts := strings.SplitN(failed, "|", 2)
				tries := asInt(p.Status["pullTries"], 0) + 1
				p.Status["pullTries"] = float64(tries)
				c.event(w, "Pod", p.Name, p.NS, "Normal", "Pulling", "Pulling image \""+parts[0]+"\"", "kubelet")
				c.event(w, "Pod", p.Name, p.NS, "Warning", "Failed", "Failed to pull image \""+parts[0]+"\": "+parts[1], "kubelet")
				c.event(w, "Pod", p.Name, p.NS, "Warning", "Failed", "Error: ErrImagePull", "kubelet")
				if strings.Contains(parts[1], "ErrImageNeverPull") {
					r.Reason = "ErrImageNeverPull"
				} else if r.Stage == "pulling" && tries == 1 {
					r.Reason = "ErrImagePull"
				} else {
					r.Reason = "ImagePullBackOff"
					c.event(w, "Pod", p.Name, p.NS, "Normal", "BackOff", "Back-off pulling image \""+parts[0]+"\"", "kubelet")
				}
				r.Stage = "pullbackoff"
				r.Next = w.Clock + math.Min(10*math.Pow(2, float64(tries-1)), 300)
				if tries == 1 {
					r.Next = w.Clock + 2
				}
				continue
			}
			for _, img := range images {
				node.Images = append(node.Images, img)
				c.event(w, "Pod", p.Name, p.NS, "Normal", "Pulling", "Pulling image \""+img+"\"", "kubelet")
				c.event(w, "Pod", p.Name, p.NS, "Normal", "Pulled", fmt.Sprintf("Successfully pulled image \"%s\" in %.1fs", img, pullTime), "kubelet")
			}
			if len(images) == 0 {
				c.event(w, "Pod", p.Name, p.NS, "Normal", "Pulled", "Container image \""+asString(cts[0]["image"])+"\" already present on machine", "kubelet")
			}
			delete(p.Status, "pullTries")
			r.Stage, r.Reason, r.Next = "creating", "ContainerCreating", w.Clock+pullTime+c.Config.StartSeconds
		case "creating":
			if problem := c.mountProblem(p); problem != "" {
				r.Reason = "ContainerCreating"
				c.event(w, "Pod", p.Name, p.NS, "Warning", "FailedMount", problem, "kubelet")
				continue
			}
			if w.Clock < r.Next {
				continue
			}
			if problem := c.configProblem(p); problem != "" {
				r.Reason = "CreateContainerConfigError"
				c.event(w, "Pod", p.Name, p.NS, "Warning", "Failed", "Error: "+problem, "kubelet")
				r.Next = w.Clock + 5
				continue
			}
			if len(c.initContainers(p)) > r.InitDone {
				r.Stage, r.Started = "init", w.Clock
				r.Reason = fmt.Sprintf("Init:%d/%d", r.InitDone, len(c.initContainers(p)))
				continue
			}
			c.startContainers(w, p)
		case "init":
			inits := c.initContainers(p)
			if r.InitDone >= len(inits) {
				r.Stage, r.Next = "creating", w.Clock
				continue
			}
			ct := inits[r.InitDone]
			b := c.behaviorOf(p, ct)
			if waitFor := waitTarget(ct); waitFor != "" {
				if c.resolveHost(waitFor, p.NS) == nil {
					r.Reason = fmt.Sprintf("Init:%d/%d", r.InitDone, len(inits))
					continue
				}
				b.Duration, b.Crash = 1, false
			}
			if b.Crash && w.Clock-r.Started >= b.CrashAfter {
				r.Restarts++
				r.LastExit, r.LastReason, r.LastLog = b.ExitCode, "Error", b.CrashLog
				r.Reason = "Init:CrashLoopBackOff"
				r.Started = w.Clock + backoffDelay(r.Restarts+1)
				c.event(w, "Pod", p.Name, p.NS, "Warning", "BackOff", "Back-off restarting failed container "+asString(ct["name"])+" in pod "+p.Name+"_"+p.NS+"("+p.UID+")", "kubelet")
				continue
			}
			if !b.Crash && w.Clock-r.Started >= math.Max(b.Duration, 0.5) {
				r.InitDone++
				r.Started = w.Clock
				r.Reason = fmt.Sprintf("Init:%d/%d", r.InitDone, len(inits))
				if r.InitDone >= len(inits) {
					r.Stage, r.Next = "creating", w.Clock
				}
			}
		case "running":
			c.runContainers(w, p, node)
		case "backoff":
			r.Ready = false
			if w.Clock-asFloat(p.Status["exitAt"]) >= 2 {
				r.Reason = "CrashLoopBackOff"
			}
			if w.Clock >= r.Next {
				c.startContainers(w, p)
			}
		}
	}
}

func (c *Cluster) initContainers(p *Object) []map[string]any {
	var out []map[string]any
	for _, x := range asList(p.Spec["initContainers"]) {
		if m := asMap(x); m != nil {
			out = append(out, m)
		}
	}
	return out
}

// waitTarget finds the host an init container waits for: until nslookup db.
func waitTarget(ct map[string]any) string {
	var parts []string
	for _, x := range append(asList(ct["command"]), asList(ct["args"])...) {
		parts = append(parts, asString(x))
	}
	cmd := strings.Join(parts, " ")
	if !strings.Contains(cmd, "until") {
		return ""
	}
	for _, tool := range []string{"nslookup ", "nc -z ", "getent hosts ", "wget -q --spider http://", "curl -s http://"} {
		if i := strings.Index(cmd, tool); i >= 0 {
			rest := strings.Fields(cmd[i+len(tool):])
			if len(rest) > 0 {
				return strings.Trim(strings.SplitN(strings.TrimSuffix(rest[0], ";"), ":", 2)[0], "\"'/")
			}
		}
	}
	return ""
}

func (c *Cluster) configProblem(p *Object) string {
	for _, ct := range containersOf(p.Spec) {
		if _, problem := c.podEnv(p, ct); problem != "" {
			return problem
		}
	}
	return ""
}

func (c *Cluster) startContainers(w *World, p *Object) {
	r := p.Pod
	r.Env = nil
	r.Env = map[string]map[string]string{}
	for _, ct := range containersOf(p.Spec) {
		env, _ := c.podEnv(p, ct)
		r.Env[asString(ct["name"])] = env
	}
	r.Stage, r.Reason, r.Started = "running", "Running", w.Clock
	r.Ready = false
	r.Log = nil
	for _, ct := range containersOf(p.Spec) {
		b := c.behaviorOf(p, ct)
		r.Log = append(r.Log, b.StartLog...)
		if r.Restarts == 0 {
			c.event(w, "Pod", p.Name, p.NS, "Normal", "Created", "Created container: "+asString(ct["name"]), "kubelet")
			c.event(w, "Pod", p.Name, p.NS, "Normal", "Started", "Started container "+asString(ct["name"]), "kubelet")
		}
	}
	if len(r.Log) > 40 {
		r.Log = r.Log[len(r.Log)-40:]
	}
}

func probeOf(ct map[string]any, kind string) map[string]any { return asMap(ct[kind]) }

// probePasses runs a probe against the behaviour: the right port and path.
func probePasses(ct map[string]any, probe map[string]any, b behavior) (bool, string) {
	if g := asMap(probe["httpGet"]); g != nil {
		port := resolvePort(ct, g["port"])
		path := asString(g["path"])
		if path == "" {
			path = "/"
		}
		if !contains(intsToStrings(b.Ports), strconv.Itoa(port)) {
			return false, fmt.Sprintf("Get \"http://10.244.0.0:%d%s\": dial tcp 10.244.0.0:%d: connect: connection refused", port, path, port)
		}
		if !b.serves(port, path) {
			return false, "HTTP probe failed with statuscode: 404"
		}
		return true, ""
	}
	if t := asMap(probe["tcpSocket"]); t != nil {
		port := resolvePort(ct, t["port"])
		if !contains(intsToStrings(b.Ports), strconv.Itoa(port)) {
			return false, fmt.Sprintf("dial tcp 10.244.0.0:%d: connect: connection refused", port)
		}
		return true, ""
	}
	return true, ""
}

func resolvePort(ct map[string]any, v any) int {
	if n := asInt(v, -1); n >= 0 {
		return n
	}
	name := asString(v)
	for _, p := range asList(ct["ports"]) {
		if asString(asMap(p)["name"]) == name {
			return asInt(asMap(p)["containerPort"], 0)
		}
	}
	return 0
}

func (c *Cluster) runContainers(w *World, p *Object, node *Node) {
	r := p.Pod
	up := w.Clock - r.Started
	allReady := true
	policy := asString(p.Spec["restartPolicy"])
	for _, ct := range containersOf(p.Spec) {
		b := c.behaviorOf(p, ct)
		_, limitMem := podLimits(map[string]any{"containers": []any{ct}})
		memory := float64(b.Memory) + b.Grow*up
		if limitMem > 0 && memory > float64(limitMem) {
			c.exitContainers(w, p, 137, "OOMKilled", b.StartLog)
			return
		}
		if b.Crash && up >= b.CrashAfter {
			reason := b.ExitReason
			if reason == "" {
				reason = "Error"
			}
			c.exitContainers(w, p, b.ExitCode, reason, b.CrashLog)
			return
		}
		if b.Completes && up >= b.Duration {
			c.exitContainers(w, p, 0, "Completed", append(b.StartLog, b.CrashLog...))
			return
		}
		started := true
		if sp := probeOf(ct, "startupProbe"); sp != nil {
			ok, why := probePasses(ct, sp, b)
			if up < b.Start {
				ok, why = false, fmt.Sprintf("Get \"http://%s:%d%s\": dial tcp %s:%d: connect: connection refused", r.IP, resolvePort(ct, dig(sp, "httpGet", "port")), firstNonEmpty(asString(dig(sp, "httpGet", "path")), "/"), r.IP, resolvePort(ct, dig(sp, "httpGet", "port")))
			}
			started = ok
			limit := float64(asInt(sp["initialDelaySeconds"], 0)) + float64(asInt(sp["periodSeconds"], 10))*float64(asInt(sp["failureThreshold"], 3))
			if !ok && up >= limit {
				c.event(w, "Pod", p.Name, p.NS, "Warning", "Unhealthy", "Startup probe failed: "+why, "kubelet")
				c.event(w, "Pod", p.Name, p.NS, "Normal", "Killing", "Container "+asString(ct["name"])+" failed startup probe, will be restarted", "kubelet")
				c.exitContainers(w, p, 137, "Error", b.StartLog)
				return
			}
		}
		if live := probeOf(ct, "livenessProbe"); live != nil && started {
			delay := float64(asInt(live["initialDelaySeconds"], 0))
			period := float64(asInt(live["periodSeconds"], 10))
			threshold := float64(asInt(live["failureThreshold"], 3))
			ok, why := probePasses(ct, live, b)
			if up < b.Start {
				ok, why = false, fmt.Sprintf("Get \"http://%s:%d%s\": dial tcp %s:%d: connect: connection refused", r.IP, resolvePort(ct, dig(live, "httpGet", "port")), firstNonEmpty(asString(dig(live, "httpGet", "path")), "/"), r.IP, resolvePort(ct, dig(live, "httpGet", "port")))
			}
			if b.LiveFail > 0 && up >= b.LiveFail {
				ok, why = false, fmt.Sprintf("Get \"http://%s:%d%s\": context deadline exceeded (Client.Timeout exceeded while awaiting headers)", r.IP, resolvePort(ct, dig(live, "httpGet", "port")), firstNonEmpty(asString(dig(live, "httpGet", "path")), "/"))
			}
			if !ok && up >= delay {
				failing := asFloat(p.Status["liveFailSince"])
				if failing == 0 {
					p.Status["liveFailSince"] = w.Clock
					failing = w.Clock
				}
				c.event(w, "Pod", p.Name, p.NS, "Warning", "Unhealthy", "Liveness probe failed: "+why, "kubelet")
				if w.Clock-failing >= period*(threshold-1) {
					delete(p.Status, "liveFailSince")
					c.event(w, "Pod", p.Name, p.NS, "Normal", "Killing", "Container "+asString(ct["name"])+" failed liveness probe, will be restarted", "kubelet")
					c.exitContainers(w, p, 137, "Error", b.StartLog)
					p.Pod.Next = w.Clock // a liveness restart is immediate, not backed off
					return
				}
			} else {
				delete(p.Status, "liveFailSince")
			}
		}
		ready := up >= 0.1 && started
		if probe := probeOf(ct, "readinessProbe"); probe != nil && started {
			ok, why := probePasses(ct, probe, b)
			delay := float64(asInt(probe["initialDelaySeconds"], 0))
			if b.NeverReady && ok {
				ok, why = false, "HTTP probe failed with statuscode: 503"
			}
			if up < b.Start {
				port := resolvePort(ct, dig(probe, "httpGet", "port"))
				ok, why = false, fmt.Sprintf("Get \"http://%s:%d%s\": dial tcp %s:%d: connect: connection refused", r.IP, port, firstNonEmpty(asString(dig(probe, "httpGet", "path")), "/"), r.IP, port)
			}
			ready = ok && up >= delay
			if !ok && up >= delay && int(up)%10 == 0 {
				c.event(w, "Pod", p.Name, p.NS, "Warning", "Unhealthy", "Readiness probe failed: "+why, "kubelet")
			}
		}
		if !ready {
			allReady = false
		}
	}
	if allReady && !r.Ready {
		p.Status["readySince"] = w.Clock
	}
	r.Ready = allReady
	_ = policy
	_ = node
}

func (c *Cluster) exitContainers(w *World, p *Object, code int, reason string, logs []string) {
	r := p.Pod
	r.Ready = false
	r.LastExit, r.LastReason = code, reason
	r.LastLog = append([]string(nil), r.Log...)
	for _, l := range logs {
		if !contains(r.Log, l) {
			r.LastLog = append(r.LastLog, l)
		}
	}
	if len(r.LastLog) > 40 {
		r.LastLog = r.LastLog[len(r.LastLog)-40:]
	}
	p.Status["exitAt"] = w.Clock
	policy := asString(p.Spec["restartPolicy"])
	if policy == "" {
		policy = "Always"
	}
	if policy == "Never" || (policy == "OnFailure" && code == 0) {
		r.Stage = "done"
		r.Log = r.LastLog
		if code == 0 {
			r.Reason = "Completed"
		} else {
			r.Reason = reason
			if reason == "Completed" {
				r.Reason = "Error"
			}
		}
		return
	}
	r.Restarts++
	r.Stage, r.Reason = "backoff", reason
	r.Next = w.Clock + backoffDelay(r.Restarts)
	for _, ct := range containersOf(p.Spec) {
		c.event(w, "Pod", p.Name, p.NS, "Warning", "BackOff", "Back-off restarting failed container "+asString(ct["name"])+" in pod "+p.Name+"_"+p.NS+"("+p.UID+")", "kubelet")
		break
	}
}

// ---- autoscaling

func (c *Cluster) metricsAvailable() bool {
	for _, p := range c.list("Pod", "kube-system") {
		if strings.HasPrefix(p.Name, "metrics-server") && p.Pod != nil && p.Pod.Ready {
			return true
		}
	}
	return false
}

func (c *Cluster) targetPods(target *Object) []*Object {
	var sel []requirement
	switch target.Kind {
	case "Deployment", "StatefulSet", "ReplicaSet", "DaemonSet":
		sel = selectorFrom(target.Spec["selector"], false)
	default:
		return nil
	}
	var out []*Object
	for _, p := range c.list("Pod", target.NS) {
		if p.Deleting == 0 && matches(sel, p.Labels) {
			out = append(out, p)
		}
	}
	return out
}

func hpaTarget(h *Object) (int, string) {
	if t := asInt(h.Spec["targetCPUUtilizationPercentage"], 0); t > 0 {
		return t, "cpu"
	}
	for _, m := range asList(h.Spec["metrics"]) {
		res := asMap(asMap(m)["resource"])
		if res != nil {
			return asInt(dig(res, "target", "averageUtilization"), 80), asString(res["name"])
		}
	}
	return 80, "cpu"
}

// utilization is the average of each ready pod's CPU use over its request.
func (c *Cluster) utilization(pods []*Object) (int, string) {
	if !c.metricsAvailable() {
		return -1, "unable to get metrics for resource cpu: no metrics returned from resource metrics API"
	}
	total, n := 0.0, 0
	for _, p := range pods {
		if p.Pod == nil || p.Pod.Stage != "running" {
			continue
		}
		req, _ := podRequests(p.Spec)
		if req == 0 {
			return -1, "failed to get cpu utilization: missing request for cpu in container " + asString(containersOf(p.Spec)[0]["name"]) + " of Pod " + p.Name
		}
		total += p.Pod.CPU / float64(req)
		n++
	}
	if n == 0 {
		return -1, "did not receive metrics for targeted pods (pods might be unready)"
	}
	return int(math.Round(100 * total / float64(n))), ""
}

func (c *Cluster) autoscale(w *World) {
	if c.LastScale == nil {
		c.LastScale = map[string]float64{}
	}
	for _, h := range c.list("HorizontalPodAutoscaler", "") {
		key := h.NS + "/" + h.Name
		if w.Clock-c.LastScale[key] < 15 {
			continue
		}
		c.LastScale[key] = w.Clock
		ref := asMap(h.Spec["scaleTargetRef"])
		target := c.find(asString(ref["kind"]), h.NS, asString(ref["name"]))
		if target == nil {
			h.Status["message"] = "the HPA controller was unable to get the target's current scale: " + strings.ToLower(asString(ref["kind"])) + "s.apps \"" + asString(ref["name"]) + "\" not found"
			c.event(w, "HorizontalPodAutoscaler", h.Name, h.NS, "Warning", "FailedGetScale", asString(h.Status["message"]), "horizontal-pod-autoscaler")
			continue
		}
		cur := asInt(target.Spec["replicas"], 1)
		minR, maxR := asInt(h.Spec["minReplicas"], 1), asInt(h.Spec["maxReplicas"], 10)
		goal, _ := hpaTarget(h)
		util, problem := c.utilization(c.targetPods(target))
		h.Status["currentReplicas"] = float64(cur)
		if util < 0 {
			h.Status["currentUtilization"] = nil
			h.Status["message"] = problem
			c.event(w, "HorizontalPodAutoscaler", h.Name, h.NS, "Warning", "FailedGetResourceMetric", problem, "horizontal-pod-autoscaler")
			continue
		}
		delete(h.Status, "message")
		h.Status["currentUtilization"] = float64(util)
		ratio := float64(util) / float64(goal)
		desired := cur
		if math.Abs(ratio-1) > 0.1 {
			desired = int(math.Ceil(float64(cur) * ratio))
		}
		desired = max(minR, min(maxR, desired))
		// scale-down stabilization: use the highest recommendation in the window
		window := float64(asInt(dig(h.Spec, "behavior", "scaleDown", "stabilizationWindowSeconds"), 300))
		var recs []any
		for _, r := range asList(h.Status["recommendations"]) {
			pair := asList(r)
			if len(pair) == 2 && w.Clock-asFloat(pair[0]) <= window {
				recs = append(recs, r)
			}
		}
		recs = append(recs, []any{w.Clock, float64(desired)})
		h.Status["recommendations"] = recs
		if desired < cur {
			for _, r := range recs {
				desired = max(desired, asInt(asList(r)[1], 0))
			}
			desired = min(desired, cur)
		}
		if desired > cur {
			limit := max(cur*2, cur+4)
			for _, pol := range asList(dig(h.Spec, "behavior", "scaleUp", "policies")) {
				pm := asMap(pol)
				switch asString(pm["type"]) {
				case "Pods":
					limit = min(limit, cur+asInt(pm["value"], 4))
				case "Percent":
					limit = min(limit, cur+int(math.Ceil(float64(cur)*float64(asInt(pm["value"], 100))/100)))
				}
			}
			desired = min(desired, limit)
		}
		h.Status["desiredReplicas"] = float64(desired)
		if desired != cur {
			target.Spec["replicas"] = float64(desired)
			h.Status["lastScaleTime"] = w.Clock
			direction := "above"
			if desired < cur {
				direction = "below"
			}
			c.event(w, "HorizontalPodAutoscaler", h.Name, h.NS, "Normal", "SuccessfulRescale", fmt.Sprintf("New size: %d; reason: cpu resource utilization (percentage of request) %s target", desired, direction), "horizontal-pod-autoscaler")
		}
	}
}

// ---- chaos

func (c *Cluster) chaos(w *World, dt float64) {
	if c.Config.ChaosPerMin <= 0 || w.random() > c.Config.ChaosPerMin*dt/60 {
		return
	}
	var victims []*Object
	for _, p := range c.list("Pod", "") {
		if p.NS != "kube-system" && p.Deleting == 0 && p.Pod != nil && p.Pod.Stage == "running" {
			victims = append(victims, p)
		}
	}
	if len(victims) == 0 {
		return
	}
	v := victims[int(w.random()*float64(len(victims)))%len(victims)]
	c.event(w, "Pod", v.Name, v.NS, "Warning", "Chaos", "pod killed by the lab's chaos setting (cluster config chaos=...)", "chaos")
	c.deletePod(w, v, 0)
}

// ---- statuses that kubectl prints and jsonpath reads

func (c *Cluster) refreshStatus(w *World) {
	for _, o := range c.Objects {
		if o.Status == nil {
			o.Status = map[string]any{}
		}
		switch o.Kind {
		case "Pod":
			c.podStatus(w, o)
		case "ReplicaSet":
			pods := livePods(c.owned(o, "Pod"))
			ready := 0
			for _, p := range pods {
				if p.Pod.Ready {
					ready++
				}
			}
			o.Status["replicas"], o.Status["readyReplicas"], o.Status["availableReplicas"] = float64(len(pods)), float64(ready), float64(ready)
			o.Status["observedGeneration"] = float64(o.Generation)
		case "Deployment":
			c.deploymentStatus(w, o)
		case "StatefulSet", "DaemonSet":
			pods := livePods(c.owned(o, "Pod"))
			ready, updated := 0, 0
			hash := templateHashOf(o)
			for _, p := range pods {
				if p.Pod.Ready {
					ready++
				}
				if strings.HasSuffix(p.Labels["controller-revision-hash"], hash) {
					updated++
				}
			}
			o.Status["replicas"], o.Status["readyReplicas"], o.Status["currentReplicas"], o.Status["updatedReplicas"] = float64(len(pods)), float64(ready), float64(len(pods)), float64(updated)
			o.Status["availableReplicas"] = float64(ready)
			if o.Kind == "DaemonSet" {
				desired := 0
				spec := asMap(dig(o.Spec, "template", "spec"))
				for _, n := range c.Nodes {
					if nodeMatches(n, spec) && tolerates(spec, n.Taints, true) {
						desired++
					}
				}
				o.Status["desiredNumberScheduled"], o.Status["currentNumberScheduled"], o.Status["numberReady"], o.Status["updatedNumberScheduled"], o.Status["numberAvailable"] = float64(desired), float64(len(pods)), float64(ready), float64(updated), float64(ready)
			}
		}
	}
}

func (c *Cluster) podStatus(w *World, p *Object) {
	r := p.Pod
	if r == nil {
		return
	}
	phase := "Pending"
	switch {
	case r.Stage == "done" && r.LastExit == 0:
		phase = "Succeeded"
	case r.Stage == "done":
		phase = "Failed"
	case r.Stage == "running" || r.Stage == "backoff":
		phase = "Running"
	}
	p.Status["phase"] = phase
	p.Status["podIP"] = r.IP
	p.Status["hostIP"] = ""
	if n := c.node(r.Node); n != nil {
		p.Status["hostIP"] = n.IP
	}
	ready := "False"
	if r.Ready {
		ready = "True"
	}
	p.Status["ready"] = ready
	p.Status["restartCount"] = float64(r.Restarts)
}

func (c *Cluster) deploymentStatus(w *World, d *Object) {
	replicas := asInt(d.Spec["replicas"], 1)
	minReady := float64(asInt(d.Spec["minReadySeconds"], 0))
	hash := templateHashOf(d)
	total, updated, ready, availableN := 0, 0, 0, 0
	for _, rs := range c.owned(d, "ReplicaSet") {
		for _, p := range livePods(c.owned(rs, "Pod")) {
			total++
			if rs.Labels["pod-template-hash"] == hash {
				updated++
			}
			if p.Pod.Ready {
				ready++
			}
			if c.available(p, minReady, w) {
				availableN++
			}
		}
	}
	prev := []int{asInt(d.Status["updatedReplicas"], -1), asInt(d.Status["availableReplicas"], -1)}
	d.Status["replicas"], d.Status["updatedReplicas"], d.Status["readyReplicas"], d.Status["availableReplicas"] = float64(total), float64(updated), float64(ready), float64(availableN)
	d.Status["unavailableReplicas"] = float64(max(0, replicas-availableN))
	d.Status["observedGeneration"] = float64(d.Generation)
	if prev[0] != updated || prev[1] != availableN {
		d.Status["progressAt"] = w.Clock
	}
	complete := updated == replicas && availableN >= replicas && total == replicas
	deadline := float64(asInt(d.Spec["progressDeadlineSeconds"], 600))
	switch {
	case complete:
		d.Status["progressing"] = "NewReplicaSetAvailable"
	case d.Spec["paused"] == true:
		d.Status["progressing"] = "DeploymentPaused"
	case w.Clock-asFloat(d.Status["progressAt"]) > deadline:
		if d.Status["progressing"] != "ProgressDeadlineExceeded" {
			c.event(w, "Deployment", d.Name, d.NS, "Warning", "ProgressDeadlineExceeded", "Deployment \""+d.Name+"\" has timed out progressing.", "deployment-controller")
		}
		d.Status["progressing"] = "ProgressDeadlineExceeded"
	default:
		d.Status["progressing"] = "ReplicaSetUpdated"
	}
	d.Status["available"] = availableN >= replicas-resolveIntOrPercent(dig(d.Spec, "strategy", "rollingUpdate", "maxUnavailable"), replicas, false, "25%")
}
