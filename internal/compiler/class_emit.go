package compiler

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

func (p *program) emitClass(c *classDecl) error {
	var out strings.Builder
	parameters, arguments := c.typeParameters(), c.typeArguments()
	receiver := "ghiData_" + c.Name + arguments
	fmt.Fprintf(&out, "package %s\ntype %s%s interface {\n", c.Namespace.GoName, c.Name, parameters)
	traceType := ""
	if !c.Interface {
		for _, f := range c.allFields() {
			if f.Owner.Namespace == p.Runtime && f.Owner.Name == "Exception" && f.Name == "stackTrace" {
				traceType = p.runtimeSymbol("StackState", c.File, c.Namespace)
				out.WriteString("GhiCaptureStack()\n")
			}
		}
		for a := c; a != nil; a = a.Parent {
			fmt.Fprintf(&out, "GhiIs_%s(%s)\n", a.key(), p.ancestorMarkerParameters(c, a))
		}
	}
	for _, field := range c.allFields() {
		if field.Static {
			continue
		}
		typ := p.typeText(field.Type, field.Owner, c.File, c.Namespace, c)
		fmt.Fprintf(&out, "%s() %s\n%s(ghi_value %s)\n", fieldGet(field), typ, fieldSet(field), typ)
		fmt.Fprintf(&out, "%s() *%s\n", fieldRef(field), typ)
	}
	for _, m := range c.allMethods() {
		fmt.Fprintf(&out, "GhiM_%s(%s)%s\n", m.Name, p.parameters(m, c.File, c.Namespace, c), p.results(m, c.File, c.Namespace, c))
		if c.Interface || m.Visibility == "public" {
			fmt.Fprintf(&out, "GhiPublic_%s()\n", m.Name)
		}
	}
	out.WriteString("}\n")
	if len(c.InterfaceNames) > 0 {
		fmt.Fprintf(&out, "func ghiVerify_%s%s(ghi_value %s%s) {\n", c.Name, parameters, c.Name, arguments)
		for _, name := range c.InterfaceNames {
			fmt.Fprintf(&out, "var _ %s = ghi_value\n", name)
		}
		out.WriteString("}\n")
	}
	if !c.Interface {
		fmt.Fprintf(&out, "type ghiData_%s%s struct {\n", c.Name, parameters)
		if traceType != "" {
			fmt.Fprintf(&out, "ghi_trace %s\n", traceType)
		}
		for _, f := range c.allFields() {
			if f.Static {
				continue
			}
			fmt.Fprintf(&out, "F_%s_%s %s\n", f.Owner.key(), f.Name, p.typeText(f.Type, f.Owner, c.File, c.Namespace, c))
		}
		out.WriteString("}\n")
		for a := c; a != nil; a = a.Parent {
			fmt.Fprintf(&out, "func (this *%s) GhiIs_%s(%s) {}\n", receiver, a.key(), p.ancestorMarkerParameters(c, a))
		}
		for _, f := range c.allFields() {
			if f.Static {
				continue
			}
			typ := p.typeText(f.Type, f.Owner, c.File, c.Namespace, c)
			if traceType != "" && f.Owner.Namespace == p.Runtime && f.Owner.Name == "Exception" && f.Name == "stackTrace" {
				field := "this.F_" + f.Owner.key() + "_" + f.Name
				fmt.Fprintf(&out, "func (this *%s) GhiCaptureStack() { this.ghi_trace.Capture(&%s) }\n", receiver, field)
				fmt.Fprintf(&out, "func (this *%s) %s() %s { return this.ghi_trace.Read(&%s) }\n", receiver, fieldGet(f), typ, field)
				fmt.Fprintf(&out, "func (this *%s) %s(value %s) { this.ghi_trace.Set(&%s,value) }\n", receiver, fieldSet(f), typ, field)
				fmt.Fprintf(&out, "func (this *%s) %s() *%s { this.ghi_trace.Expose(&%s);return &%s }\n", receiver, fieldRef(f), typ, field, field)
				continue
			}
			fmt.Fprintf(&out, "func (this *%s) %s() %s { return this.F_%s_%s }\n", receiver, fieldGet(f), typ, f.Owner.key(), f.Name)
			fmt.Fprintf(&out, "func (this *%s) %s(ghi_value %s) { this.F_%s_%s = ghi_value }\n", receiver, fieldSet(f), typ, f.Owner.key(), f.Name)
			fmt.Fprintf(&out, "func (this *%s) %s() *%s { return &this.F_%s_%s }\n", receiver, fieldRef(f), typ, f.Owner.key(), f.Name)
		}
		for _, m := range c.allMethods() {
			if m.Visibility == "public" {
				fmt.Fprintf(&out, "func (this *%s) GhiPublic_%s() {}\n", receiver, m.Name)
			}
			if m.Abstract {
				fmt.Fprintf(&out, "func (this *%s) GhiM_%s(%s)%s { panic(%q) }\n", receiver, m.Name, p.parameters(m, c.File, c.Namespace, c), p.results(m, c.File, c.Namespace, c), "abstract method "+m.Name)
				continue
			}
			ret := ""
			if m.Node.Type.Results != nil {
				ret = "return "
			}
			args := argumentNames(m)
			if args != "" {
				args = ", " + args
			}
			fmt.Fprintf(&out, "func (this *%s) GhiM_%s(%s)%s { %s%s%s(this%s) }\n", receiver, m.Name, p.parameters(m, c.File, c.Namespace, c), p.results(m, c.File, c.Namespace, c), ret, p.classSymbol(m.Owner, bodyName(m), c.File, c.Namespace), p.ancestorArgumentText(c, m.Owner), args)
		}
		ctor := c.Constructor
		args := argumentNames(ctor)
		if args != "" {
			args = ", " + args
		}
		metadata := ""
		for _, field := range c.allFields() {
			if field.Static {
				continue
			}
			if field.Owner.Namespace.Name == runtimeNamespace && field.Owner.Name == "Exception" && field.Name == "typeName" {
				metadata = fmt.Sprintf("this.%s(%q); ", fieldSet(field), c.Namespace.Name+"."+c.Name)
			}
		}
		fmt.Fprintf(&out, "func GhiNew_%s%s(%s) %s%s { this := &%s{}; GhiInit_%s%s(this%s); %sreturn this }\n", c.Name, parameters, p.parameters(ctor, c.File, c.Namespace), c.Name, arguments, receiver, c.Name, arguments, args, metadata)
	}
	for _, field := range c.Fields {
		if !field.Static {
			continue
		}
		fmt.Fprintf(&out, "func %s%s() *%s { return &%s }\n", staticRef(field), parameters, p.typeText(field.Type, c, c.File, c.Namespace), staticField(field))
	}
	if c.TypeParams != nil {
		fmt.Fprintf(&out, "func GhiStaticType_%s%s, ghi_static_value any](ghi_static_input ghi_static_value) ghi_static_value { return ghi_static_input }\n", c.Name, strings.TrimSuffix(parameters, "]"))
	}
	parsed, err := parser.ParseFile(p.Fset, c.File.Path+".generated", out.String(), parser.AllErrors|parser.SkipObjectResolution)
	if err != nil {
		return fmt.Errorf("generate class %s: %w", c.Name, err)
	}
	// Keep nullable scalar origins on the separately parsed dispatch signatures.
	c.recordOptionalSignatures(parsed)
	// Generated forwarding calls implement raw method/constructor signatures;
	// only the user's call site applies the trailing-error bridge.
	ast.Inspect(parsed, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			p.Wrapped[call] = true
		}
		return true
	})
	// Synthetic declarations belong to the source class, never a nonexistent
	// .generated file. Real method bodies retain their own original positions.
	generatedFile := p.Fset.File(parsed.Pos())
	for _, offset := range generatedFile.Lines() {
		generatedFile.AddLineColumnInfo(offset, c.File.Path, c.Line, 1)
	}
	c.File.Tree.Decls = append(c.File.Tree.Decls, parsed.Decls...)
	for _, field := range c.Fields {
		if !field.Static {
			continue
		}
		spec := &ast.ValueSpec{Names: []*ast.Ident{ast.NewIdent(staticField(field))}, Type: field.Type}
		if field.Initial != nil {
			spec.Values = []ast.Expr{field.Initial}
		}
		c.File.Tree.Decls = append(c.File.Tree.Decls, &ast.GenDecl{Tok: token.VAR, Specs: []ast.Spec{spec}})
	}
	if c.Interface {
		return nil
	}
	methods := append([]*functionDecl{}, c.Methods...)
	methods = append(methods, c.Constructor)
	for _, m := range methods {
		if m.Abstract {
			continue
		}
		name := bodyName(m)
		if m.Static {
			name = staticMethod(m)
		}
		if m == c.Constructor {
			name = "GhiInit_" + c.Name
		}
		m.Node.Name = ast.NewIdent(name)
		thisType, _ := parser.ParseExpr(c.Name + arguments)
		if c.TypeParams != nil {
			prototype, err := parser.ParseFile(p.Fset, c.File.Path, "package parsed\nfunc F"+parameters+"() {}", parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			m.Node.Type.TypeParams = prototype.Decls[0].(*ast.FuncDecl).Type.TypeParams
			if m.MethodParams != nil {
				m.Node.Type.TypeParams.List = append(m.Node.Type.TypeParams.List, m.MethodParams.List...)
			}
		}
		if !m.Static {
			m.Node.Type.Params.List = append([]*ast.Field{{Names: []*ast.Ident{ast.NewIdent("this")}, Type: thisType}}, m.Node.Type.Params.List...)
		}
		c.File.Tree.Decls = append(c.File.Tree.Decls, m.Node)
	}
	return nil
}

func (p *program) prepareConstructor(c *classDecl) error {
	if c.Interface {
		return nil
	}
	fn := c.Constructor
	parentCalls := 0
	seenThis := false
	for _, statement := range fn.Node.Body.List {
		if expr, ok := statement.(*ast.ExprStmt); ok {
			if call, ok := expr.X.(*ast.CallExpr); ok {
				if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "parent" {
					if c.Parent == nil {
						return fmt.Errorf("%s: parent constructor used without a parent class", c.Name)
					}
					if seenThis || parentCalls > 0 {
						return fmt.Errorf("%s: parent(...) must execute once before accessing this", c.Name)
					}
					parentCalls++
					for _, argument := range call.Args {
						usesThis := false
						ast.Inspect(argument, func(n ast.Node) bool {
							if id, ok := n.(*ast.Ident); ok && id.Name == "this" {
								usesThis = true
							}
							return true
						})
						if usesThis {
							return fmt.Errorf("%s: this cannot be used in parent constructor arguments", c.Name)
						}
					}
					call.Fun, _ = parser.ParseExpr(p.classSymbol(c.Parent, "GhiInit_"+c.Parent.Name, c.File, c.Namespace) + p.ancestorArgumentText(c, c.Parent))
					call.Args = append([]ast.Expr{ast.NewIdent("this")}, call.Args...)
					continue
				}
			}
		}
		ast.Inspect(statement, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "this" {
				seenThis = true
			}
			return true
		})
	}
	if c.Parent != nil && parentCalls == 0 {
		parent := c.Parent.Constructor
		required := len(parent.Node.Type.Params.List) - len(parent.Defaults)
		// Constructors have not yet had their receiver parameter inserted.
		if required > 0 {
			return fmt.Errorf("%s: explicit parent(...) required", c.Name)
		}
		fun, _ := parser.ParseExpr(p.classSymbol(c.Parent, "GhiInit_"+c.Parent.Name, c.File, c.Namespace) + p.ancestorArgumentText(c, c.Parent))
		call := &ast.CallExpr{Fun: fun, Args: []ast.Expr{ast.NewIdent("this")}}
		fn.Node.Body.List = append([]ast.Stmt{&ast.ExprStmt{X: call}}, fn.Node.Body.List...)
	}
	return nil
}

func (c *classDecl) recordOptionalSignatures(tree *ast.File) {
	ast.Inspect(tree, func(n ast.Node) bool {
		var name string
		var sig *ast.FuncType
		switch x := n.(type) {
		case *ast.FuncDecl:
			name = x.Name.Name
			sig = x.Type
		case *ast.Field:
			if len(x.Names) == 1 {
				name = x.Names[0].Name
				sig, _ = x.Type.(*ast.FuncType)
			}
		}
		if sig == nil {
			return true
		}
		var fn *functionDecl
		if name == "GhiNew_"+c.Name {
			fn = c.Constructor
		} else if strings.HasPrefix(name, "GhiM_") {
			fn = c.method(strings.TrimPrefix(name, "GhiM_"))
		}
		if fn == nil {
			return true
		}
		record := func(orig, target *ast.FieldList) {
			if orig == nil || target == nil {
				return
			}
			offset := len(orig.List) - len(target.List)
			if offset < 0 {
				return
			}
			for i, f := range target.List {
				if star, ok := orig.List[i+offset].Type.(*ast.StarExpr); ok && fn.Owner.File.Unit.NullableTypes[star] {
					if generated, ok := f.Type.(*ast.StarExpr); ok {
						c.File.Unit.NullableTypes[generated] = true
					}
				}
			}
		}
		record(fn.Node.Type.Params, sig.Params)
		record(fn.Node.Type.Results, sig.Results)
		return true
	})
}
