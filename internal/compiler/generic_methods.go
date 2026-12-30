package compiler

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
)

// map remains a collection keyword except as a method name.
func normalizeMapMethod(src []byte, ts []lexeme, m *coverageSourceMap) []byte {
	var edits []sourceEdit
	for i, t := range ts {
		if i > 0 && t.Kind == token.MAP && (ts[i-1].Kind == token.PERIOD || ts[i-1].Kind == token.FUNC && i+1 < len(ts) && (ts[i+1].Kind == token.LBRACK || ts[i+1].Kind == token.LPAREN)) {
			edits = append(edits, sourceEdit{t.Start, t.End, "ghi_map"})
		}
	}
	if len(edits) == 0 {
		return src
	}
	m.apply(src, edits)
	var out []byte
	pos := 0
	for _, e := range edits {
		out = append(out, src[pos:e.start]...)
		out = append(out, e.text...)
		pos = e.end
	}
	return append(out, src[pos:]...)
}

// Go has generic functions but no virtual generic methods. A generic
// method is statically selected and inherits the ordinary receiver ABI.
func (p *program) genericMethodCall(call *ast.CallExpr, sel *ast.SelectorExpr, explicit []ast.Expr, caller *classDecl, info *types.Info, file *sourceFile, ns *namespace) (bool, error) {
	var method *functionDecl
	var class *classDecl
	var args []ast.Expr
	receiver := sel.X
	parent := false
	if id, ok := sel.X.(*ast.Ident); ok && id.Name == "parent" && caller != nil && caller.Parent != nil {
		class = caller.Parent
		method = class.method(sel.Sel.Name)
		parent = true
		receiver = ast.NewIdent("this")
	} else {
		class, method = p.expressionMethod(sel.X, sel.Sel.Name, info)
	}
	static := false
	if method == nil {
		if c, a := p.staticClass(sel.X, info, file, ns); c != nil {
			class = c
			method = c.method(sel.Sel.Name)
			args = a
			static = true
		}
	}
	if method == nil || method.MethodParams == nil {
		return false, nil
	}
	if !accessible(method.Visibility, method.Owner, caller) {
		return false, fmt.Errorf("method %s is %s", method.Name, method.Visibility)
	}
	if static != method.Static {
		return false, fmt.Errorf("incorrect receiver for generic method %s", method.Name)
	}
	if parent {
		args = p.ancestorArguments(caller, method.Owner)
	} else {
		if !static && class.TypeParams != nil {
			_, named := p.constraintClass(info.TypeOf(receiver), func(c *classDecl) bool { return c == class })
			if named == nil {
				return false, nil
			}
			for i := 0; i < named.TypeArgs().Len(); i++ {
				a, err := parser.ParseExpr(types.TypeString(named.TypeArgs().At(i), func(pkg *types.Package) string {
					if pkg.Path() == namespacePath(ns) {
						return ""
					}
					return p.importAlias(nil, file, pkg.Path(), pkg.Name())
				}))
				if err != nil {
					return false, err
				}
				args = append(args, a)
			}
		}
		if len(args) != len(classParameterNames(class)) {
			return false, fmt.Errorf("wrong number of class type arguments for %s", class.Name)
		}
		if class != method.Owner {
			var inherited []ast.Expr
			for _, arg := range p.ancestorArguments(class, method.Owner) {
				relocated, err := parser.ParseExpr(p.typeText(arg, class, file, ns))
				if err != nil {
					return false, err
				}
				inherited = append(inherited, substituteType(relocated, classBindings(class, args)))
			}
			args = inherited
		}
	}
	methodScope := &classDecl{TypeParams: method.MethodParams}
	if len(explicit) > len(classParameterNames(methodScope)) {
		return false, fmt.Errorf("too many type arguments for %s", method.Name)
	}
	bindings := classBindings(method.Owner, args)
	for k, v := range classBindings(methodScope, explicit) {
		bindings[k] = v
	}
	transform := p.classDefaultTransform(method.Owner, bindings, file, ns)
	symbol := bodyName(method)
	offset := 0
	if static {
		symbol = staticMethod(method)
	} else {
		offset = 1
		call.Args = append([]ast.Expr{receiver}, call.Args...)
	}
	bound, err := bindNamed(file, call, method, offset, transform)
	if err != nil {
		return false, err
	}
	if !bound {
		appendDefaults(call, method, offset, transform)
	}
	fun, err := parser.ParseExpr(p.classSymbol(method.Owner, symbol, file, ns))
	if err != nil {
		return false, err
	}
	ast.Inspect(fun, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			id.NamePos = sel.Pos()
		}
		return true
	})
	call.Fun = staticIndexed(fun, append(args, explicit...))
	p.recordAnalysisMethod(sel, method)
	return true, nil
}
