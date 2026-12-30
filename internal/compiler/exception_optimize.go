package compiler

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// An exception can travel as a second result only along a closed chain of
// direct tail calls. Keep the original entry points for every other caller.
type resultPath struct {
	file    *sourceFile
	fn      *ast.FuncDecl
	throws  bool
	emitted bool
	tails   map[*ast.CallExpr]*resultPath
	raises  map[*ast.ExprStmt]ast.Expr
}

func (p *program) optimizeExceptions(info *types.Info) {
	if p.Coverage != nil || p.AnalyzeTypes {
		return
	}
	for _, ns := range p.Ordered {
		if ns == p.Runtime || p.reusedNamespace(ns) {
			continue
		}
		paths := map[types.Object]*resultPath{}
		for _, file := range ns.Files {
			if file.Unit.Native || file.Tree == nil {
				continue
			}
			functions := []*functionDecl{}
			for _, fn := range file.Unit.Functions {
				functions = append(functions, fn)
			}
			for _, class := range file.Unit.Classes {
				if class.TypeParams == nil {
					for _, method := range class.Methods {
						if !method.Abstract && method.MethodParams == nil {
							functions = append(functions, method)
						}
					}
				}
			}
			for _, fn := range functions {
				d := fn.Node
				if d == nil || d.Body == nil || d.Recv != nil || d.Type.TypeParams != nil || d.Type.Results == nil || len(d.Type.Results.List) != 1 {
					continue
				}
				field := d.Type.Results.List[0]
				if len(field.Names) != 0 {
					continue
				}
				id, ok := field.Type.(*ast.Ident)
				if !ok || info.Uses[id] == nil || info.Uses[id].Pkg() != nil {
					continue
				}
				if _, ok := info.TypeOf(id).(*types.Basic); !ok {
					continue
				}
				if obj := info.Defs[d.Name]; obj != nil {
					paths[obj] = &resultPath{file: file, fn: d, tails: map[*ast.CallExpr]*resultPath{}, raises: map[*ast.ExprStmt]ast.Expr{}}
				}
			}
		}
		if len(paths) == 0 {
			continue
		}
		aliases := stableFunctionBindings(ns, info, paths)
		lookup := func(c *ast.CallExpr) *resultPath {
			id, ok := c.Fun.(*ast.Ident)
			if !ok {
				return nil
			}
			obj := info.Uses[id]
			if target := paths[obj]; target != nil {
				return target
			}
			return aliases[obj]
		}
		valid := map[*resultPath]bool{}
		for _, path := range paths {
			valid[path] = path.inspect(info, lookup, p.safeExceptionConstructors(info))
		}
		// A single unknown edge invalidates its callers, including recursive cycles.
		for changed := true; changed; {
			changed = false
			for path, ok := range valid {
				if !ok {
					continue
				}
				for _, callee := range path.tails {
					if !valid[callee] {
						valid[path] = false
						changed = true
						break
					}
					if callee.throws && !path.throws {
						path.throws = true
						changed = true
					}
				}
			}
		}
		dynamic := p.exceptionMethods(ns, paths, valid, info)
		for _, file := range ns.Files {
			if file.Unit.Native || file.Tree == nil {
				continue
			}
			for _, decl := range file.Tree.Decls {
				walkNode(decl, func(n ast.Node) ast.Node {
					s, ok := n.(*ast.ExprStmt)
					if !ok {
						return n
					}
					c, ok := s.X.(*ast.CallExpr)
					if !ok || !runtimeCall(info, c, "Try") || len(c.Args) != 3 {
						return n
					}
					last, ok := c.Args[2].(*ast.Ident)
					if !ok || last.Name != "nil" {
						return n
					}
					body, ok := c.Args[0].(*ast.FuncLit)
					if !ok || !resultBody(body.Body.List) {
						return n
					}
					assignment, ok := body.Body.List[0].(*ast.AssignStmt)
					if !ok || assignment.Tok != token.ASSIGN || len(assignment.Lhs) != 1 || len(assignment.Rhs) != 1 {
						return n
					}
					if _, ok := assignment.Lhs[0].(*ast.Ident); !ok {
						return n
					}
					call, ok := assignment.Rhs[0].(*ast.CallExpr)
					if !ok || !simpleArguments(call) {
						return n
					}
					path := lookup(call)
					var dispatch *ast.IfStmt
					if !valid[path] {
						var replacement *ast.CallExpr
						dispatch, replacement = p.dynamicExceptionCall(call, c, dynamic, info)
						if dispatch == nil {
							return n
						}
						path = &resultPath{throws: true}
						call = replacement
					}
					if !path.throws {
						selector, ok := c.Fun.(*ast.SelectorExpr)
						if !ok {
							return n
						}
						// Retain the handler for lexical captures and import use.
						selector.Sel.Name = "TryPure"
						return n
					}
					handler, ok := c.Args[1].(*ast.FuncLit)
					if !ok || !metadataOnly(handler, info) {
						return n
					}
					if dispatch == nil {
						path.emit()
						call.Fun = ast.NewIdent(path.name())
					}
					assignment.Rhs[0] = ast.NewIdent("ghi_value")
					init := &ast.AssignStmt{Tok: token.DEFINE, Lhs: []ast.Expr{ast.NewIdent("ghi_value"), ast.NewIdent("ghi_failure")}, Rhs: []ast.Expr{call}}
					test := &ast.BinaryExpr{X: ast.NewIdent("ghi_failure"), Op: token.NEQ, Y: ast.NewIdent("nil")}
					handle := &ast.ExprStmt{X: &ast.CallExpr{Fun: handler, Args: []ast.Expr{ast.NewIdent("ghi_failure")}}}
					success := body.Body
					if len(success.List) > 1 {
						success = &ast.BlockStmt{List: []ast.Stmt{&ast.ExprStmt{X: &ast.CallExpr{Fun: body}}}}
					}
					result := &ast.IfStmt{Init: init, Cond: test, Body: &ast.BlockStmt{List: []ast.Stmt{handle}}, Else: success}
					if dispatch != nil {
						dispatch.Body.List = []ast.Stmt{result}
						return dispatch
					}
					return result
				}, true)
			}
		}
	}
}

// Only private function variables with no writes, address escapes or other
// non-call uses are equivalent to a direct function reference.
func stableFunctionBindings(ns *namespace, info *types.Info, paths map[types.Object]*resultPath) map[types.Object]*resultPath {
	aliases := map[types.Object]*resultPath{}
	for _, file := range ns.Files {
		for _, d := range file.Unit.Declarations {
			spec, ok := d.Node.(*ast.ValueSpec)
			if !ok || d.Visibility != "private" || len(spec.Names) != 1 || len(spec.Values) != 1 || spec.Type != nil {
				continue
			}
			id, ok := spec.Values[0].(*ast.Ident)
			if !ok {
				continue
			}
			if target := paths[info.Uses[id]]; target != nil && info.Defs[spec.Names[0]] != nil {
				aliases[info.Defs[spec.Names[0]]] = target
			}
		}
	}
	if len(aliases) == 0 {
		return aliases
	}
	calls := map[*ast.Ident]bool{}
	for _, file := range ns.Files {
		if file.Tree == nil {
			return nil
		}
		for _, decl := range file.Tree.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && strings.HasPrefix(fn.Name.Name, namespaceRefPrefix) {
				continue
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.CallExpr:
					if id, ok := x.Fun.(*ast.Ident); ok {
						calls[id] = true
					}
				case *ast.Ident:
					if !calls[x] {
						delete(aliases, info.Uses[x])
					}
				}
				return true
			})
		}
	}
	return aliases
}

// A return inside try has already been lowered to a slot, a flow signal
// and a return from the callback. Keep that return in the callback.
func resultBody(list []ast.Stmt) bool {
	if len(list) == 1 {
		return true
	}
	if len(list) != 3 {
		return false
	}
	signal, ok := list[1].(*ast.AssignStmt)
	if !ok || len(signal.Lhs) != 1 || len(signal.Rhs) != 1 {
		return false
	}
	id, ok := signal.Lhs[0].(*ast.Ident)
	if !ok || id.Name != "ghi_flow" {
		return false
	}
	_, ok = list[2].(*ast.ReturnStmt)
	return ok
}

func simpleArguments(call *ast.CallExpr) bool {
	for _, arg := range call.Args {
		safe := true
		ast.Inspect(arg, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr, *ast.FuncLit:
				safe = false
			case *ast.UnaryExpr:
				if x.Op == token.ARROW {
					safe = false
				}
			}
			return safe
		})
		if !safe {
			return false
		}
	}
	return true
}

func (path *resultPath) inspect(info *types.Info, lookup func(*ast.CallExpr) *resultPath, constructors map[types.Object]bool) bool {
	ok := true
	allowed := map[*ast.CallExpr]bool{}
	ast.Inspect(path.fn.Body, func(n ast.Node) bool {
		if !ok {
			return false
		}
		switch x := n.(type) {
		case *ast.FuncLit, *ast.GoStmt, *ast.DeferStmt, *ast.RangeStmt:
			ok = false
		case *ast.ReturnStmt:
			if len(x.Results) != 1 {
				ok = false
				break
			}
			if call, isCall := x.Results[0].(*ast.CallExpr); isCall {
				target := lookup(call)
				if target == nil || !types.Identical(info.TypeOf(call), info.TypeOf(path.fn.Type.Results.List[0].Type)) {
					ok = false
					break
				}
				path.tails[call] = target
				allowed[call] = true
			}
		case *ast.ExprStmt:
			panicCall, isPanic := callNamed(x.X, "panic")
			if !isPanic || len(panicCall.Args) != 1 || info.Uses[panicCall.Fun.(*ast.Ident)] != types.Universe.Lookup("panic") {
				ok = false
				break
			}
			raise, yes := panicCall.Args[0].(*ast.CallExpr)
			if !yes || !runtimeCall(info, raise, "Raise") || len(raise.Args) != 1 {
				ok = false
				break
			}
			fresh, yes := raise.Args[0].(*ast.CallExpr)
			if !yes || !runtimeCall(info, fresh, "GhiNew_Exception") && !constructors[callObject(info, fresh)] {
				ok = false
				break
			}
			path.raises[x] = fresh
			path.throws = true
			allowed[panicCall] = true
			allowed[raise] = true
			allowed[fresh] = true
		case *ast.CallExpr:
			if sel, yes := x.Fun.(*ast.SelectorExpr); yes && strings.HasPrefix(sel.Sel.Name, "GhiGet_") {
				if id, yes := sel.X.(*ast.Ident); yes && id.Name == "this" {
					break
				}
			}
			ok = allowed[x]
		}
		return ok
	})
	return ok
}

// Require the catch-all arm generated by exception_parse. Passing the object
// itself to another function, inspecting the trace or rethrowing needs Raise.
func metadataOnly(handler *ast.FuncLit, info *types.Info) bool {
	list := handler.Body.List
	if len(list) != 2 {
		return false
	}
	arm, ok := list[1].(*ast.IfStmt)
	if !ok {
		return false
	}
	init, ok := arm.Init.(*ast.AssignStmt)
	if !ok || len(init.Rhs) != 1 {
		return false
	}
	assertion, ok := init.Rhs[0].(*ast.TypeAssertExpr)
	if !ok || !types.Identical(info.TypeOf(assertion.Type), info.TypeOf(assertion.X)) {
		return false
	}
	name, ok := init.Lhs[0].(*ast.Ident)
	if !ok {
		return false
	}
	obj := info.Defs[name]
	if obj == nil {
		return false
	}
	safe := true
	for _, stmt := range arm.Body.List[1:] {
		ast.Inspect(stmt, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && info.Uses[id] == obj {
					switch sel.Sel.Name {
					case "GhiGet_6768692e72756e74696d65_Exception_code", "GhiGet_6768692e72756e74696d65_Exception_message", "GhiGet_6768692e72756e74696d65_Exception_typeName":
						return false
					}
				}
			}
			if id, ok := n.(*ast.Ident); ok && info.Uses[id] == obj {
				safe = false
			}
			return safe
		})
	}
	return safe
}

func (path *resultPath) name() string { return "ghi_result_" + path.fn.Name.Name }
func (path *resultPath) emit() {
	if path.emitted {
		return
	}
	path.emitted = true
	copies := map[ast.Node]ast.Node{}
	fn := cloneSpecializationNode(path.fn, copies).(*ast.FuncDecl)
	fn.Name.Name = path.name()
	fields := fn.Type.Results
	fields.List = append(fields.List, &ast.Field{Type: ast.NewIdent("Exception")})
	walkNode(fn.Body, func(n ast.Node) ast.Node {
		switch x := n.(type) {
		case *ast.ExprStmt:
			if value := path.raises[copies[x].(*ast.ExprStmt)]; value != nil {
				zero := ast.NewIdent("ghi_zero")
				return &ast.ReturnStmt{Return: x.Pos(), Results: []ast.Expr{zero, value}}
			}
		case *ast.ReturnStmt:
			if c, ok := x.Results[0].(*ast.CallExpr); ok {
				target := path.tails[copies[c].(*ast.CallExpr)]
				if target.throws {
					target.emit()
					c.Fun = ast.NewIdent(target.name())
					return n
				}
			}
			x.Results = append(x.Results, ast.NewIdent("nil"))
		}
		return n
	}, true)
	if len(path.raises) > 0 {
		zero := &ast.ValueSpec{Names: []*ast.Ident{ast.NewIdent("ghi_zero")}, Type: fields.List[0].Type}
		decl := &ast.DeclStmt{Decl: &ast.GenDecl{Tok: token.VAR, Specs: []ast.Spec{zero}}}
		fn.Body.List = append([]ast.Stmt{decl}, fn.Body.List...)
	}
	path.file.Tree.Decls = append(path.file.Tree.Decls, fn)
}
