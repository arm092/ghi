package compiler

import (
	"fmt"
	"go/ast"
	"go/token"
)

type promotion struct {
	index      int
	visibility string
	readonly   bool
}

// Blank only modifier bytes so type diagnostics keep their source positions.
func promotedParameters(text string) (string, []promotion, error) {
	data := []byte(text)
	ts, err := lexSource("constructor", data)
	if err != nil {
		return "", nil, err
	}
	var out []promotion
	index, depth := 0, 0
	first := true
	for i, t := range ts {
		if first && (t.Text == "public" || t.Text == "protected" || t.Text == "private") {
			p := promotion{index: index, visibility: t.Text}
			erase(data, t.Start, t.End)
			if i+2 < len(ts) && ts[i+1].Text == "readonly" && ts[i+2].Kind == token.IDENT && i+3 < len(ts) && ts[i+3].Kind != token.COMMA && ts[i+3].Kind != token.SEMICOLON && ts[i+3].Kind != token.ASSIGN {
				p.readonly = true
				erase(data, ts[i+1].Start, ts[i+1].End)
			}
			out = append(out, p)
		}
		first = false
		switch t.Kind {
		case token.LPAREN, token.LBRACK, token.LBRACE:
			depth++
		case token.RPAREN, token.RBRACK, token.RBRACE:
			depth--
		case token.COMMA:
			if depth == 0 {
				index++
				first = true
			}
		}
	}
	return string(data), out, nil
}

func (c *classDecl) promote(fn *functionDecl, ps []promotion, names map[string]bool) error {
	if len(ps) == 0 {
		return nil
	}
	var assignments []ast.Stmt
	for _, p := range ps {
		if p.index >= len(fn.Node.Type.Params.List) {
			return fmt.Errorf("missing promoted parameter")
		}
		param := fn.Node.Type.Params.List[p.index]
		id := param.Names[0]
		if _, variadic := param.Type.(*ast.Ellipsis); variadic || id.Name == "_" {
			return fmt.Errorf("promotion requires a named non-variadic parameter")
		}
		if names[id.Name] {
			return fmt.Errorf("duplicate member %s", id.Name)
		}
		names[id.Name] = true
		copies := map[ast.Node]ast.Node{}
		typ := cloneSpecializationNode(param.Type, copies).(ast.Expr)
		origins := map[*ast.StarExpr]token.Position{}
		for copy, original := range copies {
			if star, ok := copy.(*ast.StarExpr); ok {
				origins[star] = fn.ParameterOrigins[original.(*ast.StarExpr)]
			}
		}
		c.Fields = append(c.Fields, &fieldDecl{Name: id.Name, Visibility: p.visibility, Readonly: p.readonly, Promoted: true, Owner: c, Type: typ, TypeOrigins: origins})
		field := &ast.SelectorExpr{X: &ast.Ident{Name: "this", NamePos: id.Pos()}, Sel: &ast.Ident{Name: id.Name, NamePos: id.Pos()}}
		assignments = append(assignments, &ast.AssignStmt{Lhs: []ast.Expr{field}, Tok: token.ASSIGN, TokPos: id.Pos(), Rhs: []ast.Expr{&ast.Ident{Name: id.Name, NamePos: id.Pos()}}})
	}
	body := fn.Node.Body.List
	at := 0
	for i, s := range body {
		if e, ok := s.(*ast.ExprStmt); ok {
			if _, ok := callNamed(e.X, "parent"); ok {
				at = i + 1
				break
			}
		}
	}
	fn.Node.Body.List = append(body[:at:at], append(assignments, body[at:]...)...)
	return nil
}
