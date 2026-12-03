package main

// Bash arrays over the lab's string variables. The app stores State.Vars as
// a flat name -> string map, so an array lives in Vars under a key no shell
// name can take ("@a:NAME" indexed, "@A:NAME" associative) as a JSON object.
// Its encoded size counts against the same 4 KiB per variable and the lab's
// total, so arrays cannot grow the state past the limits the app checks.
import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/syntax"
)

const maxArrayElems = 512

// shoptKey keeps the shopt options that change globbing, so they last
// between prompts like they do in an interactive bash.
const shoptKey = "@shopt"

// reservedVar reports whether a Vars key is the shell's own bookkeeping
// rather than a variable listings should show.
func reservedVar(k string) bool { return strings.HasPrefix(k, "@") }

func arrayKey(name string, assoc bool) string {
	if assoc {
		return "@A:" + name
	}
	return "@a:" + name
}

// shArray is an indexed (sparse) or associative array.
type shArray struct {
	assoc bool
	idx   map[int]string
	keys  map[string]string
}

func indexedArray(values []string) shArray {
	a := shArray{idx: map[int]string{}}
	for i, v := range values {
		a.idx[i] = v
	}
	return a
}

func arrayFromVariable(vr expand.Variable) shArray {
	if vr.Kind == expand.Associative {
		return shArray{assoc: true, keys: copyMap(vr.Map)}
	}
	a := shArray{idx: map[int]string{}}
	for i, v := range vr.List {
		if vr.Indexes != nil {
			a.idx[vr.Indexes[i]] = v
		} else {
			a.idx[i] = v
		}
	}
	return a
}

func (a shArray) len() int {
	if a.assoc {
		return len(a.keys)
	}
	return len(a.idx)
}

// indices returns an indexed array's indices in order.
func (a shArray) indices() []int {
	out := make([]int, 0, len(a.idx))
	for i := range a.idx {
		out = append(out, i)
	}
	sort.Ints(out)
	return out
}

func (a shArray) maxIndex() int {
	m := -1
	for i := range a.idx {
		m = max(m, i)
	}
	return m
}

// variable is the array as the expander sees it.
func (a shArray) variable() expand.Variable {
	if a.assoc {
		return expand.Variable{Set: true, Kind: expand.Associative, Map: copyMap(a.keys)}
	}
	vr := expand.Variable{Set: true, Kind: expand.Indexed, List: []string{}}
	dense := true
	for n, i := range a.indices() {
		vr.List = append(vr.List, a.idx[i])
		vr.Indexes = append(vr.Indexes, i)
		dense = dense && n == i
	}
	if dense {
		vr.Indexes = nil
	}
	return vr
}

func (s *Shell) array(name string) (shArray, bool) {
	for _, assoc := range []bool{false, true} {
		raw, ok := s.state.Vars[arrayKey(name, assoc)]
		if !ok {
			continue
		}
		var m map[string]string
		if json.Unmarshal([]byte(raw), &m) != nil {
			continue
		}
		if assoc {
			return shArray{assoc: true, keys: m}, true
		}
		a := shArray{idx: map[int]string{}}
		for k, v := range m {
			if i, err := strconv.Atoi(k); err == nil {
				a.idx[i] = v
			}
		}
		return a, true
	}
	return shArray{}, false
}

// storeArray replaces whatever NAME held with the array.
func (s *Shell) storeArray(name string, a shArray) error {
	if name == "HOME" || name == "PWD" || name == "IFS" {
		return errors.New(name + ": cannot be an array")
	}
	if a.len() > maxArrayElems {
		return fmt.Errorf("%s: arrays are limited to %d elements in this lab", name, maxArrayElems)
	}
	m := map[string]string{}
	if a.assoc {
		m = a.keys
	} else {
		for i, v := range a.idx {
			m[strconv.Itoa(i)] = v
		}
	}
	if m == nil {
		m = map[string]string{}
	}
	data, _ := json.Marshal(m)
	if len(data) > 4096 {
		return errors.New(name + ": array exceeds 4 KiB")
	}
	saved := map[string]*string{}
	for _, k := range []string{name, arrayKey(name, false), arrayKey(name, true)} {
		if v, ok := s.state.Vars[k]; ok {
			saved[k] = &v
		}
		delete(s.state.Vars, k)
	}
	s.state.Vars[arrayKey(name, a.assoc)] = string(data)
	if err := validateState(s.state); err != nil {
		delete(s.state.Vars, arrayKey(name, a.assoc))
		for k, v := range saved {
			s.state.Vars[k] = *v
		}
		return err
	}
	return nil
}

// unsetVar removes a variable of any kind.
func (s *Shell) unsetVar(name string) {
	delete(s.state.Vars, name)
	delete(s.state.Vars, arrayKey(name, false))
	delete(s.state.Vars, arrayKey(name, true))
}

func (s *Shell) arrayNames() []string {
	var names []string
	for k := range s.state.Vars {
		if strings.HasPrefix(k, "@a:") || strings.HasPrefix(k, "@A:") {
			names = append(names, k[3:])
		}
	}
	sort.Strings(names)
	return names
}

// setElement assigns one element. key is the subscript as written: an
// associative array uses it as is, an indexed one evaluates it as a number.
func (s *Shell) setElement(name, key, value string, appendTo bool) error {
	a, ok := s.array(name)
	if !ok {
		a = shArray{idx: map[int]string{}}
		if v, scalar := s.state.Vars[name]; scalar {
			a.idx[0] = v
		}
	}
	if a.assoc {
		if appendTo {
			value = a.keys[key] + value
		}
		if a.keys == nil {
			a.keys = map[string]string{}
		}
		a.keys[key] = value
		return s.storeArray(name, a)
	}
	i, err := s.subscript(key)
	if err != nil {
		return err
	}
	if i < 0 {
		if i += a.maxIndex() + 1; i < 0 {
			return errors.New(name + "[" + key + "]: bad array subscript")
		}
	}
	if appendTo {
		value = a.idx[i] + value
	}
	a.idx[i] = value
	return s.storeArray(name, a)
}

// subscript evaluates an indexed array subscript written as text.
func (s *Shell) subscript(key string) (int, error) {
	if n, err := strconv.Atoi(strings.TrimSpace(key)); err == nil {
		return n, nil
	}
	p := syntax.NewParser(syntax.Variant(syntax.LangBash))
	f, err := p.Parse(strings.NewReader("(( "+key+" ))"), "")
	if err != nil || len(f.Stmts) != 1 {
		return 0, errors.New(key + ": bad array subscript")
	}
	cmd, ok := f.Stmts[0].Cmd.(*syntax.ArithmCmd)
	if !ok {
		return 0, errors.New(key + ": bad array subscript")
	}
	return expand.Arithm(s.config(), cmd.X)
}

// subscriptKey turns a parsed subscript into the key it names: text for an
// associative array, the evaluated number for an indexed one.
func (s *Shell) subscriptKey(idx syntax.ArithmExpr, assoc bool) (string, error) {
	if assoc {
		if w, ok := idx.(*syntax.Word); ok {
			return s.literal(w)
		}
		var b strings.Builder
		if err := syntax.NewPrinter().Print(&b, idx); err != nil {
			return "", err
		}
		return b.String(), nil
	}
	n, err := expand.Arithm(s.config(), idx)
	return strconv.Itoa(n), err
}

// assign performs one assignment word: name=value, name+=value,
// name[i]=value, name=(a b c) or name+=(d). kind is 'a' or 'A' when declare
// asked for an array type.
func (s *Shell) assign(a *syntax.Assign, kind byte) error {
	name := a.Name.Value
	existing, isArray := s.array(name)
	assoc := kind == 'A' || (isArray && existing.assoc)
	switch {
	case a.Array != nil:
		arr := shArray{assoc: assoc, idx: map[int]string{}, keys: map[string]string{}}
		if a.Append {
			if isArray {
				arr = existing
			} else if v, ok := s.state.Vars[name]; ok {
				arr.idx[0] = v
			}
			if arr.idx == nil {
				arr.idx = map[int]string{}
			}
			if arr.keys == nil {
				arr.keys = map[string]string{}
			}
		}
		next := arr.maxIndex() + 1
		var pending []string
		for _, el := range a.Array.Elems {
			if err := s.step(); err != nil {
				return err
			}
			if el.Index != nil {
				key, err := s.subscriptKey(el.Index, assoc)
				if err != nil {
					return err
				}
				v, err := s.literal(el.Value)
				if err != nil {
					return err
				}
				if assoc {
					arr.keys[key] = v
					continue
				}
				i, _ := strconv.Atoi(key)
				if i < 0 {
					i += arr.maxIndex() + 1
				}
				arr.idx[i] = v
				next = i + 1
				continue
			}
			fields, err := s.words([]*syntax.Word{el.Value})
			if err != nil {
				return err
			}
			if assoc {
				// declare -A m=(k1 v1 k2 v2) pairs keys with values
				pending = append(pending, fields...)
				continue
			}
			for _, f := range fields {
				arr.idx[next] = f
				next++
			}
		}
		for i := 0; i+1 < len(pending); i += 2 {
			arr.keys[pending[i]] = pending[i+1]
		}
		if len(pending)%2 == 1 {
			arr.keys[pending[len(pending)-1]] = ""
		}
		return s.storeArray(name, arr)
	case a.Index != nil:
		if kind == 'A' && !isArray {
			if err := s.storeArray(name, shArray{assoc: true, keys: map[string]string{}}); err != nil {
				return err
			}
		}
		key, err := s.subscriptKey(a.Index, assoc)
		if err != nil {
			return err
		}
		v, err := s.literal(a.Value)
		if err != nil {
			return err
		}
		return s.setElement(name, key, v, a.Append)
	}
	v, err := s.literal(a.Value)
	if err != nil {
		return err
	}
	if kind != 0 && !isArray {
		arr := shArray{assoc: kind == 'A', idx: map[int]string{}, keys: map[string]string{}}
		if kind == 'A' {
			arr.keys["0"] = v
		} else {
			arr.idx[0] = v
		}
		return s.storeArray(name, arr)
	}
	if a.Append {
		v = labEnv{s}.Get(name).String() + v
	}
	return s.setVar(name, v)
}

// declareLine prints a variable the way declare -p does.
func (s *Shell) declareLine(name string) (string, bool) {
	if a, ok := s.array(name); ok {
		var parts []string
		if a.assoc {
			for _, k := range sortedKeys(a.keys) {
				parts = append(parts, "["+k+"]="+bashQuote(a.keys[k]))
			}
			return "declare -A " + name + "=(" + strings.Join(parts, " ") + " )", true
		}
		for _, i := range a.indices() {
			parts = append(parts, "["+strconv.Itoa(i)+"]="+bashQuote(a.idx[i]))
		}
		return "declare -a " + name + "=(" + strings.Join(parts, " ") + ")", true
	}
	if v, ok := s.state.Vars[name]; ok && !reservedVar(name) {
		return "declare -- " + name + "=" + bashQuote(v), true
	}
	if v := (labEnv{s}).Get(name); v.IsSet() && v.Kind == expand.String {
		return "declare -x " + name + "=" + bashQuote(v.Str), true
	}
	return "", false
}

// bashQuote double-quotes a value as declare -p prints it.
func bashQuote(v string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`")
	return `"` + r.Replace(v) + `"`
}

// unsetElement handles unset 'a[1]' and unset 'm[key]'.
func (s *Shell) unsetElement(spec string) error {
	name, key, _ := strings.Cut(spec, "[")
	key = strings.TrimSuffix(key, "]")
	a, ok := s.array(name)
	if !ok {
		if key == "0" || key == "@" || key == "*" {
			s.unsetVar(name)
		}
		return nil
	}
	if key == "@" || key == "*" {
		s.unsetVar(name)
		return nil
	}
	if a.assoc {
		delete(a.keys, strings.Trim(key, `"'`))
		return s.storeArray(name, a)
	}
	i, err := s.subscript(key)
	if err != nil {
		return err
	}
	if i < 0 {
		i += a.maxIndex() + 1
	}
	delete(a.idx, i)
	return s.storeArray(name, a)
}

func (s *Shell) pipestatusVar() expand.Variable {
	statuses := s.pipestatus
	if statuses == nil {
		n, _ := strconv.Atoi(s.state.Vars["?"])
		statuses = []int{n}
	}
	vr := expand.Variable{Set: true, Kind: expand.Indexed}
	for _, st := range statuses {
		vr.List = append(vr.List, strconv.Itoa(st))
	}
	return vr
}

// isLimit reports an error that must stop the run rather than fail one
// command: budgets, storage limits and reserved names, as before arrays.
func isLimit(err error) bool {
	msg := err.Error()
	for _, w := range []string{"limit", "budget", "stopped", "exceeds", "reserved", "cannot be an array"} {
		if strings.Contains(msg, w) {
			return true
		}
	}
	return false
}

// The expander lists associative arrays in map order for "${!m[@]}" and
// counts ${#m[@]} as one, so whole-array expansions are pointed at
// synthetic names the lab resolves itself: keys sorted, values in key order,
// as stable as a lab needs. Function bodies are printed back without them.
const listVals, listKeys = "\x01vals\x01", "\x01keys\x01"

func rewriteListParam(pe *syntax.ParamExp) {
	w, ok := pe.Index.(*syntax.Word)
	if pe.Param == nil || pe.Names != 0 || !ok || !validName(pe.Param.Value) {
		return
	}
	if lit := w.Lit(); lit != "@" && lit != "*" {
		return
	}
	prefix := listVals
	if pe.Excl {
		prefix, pe.Excl = listKeys, false
	}
	pe.Param = &syntax.Lit{ValuePos: pe.Param.ValuePos, ValueEnd: pe.Param.ValueEnd, Value: prefix + pe.Param.Value}
}

func restoreListParams(n syntax.Node) {
	syntax.Walk(n, func(node syntax.Node) bool {
		pe, ok := node.(*syntax.ParamExp)
		if !ok || pe.Param == nil {
			return true
		}
		if name, ok := strings.CutPrefix(pe.Param.Value, listKeys); ok {
			pe.Param = &syntax.Lit{ValuePos: pe.Param.ValuePos, ValueEnd: pe.Param.ValueEnd, Value: name}
			pe.Excl = true
		} else if name, ok := strings.CutPrefix(pe.Param.Value, listVals); ok {
			pe.Param = &syntax.Lit{ValuePos: pe.Param.ValuePos, ValueEnd: pe.Param.ValueEnd, Value: name}
		}
		return true
	})
}

// listParamText removes the synthetic prefixes from an error message.
func listParamText(msg string) string {
	return strings.NewReplacer(listVals, "", listKeys, "").Replace(msg)
}

// listVar is NAME's elements (or keys) as an indexed list.
func (s *Shell) listVar(name string, keys bool) expand.Variable {
	if a, ok := s.array(name); ok {
		vr := expand.Variable{Set: true, Kind: expand.Indexed, List: []string{}}
		if a.assoc {
			for _, k := range sortedKeys(a.keys) {
				if keys {
					vr.List = append(vr.List, k)
				} else {
					vr.List = append(vr.List, a.keys[k])
				}
			}
			return vr
		}
		if !keys {
			return a.variable()
		}
		for _, i := range a.indices() {
			vr.List = append(vr.List, strconv.Itoa(i))
		}
		return vr
	}
	v := labEnv{s}.Get(name)
	if !keys || !v.IsSet() {
		return v
	}
	if v.Kind == expand.Indexed {
		out := expand.Variable{Set: true, Kind: expand.Indexed}
		for i := range v.List {
			out.List = append(out.List, strconv.Itoa(i))
		}
		return out
	}
	return expand.Variable{Set: true, Kind: expand.Indexed, List: []string{"0"}}
}
