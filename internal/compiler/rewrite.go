package compiler

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
)

func (p *program) expressionClass(expression ast.Expr, info *types.Info) *classDecl {
	if info == nil {
		return nil
	}
	return p.classType(info.TypeOf(expression))
}

func appendDefaults(call *ast.CallExpr, fn *functionDecl, receiverArguments int, transforms ...func(ast.Expr) ast.Expr) bool {
	if fn == nil {
		return false
	}
	count := len(fn.Node.Type.Params.List)
	if fn.Owner != nil && !fn.Owner.Interface && !fn.Static && !fn.Abstract {
		count--
	}
	changed := false
	for len(call.Args)-receiverArguments < count {
		value := fn.Defaults[len(call.Args)-receiverArguments]
		if value == nil {
			break
		}
		clone, _ := parser.ParseExpr(expressionText(value))
		if len(transforms) > 0 {
			// Parse a file wrapper to resolve lambda-local names. ParseExpr alone
			// does not populate resolution objects used by scoped substitution.
			parsed, err := parser.ParseFile(token.NewFileSet(), "default.ghi", "package defaults\nvar ghi_default_placeholder = "+expressionText(value), 0)
			if err == nil {
				clone = parsed.Decls[0].(*ast.GenDecl).Specs[0].(*ast.ValueSpec).Values[0]
			}
			clone = transforms[0](clone)
		}
		call.Args = append(call.Args, clone)
		changed = true
	}
	return changed
}

func (p *program) rewrite(info *types.Info) (bool, error) {
	changed := false
	var failure error
	for _, ns := range p.Ordered {
		for _, file := range ns.Files {
			if file.Unit.Native || file.Cached != nil {
				continue
			}
			owners := map[ast.Decl]*classDecl{}
			staticOwners := map[string]*classDecl{}
			for _, c := range file.Unit.Classes {
				if c.Interface {
					continue
				}
				owners[c.Constructor.Node] = c
				for _, method := range c.Methods {
					owners[method.Node] = c
				}
				for _, field := range c.Fields {
					if field.Static {
						staticOwners[staticField(field)] = c
					}
				}
			}
			for _, decl := range file.Tree.Decls {
				owner := owners[decl]
				if group, ok := decl.(*ast.GenDecl); ok && group.Tok == token.VAR && len(group.Specs) == 1 {
					if value, ok := group.Specs[0].(*ast.ValueSpec); ok && len(value.Names) == 1 {
						owner = staticOwners[value.Names[0].Name]
					}
				}
				walkNode(decl, func(node ast.Node) ast.Node {
					if failure != nil {
						return node
					}
					reject := func(message string) { failure = fmt.Errorf("%s: %s", p.Fset.Position(node.Pos()), message) }
					fillDefaults := func(call *ast.CallExpr, fn *functionDecl, receiver int, transforms ...func(ast.Expr) ast.Expr) bool {
						if fn == nil {
							return false
						}
						if len(call.Args) == 1 && isNamedTuple(call.Args[0]) {
							return false
						}
						transform := func(e ast.Expr) ast.Expr { return e }
						if len(transforms) > 0 {
							transform = transforms[0]
						}
						bound, err := bindNamed(file, call, fn, receiver, transform)
						if err != nil {
							reject(err.Error())
							return false
						}
						return bound || appendDefaults(call, fn, receiver, transforms...)
					}
					switch n := node.(type) {
					case *ast.DeferStmt, *ast.GoStmt:
						var call *ast.CallExpr
						switch statement := n.(type) {
						case *ast.DeferStmt:
							call = statement.Call
						case *ast.GoStmt:
							call = statement.Call
						}
						if !p.Wrapped[call] {
							_, asynchronous := n.(*ast.GoStmt)
							signature := p.trailingErrorSignature(call, info)
							bridgeErrors := signature != nil
							builtin := false
							if asynchronous {
								signature, builtin = scheduledSignature(call, info)
								// Let ordinary call rewriting supply Ghi defaults first.
								if signature != nil && !scheduledArgumentsReady(call, signature, info) {
									signature = nil
								}
							}
							if signature != nil {
								replacement, err := p.captureScheduledCall(call, signature, file, ns, asynchronous, bridgeErrors, builtin)
								if err != nil {
									reject(err.Error())
									return node
								}
								switch statement := n.(type) {
								case *ast.DeferStmt:
									statement.Call = replacement
								case *ast.GoStmt:
									statement.Call = replacement
								}
								changed = true
							}
						}
					case *ast.IncDecStmt:
						if selector, ok := n.X.(*ast.SelectorExpr); ok {
							if c := p.expressionClass(selector.X, info); c != nil && c.field(selector.Sel.Name) != nil {
								op := token.ADD_ASSIGN
								if n.Tok == token.DEC {
									op = token.SUB_ASSIGN
								}
								replacement := &ast.AssignStmt{Lhs: []ast.Expr{n.X}, Tok: op, Rhs: []ast.Expr{&ast.BasicLit{Kind: token.INT, Value: "1"}}}
								// Keep this rewrite separate: the next typecheck annotates the new assignment.
								changed = true
								return replacement
							}
						}
					case *ast.AssignStmt:
						// Writes are lowered before member reads, preserving object identity.
						if len(n.Lhs) == 1 && len(n.Rhs) == 1 {
							if selector, ok := n.Lhs[0].(*ast.SelectorExpr); ok {
								if c := p.expressionClass(selector.X, info); c != nil {
									if field := c.field(selector.Sel.Name); field != nil {
										if field.Readonly && !field.Initializers[selector] {
											reject("cannot write readonly field " + field.Name)
											return node
										}
										if field.Static {
											reject("static field " + field.Name + " requires class-qualified access")
											return node
										}
										if !accessible(field.Visibility, field.Owner, owner) {
											reject("field " + field.Name + " is " + field.Visibility)
											return node
										}
										if n.Tok != token.ASSIGN {
											// Taking the field address evaluates the receiver once and
											// lets Go perform the compound operation directly.
											address := &ast.CallExpr{Fun: &ast.SelectorExpr{X: selector.X, Sel: ast.NewIdent(fieldRef(field))}}
											p.Wrapped[address] = true
											star := &ast.StarExpr{Star: selector.Pos(), X: address}
											// A generated field accessor always returns the address of
											// initialized storage, including storage of a type parameter.
											if p.CheckedDereferences == nil {
												p.CheckedDereferences = map[*ast.StarExpr]bool{}
											}
											p.CheckedDereferences[star] = true
											n.Lhs[0] = star
											changed = true
											return n
										}
										changed = true
										return &ast.ExprStmt{X: &ast.CallExpr{Fun: &ast.SelectorExpr{X: selector.X, Sel: ast.NewIdent(fieldSet(field))}, Args: n.Rhs}}
									}
								}
							}
						}
					case *ast.CallExpr:
						if captured, err := p.captureScopedDefer(n, info, file, ns); err != nil {
							reject(err.Error())
							return node
						} else if captured {
							changed = true
							return node
						}
						target, explicitNew := unwrapConstruction(n.Fun)
						n.Fun = target
						base, typeArguments := genericBase(n.Fun)
						text := expressionText(n.Fun)
						if explicitNew && p.classNamed(text, file, ns) == nil {
							reject("new requires a Ghi class, got " + text)
							return node
						}
						baseText := expressionText(base)
						if selector, ok := base.(*ast.SelectorExpr); ok {
							handled, err := p.genericMethodCall(n, selector, typeArguments, owner, info, file, ns)
							if err != nil {
								reject(err.Error())
								return node
							}
							if handled {
								changed = true
								return node
							}
						}
						if text == "GhiThrow" {
							fun, _ := parser.ParseExpr(p.runtimeSymbol("Raise", file, ns))
							changed = true
							return &ast.CallExpr{Fun: ast.NewIdent("panic"), Args: []ast.Expr{&ast.CallExpr{Fun: fun, Args: n.Args}}}
						}
						if !p.Wrapped[n] {
							if signature := p.trailingErrorSignature(n, info); signature != nil {
								p.Wrapped[n] = true
								name := p.ensureErrorHelper(signature.Results().Len() - 1)
								fun, _ := parser.ParseExpr(p.runtimeSymbol(name, file, ns))
								changed = true
								bridge := &ast.CallExpr{Fun: fun, Args: []ast.Expr{n}}
								if p.AnalyzeTypes {
									if p.AnalysisCalls == nil {
										p.AnalysisCalls = map[*ast.CallExpr]*ast.CallExpr{}
									}
									p.AnalysisCalls[n] = bridge
								}
								// Only the original final error is operational; any
								// remaining error-valued result is ordinary data.
								p.Wrapped[bridge] = true
								return bridge
							}
						}
						if fn := p.functionNamed(baseText, file, ns); fn != nil && fillDefaults(n, fn, 0, p.functionDefaultTransform(fn, typeArguments, file, ns)) {
							changed = true
						}
						for _, c := range p.classes() {
							if !c.Interface && baseText == p.classSymbolIfImported(c, "GhiInit_"+c.Name, file, ns) && fillDefaults(n, c.Constructor, 1, p.classDefaultTransform(c, classBindings(c, typeArguments), file, ns)) {
								changed = true
							}
						}
						if c := p.classNamed(text, file, ns); c != nil {
							if c.Abstract {
								reject("cannot instantiate abstract class " + c.Name)
								return node
							}
							if c.Interface {
								reject("cannot instantiate interface " + c.Name)
								return node
							}
							constructor := p.classSymbol(c, "GhiNew_"+c.Name, file, ns)
							if qualified, ok := base.(*ast.SelectorExpr); ok && c.Namespace != ns {
								// Keep the actual call-site binding when several aliases
								// import the same namespace in this file.
								constructor = expressionText(qualified.X) + ".GhiNew_" + c.Name
							}
							constructed, _ := parser.ParseExpr(constructor)
							ast.Inspect(constructed, func(node ast.Node) bool {
								if id, ok := node.(*ast.Ident); ok {
									id.NamePos = base.Pos()
								}
								return true
							})
							// Keep the source type argument nodes: reparsing them assigns
							// positions near the start of an unrelated source file.
							switch indexed := n.Fun.(type) {
							case *ast.IndexExpr:
								indexed.X = constructed
							case *ast.IndexListExpr:
								indexed.X = constructed
							default:
								n.Fun = constructed
							}
							fillDefaults(n, c.Constructor, 0, p.classDefaultTransform(c, classBindings(c, typeArguments), file, ns))
							changed = true
							return node
						}
						if id, ok := n.Fun.(*ast.Ident); ok {
							if id.Name == "parent" {
								reject("parent(...) is only allowed as a direct constructor statement")
								return node
							}
							if fn := file.Unit.Functions[id.Name]; fn != nil && fillDefaults(n, fn, 0) {
								changed = true
							}
							for _, c := range file.Unit.Classes {
								if !c.Interface && id.Name == "GhiInit_"+c.Name && fillDefaults(n, c.Constructor, 1) {
									changed = true
								}
							}
						}
						if selector, ok := n.Fun.(*ast.SelectorExpr); ok {
							if c, args := p.staticClass(selector.X, info, file, ns); c != nil {
								if method := c.method(selector.Sel.Name); method != nil && method.Static {
									fillDefaults(n, method, 0, p.classDefaultTransform(method.Owner, classBindings(method.Owner, p.staticArguments(c, method.Owner, args)), file, ns))
								}
							}
							if id, ok := selector.X.(*ast.Ident); ok && id.Name == "parent" {
								if owner == nil || owner.Parent == nil {
									reject("parent method call requires a parent class")
									return node
								}
								method := owner.Parent.method(selector.Sel.Name)
								if method != nil && method.Static {
									reject("static method " + method.Name + " requires class-qualified access")
									return node
								}
								if method != nil && method.Abstract {
									reject("cannot call abstract parent method " + method.Name)
									return node
								}
								if method == nil || !accessible(method.Visibility, method.Owner, owner) {
									reject("parent method is missing or inaccessible")
									return node
								}
								n.Fun, _ = parser.ParseExpr(p.classSymbol(method.Owner, bodyName(method), file, ns) + p.ancestorArgumentText(owner, method.Owner))
								n.Args = append([]ast.Expr{ast.NewIdent("this")}, n.Args...)
								fillDefaults(n, method, 1, p.classDefaultTransform(method.Owner, classBindings(method.Owner, p.ancestorArguments(owner, method.Owner)), file, ns))
								changed = true
								return node
							}
							if c, method := p.expressionMethod(selector.X, selector.Sel.Name, info); method != nil {
								if method.Static {
									if _, _, err := p.staticSelector(selector, owner, info, file, ns); err != nil {
										reject(err.Error())
										return node
									}
									if class, _ := p.staticClass(selector.X, info, file, ns); class == nil {
										reject("static method " + method.Name + " requires class-qualified access")
										return node
									}
									return node
								}
								if !accessible(method.Visibility, method.Owner, owner) {
									reject("method " + method.Name + " is " + method.Visibility)
									return node
								}
								selector.Sel.Name = "GhiM_" + method.Name
								p.recordAnalysisMethod(selector, method)
								fillDefaults(n, method, 0, func(value ast.Expr) ast.Expr {
									bindings := p.inheritedCallBindings(c, method.Owner, selector.X, value, info, file, ns)
									return p.classDefaultTransform(method.Owner, bindings, file, ns)(value)
								})
								changed = true
								return node
							}
						}
					case *ast.SelectorExpr:
						if replacement, handled, err := p.staticSelector(n, owner, info, file, ns); handled {
							if err != nil {
								reject(err.Error())
								return node
							}
							changed = true
							return replacement
						}
						if c := p.expressionClass(n.X, info); c != nil {
							if field := c.field(n.Sel.Name); field != nil {
								if field.Static {
									reject("static field " + field.Name + " requires class-qualified access")
									return node
								}
								if !accessible(field.Visibility, field.Owner, owner) {
									reject("field " + field.Name + " is " + field.Visibility)
									return node
								}
								changed = true
								getter := &ast.CallExpr{Fun: &ast.SelectorExpr{X: n.X, Sel: ast.NewIdent(fieldGet(field))}}
								if p.AnalyzeTypes {
									if p.AnalysisFieldReads == nil {
										p.AnalysisFieldReads = map[*ast.SelectorExpr]ast.Expr{}
									}
									p.AnalysisFieldReads[n] = getter
								}
								p.Wrapped[getter] = true
								return getter
							}
						}
						if _, method := p.expressionMethod(n.X, n.Sel.Name, info); method != nil {
							if method.MethodParams != nil {
								reject("generic method requires a call")
								return node
							}
							if method.Static {
								reject("static method " + method.Name + " requires class-qualified access")
								return node
							}
							if !accessible(method.Visibility, method.Owner, owner) {
								reject("method " + method.Name + " is " + method.Visibility)
								return node
							}
							n.Sel.Name = "GhiM_" + method.Name
							p.recordAnalysisMethod(n, method)
							changed = true
						}
					}
					return node
				}, false)
				if failure != nil {
					return false, failure
				}
			}
		}
	}
	return changed, nil
}
