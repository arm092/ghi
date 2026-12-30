package compiler

import (
	"context"
	"crypto/sha256"
	"fmt"
	"ghi/internal/toolchain"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

type SemanticRequest struct {
	skip          string
	SchemaVersion int               `json:"schemaVersion"`
	Overlays      map[string]string `json:"overlays"`
	Tests         bool              `json:"tests"`
	Cursor        *SemanticCursor   `json:"cursor"`
	Rename        string            `json:"rename"`
	SnapshotID    string            `json:"snapshotId"`
}
type SemanticCursor struct {
	File   string `json:"file"`
	Offset int    `json:"offset"`
}
type fact map[string]any
type document struct {
	f          *sourceFile
	ns         *namespace
	path       string
	source     []byte
	tokens     []lexeme
	candidates map[ast.Expr][2]int
	at         map[int]ast.Expr
	ends       map[int]types.Type
	imports    []selectedTypeImport
	defs       map[int]string
}
type snapshot struct {
	originals                                    map[string][]byte
	skip                                         string
	p                                            *program
	docs                                         []*document
	cursor                                       string
	pos                                          int
	response                                     fact
	symbols                                      map[string]fact
	objects                                      map[types.Object]string
	members                                      map[*classDecl]map[string]string
	classes                                      map[*classDecl]string
	top                                          map[string]string
	types                                        map[string]fact
	refs, exprs, calls, relations, scopes, diags []fact
}

func sourceName(root, path string, tests bool) (string, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path = filepath.Clean(path)
	rel, e := filepath.Rel(root, path)
	if e != nil || !filepath.IsLocal(rel) || filepath.Ext(path) != ".ghi" {
		return "", fmt.Errorf("invalid project source %q", path)
	}
	dir := root
	for i, part := range strings.Split(filepath.ToSlash(rel), "/") {
		dir = filepath.Join(dir, part)
		if strings.HasPrefix(part, ".") || part == "vendor" || part == "bin" || part == "node_modules" || i == 0 && part == "tests" && !tests || strings.HasPrefix(filepath.ToSlash(rel), "tests/fixtures/") {
			return "", fmt.Errorf("excluded source %q", rel)
		}
		if st, err := os.Lstat(dir); err == nil && st.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("symlink in source path")
		}
	}
	return path, nil
}
func AnalyzeSemantic(ctx context.Context, project string, r SemanticRequest) (result fact, failure error) {
	defer func() {
		if reason := recover(); reason != nil {
			result = nil
			failure = fmt.Errorf("semantic analysis failed: %v", reason)
		}
	}()
	if r.SchemaVersion != 1 {
		return nil, fmt.Errorf("expected schemaVersion 1")
	}
	root, e := filepath.Abs(project)
	if e != nil {
		return nil, e
	}
	s := &snapshot{skip: r.skip, pos: -1, symbols: map[string]fact{}, objects: map[types.Object]string{}, members: map[*classDecl]map[string]string{}, classes: map[*classDecl]string{}, top: map[string]string{}, types: map[string]fact{}}
	overlays := map[string][]byte{}
	for k, v := range r.Overlays {
		path, err := sourceName(root, k, r.Tests)
		if err != nil {
			return nil, err
		}
		if _, exists := overlays[path]; exists {
			return nil, fmt.Errorf("duplicate overlay %s", path)
		}
		overlays[path] = []byte(v)
	}
	originals := map[string][]byte{}
	s.originals = originals
	if r.Cursor != nil {
		path, err := sourceName(root, r.Cursor.File, r.Tests)
		if err != nil {
			return nil, err
		}
		b, ok := overlays[path]
		if !ok {
			b, err = os.ReadFile(path)
			if err != nil {
				return nil, err
			}
		}
		pos := r.Cursor.Offset
		if pos < 0 || pos > len(b) || !utf8.Valid(b[:pos]) {
			return nil, fmt.Errorf("invalid cursor offset")
		}
		s.cursor = path
		s.pos = pos
		overlays[path] = b
		if pos > 0 && b[pos-1] == '.' && (pos == len(b) || strings.ContainsRune(" \r\n\t})],", rune(b[pos]))) {
			originals[path] = b
			fixed := append([]byte(nil), b...)
			fixed[pos-1] = ' '
			// Close nested calls before an implicit semicolon can be inserted.
			// Lexing keeps delimiters in strings and comments out of the stack.
			if len(strings.TrimSpace(string(b[pos:]))) == 0 {
				ts, _ := lexSource(path, fixed[:pos])
				var stack []byte
				for _, t := range ts {
					switch t.Kind {
					case token.LBRACE:
						stack = append(stack, '}')
					case token.LPAREN:
						stack = append(stack, ')')
					case token.LBRACK:
						stack = append(stack, ']')
					case token.RBRACE, token.RPAREN, token.RBRACK:
						if n := len(stack); n > 0 && stack[n-1] == t.Kind.String()[0] {
							stack = stack[:n-1]
						}
					}
				}
				fixed = fixed[:pos]
				for i := len(stack) - 1; i >= 0; i-- {
					fixed = append(fixed, stack[i])
				}
				fixed = append(fixed, b[pos:]...)
			}
			overlays[path] = fixed
			s.diags = append(s.diags, fact{"file": path, "start": pos - 1, "end": pos, "code": "incomplete_selector", "severity": "error", "message": "Expected a member name"})
		}
	}
	s.response = fact{"schemaVersion": 1, "capabilities": []string{"symbols", "references", "types", "completion", "localRename", "classRename", "methodRename", "fileMoves", "goMembers", "overlays", "tests"}, "complete": false}
	p, e := loadProjectSnapshot(root, r.Tests, overlays, s)
	if e != nil {
		s.diagnose(e)
		return s.finish(r), nil
	}
	s.p = p
	p.AnalysisNarrow = map[*ast.Ident]bool{}
	hash := sha256.New()
	fmt.Fprintf(hash, "tests=%t\n", r.Tests)
	files := []fact{}
	for _, ns := range p.Ordered {
		sort.SliceStable(ns.Files, func(i, j int) bool { return ns.Files[i].Path < ns.Files[j].Path })
		for _, f := range ns.Files {
			src := f.Source
			if b, ok := originals[f.Path]; ok {
				src = b
			}
			digest := fmt.Sprintf("%x", sha256.Sum256(src))
			fmt.Fprintf(hash, "%s\x00%s\n", f.Path, digest)
			files = append(files, fact{"file": f.Path, "sha256": digest, "namespace": ns.Name, "test": f.Test})
			ts, _ := lexSource(f.Path, src)
			d := &document{imports: append([]selectedTypeImport{}, f.Unit.TypeImports...), f: f, ns: ns, path: f.Path, source: src, tokens: ts, candidates: p.expressionCandidates(f), at: map[int]ast.Expr{}, defs: map[int]string{}}
			for expr, span := range d.candidates {
				if _, ok := expr.(*ast.Ident); ok {
					d.at[span[0]] = expr
				}
			}
			s.docs = append(s.docs, d)
		}
	}
	s.response["files"] = files
	s.response["snapshotId"] = fmt.Sprintf("%x", hash.Sum(nil))
	if r.SnapshotID != "" && s.response["snapshotId"] != r.SnapshotID {
		return nil, fmt.Errorf("stale snapshot")
	}
	p.AnalyzeTypes = true

	workspace, err := os.MkdirTemp("", "ghi-semantic-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(workspace)
	goPath, err := (toolchain.Manager{}).Ensure(ctx)
	if err != nil {
		return nil, err
	}
	if err = p.prepareGeneration(ctx, workspace, goPath); err == nil {
		err = p.lower(ctx, goPath, workspace)
	}
	if verification := p.verifyDependencies(); verification != nil {
		err = verification
	}
	if err != nil && !(len(originals) > 0 && strings.Contains(err.Error(), "is not used") && strings.Contains(err.Error(), s.cursor)) {
		s.diagnose(p.sourceError(err))
	}
	for _, d := range s.docs {
		s.declarations(d)
	}
	if p.AnalysisInfo != nil {
		if p.Runtime != nil {
			f := p.Runtime.Files[0]
			ts, _ := lexSource(f.Path, []byte(runtimeClasses))
			s.declarations(&document{f: f, ns: p.Runtime, path: f.Path, tokens: ts, defs: map[int]string{}})
			for _, sym := range s.symbols {
				if sym["namespace"] == runtimeNamespace {
					sym["synthetic"] = true
					for _, k := range []string{"file", "start", "end", "declarationStart", "declarationEnd"} {
						delete(sym, k)
					}
				}
			}
		}
		for _, d := range s.docs {
			s.locals(d)
		}
		for _, d := range s.docs {
			s.index(d)
		}
		s.link()
		s.response["complete"] = len(s.diags) == 0
		unresolved := 0
		for _, ref := range s.refs {
			if ref["status"] != "resolved" {
				unresolved++
			}
		}
		s.response["unresolvedCount"] = unresolved
		s.response["referencesComplete"] = len(s.diags) == 0 && unresolved == 0
	}
	out := s.finish(r)
	if r.Rename != "" && out["complete"] == true {
		out["rename"] = s.propose(ctx, root, r)
	}
	return out, nil
}

func (s *snapshot) diagnose(e error) {
	msg := e.Error()
	path := ""
	start, end := 0, 0
	for _, d := range s.docs {
		if i := strings.Index(msg, d.path+":"); i >= 0 {
			path = d.path
			var line, col int
			fmt.Sscanf(msg[i+len(path)+1:], "%d:%d", &line, &col)
			if line > 0 {
				start = len(d.source)
				end = start
			}
			for _, t := range d.tokens {
				if t.Start <= len(d.source) && t.Line == line && t.Start-strings.LastIndexByte(string(d.source[:t.Start]), 10) >= col {
					start = t.Start
					end = min(t.End, len(d.source))
					break
				}
			}
			break
		}
	}
	s.diags = append(s.diags, fact{"code": "compiler", "severity": "error", "file": path, "start": start, "end": end, "message": msg})
}
func (d *document) span(i int) fact {
	t := d.tokens[i]
	return fact{"file": d.path, "start": t.Start, "end": t.End}
}
func (d *document) word(i int) string {
	if i < 0 || i >= len(d.tokens) {
		return ""
	}
	t := d.tokens[i]
	if t.Text != "" {
		return t.Text
	}
	return t.Kind.String()
}
func (d *document) find(word string, line int) int {
	for i, t := range d.tokens {
		if t.Line >= line && t.Text == word && d.defs[t.Start] == "" {
			return i
		}
	}
	return -1
}
func (s *snapshot) add(d *document, i int, kind, owner, visibility string) string {
	if i < 0 {
		return ""
	}
	t := d.tokens[i]
	id := fmt.Sprintf("%s#%d", d.path, t.Start)
	v := d.span(i)
	v["name"] = t.Text
	v["kind"] = kind
	v["namespace"] = d.ns.Name
	v["owner"] = owner
	v["visibility"] = visibility
	v["symbolId"] = id
	v["synthetic"] = false
	first := i
	for first > 0 {
		switch d.word(first - 1) {
		case "class", "func", "interface", "enum", "type", "var", "const", "abstract", "override", "static", "final", "private", "protected", "public", "readonly":
			first--
			continue
		}
		break
	}
	v["declarationStart"] = d.tokens[first].Start
	v["declarationEnd"] = t.End
	switch kind {
	case "class", "interface", "enum", "method", "func", "constructor":
		for j := i + 1; j < len(d.tokens); j++ {
			if d.tokens[j].Kind == token.SEMICOLON || d.tokens[j].Kind == token.RBRACE {
				v["declarationEnd"] = d.tokens[j-1].End
				break
			}
			if d.tokens[j].Kind == token.LBRACE {
				if end, err := match(d.path, d.tokens, j, token.LBRACE, token.RBRACE); err == nil {
					v["declarationEnd"] = d.tokens[end].End
				}
				break
			}
		}
	}
	s.symbols[id] = v
	d.defs[t.Start] = id
	return id
}
func (s *snapshot) declarations(d *document) {
	info := s.p.AnalysisInfo
	if info == nil {
		info = &types.Info{}
	}
	for _, decl := range d.f.Unit.orderedDeclarations() {
		i := d.find(decl.Name, decl.Line)
		if i < 0 {
			continue
		}
		id := s.add(d, i, decl.Kind, "", decl.Visibility)
		s.top[d.ns.Name+"."+decl.Name] = id
		if pkg := s.p.AnalysisPackages[namespacePath(d.ns)]; pkg != nil {
			o := pkg.Scope().Lookup(decl.Name)
			if o == nil {
				o = pkg.Scope().Lookup(namespaceExportName(decl.Name))
			}
			s.bind(d, id, o)
		}
		if fn, ok := decl.Node.(*ast.FuncDecl); ok {
			s.bind(d, id, info.Defs[fn.Name])
		}
	}
	for _, enum := range d.f.Unit.Enums {
		owner := s.top[d.ns.Name+"."+enum.Name]
		for _, item := range enum.Cases {
			id := s.add(d, d.find(item.Name, item.Line), "enumCase", owner, "public")
			if id != "" {
				s.top[d.ns.Name+"."+enum.Name+"."+item.Name] = id
				s.symbols[id]["typeId"] = s.symbols[owner]["typeId"]
			}
		}
	}
	for _, c := range d.f.Unit.Classes {
		owner := s.top[d.ns.Name+"."+c.Name]
		s.classes[c] = owner
		if symbol := s.symbols[owner]; symbol != nil {
			symbol["abstract"] = c.Abstract
			symbol["final"] = c.Final
		}
		if c.TypeParams != nil {
			for _, field := range c.TypeParams.List {
				for _, name := range field.Names {
					id := s.add(d, d.find(name.Name, c.Line), "typeParameter", owner, "local")
					if id != "" {
						s.symbols[id]["constraint"] = expressionText(field.Type)
					}
				}
			}
		}
		m := map[string]string{}
		s.members[c] = m
		for _, field := range c.Fields {
			i := -1
			for j, t := range d.tokens {
				if t.Line < c.Line || t.Text != field.Name || d.defs[t.Start] != "" {
					continue
				}
				switch d.word(j - 1) {
				case "public", "private", "protected", "readonly", "static", "{", "\n", ";":
					i = j
				}
				if i >= 0 {
					break
				}
			}
			id := s.add(d, i, "field", owner, field.Visibility)
			if id == "" {
				continue
			}
			m[field.Name] = id
			v := s.symbols[id]
			v["static"] = field.Static
			v["promoted"] = field.Promoted
			v["readonly"] = field.Readonly
			v["type"] = expressionText(field.Type)
			if pkg := s.p.AnalysisPackages[namespacePath(d.ns)]; pkg != nil {
				if o := pkg.Scope().Lookup(c.Name); o != nil {
					if get, _, _ := types.LookupFieldOrMethod(o.Type(), false, pkg, fieldGet(field)); get != nil {
						if sig, ok := get.Type().(*types.Signature); ok && sig.Results().Len() == 1 {
							v["typeId"] = s.typeID(d, sig.Results().At(0).Type())
							s.objects[get] = id
						}
					}
				}
			}
		}
		for _, fn := range append(append([]*functionDecl{}, c.Methods...), c.Constructor) {
			if fn == nil || fn.Node == nil {
				continue
			}
			name := fn.Name
			if name == "ghi_map" {
				name = "map"
			}
			kind := "method"
			if fn == c.Constructor {
				name = "constructor"
				kind = "constructor"
			}
			for j, t := range d.tokens {
				if t.Line >= c.Line && d.word(j) == name && (kind == "constructor" || d.word(j-1) == "func") {
					id := s.add(d, j, kind, owner, fn.Visibility)
					m[name] = id
					s.symbols[id]["name"] = name
					s.symbols[id]["static"] = fn.Static
					if fn.MethodParams != nil {
						for _, field := range fn.MethodParams.List {
							for _, name := range field.Names {
								key := s.add(d, d.find(name.Name, t.Line), "typeParameter", id, "local")
								if key != "" {
									s.symbols[key]["constraint"] = expressionText(field.Type)
								}
							}
						}
					}
					s.symbols[id]["override"] = fn.Override
					s.symbols[id]["abstract"] = fn.Abstract
					s.symbols[id]["final"] = fn.Final
					s.bind(d, id, info.Defs[fn.Node.Name])
					if c.Interface {
						var signature *types.Signature
						if pkg := s.p.AnalysisPackages[namespacePath(d.ns)]; pkg != nil {
							if o := pkg.Scope().Lookup(c.Name); o != nil {
								method, _, _ := types.LookupFieldOrMethod(o.Type(), false, pkg, "GhiM_"+name)
								if method != nil {
									s.bind(d, id, method)
									signature, _ = method.Type().(*types.Signature)
								}
							}
						}
						pos, k := j+1, 0
						for _, param := range fn.Node.Type.Params.List {
							for _, n := range param.Names {
								for pos < len(d.tokens) && d.tokens[pos].Start < s.symbols[id]["declarationEnd"].(int) && d.word(pos) != n.Name {
									pos++
								}
								if pos < len(d.tokens) && d.word(pos) == n.Name && d.tokens[pos].Start < s.symbols[id]["declarationEnd"].(int) {
									pid := s.add(d, pos, "parameter", id, "local")
									if signature != nil && k < signature.Params().Len() {
										s.bind(d, pid, signature.Params().At(k))
									}
									pos++
								}
								k++
							}
						}
					}
					break
				}
			}
		}
	}
}
func (s *snapshot) bind(d *document, id string, o types.Object) {
	if o == nil || id == "" {
		return
	}
	s.objects[o] = id
	typValue := o.Type()
	if sig, ok := typValue.(*types.Signature); ok && sig.Params().Len() > 0 && sig.Params().At(0).Name() == "ghi_receiver" {
		params := []*types.Var{}
		for j := 1; j < sig.Params().Len(); j++ {
			params = append(params, sig.Params().At(j))
		}
		typValue = types.NewSignatureType(nil, nil, nil, types.NewTuple(params...), sig.Results(), sig.Variadic())
	}
	if typ := s.typeID(d, typValue); typ != "" {
		s.symbols[id]["typeId"] = typ
	}
}
func (s *snapshot) typeID(d *document, t types.Type) string {
	if t == nil || t == types.Typ[types.Invalid] {
		return ""
	}
	label := s.p.analysisType(t, d.f, d.ns)
	if label == "" || strings.Contains(label, "invalid type") {
		return ""
	}
	id := d.ns.Name + ":" + types.TypeString(t, func(pkg *types.Package) string { return pkg.Path() })
	if param, ok := t.(*types.TypeParam); ok {
		id += fmt.Sprintf("#%d", param.Obj().Pos())
	}
	if s.p.NullableOrigins[t] {
		id = "?" + id
	}
	if s.types[id] != nil {
		return id
	}
	v := fact{"typeId": id, "display": label, "kind": "named", "nullable": strings.HasPrefix(label, "?")}
	s.types[id] = v
	slots := func(tuple *types.Tuple) []string {
		ids := []string{}
		for i := 0; i < tuple.Len(); i++ {
			ids = append(ids, s.typeID(d, tuple.At(i).Type()))
		}
		return ids
	}
	switch x := types.Unalias(t).(type) {
	case *types.Basic:
		v["kind"] = "basic"
	case *types.Pointer:
		v["kind"] = "pointer"
		v["element"] = s.typeID(d, x.Elem())
	case *types.Slice:
		v["kind"] = "slice"
		v["element"] = s.typeID(d, x.Elem())
	case *types.Map:
		v["kind"] = "map"
		v["key"] = s.typeID(d, x.Key())
		v["element"] = s.typeID(d, x.Elem())
	case *types.Tuple:
		v["kind"] = "tuple"
		v["slots"] = slots(x)
	case *types.Signature:
		v["kind"] = "function"
		v["parameters"] = slots(x.Params())
		v["results"] = slots(x.Results())
		v["variadic"] = x.Variadic()
	case *types.TypeParam:
		v["kind"] = "parameter"
		v["constraint"] = s.typeID(d, x.Constraint())
	case *types.Named:
		if symbol := s.objects[x.Obj()]; symbol != "" {
			v["symbolId"] = symbol
		}
		args := []string{}
		for i := 0; i < x.TypeArgs().Len(); i++ {
			args = append(args, s.typeID(d, x.TypeArgs().At(i)))
		}
		v["arguments"] = args
	}
	return id
}
