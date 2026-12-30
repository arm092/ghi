package compiler

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/scanner"
	"go/token"
	"strings"
)

type lexeme struct {
	Kind             token.Token
	Text             string
	Start, End, Line int
}
type fieldDecl struct {
	Name, Visibility string
	Type             ast.Expr
	Static           bool
	Readonly         bool
	Promoted         bool
	Initializers     map[*ast.SelectorExpr]bool
	Initial          ast.Expr
	Owner            *classDecl
	TypeOrigins      map[*ast.StarExpr]token.Position
}
type functionDecl struct {
	File      *sourceFile
	Namespace *namespace
	// Class members are parsed as separate Go fragments. Preserve the tail
	// offset so source tooling can recover columns on their declaration line.
	SourceTail       token.Position
	HeaderWidth      int
	ParameterOrigins map[*ast.StarExpr]token.Position
	Name             string
	Node             *ast.FuncDecl
	Defaults         map[int]ast.Expr
	Visibility       string
	MethodParams     *ast.FieldList
	Override         bool
	Final            bool
	Static           bool
	Abstract         bool
	Owner            *classDecl
}
type classDecl struct {
	Name           string
	Line           int
	TypeParams     *ast.FieldList
	ParentName     string
	InterfaceNames []string
	Interface      bool
	Abstract       bool
	Final          bool
	Fields         []*fieldDecl
	Methods        []*functionDecl
	Constructor    *functionDecl
	File           *sourceFile
	Namespace      *namespace
	Parent         *classDecl
	Interfaces     []*classDecl
}
type unit struct {
	Declarations   map[string]*namespaceDeclaration
	NullableTypes  map[*ast.StarExpr]bool
	NativePointers map[*ast.StarExpr]bool
	CoverageSource *coverageSourceMap
	Enums          []*enumDecl
	TypeImports    []selectedTypeImport
	Native         bool
	Classes        []*classDecl
	Functions      map[string]*functionDecl
}

func lexSource(filename string, source []byte) ([]lexeme, error) {
	fset := token.NewFileSet()
	file := fset.AddFile(filename, -1, len(source))
	var s scanner.Scanner
	var first error
	s.Init(file, source, func(pos token.Position, msg string) {
		if pos.Offset < len(source) && source[pos.Offset] == '?' {
			return
		}
		if first == nil {
			first = fmt.Errorf("%s: %s", pos, msg)
		}
	}, 0)
	var result []lexeme
	for {
		pos, kind, text := s.Scan()
		offset := file.Offset(pos)
		end := offset + len(text)
		if text == "" {
			end = offset + len(kind.String())
		}
		if kind == token.EOF {
			end = offset
		}
		result = append(result, lexeme{kind, text, offset, end, fset.Position(pos).Line})
		if kind == token.EOF {
			break
		}
	}
	return result, first
}

func match(filename string, tokens []lexeme, start int, open, close token.Token) (int, error) {
	depth := 0
	for i := start; i < len(tokens); i++ {
		if tokens[i].Kind == open {
			depth++
		}
		if tokens[i].Kind == close {
			depth--
			if depth == 0 {
				return i, nil
			}
		}
	}
	return 0, fmt.Errorf("%s:%d: unclosed %s", filename, tokens[start].Line, open)
}

func erase(data []byte, start, end int) {
	for i := start; i < end && i < len(data); i++ {
		if data[i] != '\n' && data[i] != '\r' {
			data[i] = ' '
		}
	}
}

func expressionText(expression ast.Expr) string {
	var out bytes.Buffer
	printer.Fprint(&out, token.NewFileSet(), expression)
	return out.String()
}

// normalizeParameters removes default expressions for the underlying Go parser.
// Defaults are retained in the language AST and inserted at call sites later.
func normalizeParameters(text string) (string, map[int]ast.Expr, error) {
	tokens, err := lexSource("parameters", []byte(text))
	if err != nil {
		return "", nil, err
	}
	data := []byte(text)
	defaults := map[int]ast.Expr{}
	index := 0
	depth := 0
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		switch t.Kind {
		case token.LPAREN, token.LBRACK, token.LBRACE:
			depth++
		case token.RPAREN, token.RBRACK, token.RBRACE:
			depth--
		case token.COMMA:
			if depth == 0 {
				index++
			}
		case token.ASSIGN:
			if depth != 0 {
				continue
			}
			start := t.Start
			end := len(text)
			j := i + 1
			inner := 0
			for ; j < len(tokens); j++ {
				k := tokens[j].Kind
				if inner == 0 && (k == token.COMMA || k == token.EOF || k == token.SEMICOLON) {
					end = tokens[j].Start
					break
				}
				switch k {
				case token.LPAREN, token.LBRACK, token.LBRACE:
					inner++
				case token.RPAREN, token.RBRACK, token.RBRACE:
					inner--
				}
			}
			value, err := parser.ParseExpr(text[t.End:end])
			if err != nil {
				return "", nil, fmt.Errorf("default argument: %w", err)
			}
			defaults[index] = value
			erase(data, start, end)
			// Erasing a multiline default must not leave an implicit semicolon
			// after the parameter type. Move its separator before the erased
			// newlines, retaining their source locations for the function body.
			if strings.Contains(text[start:end], "\n") {
				data[start] = ','
				if end < len(data) && data[end] == ',' {
					data[end] = ' '
				}
			}
			i = j - 1
		}
	}
	return string(data), defaults, nil
}

func parseFunction(fset *token.FileSet, filename, name, parameters, tail string, line int) (*functionDecl, error) {
	params, defaults, err := normalizeParameters(parameters)
	if err != nil {
		return nil, err
	}
	normalized, err := normalizeExceptionsAt(filename, []byte(tail), line+strings.Count(parameters, "\n"))
	if err != nil {
		return nil, err
	}
	text := fmt.Sprintf("package parsed\n//line %s:%d\nfunc %s(%s)%s", filename, line, name, params, normalized)
	tree, err := parser.ParseFile(fset, filename, text, parser.AllErrors)
	if err != nil {
		return nil, err
	}
	fn := tree.Decls[0].(*ast.FuncDecl)
	for i, field := range fn.Type.Params.List {
		if len(field.Names) != 1 {
			return nil, fmt.Errorf("%s:%d: each Ghi parameter requires its own name and type", filename, line)
		}
		if _, ok := defaults[i]; !ok {
			for previous := range defaults {
				if previous < i {
					return nil, fmt.Errorf("%s:%d: required parameter follows a default parameter", filename, line)
				}
			}
		}
	}
	header := "func " + name + "(" + params + ")"
	return &functionDecl{Name: name, Node: fn, Defaults: defaults, Visibility: "private", HeaderWidth: len(header) - strings.LastIndex(header, "\n") - 1}, nil
}

func extractExtensions(fset *token.FileSet, filename string, source []byte, coverage ...bool) ([]byte, *unit, error) {
	tokens, err := lexSource(filename, source)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range tokens {
		if t.Kind != token.IDENT {
			continue
		}
		for _, prefix := range []string{"GhiExport_", "GhiExportRef_", "GhiEnum_", "GhiGet_", "GhiSet_", "GhiRef_", "GhiM_", "GhiPublic_", "GhiBody_", "GhiStatic_", "GhiStaticRef_", "GhiStaticType_", "GhiNew_", "GhiInit_", "GhiIs_", "GhiFast_", "GhiCaptureStack", "GhiTry", "GhiThrow", "ghiData_", "ghi_"} {
			if strings.HasPrefix(t.Text, prefix) {
				return nil, nil, fmt.Errorf("%s:%d: identifier %s is reserved for the compiler", filename, t.Line, t.Text)
			}
		}
	}
	// Source origins serve diagnostics as well as optional coverage. Storage
	// is allocated lazily when a width-changing rewrite actually occurs.
	mapping := &coverageSourceMap{}
	source = normalizeMapMethod(source, tokens, mapping)
	source, err = normalizeTernaries(filename, source, mapping)
	if err != nil {
		return nil, nil, err
	}
	source, err = normalizeMatches(filename, source, mapping)
	if err != nil {
		return nil, nil, err
	}
	source, err = normalizeOptionalOps(filename, source, mapping)
	if err != nil {
		return nil, nil, err
	}
	source, err = normalizeNamed(filename, source, mapping)
	if err != nil {
		return nil, nil, err
	}
	source, err = normalizeArrows(filename, source, mapping)
	if err != nil {
		return nil, nil, err
	}
	tokens, err = lexSource(filename, source)
	if err != nil {
		return nil, nil, err
	}
	source, err = normalizeNew(filename, source, tokens)
	if err != nil {
		return nil, nil, err
	}
	tokens, err = lexSource(filename, source)
	if err != nil {
		return nil, nil, err
	}
	data := append([]byte(nil), source...)
	if mapping != nil {
		mapping.finish(source)
	}
	u := &unit{Functions: map[string]*functionDecl{}, CoverageSource: mapping}
	depth := 0
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		abstractClass := depth == 0 && t.Text == "abstract" && i+1 < len(tokens) && tokens[i+1].Text == "class"
		finalClass := depth == 0 && t.Text == "final" && i+1 < len(tokens) && tokens[i+1].Text == "class"
		if abstractClass || finalClass {
			i++
		}
		if depth == 0 && (abstractClass || finalClass || t.Text == "class" || (t.Kind == token.INTERFACE && i+1 < len(tokens) && tokens[i+1].Kind == token.IDENT)) {
			class := &classDecl{Interface: t.Kind == token.INTERFACE, Abstract: abstractClass, Final: finalClass, Line: t.Line}
			i++
			if tokens[i].Kind != token.IDENT {
				return nil, nil, fmt.Errorf("%s:%d: expected class name", filename, t.Line)
			}
			class.Name = tokens[i].Text
			i++
			if tokens[i].Kind == token.LBRACK {
				close, err := match(filename, tokens, i, token.LBRACK, token.RBRACK)
				if err != nil {
					return nil, nil, err
				}
				declaration := "package parsed\ntype Parameters" + string(source[tokens[i].Start:tokens[close].End]) + " struct{}"
				tree, err := parser.ParseFile(fset, filename, declaration, parser.AllErrors)
				if err != nil {
					return nil, nil, err
				}
				class.TypeParams = tree.Decls[0].(*ast.GenDecl).Specs[0].(*ast.TypeSpec).TypeParams
				i = close + 1
			}
			clauses := map[string]bool{}
			for tokens[i].Kind != token.LBRACE {
				if tokens[i].Kind == token.EOF {
					return nil, nil, fmt.Errorf("%s:%d: expected class body", filename, t.Line)
				}
				keyword := tokens[i].Text
				if keyword != "extends" && keyword != "implements" {
					return nil, nil, fmt.Errorf("%s:%d: unexpected class clause %s", filename, tokens[i].Line, keyword)
				}
				if clauses[keyword] {
					return nil, nil, fmt.Errorf("%s:%d: duplicate %s clause", filename, tokens[i].Line, keyword)
				}
				clauses[keyword] = true
				i++
				start := i
				for tokens[i].Kind != token.LBRACE && tokens[i].Kind != token.EOF && tokens[i].Text != "implements" && tokens[i].Text != "extends" {
					i++
				}
				if tokens[i].Kind == token.EOF {
					return nil, nil, fmt.Errorf("%s:%d: expected class body", filename, t.Line)
				}
				value := strings.TrimSpace(string(source[tokens[start].Start:tokens[i].Start]))
				if value == "" {
					return nil, nil, fmt.Errorf("%s:%d: %s requires a type name", filename, tokens[start].Line, keyword)
				}
				switch keyword {
				case "extends":
					class.ParentName = value
				case "implements":
					for _, name := range splitTypeNames(value) {
						class.InterfaceNames = append(class.InterfaceNames, strings.TrimSpace(name))
					}
				default:
					return nil, nil, fmt.Errorf("%s:%d: unexpected class clause %s", filename, t.Line, keyword)
				}
			}
			close, err := match(filename, tokens, i, token.LBRACE, token.RBRACE)
			if err != nil {
				return nil, nil, err
			}
			if err := parseMembers(fset, filename, source, tokens, i+1, close, class); err != nil {
				return nil, nil, err
			}
			endOffset := tokens[close].End
			if close+1 < len(tokens) && tokens[close+1].Kind == token.SEMICOLON {
				endOffset = tokens[close+1].End
			}
			erase(data, t.Start, endOffset)
			i = close
			u.Classes = append(u.Classes, class)
			continue
		}
		if depth == 0 && t.Kind == token.FUNC && i+2 < len(tokens) && tokens[i+1].Kind == token.IDENT {
			open := i + 2
			if tokens[open].Kind == token.LBRACK {
				close, err := match(filename, tokens, open, token.LBRACK, token.RBRACK)
				if err != nil {
					return nil, nil, err
				}
				open = close + 1
			}
			if tokens[open].Kind != token.LPAREN {
				continue
			}
			close, err := match(filename, tokens, open, token.LPAREN, token.RPAREN)
			if err != nil {
				return nil, nil, err
			}
			text := string(source[tokens[open].End:tokens[close].Start])
			normalized, defaults, err := normalizeParameters(text)
			if err != nil {
				return nil, nil, err
			}
			copy(data[tokens[open].End:tokens[close].Start], normalized)
			u.Functions[tokens[i+1].Text] = &functionDecl{Defaults: defaults}
		}
		switch t.Kind {
		case token.LBRACE:
			depth++
		case token.RBRACE:
			depth--
		}
	}
	return data, u, nil
}

func parseMembers(fset *token.FileSet, filename string, source []byte, tokens []lexeme, start, end int, class *classDecl) error {
	names := map[string]bool{}
	for i := start; i < end; {
		if tokens[i].Kind == token.SEMICOLON {
			i++
			continue
		}
		visibility := "private"
		override := false
		static, abstract, final, readonly := false, false, false, false
		if class.Interface {
			visibility = "public"
		}
		for i < end && memberModifier(source, tokens, i, end) {
			if tokens[i].Text == "override" {
				override = true
			} else if tokens[i].Text == "static" {
				if static {
					return fmt.Errorf("%s:%d: duplicate static modifier", filename, tokens[i].Line)
				}
				static = true
			} else if tokens[i].Text == "final" {
				if final {
					return fmt.Errorf("%s:%d: duplicate final modifier", filename, tokens[i].Line)
				}
				final = true
			} else if tokens[i].Text == "readonly" {
				if readonly {
					return fmt.Errorf("%s:%d: duplicate readonly modifier", filename, tokens[i].Line)
				}
				readonly = true
			} else if tokens[i].Text == "abstract" {
				if abstract {
					return fmt.Errorf("%s:%d: duplicate abstract modifier", filename, tokens[i].Line)
				}
				abstract = true
			} else {
				visibility = tokens[i].Text
			}
			i++
		}
		if i >= end {
			return fmt.Errorf("%s: expected class member after modifiers", filename)
		}
		first := tokens[i]
		if final && (class.Interface || abstract || static || first.Kind != token.FUNC) {
			return fmt.Errorf("%s:%d: final requires a concrete instance method", filename, first.Line)
		}
		if readonly && (class.Interface || static || first.Kind == token.FUNC || first.Text == "constructor") {
			return fmt.Errorf("%s:%d: readonly requires an instance field", filename, first.Line)
		}
		if class.Interface && (visibility != "public" || override || static || abstract) {
			return fmt.Errorf("%s:%d: interface methods must be public and cannot override", filename, first.Line)
		}
		if first.Kind == token.FUNC || first.Text == "constructor" {
			name := "constructor"
			if first.Kind == token.FUNC {
				i++
				name = tokens[i].Text
			}
			if names[name] {
				return fmt.Errorf("%s:%d: duplicate member %s; overloading is not supported", filename, first.Line, name)
			}
			names[name] = true
			i++
			methodParams := ""
			if tokens[i].Kind == token.LBRACK {
				if class.Interface || abstract || override || name == "constructor" {
					return fmt.Errorf("%s:%d: generic methods require a concrete non-overriding method", filename, first.Line)
				}
				endParams, e := match(filename, tokens, i, token.LBRACK, token.RBRACK)
				if e != nil {
					return e
				}
				methodParams = string(source[tokens[i].Start:tokens[endParams].End])
				i = endParams + 1
			}
			if tokens[i].Kind != token.LPAREN {
				return fmt.Errorf("%s:%d: expected parameter list", filename, first.Line)
			}
			close, err := match(filename, tokens, i, token.LPAREN, token.RPAREN)
			if err != nil {
				return err
			}
			parameterStart := tokens[i].End
			parameters := string(source[parameterStart:tokens[close].Start])
			var promotions []promotion
			if first.Text == "constructor" {
				parameters, promotions, err = promotedParameters(parameters)
				if err != nil {
					return fmt.Errorf("%s:%d: %w", filename, first.Line, err)
				}
			}
			i = close + 1
			resultStart := tokens[close].End
			for i < end && tokens[i].Kind != token.LBRACE && tokens[i].Kind != token.SEMICOLON {
				i++
			}
			var tail string
			if class.Interface || abstract {
				if i < end && tokens[i].Kind == token.LBRACE {
					if abstract {
						return fmt.Errorf("%s:%d: abstract methods cannot have a body", filename, first.Line)
					}
					return fmt.Errorf("%s:%d: interfaces cannot contain method implementations", filename, first.Line)
				}
				tail = string(source[resultStart:tokens[i].Start]) + " {}"
			} else {
				if tokens[i].Kind != token.LBRACE {
					return fmt.Errorf("%s:%d: expected method body", filename, first.Line)
				}
				bodyEnd, err := match(filename, tokens, i, token.LBRACE, token.RBRACE)
				if err != nil {
					return err
				}
				tail = string(source[resultStart:tokens[bodyEnd].End])
				i = bodyEnd + 1
			}
			fn, err := parseFunction(fset, filename, name+methodParams, parameters, tail, first.Line)
			if err != nil {
				return err
			}
			fn.Name = name
			fn.MethodParams = fn.Node.Type.TypeParams
			if fn.MethodParams != nil {
				for _, param := range classParameterNames(&classDecl{TypeParams: fn.MethodParams}) {
					for _, outer := range classParameterNames(class) {
						if param == outer {
							return fmt.Errorf("%s:%d: method type parameter %s shadows class type parameter", filename, first.Line, param)
						}
					}
				}
			}
			// Parameter types live in a separately parsed function fragment. Keep
			// their physical byte origins before class lowering rewrites its header.
			fn.ParameterOrigins = map[*ast.StarExpr]token.Position{}
			fragment := fset.File(fn.Node.Pos())
			parameterOffset := fragment.Offset(fn.Node.Type.Params.Opening) + 1
			ast.Inspect(fn.Node.Type.Params, func(node ast.Node) bool {
				if star, ok := node.(*ast.StarExpr); ok {
					offset := parameterStart + fragment.Offset(star.Pos()) - parameterOffset
					prefix := string(source[:offset])
					fn.ParameterOrigins[star] = token.Position{Line: 1 + strings.Count(prefix, "\n"), Column: offset - strings.LastIndex(prefix, "\n")}
				}
				return true
			})
			if err := class.promote(fn, promotions, names); err != nil {
				return fmt.Errorf("%s:%d: %w", filename, first.Line, err)
			}
			fn.Visibility = visibility
			prefix := string(source[:resultStart])
			fn.SourceTail = token.Position{Filename: filename, Line: 1 + strings.Count(prefix, "\n"), Column: resultStart - strings.LastIndex(prefix, "\n")}
			fn.Override = override
			fn.Final = final
			fn.Static, fn.Abstract = static, abstract
			fn.Owner = class
			if name == "constructor" {
				if class.Interface {
					return fmt.Errorf("interface cannot declare a constructor")
				}
				if static {
					return fmt.Errorf("%s:%d: constructor cannot be static", filename, first.Line)
				}
				if abstract {
					return fmt.Errorf("%s:%d: constructor cannot be abstract", filename, first.Line)
				}
				class.Constructor = fn
			} else {
				class.Methods = append(class.Methods, fn)
			}
		} else {
			if abstract || override {
				return fmt.Errorf("%s:%d: abstract/override modifiers require a method", filename, first.Line)
			}
			if class.Interface {
				return fmt.Errorf("%s:%d: interface members must be methods", filename, first.Line)
			}
			if first.Kind != token.IDENT {
				return fmt.Errorf("%s:%d: expected field or method", filename, first.Line)
			}
			name := first.Text
			if names[name] {
				return fmt.Errorf("duplicate member %s", name)
			}
			names[name] = true
			i++
			typeStart := tokens[i].Start
			i = memberFieldEnd(tokens, i, end)
			text := string(source[first.Start:tokens[i].Start])
			tree, err := parser.ParseFile(fset, filename, "package field\nvar "+text, parser.AllErrors)
			if err != nil {
				return err
			}
			if len(tree.Decls) != 1 {
				return fmt.Errorf("%s:%d: expected one field", filename, first.Line)
			}
			spec := tree.Decls[0].(*ast.GenDecl).Specs[0].(*ast.ValueSpec)
			staticFieldPosition(fset, tree, filename, source, first)
			if spec.Type == nil || len(spec.Names) != 1 || len(spec.Values) > 1 {
				return fmt.Errorf("%s:%d: fields require an explicit type", filename, first.Line)
			}
			typ := spec.Type
			var initial ast.Expr
			if len(spec.Values) == 1 {
				initial = spec.Values[0]
			}
			if initial != nil && !static {
				return fmt.Errorf("%s:%d: instance fields are initialized in constructors", filename, first.Line)
			}
			// Restore the fragment's type positions to the previous ParseExpr origin.
			typeOffset := fset.File(typ.Pos()).Offset(typ.Pos())
			field := &fieldDecl{Name: name, Visibility: visibility, Type: typ, Static: static, Readonly: readonly, Initial: initial, Owner: class, TypeOrigins: map[*ast.StarExpr]token.Position{}}
			ast.Inspect(typ, func(node ast.Node) bool {
				if star, ok := node.(*ast.StarExpr); ok {
					offset := typeStart + fset.File(star.Pos()).Offset(star.Pos()) - typeOffset
					prefix := string(source[:offset])
					field.TypeOrigins[star] = token.Position{Line: 1 + strings.Count(prefix, "\n"), Column: offset - strings.LastIndex(prefix, "\n")}
				}
				return true
			})
			class.Fields = append(class.Fields, field)
		}
	}
	return nil
}

// static/abstract remain usable as ordinary identifiers in pre-1.1 source.
func memberModifier(source []byte, tokens []lexeme, i, end int) bool {
	switch tokens[i].Text {
	case "public", "private", "protected", "override":
		return true
	case "static", "abstract", "final", "readonly":
		if i+1 >= end {
			return false
		}
		// A complete old-style field wins over contextual modifier parsing,
		// including function types and types named constructor/public/static.
		if memberLooksLikeField(source, tokens, i, end) {
			return false
		}
		next := tokens[i+1]
		if next.Kind == token.FUNC {
			return i+2 < end && tokens[i+2].Kind == token.IDENT
		}
		if next.Text == "constructor" || next.Text == "public" || next.Text == "private" || next.Text == "protected" || next.Text == "override" {
			return true
		}
		if next.Text == "final" || next.Text == "readonly" || next.Text == "abstract" || next.Text == "static" {
			return true
		}
		if next.Kind != token.IDENT {
			return false
		}
		return memberLooksLikeField(source, tokens, i+1, end)
	}
	return false
}

func memberLooksLikeField(source []byte, tokens []lexeme, start, end int) bool {
	stop := memberFieldEnd(tokens, start, end)
	tree, err := parser.ParseFile(token.NewFileSet(), "field", "package field\nvar "+string(source[tokens[start].Start:tokens[stop].Start]), 0)
	if err != nil || len(tree.Decls) != 1 {
		return false
	}
	group, ok := tree.Decls[0].(*ast.GenDecl)
	if !ok || len(group.Specs) != 1 {
		return false
	}
	spec, ok := group.Specs[0].(*ast.ValueSpec)
	return ok && len(spec.Names) == 1 && spec.Type != nil
}

func memberFieldEnd(tokens []lexeme, i, end int) int {
	depth := 0
	for i < end {
		if tokens[i].Kind == token.SEMICOLON && depth == 0 {
			break
		}
		switch tokens[i].Kind {
		case token.LPAREN, token.LBRACK, token.LBRACE:
			depth++
		case token.RPAREN, token.RBRACK, token.RBRACE:
			depth--
		}
		i++
	}
	return i
}
