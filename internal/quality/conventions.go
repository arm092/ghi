package quality

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

var generatedHeader = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.\r?$`)
var snakeFile = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*\.ghi$`)

func generatedSource(path string, content []byte) bool {
	for _, part := range strings.Split(filepath.ToSlash(filepath.Dir(path)), "/") {
		switch part {
		case "generated", ".ghi", "vendor":
			return true
		}
	}
	return strings.HasSuffix(path, ".gen.ghi") || generatedHeader.Match(content)
}

func typeFilename(name string) string {
	var b strings.Builder
	chars := []rune(name)
	for i, c := range chars {
		if i > 0 && unicode.IsUpper(c) && (unicode.IsLower(chars[i-1]) || unicode.IsDigit(chars[i-1]) || i+1 < len(chars) && unicode.IsLower(chars[i+1]) && unicode.IsUpper(chars[i-1])) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(c))
	}
	return b.String() + ".ghi"
}

func conventionFindings(path string, tokens []Token) []Finding {
	if len(tokens) == 0 {
		return nil
	}
	var out []Finding
	add := func(rule string, t Token, msg string) {
		out = append(out, Finding{Rule: rule, Message: msg, Line: t.Line, Column: t.Column, Start: t.Start, End: t.End})
	}
	lower := func(rule string, t Token) {
		if t.Kind == "IDENT" && t.Text != "_" && (strings.Contains(t.Text, "_") || !unicode.IsLower([]rune(t.Text + " ")[0])) {
			add(rule, t, t.Text+" should use lowerCamelCase")
		}
	}
	file := filepath.Base(path)
	production := !strings.Contains("/"+filepath.ToSlash(path), "/tests/")
	if !snakeFile.MatchString(file) {
		add("naming_file", tokens[0], "expected snake_case.ghi")
	}
	var types, functions, constants, variables []Token
	depth := 0
	classEnd := -1
	for i, t := range tokens {
		if t.Kind == "{" {
			depth++
			continue
		}
		if t.Kind == "}" {
			depth--
			continue
		}
		if i+1 >= len(tokens) {
			continue
		}
		next := tokens[i+1]
		previous := i - 1
		for previous >= 0 && tokens[previous].Kind == "COMMENT" {
			previous--
		}
		start := previous < 0 || tokens[previous].Kind == ";" || tokens[previous].Kind == "{"
		if depth == 0 && (start || declarationPrefix(tokens, previous)) {
			switch t.Text {
			case "namespace":
				for j := i + 1; j < len(tokens) && (tokens[j].Kind == "IDENT" || tokens[j].Kind == "."); j++ {
					if strings.ToLower(tokens[j].Text) != tokens[j].Text {
						add("naming_namespace", tokens[j], "namespace segment should be lowercase")
					}
				}
			case "class", "type", "interface", "enum":
				if next.Kind != "IDENT" {
					continue
				}
				types = append(types, next)
				if badName(next.Text, "camel", true) {
					add("naming_type", next, "expected PascalCase")
				}
				if t.Text == "class" || t.Text == "interface" {
					if open := nextKind(tokens, i+2, "{"); open >= 0 {
						classEnd = tokens[open].Matching
					}
				}
			case "var":
				variables = append(variables, t)
			case "const":
				constants = append(constants, t)
			case "func":
				if next.Kind == "IDENT" {
					functions = append(functions, next)
				}
			}
		}
		inClass := depth == 1 && i < classEnd
		if inClass && start && t.Kind == "IDENT" {
			if field, ok := classField(tokens, i, classEnd); ok {
				lower("naming_member", field)
			}
		}
		if t.Kind == "func" || inClass && start && t.Text == "constructor" {
			open := i + 1
			if next.Kind == "IDENT" {
				if inClass {
					lower("naming_member", next)
				}
				open++
			}
			if open < len(tokens) && tokens[open].Kind == "[" {
				open = tokens[open].Matching + 1
			}
			if open >= len(tokens) || tokens[open].Kind != "(" {
				continue
			}
			end := tokens[open].Matching
			if end <= open || end >= len(tokens) {
				continue
			}
			for j := open + 1; j < end; j++ {
				if (j == open+1 || tokens[j-1].Kind == ",") && j+1 < end && tokens[j+1].Kind != "." && tokens[j+1].Kind != "," {
					if t.Text == "constructor" && promotionVisibility(tokens[j].Text) {
						k := j + 1
						if k+2 < end && tokens[k].Text == "readonly" && tokens[k+2].Kind != "," && tokens[k+2].Kind != "=" {
							k++
						}
						if k < end {
							lower("naming_member", tokens[k])
						}
						continue
					}
					lower("naming_variable", tokens[j])
					for k := j - 2; k > open && tokens[k].Kind == "IDENT" && (k == open+1 || tokens[k-1].Kind == ","); k -= 2 {
						lower("naming_variable", tokens[k])
					}
				}
				if tokens[j].Matching > j && tokens[j].Matching <= end {
					j = tokens[j].Matching
				}
			}
		}
		if depth > 0 && !inClass {
			if t.Kind == "var" || t.Text == "catch" {
				lower("naming_variable", next)
			}
			if t.Kind == ":=" {
				for j := i - 1; j >= 0 && tokens[j].Kind == "IDENT"; j -= 2 {
					lower("naming_variable", tokens[j])
					if j < 1 || tokens[j-1].Kind != "," {
						break
					}
				}
			}
		}
	}
	if production && len(types) > 0 {
		if len(types) == 1 && !badName(types[0].Text, "camel", true) {
			if want := typeFilename(types[0].Text); file != want {
				add("naming_file", types[0], "expected "+want)
			}
		}
		for _, t := range types[1:] {
			add("file_organization", t, "move additional type to its own file")
		}
		for _, t := range functions {
			add("file_organization", t, "move free function to a function-only file")
		}
	}
	if production && len(types)+len(functions)+len(constants) > 0 {
		for _, t := range variables {
			add("file_organization", t, "keep variables in a separate file")
		}
	}
	if production && len(types)+len(functions) > 0 {
		for _, t := range constants {
			add("file_organization", t, "keep constants in a separate file")
		}
	}
	return out
}

// Mirror the compiler's field-first interpretation of contextual modifiers.
// A complete field such as "static Item[int]" names the field static.
func classField(tokens []Token, i, end int) (Token, bool) {
	for i < end && i < len(tokens) {
		t := tokens[i]
		if t.Kind == "COMMENT" {
			i++
			continue
		}
		switch t.Text {
		case "public", "protected", "private", "override":
			i++
		case "static", "abstract", "final", "readonly":
			if i+2 < end && tokens[i+1].Kind == "func" && tokens[i+2].Kind == "IDENT" {
				return Token{}, false
			}
			var decl strings.Builder
			decl.WriteString("package p\nvar ")
			for j := i; j < end && j < len(tokens); j++ {
				if tokens[j].Kind == ";" || tokens[j].Kind == "=" {
					break
				}
				if tokens[j].Kind != "COMMENT" {
					decl.WriteString(tokens[j].Text)
					decl.WriteByte(' ')
				}
			}
			tree, err := parser.ParseFile(token.NewFileSet(), "field", decl.String(), 0)
			if err == nil && len(tree.Decls) == 1 {
				group, ok := tree.Decls[0].(*ast.GenDecl)
				if ok && len(group.Specs) == 1 {
					if spec, ok := group.Specs[0].(*ast.ValueSpec); ok && spec.Type != nil {
						return t, true
					}
				}
			}
			i++
		default:
			return t, t.Kind == "IDENT" && t.Text != "constructor"
		}
	}
	return Token{}, false
}

func declarationPrefix(tokens []Token, i int) bool {
	for ; i >= 0; i-- {
		if tokens[i].Kind == "COMMENT" {
			continue
		}
		switch tokens[i].Text {
		case "public", "private", "abstract", "final":
			continue
		default:
			return tokens[i].Kind == ";"
		}
	}
	return true
}

func promotionVisibility(name string) bool {
	return name == "public" || name == "private" || name == "protected"
}
