package compiler

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
)

func optionalOperator(t formatToken) bool { return t.text == "?." || t.text == "??" || t.text == "??=" }

// A safe selector binds as tightly as an ordinary selector. Coalescing
// binds outside binary operations and associates to the right.
func normalizeOptionalOps(filename string, src []byte, m *coverageSourceMap) ([]byte, error) {
	if !bytes.Contains(src, []byte("?")) {
		return src, nil
	}
	for {
		ts, groups, _, err := ternaryTokens(filename, src)
		if err != nil {
			return nil, err
		}
		op := -1
		for i, t := range ts {
			if optionalOperator(t) {
				op = i
				if t.text == "?." {
					break
				}
			}
		}
		if op < 0 {
			return src, nil
		}
		t := ts[op]
		bad := func() ([]byte, error) {
			return nil, fmt.Errorf("%s: invalid operands for %s", tokenPosition(src, filename, t.start), t.text)
		}
		if op == 0 || op+1 >= len(ts) {
			return bad()
		}
		start, end := op-1, op+1
		var prefix, between, suffix string
		if t.text == "?." {
			if ts[end].kind != token.IDENT {
				return bad()
			}
			for {
				if open, ok := groups[start]; ok && open < start {
					start = open
					if start > 0 && (ts[start-1].kind == token.IDENT || ts[start-1].kind == token.RBRACK || ts[start-1].kind == token.RPAREN) {
						start--
						continue
					}
				}
				if start >= 2 && ts[start-1].kind == token.PERIOD {
					start -= 2
					continue
				}
				break
			}
			if start > 0 && ts[start-1].text == "new" {
				start--
			}
			if end+1 < len(ts) && ts[end+1].kind == token.LBRACK {
				if close, ok := groups[end+1]; ok && close+1 < len(ts) && ts[close+1].kind == token.LPAREN {
					end = close
				}
			}
			if end+1 < len(ts) && ts[end+1].kind == token.LPAREN {
				close, ok := groups[end+1]
				if !ok {
					return bad()
				}
				end = close
			}
			prefix = "(func() ghi_optional_result {ghi_opt := "
			between = "; if ghi_opt == nil {return nil}; return (*ghi_opt)."
			suffix = "})()"
		} else {
			for ; start >= 0; start-- {
				if open, ok := groups[start]; ok && open < start {
					start = open
					continue
				}
				k := ts[start].kind
				if optionalOperator(ts[start]) || k == token.LPAREN || k == token.LBRACK || k == token.LBRACE || k == token.COMMA || k == token.SEMICOLON || k == token.COLON || k == token.RETURN || k == token.IF || k == token.FOR || k == token.SWITCH || k == token.CASE || k == token.RANGE || k == token.DEFINE || k == token.ASSIGN || k >= token.ADD_ASSIGN && k <= token.AND_NOT_ASSIGN || ts[start].text == "throw" || k == token.ARROW {
					break
				}
			}
			start++
			for ; end < len(ts); end++ {
				k := ts[end].kind
				if k == token.LBRACE && end > op+1 && ternaryInHeader(ts, groups, start) {
					break
				}
				if close, ok := groups[end]; ok && close > end {
					end = close
					continue
				}
				if k == token.COMMA || k == token.SEMICOLON || k == token.COLON || k == token.RPAREN || k == token.RBRACK || k == token.RBRACE || k == token.EOF {
					break
				}
			}
			end--
			if t.text == "??=" {
				prefix = "ghi_coalesce_set("
				between = ","
				suffix = ")"
			} else {
				prefix = "(func() ghi_ternary_result {ghi_opt := "
				between = "; if ghi_opt != nil { return *ghi_opt }; return "
				suffix = "})()"
			}
		}
		if start >= op || end <= op {
			return bad()
		}
		a, b := ts[start].start, ts[end].end
		edits := []sourceEdit{{a, a, prefix}, {t.start, t.end, between}, {b, b, suffix}}
		m.applyExpression(src, edits, a, b)
		var out bytes.Buffer
		off := 0
		for _, e := range edits {
			out.Write(src[off:e.start])
			out.WriteString(e.text)
			off = e.end
		}
		out.Write(src[off:])
		src = out.Bytes()
	}
}

// Capture the storage location once before testing it. Field accesses
// remain ordinary selectors until visibility and readonly checks run.
func (p *program) lowerCoalesceAssignments() (bool, error) {
	changed := false
	var err error
	for _, ns := range p.Ordered {
		for _, file := range ns.Files {
			if file.Unit.Native || file.Cached != nil {
				continue
			}
			walkNode(file.Tree, func(node ast.Node) ast.Node {
				stmt, ok := node.(*ast.ExprStmt)
				if !ok {
					return node
				}
				call, ok := callNamed(stmt.X, "ghi_coalesce_set")
				if !ok || len(call.Args) != 2 {
					return node
				}
				lhs := unparen(call.Args[0])
				var body []ast.Stmt
				capture := func(name string, x ast.Expr) ast.Expr {
					body = append(body, &ast.AssignStmt{Lhs: []ast.Expr{ast.NewIdent(name)}, Tok: token.DEFINE, TokPos: x.Pos(), Rhs: []ast.Expr{x}})
					return &ast.Ident{Name: name, NamePos: x.Pos()}
				}
				switch x := lhs.(type) {
				case *ast.Ident:
					if x.Name == "_" {
						err = fmt.Errorf("%s: ??= requires a writable target", p.Fset.Position(x.Pos()))
						return node
					}
				case *ast.SelectorExpr:
					if _, ok := x.X.(*ast.Ident); !ok {
						x.X = capture("ghi_receiver", x.X)
					}
				case *ast.IndexExpr:
					if _, simple := x.X.(*ast.Ident); !simple {
						x.X = capture("ghi_items", x.X)
					}
					x.Index = capture("ghi_key", x.Index)
				default:
					err = fmt.Errorf("%s: ??= requires a writable target", p.Fset.Position(lhs.Pos()))
					return node
				}
				condition := &ast.BinaryExpr{X: cloneSpecializationNode(lhs, map[ast.Node]ast.Node{}).(ast.Expr), Op: token.EQL, Y: ast.NewIdent("nil")}
				assign := &ast.AssignStmt{Lhs: []ast.Expr{lhs}, Tok: token.ASSIGN, TokPos: call.Pos(), Rhs: call.Args[1:]}
				body = append(body, &ast.IfStmt{Cond: condition, Body: &ast.BlockStmt{List: []ast.Stmt{assign}}})
				changed = true
				return &ast.BlockStmt{List: body}
			}, false)
		}
	}
	return changed, err
}
