package compiler

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

const namedPrefix = "ghi_named_"

// Only a label at the start of an argument is special. Colons inside
// composite literals, slices, branches and normalized ternaries stay intact.
func normalizeNamed(filename string, src []byte, m *coverageSourceMap) ([]byte, error) {
	if !bytes.Contains(src, []byte(":")) {
		return src, nil
	}
	ts, err := lexSource(filename, src)
	if err != nil {
		return nil, err
	}
	type frame struct {
		kind          token.Token
		start, marked bool
	}
	var stack []frame
	var edits []sourceEdit
	for i, t := range ts {
		if len(stack) > 0 {
			f := &stack[len(stack)-1]
			if f.kind == token.LPAREN {
				if t.Kind == token.COMMA || t.Kind == token.RPAREN {
					if f.marked {
						edits = append(edits, sourceEdit{t.Start, t.Start, ")"})
						f.marked = false
					}
					f.start = true
				} else {
					if f.start && t.Kind == token.IDENT && i+1 < len(ts) && ts[i+1].Kind == token.COLON {
						edits = append(edits, sourceEdit{t.Start, t.Start, namedPrefix}, sourceEdit{ts[i+1].Start, ts[i+1].End, "("})
						f.marked = true
					}
					f.start = false
				}
			}
		}
		switch t.Kind {
		case token.LPAREN, token.LBRACK, token.LBRACE:
			stack = append(stack, frame{kind: t.Kind, start: true})
		case token.RPAREN, token.RBRACK, token.RBRACE:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if len(edits) == 0 {
		return src, nil
	}
	if m != nil {
		m.apply(src, edits)
	}
	var buf bytes.Buffer
	off := 0
	for _, e := range edits {
		buf.Write(src[off:e.start])
		buf.WriteString(e.text)
		off = e.end
	}
	buf.Write(src[off:])
	return buf.Bytes(), nil
}

func namedArgument(expr ast.Expr) (string, *ast.CallExpr) {
	if c, ok := expr.(*ast.CallExpr); ok {
		if id, ok := c.Fun.(*ast.Ident); ok && strings.HasPrefix(id.Name, namedPrefix) {
			return strings.TrimPrefix(id.Name, namedPrefix), c
		}
	}
	return "", nil
}

func bindNamed(file *sourceFile, call *ast.CallExpr, fn *functionDecl, receiver int, transform func(ast.Expr) ast.Expr) (bool, error) {
	first := -1
	for i, a := range call.Args {
		if _, marker := namedArgument(a); marker != nil {
			first = i
			break
		}
	}
	if first < 0 {
		return false, nil
	}
	params := fn.Node.Type.Params.List
	if len(params) > 0 && len(params[0].Names) == 1 && params[0].Names[0].Name == "this" && fn.Owner != nil {
		params = params[1:]
	}
	slots := make(map[string]int)
	for i, p := range params {
		if len(p.Names) != 1 {
			return false, fmt.Errorf("named arguments require individually named parameters")
		}
		if _, ok := p.Type.(*ast.Ellipsis); ok {
			return false, fmt.Errorf("named arguments are not supported for variadic calls")
		}
		slots[p.Names[0].Name] = i
	}
	values := make([]ast.Expr, len(params))
	var order []int
	for i, arg := range call.Args[receiver:] {
		name, marker := namedArgument(arg)
		j := i
		if marker != nil {
			var ok bool
			j, ok = slots[name]
			if !ok || name == "_" {
				return false, fmt.Errorf("unknown named argument %s", name)
			}
			if len(marker.Args) != 1 {
				return false, fmt.Errorf("expected value for argument %s", name)
			}
			arg = marker.Args[0]
		} else if i+receiver >= first {
			return false, fmt.Errorf("positional argument after named argument")
		}
		if j >= len(values) {
			return false, fmt.Errorf("too many arguments")
		}
		if values[j] != nil {
			return false, fmt.Errorf("duplicate argument %s", name)
		}
		values[j] = arg
		order = append(order, j)
	}
	for i, v := range values {
		if v == nil {
			d := fn.Defaults[i]
			if d == nil {
				return false, fmt.Errorf("missing required argument %s", params[i].Names[0].Name)
			}
			parsed, err := parser.ParseFile(token.NewFileSet(), "default.ghi", "package defaults\nvar value = "+expressionText(d), 0)
			if err != nil {
				return false, err
			}
			values[i] = transform(parsed.Decls[0].(*ast.GenDecl).Specs[0].(*ast.ValueSpec).Values[0])
			order = append(order, i)
		}
	}
	// A tuple-producing function keeps the target receiver before arguments,
	// including in go/defer statements. Straight-line calls need no wrapper.
	ordered := true
	for i, j := range order {
		if i != j {
			ordered = false
		}
	}
	if ordered {
		call.Args = append(call.Args[:receiver], values...)
		return true, nil
	}
	// Reuse the default-expression transformer on a typed field so class
	// and method type arguments are substituted in the tuple signature.
	relocate := func(t ast.Expr) ast.Expr {
		ast.Inspect(t, func(node ast.Node) bool {
			if id, ok := node.(*ast.Ident); ok && id.Obj != nil && id.Obj.Kind == ast.Typ {
				id.Obj = nil
			}
			return true
		})
		wrapper := &ast.FuncType{Params: &ast.FieldList{List: []*ast.Field{{Type: t}}}}
		return transform(wrapper).(*ast.FuncType).Params.List[0].Type
	}
	ft := &ast.FuncType{Func: call.Pos(), Params: &ast.FieldList{}, Results: &ast.FieldList{}}
	result := &ast.ReturnStmt{Return: call.Pos()}
	args := append([]ast.Expr{}, call.Args[:receiver]...)
	if receiver > 0 {
		// Explicit parent receivers have already been inserted by the compiler.
		typ := relocate(cloneSpecializationNode(fn.Node.Type.Params.List[0].Type, map[ast.Node]ast.Node{}).(ast.Expr))
		ft.Params.List = append(ft.Params.List, &ast.Field{Names: []*ast.Ident{ast.NewIdent("ghi_self")}, Type: typ})
		ft.Results.List = append(ft.Results.List, &ast.Field{Type: typ})
		result.Results = append(result.Results, ast.NewIdent("ghi_self"))
	}
	for i, p := range params {
		origin := fn.File
		if fn.Owner != nil {
			origin = fn.Owner.File
		}
		copies := map[ast.Node]ast.Node{}
		typ := relocate(cloneSpecializationNode(p.Type, copies).(ast.Expr))
		for copy, original := range copies {
			if star, ok := copy.(*ast.StarExpr); ok && origin != nil && origin.Unit.NullableTypes[original.(*ast.StarExpr)] {
				file.Unit.NullableTypes[star] = true
			}
		}
		ft.Results.List = append(ft.Results.List, &ast.Field{Type: typ})
		result.Results = append(result.Results, ast.NewIdent(fmt.Sprintf("ghi_namedValue%d", i)))
	}
	for _, j := range order {
		copies := map[ast.Node]ast.Node{}
		typ := cloneSpecializationNode(ft.Results.List[j+receiver].Type, copies).(ast.Expr)
		for copy, original := range copies {
			if star, ok := copy.(*ast.StarExpr); ok && file.Unit.NullableTypes[original.(*ast.StarExpr)] {
				file.Unit.NullableTypes[star] = true
			}
		}
		ft.Params.List = append(ft.Params.List, &ast.Field{Names: []*ast.Ident{ast.NewIdent(fmt.Sprintf("ghi_namedValue%d", j))}, Type: typ})
		args = append(args, values[j])
	}
	call.Args = []ast.Expr{&ast.CallExpr{Fun: &ast.FuncLit{Type: ft, Body: &ast.BlockStmt{List: []ast.Stmt{result}}}, Args: args}}
	return true, nil
}

func isNamedTuple(e ast.Expr) bool {
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	f, ok := c.Fun.(*ast.FuncLit)
	if !ok || len(f.Type.Params.List) == 0 {
		return false
	}
	names := f.Type.Params.List[0].Names
	return len(names) == 1 && (strings.HasPrefix(names[0].Name, "ghi_namedValue") || names[0].Name == "ghi_self")
}
