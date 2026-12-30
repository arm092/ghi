package compiler

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

func (s *snapshot) locals(d *document) {
	info := s.p.AnalysisInfo
	stack := []fact{}
	push := func(start int, parent string) {
		v := fact{"scopeId": fmt.Sprintf("%s@%d", d.path, start), "parent": parent, "file": d.path, "start": start, "end": len(d.source)}
		stack = append(stack, v)
		s.scopes = append(s.scopes, v)
	}
	push(0, "")
	for i, t := range d.tokens {
		scope := stack[len(stack)-1]
		switch t.Kind {
		case token.LBRACE:
			push(t.End, scope["scopeId"].(string))
		case token.RBRACE:
			if len(stack) > 1 {
				scope["end"] = t.Start
				stack = stack[:len(stack)-1]
			}
		case token.IDENT:
			id := d.defs[t.Start]
			ident, _ := d.at[t.Start].(*ast.Ident)
			if obj := info.Defs[ident]; obj != nil && t.Text != "_" {
				if id == "" {
					kind := "local"
					switch obj.(type) {
					case *types.TypeName:
						kind = "type"
					case *types.PkgName:
						kind = "import"
					case *types.Const:
						kind = "constant"
					}
					id = s.add(d, i, kind, "", "local")
				}
				s.bind(d, id, obj)
			}
			if id != "" {
				v := s.symbols[id]
				v["scopeId"] = scope["scopeId"]
				if o := info.Defs[ident]; o != nil && o.Parent() != nil && v["visibility"] == "local" {
					v["scopeEndLine"] = s.p.Fset.Position(o.Parent().End()).Line
					if variable, ok := o.(*types.Var); ok {
						if variable.IsField() {
							v["kind"] = "field"
						}
						if variable.Parent() != nil && variable.Parent().Pos() < ident.Pos() && d.word(i+1) != ":=" {
							for n, scope := range info.Scopes {
								if scope != variable.Parent() {
									continue
								}
								if ft, ok := n.(*ast.FuncType); ok && ft.Params != nil && ft.Params.Pos() <= ident.Pos() && ident.Pos() < ft.Params.End() {
									v["kind"] = "parameter"
								}
								break
							}
						}
					}

				}
			}
		}
	}
}
func (s *snapshot) class(t types.Type) *classDecl {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	return s.p.classType(t)
}
func (s *snapshot) lookup(d *document, name string) string {
	for _, imp := range d.f.Unit.TypeImports {
		alias := imp.Alias
		if alias == "" {
			alias = imp.Name
		}
		if name == alias {
			return s.top[imp.Namespace+"."+imp.Name]
		}
	}
	if key := s.top[d.ns.Name+"."+name]; key != "" {
		return key
	}
	return s.top[runtimeNamespace+"."+name]
}
func (s *snapshot) owner(id string) *classDecl {
	if id != "" {
		for c, key := range s.classes {
			if key == id {
				return c
			}
		}
	}
	return nil
}
func (s *snapshot) receiver(d *document, i int) (*classDecl, bool) {
	if i < 0 {
		return nil, false
	}
	if c := s.class(d.ends[d.tokens[i].End]); c != nil {
		return c, false
	}
	if expr := d.at[d.tokens[i].Start]; expr != nil {
		if c := s.class(s.p.AnalysisInfo.TypeOf(expr)); c != nil {
			return c, false
		}
	}
	if d.word(i) == "this" || d.word(i) == "parent" {
		for _, c := range d.f.Unit.Classes {
			if d.word(i) == "parent" {
				return c.Parent, false
			}
			return c, false
		}
	}
	return s.owner(s.lookup(d, d.word(i))), true
}
func (s *snapshot) member(c *classDecl, name string) string {
	for ; c != nil; c = c.Parent {
		if id := s.members[c][name]; id != "" {
			return id
		}
	}
	return ""
}
func (s *snapshot) external(d *document, obj types.Object) string {
	if obj == nil {
		return ""
	}
	if id := s.objects[obj]; id != "" {
		return id
	}
	pkg := "builtin"
	if obj.Pkg() != nil {
		if obj.Pkg().Scope().Lookup(obj.Name()) == nil && obj.Parent() != nil {
			return ""
		}
		pkg = obj.Pkg().Path()
	}
	id := fmt.Sprintf("external:%s:%s:%d", pkg, obj.Name(), obj.Pos())
	s.symbols[id] = fact{"symbolId": id, "name": obj.Name(), "kind": "external", "namespace": pkg, "synthetic": true, "typeId": s.typeID(d, obj.Type())}
	s.objects[obj] = id
	return id
}
func (s *snapshot) index(d *document) {
	info := s.p.AnalysisInfo
	bySpan := map[[2]int]fact{}
	for _, e := range s.p.checkedExpressions(d.f, d.ns, d.candidates) {
		v := fact{"file": d.path, "start": e.Start, "end": e.End, "type": e.Type}
		s.exprs = append(s.exprs, v)
		bySpan[[2]int{e.Start, e.End}] = v
	}
	d.ends = map[int]types.Type{}
	starts := map[int]int{}
	for x, span := range d.candidates {
		if v := bySpan[span]; v != nil {
			checked := x
			if call, ok := x.(*ast.CallExpr); ok && s.p.AnalysisCalls[call] != nil {
				checked = s.p.AnalysisCalls[call]
				v["errorBridge"] = true
			}
			if sel, ok := x.(*ast.SelectorExpr); ok && s.p.AnalysisFieldReads[sel] != nil {
				checked = s.p.AnalysisFieldReads[sel]
			}
			tv := info.Types[checked]
			if tv.Type != nil && (d.ends[span[1]] == nil || starts[span[1]] > span[0]) {
				d.ends[span[1]] = tv.Type
				starts[span[1]] = span[0]
			}
			if id := s.typeID(d, tv.Type); id != "" && s.types[id]["display"] == v["type"] {
				v["typeId"] = id
			}
			if tv.HasOk() {
				v["commaOK"] = true
			}
		}
	}
	catches := map[string][]fact{}
	for i, t := range d.tokens {
		if d.word(i-1) == "catch" && t.Kind == token.IDENT && i+2 < len(d.tokens) {
			j := i + 2
			for j < len(d.tokens) && d.tokens[j].Kind != token.LBRACE {
				j++
			}
			if j < len(d.tokens) {
				if end, err := match(d.path, d.tokens, j, token.LBRACE, token.RBRACE); err == nil {
					id := s.add(d, i, "catch", "", "local")
					v := s.symbols[id]
					v["scopeId"] = fmt.Sprintf("%s@%d", d.path, d.tokens[j].End)
					v["until"] = d.tokens[end].Start
					key := s.lookup(d, d.word(i+1))
					if j == i+4 {
						key = s.top[d.word(i+1)+"."+d.word(i+3)]
					}
					v["class"] = key
					v["typeId"] = s.symbols[key]["typeId"]
					catches[t.Text] = append(catches[t.Text], v)
				}
			}
		}
		if t.Line == 1 || t.Kind != token.IDENT && !(t.Kind == token.MAP && d.word(i-1) == ".") || t.Text == "_" || d.defs[t.Start] != "" {
			continue
		}
		ident, _ := d.at[t.Start].(*ast.Ident)
		obj := info.Uses[ident]
		id := s.objects[obj]
		role := "read"
		prev, next := d.word(i-1), d.word(i+1)
		if next == "(" {
			role = "call"
		} else if next == "=" || next == "++" || next == "--" {
			role = "write"
		}
		if _, ok := obj.(*types.TypeName); ok {
			role = "type"
		}
		if prev == "." {
			if c, _ := s.receiver(d, i-2); c != nil {
				id = s.member(c, d.word(i))
			}
		} else if id == "" && obj == nil {
			id = s.lookup(d, t.Text)
			if s.owner(id) != nil && role != "call" {
				role = "type"
			}
		}
		for _, imp := range d.f.Unit.TypeImports {
			if imp.Line == t.Line && (t.Text == imp.Name || t.Text == imp.Alias) {
				id = s.top[imp.Namespace+"."+imp.Name]
				role = "import"
			}
		}
		if prev == "." && id == "" {
			if enum := s.symbols[s.lookup(d, d.word(i-2))]; enum != nil && enum["kind"] == "enum" {
				id = s.top[fmt.Sprint(enum["namespace"], ".", enum["name"], ".", t.Text)]
			}
		}
		if (t.Text == "this" || t.Text == "parent") && len(d.f.Unit.Classes) == 1 {
			c := d.f.Unit.Classes[0]
			if t.Text == "parent" {
				c = c.Parent
			}
			id = s.classes[c]
		}
		for _, imp := range d.imports {
			ns := strings.TrimPrefix(imp.Namespace+"."+imp.Name, ".")
			if s.p.Namespaces[ns] == nil {
				continue
			}
			if (imp.Line == t.Line && (t.Text == imp.Name || t.Text == imp.Alias)) || (imp.Alias == t.Text && next == "." && id == "") {
				id = "namespace:" + ns
				s.symbols[id] = fact{"symbolId": id, "namespace": ns, "kind": "namespace", "name": ns, "synthetic": true}
				if imp.Line == t.Line {
					role = "import"
				}
			}
			if id == "" && prev == "." && d.word(i-2) == imp.Alias {
				key := s.top[ns+"."+t.Text]
				if s.symbols[key]["visibility"] == "public" {
					id = key
					if s.owner(id) != nil && role != "call" {
						role = "type"
					}
				}
			}
		}
		if id == "" && prev == "." && i >= 2 {
			if key := s.top[d.word(i-2)+"."+t.Text]; key != "" && s.symbols[key]["visibility"] == "public" {
				id = key
			}
		}
		if id == "" && prev == "." && i >= 2 {
			for o := range s.objects {
				if pkg, ok := o.(*types.PkgName); ok && pkg.Name() == d.word(i-2) && s.symbols[s.objects[o]]["file"] == d.path {
					if member := pkg.Imported().Scope().Lookup(t.Text); member != nil && member.Exported() {
						id = s.external(d, member)
						obj = member
					}
					break
				}
			}
		}
		if id == "" && next == "." {
			ns := t.Text
			for _, imp := range d.f.Unit.TypeImports {
				if imp.Line == t.Line {
					ns = imp.Namespace
					role = "import"
				}
			}
			if s.p.Namespaces[ns] != nil && (role == "import" || s.top[ns+"."+d.word(i+2)] != "") {
				id = "namespace:" + ns
				s.symbols[id] = fact{"symbolId": id, "name": ns, "kind": "namespace", "synthetic": true, "namespace": ns}
			}
		}
		if id == "" && len(d.f.Unit.Classes) > 0 {
			for key, sym := range s.symbols {
				if sym["kind"] != "typeParameter" || sym["file"] != d.path || sym["name"] != t.Text {
					continue
				}
				owner := s.symbols[fmt.Sprint(sym["owner"])]
				if owner != nil && owner["declarationStart"].(int) <= t.Start && t.Start < owner["declarationEnd"].(int) {
					id = key
					role = "type"
					if owner["kind"] == "method" {
						break
					}
				}
			}
		}
		if id == "" {
			receiver := t.Text
			if prev == "." {
				receiver = d.word(i - 2)
			}
			for _, v := range catches[receiver] {
				if t.Start >= v["until"].(int) {
					continue
				}
				if prev == "." {
					id = s.member(s.owner(v["class"].(string)), t.Text)
				} else {
					id = v["symbolId"].(string)
				}
			}
		}
		if id == "" && ident != nil && obj == nil && prev != "." && len(d.f.Unit.Classes) > 0 && d.f.Unit.Classes[0].Interface {
			if built := types.Universe.Lookup(t.Text); built != nil {
				obj = built
				role = "type"
			}
			for o, key := range s.objects {
				if pkg, ok := o.(*types.PkgName); ok && pkg.Name() == t.Text && s.symbols[key]["file"] == d.path {
					id = key
					break
				}
			}
		}
		if id == "" && obj != nil {
			id = s.external(d, obj)
		}
		if prev == "namespace" || next == ":" && ident == nil {
			continue
		}
		if id == "" && ident == nil && prev != "." {
			continue
		}
		ref := d.span(i)
		ref["role"] = role
		ref["symbolId"] = id
		ref["status"] = "resolved"
		if id == "" {
			ref["status"] = "unresolved"
			if prev == "." {
				var choices []string
				for c, m := range s.members {
					if c.Interface && m[t.Text] != "" {
						choices = append(choices, m[t.Text])
					}
				}
				if len(choices) > 1 {
					sort.Strings(choices)
					ref["candidates"] = choices
					ref["status"] = "ambiguous"
				}
			}
		}
		if obj != nil {
			typ := obj.Type()
			ref["declaredTypeId"] = s.typeID(d, typ)
			if ptr, ok := typ.(*types.Pointer); ok && role != "write" && s.p.AnalysisNarrow[ident] {
				typ = ptr.Elem()
				ref["narrowed"] = true
			}
			ref["typeId"] = s.typeID(d, typ)
		} else if v := s.symbols[id]; v != nil {
			ref["typeId"] = v["typeId"]
		}
		if prev == "." && i >= 2 {
			if expression := bySpan[[2]int{d.tokens[i-2].Start, t.End}]; expression != nil && expression["typeId"] != nil {
				ref["typeId"] = expression["typeId"]
			}
		}
		s.refs = append(s.refs, ref)
		if role == "call" {
			s.call(d, i, id, ident)
		}
	}
}
func (s *snapshot) call(d *document, i int, id string, ident *ast.Ident) {
	end, err := match(d.path, d.tokens, i+1, token.LPAREN, token.RPAREN)
	if err != nil {
		return
	}
	v := d.span(i)
	v["end"] = d.tokens[end].End
	info := s.p.AnalysisInfo
	if ins, ok := info.Instances[ident]; ok {
		v["signature"] = s.typeID(d, ins.Type)
		if fn, ok := info.Uses[ident].Type().(*types.Signature); ok {
			sub := fact{}
			for j := 0; j < min(fn.TypeParams().Len(), ins.TypeArgs.Len()); j++ {
				sub[fn.TypeParams().At(j).Obj().Name()] = s.typeID(d, ins.TypeArgs.At(j))
			}
			v["substitutions"] = sub
		}
	}
	var fn *functionDecl
	if c := s.owner(id); c != nil {
		fn = c.Constructor
		if key := s.members[c]["constructor"]; key != "" {
			id = key
		}
	} else if sym := s.symbols[id]; sym != nil {
		if c := s.owner(fmt.Sprint(sym["owner"])); c != nil {
			for _, m := range c.Methods {
				if m.Name == sym["name"] || m.Name == "ghi_map" && sym["name"] == "map" {
					fn = m
				}
			}
		} else {
			for _, doc := range s.docs {
				if doc.path == sym["file"] {
					fn = doc.f.Unit.Functions[fmt.Sprint(sym["name"])]
				}
			}
		}
	}
	v["symbolId"] = id
	if v["signature"] == nil {
		v["signature"] = s.symbols[id]["typeId"]
	}
	var params []string
	if fn != nil && fn.Node != nil {
		for _, f := range fn.Node.Type.Params.List {
			for _, n := range f.Names {
				if n.Name != "this" && n.Name != "ghi_receiver" {
					params = append(params, n.Name)
				}
			}
		}
	}
	args := []fact{}
	used := map[string]bool{}
	depth, start := 0, i+2
	for j := start; j <= end; j++ {
		if j == end || depth == 0 && d.word(j) == "," {
			if j > start {
				a := d.span(start)
				a["end"] = d.tokens[j-1].End
				name := ""
				if d.word(start+1) == ":" {
					name = d.word(start)
					a["named"] = true
					if fn != nil && fn.Owner != nil {
						if field := s.members[fn.Owner][name]; field != "" && s.symbols[field]["promoted"] == true {
							r := d.span(start)
							r["role"] = "namedArgument"
							r["symbolId"] = field
							r["status"] = "resolved"
							s.refs = append(s.refs, r)
						}
					}
				} else if len(args) < len(params) {
					name = params[len(args)]
				}
				a["parameter"] = name
				used[name] = true
				args = append(args, a)
			}
			start = j + 1
			continue
		}
		switch d.word(j) {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		}
	}
	for j, name := range params {
		if !used[name] && fn.Defaults[j] != nil {
			args = append(args, fact{"parameter": name, "default": true, "synthetic": true})
		}
	}
	v["arguments"] = args
	for j := len(s.exprs) - 1; j >= 0; j-- {
		e := s.exprs[j]
		if e["file"] != d.path {
			break
		}
		if e["end"] == v["end"] && e["start"].(int) <= v["start"].(int) && e["typeId"] != nil {
			v["resultTypeId"] = e["typeId"]
			if e["errorBridge"] == true {
				v["errorBridge"] = true
			}
			break
		}
	}
	s.calls = append(s.calls, v)
}
func (s *snapshot) link() {
	for c, key := range s.classes {
		if c.Namespace == s.p.Runtime {
			continue
		}
		edge := func(from, to, kind string) {
			if from != "" && to != "" {
				s.relations = append(s.relations, fact{"from": from, "to": to, "kind": kind})
			}
		}
		edge(key, s.classes[c.Parent], "extends")
		for _, m := range c.Methods {
			if m.Override {
				edge(s.members[c][m.Name], s.member(c.Parent, m.Name), "overrides")
			}
		}
		interfaces := append([]*classDecl{}, c.Interfaces...)
		if !c.Interface {
			for iface := range s.classes {
				if !iface.Interface || len(iface.Methods) == 0 {
					continue
				}
				a, b := s.p.AnalysisPackages[namespacePath(c.Namespace)], s.p.AnalysisPackages[namespacePath(iface.Namespace)]
				if a == nil || b == nil {
					continue
				}
				from, to := a.Scope().Lookup(c.Name), b.Scope().Lookup(iface.Name)
				if from == nil || to == nil {
					continue
				}
				contract, ok := to.Type().Underlying().(*types.Interface)
				if !ok || !types.Implements(from.Type(), contract) {
					continue
				}
				exists := false
				for _, known := range interfaces {
					if known == iface {
						exists = true
					}
				}
				if !exists {
					interfaces = append(interfaces, iface)
				}
			}
		}
		for _, iface := range interfaces {
			edge(key, s.classes[iface], "implements")
			for _, m := range iface.Methods {
				edge(s.member(c, m.Name), s.members[iface][m.Name], "implements")
			}
		}
	}
	sort.Slice(s.relations, func(i, j int) bool { return fmt.Sprint(s.relations[i]) < fmt.Sprint(s.relations[j]) })
}
func (s *snapshot) finish(r SemanticRequest) fact {
	out := s.response
	if out["referencesComplete"] == nil {
		out["referencesComplete"] = false
	}
	list := func(m map[string]fact) []fact {
		keys := []string{}
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		vs := []fact{}
		for _, k := range keys {
			vs = append(vs, m[k])
		}
		return vs
	}
	out["symbols"] = list(s.symbols)
	out["types"] = list(s.types)
	for k, v := range map[string][]fact{"references": s.refs, "calls": s.calls, "relations": s.relations, "expressions": s.exprs, "diagnostics": s.diags, "scopes": s.scopes} {
		if v == nil {
			v = []fact{}
		}
		out[k] = v
	}
	target := ""
	for _, vs := range [][]fact{out["symbols"].([]fact), s.refs} {
		for _, v := range vs {
			if s.cursor != "" && v["file"] == s.cursor && v["start"].(int) <= s.pos && s.pos < v["end"].(int) {
				target, _ = v["symbolId"].(string)
			}
		}
	}
	out["targetSymbolId"] = target
	uses := []fact{}
	for _, v := range s.refs {
		if target != "" && v["symbolId"] == target {
			uses = append(uses, v)
		}
	}
	out["usages"] = uses
	if r.Rename != "" {
		out["rename"] = fact{"allowed": false, "reason": "Requires a complete snapshot"}
	}
	for _, d := range s.docs {
		if d.path != s.cursor || s.p.AnalysisInfo == nil {
			continue
		}
		visible, members := []string{}, []string{}
		scopes := map[any]bool{}
		for _, scope := range s.scopes {
			if scope["file"] == d.path && scope["start"].(int) <= s.pos && s.pos <= scope["end"].(int) {
				scopes[scope["scopeId"]] = true
			}
		}
		line := 1 + strings.Count(string(d.source[:s.pos]), "\n")
		for id, v := range s.symbols {
			if last, ok := v["scopeEndLine"].(int); ok && last > 0 && last < line {
				continue
			}
			if v["owner"] != "" || v["namespace"] != d.ns.Name {
				continue
			}
			if v["visibility"] == "local" && (!scopes[v["scopeId"]] || v["start"].(int) > s.pos) {
				continue
			}
			visible = append(visible, id)
		}
		for i, t := range d.tokens {
			if t.Kind == token.PERIOD && t.End == s.pos {
				c, static := s.receiver(d, i-1)
				if c == nil && i > 0 {
					members = s.goMembers(d, i-1)
				}
				seen := map[string]bool{}
				var caller *classDecl
				if len(d.f.Unit.Classes) == 1 {
					caller = d.f.Unit.Classes[0]
				}
				for ; c != nil; c = c.Parent {
					for name, id := range s.members[c] {
						v := s.symbols[id]
						if v["static"] != static || name == "constructor" || seen[name] || !accessible(fmt.Sprint(v["visibility"]), c, caller) {
							continue
						}
						seen[name] = true
						members = append(members, id)
					}
				}
			}
		}
		byName := map[any]string{}
		for _, id := range visible {
			sym := s.symbols[id]
			existing := s.symbols[byName[sym["name"]]]
			if existing == nil || sym["visibility"] == "local" && (existing["visibility"] != "local" || existing["start"].(int) < sym["start"].(int)) {
				byName[sym["name"]] = id
			}
		}
		visible = visible[:0]
		for _, id := range byName {
			visible = append(visible, id)
		}
		sort.Strings(visible)
		sort.Strings(members)
		out["symbols"] = list(s.symbols)
		out["types"] = list(s.types)
		out["completion"] = fact{"visible": visible, "members": members}

	}
	return out
}
