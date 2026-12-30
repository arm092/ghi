package compiler

import (
	"fmt"
	"go/ast"
	"go/token"
	"sort"
	"strings"
)

type namespaceDeclaration struct {
	Name, Kind, Visibility string
	Line                   int
	Node                   ast.Node
	Type                   ast.Expr
}

// Erasing only contextual modifiers preserves original editor/source positions.
func extractNamespaceVisibility(filename string, source []byte) ([]byte, map[string]string, error) {
	ts, err := lexSource(filename, source)
	if err != nil {
		return nil, nil, err
	}
	data := append([]byte(nil), source...)
	marks := map[string]string{}
	braces, parens, brackets := 0, 0, 0
	for i, t := range ts {
		start := i == 0 || ts[i-1].Kind == token.SEMICOLON || ts[i-1].Kind == token.RBRACE
		if braces == 0 && parens == 0 && brackets == 0 && start && (t.Text == "public" || t.Text == "private" || t.Text == "protected") {
			j := i
			for j < len(ts) && (ts[j].Text == "public" || ts[j].Text == "private" || ts[j].Text == "protected") {
				j++
			}
			kind := j
			if kind < len(ts) && (ts[kind].Text == "abstract" || ts[kind].Text == "final") {
				kind++
			}
			if kind >= len(ts) {
				continue
			}
			switch ts[kind].Text {
			case "class", "interface", "enum", "func", "type", "const", "var":
			default:
				continue
			}
			if t.Text == "protected" {
				return nil, nil, fmt.Errorf("%s:%d: protected is only valid on class members", filename, t.Line)
			}
			if j != i+1 {
				return nil, nil, fmt.Errorf("%s:%d: duplicate namespace visibility modifier", filename, t.Line)
			}
			if kind+1 >= len(ts) {
				return nil, nil, fmt.Errorf("%s:%d: expected declaration after %s", filename, t.Line, t.Text)
			}
			name := ts[kind+1]
			if name.Kind == token.IDENT {
				marks[name.Text] = t.Text
			} else if name.Kind == token.LPAREN && (ts[kind].Kind == token.TYPE || ts[kind].Kind == token.CONST || ts[kind].Kind == token.VAR) {
				end, e := match(filename, ts, kind+1, token.LPAREN, token.RPAREN)
				if e != nil {
					return nil, nil, e
				}
				depth, first := 0, true
				for k := kind + 2; k < end; k++ {
					x := ts[k]
					if depth == 0 && first && x.Kind == token.IDENT {
						marks[x.Text] = t.Text
						first = false
					}
					if depth == 0 && x.Kind == token.SEMICOLON {
						first = true
					}
					switch x.Kind {
					case token.LPAREN, token.LBRACK, token.LBRACE:
						depth++
					case token.RPAREN, token.RBRACK, token.RBRACE:
						depth--
					}
				}
			} else {
				return nil, nil, fmt.Errorf("%s:%d: namespace visibility requires a named declaration", filename, t.Line)
			}
			erase(data, t.Start, ts[j].Start)
		}
		switch t.Kind {
		case token.LBRACE:
			braces++
		case token.RBRACE:
			braces--
		case token.LPAREN:
			parens++
		case token.RPAREN:
			parens--
		case token.LBRACK:
			brackets++
		case token.RBRACK:
			brackets--
		}
	}
	return data, marks, nil
}

func recordNamespaceDeclarations(fset *token.FileSet, tree *ast.File, unit *unit, marks map[string]string) {
	unit.Declarations = map[string]*namespaceDeclaration{}
	add := func(name, kind string, line int, node ast.Node, typ ast.Expr, visibility string) {
		if visibility == "" {
			visibility = marks[name]
		}
		if visibility == "" {
			visibility = "private"
		}
		key := name
		if name == "_" {
			key = fmt.Sprintf("\x00blank%d", len(unit.Declarations))
		}
		unit.Declarations[key] = &namespaceDeclaration{name, kind, visibility, line, node, typ}
	}
	for _, c := range unit.Classes {
		kind := "class"
		if c.Interface {
			kind = "interface"
		}
		add(c.Name, kind, c.Line, nil, nil, "")
	}
	for _, e := range unit.Enums {
		add(e.Name, "enum", e.Line, nil, nil, "")
	}
	for _, decl := range tree.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				add(d.Name.Name, "func", fset.Position(d.Pos()).Line, d, nil, "")
			}
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				continue
			}
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					add(s.Name.Name, "type", fset.Position(s.Pos()).Line, s, s.Type, "")
				case *ast.ValueSpec:
					visibility := ""
					if len(s.Names) > 0 {
						visibility = marks[s.Names[0].Name]
					}
					for _, name := range s.Names {
						add(name.Name, d.Tok.String(), fset.Position(name.Pos()).Line, s, s.Type, visibility)
					}
				}
			}
		}
	}
}

func (ns *namespace) declaration(name string) (*namespaceDeclaration, *sourceFile) {
	for _, file := range ns.Files {
		if d := file.Unit.Declarations[name]; d != nil {
			return d, file
		}
	}
	return nil, nil
}
func (ns *namespace) publicDeclaration(name string) bool {
	d, f := ns.declaration(name)
	return d != nil && (d.Visibility == "public" || f.Unit.Native)
}
func (u *unit) orderedDeclarations() []*namespaceDeclaration {
	r := make([]*namespaceDeclaration, 0, len(u.Declarations))
	for _, d := range u.Declarations {
		r = append(r, d)
	}
	sort.Slice(r, func(i, j int) bool {
		if r[i].Line != r[j].Line {
			return r[i].Line < r[j].Line
		}
		return r[i].Name < r[j].Name
	})
	return r
}

const namespaceExportPrefix = "GhiExport_"
const namespaceRefPrefix = "GhiExportRef_"

func namespaceExportName(name string) string {
	if ast.IsExported(name) {
		return name
	}
	return namespaceExportPrefix + name
}
func sourceNamespaceName(name string) string { return strings.TrimPrefix(name, namespaceExportPrefix) }
