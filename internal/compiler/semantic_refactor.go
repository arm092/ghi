package compiler

import (
	"context"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Consult the checker for Go members, including embedded fields and promoted methods.
func (s *snapshot) goMembers(d *document, i int) []string {
	info := s.p.AnalysisInfo
	ident, _ := d.at[d.tokens[i].Start].(*ast.Ident)
	ids := []string{}
	add := func(obj types.Object) {
		if obj != nil && obj.Exported() {
			if key := s.external(d, obj); key != "" {
				ids = append(ids, key)
			}
		}
	}
	if pkg, ok := info.Uses[ident].(*types.PkgName); ok {
		scope := pkg.Imported().Scope()
		for _, name := range scope.Names() {
			add(scope.Lookup(name))
		}
		return ids
	}
	t := d.ends[d.tokens[i].End]
	if t == nil && ident != nil {
		t = info.TypeOf(ident)
	}
	if t == nil {
		return ids
	}
	visited := map[types.Type]bool{}
	names := map[string]bool{}
	var visit func(types.Type)
	visit = func(typ types.Type) {
		if ptr, ok := types.Unalias(typ).(*types.Pointer); ok {
			typ = ptr.Elem()
		}
		if visited[typ] {
			return
		}
		visited[typ] = true
		if st, ok := typ.Underlying().(*types.Struct); ok {
			for j := 0; j < st.NumFields(); j++ {
				field := st.Field(j)
				names[field.Name()] = true
				if field.Embedded() {
					visit(field.Type())
				}
			}
		}
	}
	visit(t)
	addressable := ident != nil && info.Types[ident].Addressable()
	mt := t
	if _, pointer := types.Unalias(t).(*types.Pointer); !pointer && addressable {
		if _, iface := t.Underlying().(*types.Interface); !iface {
			mt = types.NewPointer(t)
		}
	}
	methods := types.NewMethodSet(mt)
	for j := 0; j < methods.Len(); j++ {
		names[methods.At(j).Obj().Name()] = true
	}
	for name := range names {
		obj, _, _ := types.LookupFieldOrMethod(t, addressable, nil, name)
		add(obj)
	}
	return ids
}

func (s *snapshot) propose(ctx context.Context, root string, r SemanticRequest) fact {
	deny := func(reason string) fact { return fact{"allowed": false, "reason": reason} }
	target := s.response["targetSymbolId"].(string)
	sym := s.symbols[target]
	kind := sym["kind"]
	if kind != "local" && kind != "class" && kind != "method" {
		return deny("Select a project class, method or local variable")
	}
	old := sym["name"].(string)
	name := r.Rename
	if !token.IsIdentifier(name) || name == "_" || name == old || strings.Contains(" class namespace enum constructor new parent this private public protected static abstract match throw catch try readonly final override extends implements as ", " "+name+" ") {
		return deny("Invalid or unchanged identifier")
	}
	family := map[string]bool{target: true}
	if kind == "method" {
		for changed := true; changed; {
			changed = false
			for _, edge := range s.relations {
				a, b := edge["from"].(string), edge["to"].(string)
				if family[a] != family[b] && s.symbols[a]["kind"] == "method" && s.symbols[b]["kind"] == "method" {
					family[a] = true
					family[b] = true
					changed = true
				}
			}
		}
	}
	updated := SemanticRequest{SchemaVersion: 1, Tests: r.Tests, Overlays: map[string]string{}}
	moves, edits := []fact{}, []fact{}
	file := sym["file"].(string)
	dest := file
	if kind == "class" && filepath.Base(file) == sourceTypeFilename(old) {
		dest = filepath.Join(filepath.Dir(file), sourceTypeFilename(name))
		if dest != file {
			if _, err := os.Lstat(dest); !os.IsNotExist(err) {
				return deny("Destination exists or cannot be checked")
			}
			moves = append(moves, fact{"from": file, "to": dest})
			updated.skip = file
		}
	}
	// Remap each declaration and use to its post-edit byte offset, including file moves.
	type location struct {
		file string
		pos  int
	}
	expected := map[location]location{}
	defs := map[string]location{}
	uses := map[location]string{}
	bindings := map[location]string{}
	for _, ref := range s.refs {
		loc := location{ref["file"].(string), ref["start"].(int)}
		bindings[loc] = ref["symbolId"].(string)
	}
	for id := range family {
		decl := s.symbols[id]
		if decl["synthetic"] == true {
			return deny("External declaration")
		}
		if _, err := sourceName(root, decl["file"].(string), r.Tests); err != nil {
			return deny("External declaration")
		}
	}
	for _, d := range s.docs {
		if _, err := sourceName(root, d.path, r.Tests); err != nil {
			continue
		}
		path := d.path
		if path == file {
			path = dest
		} else if strings.EqualFold(path, dest) {
			return deny("Destination is occupied")
		}
		var b strings.Builder
		prev := 0
		for _, t := range d.tokens {
			if t.Kind != token.IDENT && t.Kind != token.MAP {
				continue
			}
			id := d.defs[t.Start]
			declaration := id != ""
			if !declaration {
				id = bindings[location{d.path, t.Start}]
			}
			if (kind != "local" || d.path == file) && d.wordAt(t) == name {
				return deny("Potential name conflict")
			}
			if !family[id] {
				if d.wordAt(t) == old && id == "" && (kind != "local" || d.path == file) {
					return deny("Incomplete bindings for this name")
				}
				continue
			}
			loc := location{path, b.Len() + t.Start - prev}
			if declaration {
				defs[id] = loc
			} else {
				uses[loc] = id
			}
			// Class aliases and implicit this/parent references keep their original spelling.
			if d.wordAt(t) != old {
				continue
			}
			b.Write(d.source[prev:t.Start])
			b.WriteString(name)
			prev = t.End
			edits = append(edits, fact{"file": d.path, "start": t.Start, "end": t.End, "text": name})
		}
		b.Write(d.source[prev:])
		updated.Overlays[path] = b.String()
	}
	if len(defs) != len(family) {
		return deny("Missing declaration range")
	}
	for loc, id := range uses {
		expected[loc] = defs[id]
	}
	out, err := AnalyzeSemantic(ctx, root, updated)
	if err != nil || out["complete"] != true {
		return deny("Renamed project did not pass analysis")
	}
	newIDs := map[string]location{}
	for _, v := range out["symbols"].([]fact) {
		if v["synthetic"] == true || v["kind"] != kind || v["name"] != name {
			continue
		}
		loc := location{v["file"].(string), v["start"].(int)}
		for _, want := range defs {
			if loc == want {
				newIDs[v["symbolId"].(string)] = loc
			}
		}
	}
	if len(newIDs) != len(defs) {
		return deny("Declaration changed identity")
	}
	for _, ref := range out["references"].([]fact) {
		if to, ok := newIDs[ref["symbolId"].(string)]; ok {
			loc := location{ref["file"].(string), ref["start"].(int)}
			if expected[loc] != to {
				return deny("Reference would change binding")
			}
			delete(expected, loc)
		}
	}
	if len(expected) > 0 {
		return deny(fmt.Sprintf("Could not verify %d references", len(expected)))
	}
	sort.Slice(edits, func(i, j int) bool {
		if edits[i]["file"] != edits[j]["file"] {
			return edits[i]["file"].(string) < edits[j]["file"].(string)
		}
		return edits[i]["start"].(int) > edits[j]["start"].(int)
	})
	return fact{"allowed": true, "edits": edits, "fileMoves": moves}
}
func (d *document) wordAt(t lexeme) string {
	if t.Text == "" {
		return t.Kind.String()
	}
	return t.Text
}
