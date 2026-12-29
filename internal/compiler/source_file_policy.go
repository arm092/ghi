package compiler

import (
	"fmt"
	"go/token"
	"path/filepath"
	"strings"
	"unicode"
)

func sourceTypeFilename(name string) string {
	chars := []rune(name)
	var out strings.Builder
	for i, c := range chars {
		if unicode.IsUpper(c) && i > 0 && chars[i-1] != '_' && (unicode.IsLower(chars[i-1]) || unicode.IsDigit(chars[i-1]) || unicode.IsUpper(chars[i-1]) && i+1 < len(chars) && unicode.IsLower(chars[i+1])) {
			out.WriteByte('_')
		}
		out.WriteRune(unicode.ToLower(c))
	}
	name = strings.Trim(out.String(), "_")
	for strings.Contains(name, "__") {
		name = strings.ReplaceAll(name, "__", "_")
	}
	return name + ".ghi"
}

func snakeSourceFilename(name string) bool {
	if !strings.HasSuffix(name, ".ghi") {
		return false
	}
	chars := []rune(strings.TrimSuffix(name, ".ghi"))
	if len(chars) == 0 || !unicode.IsLower(chars[0]) {
		return false
	}
	for i, c := range chars {
		if c == '_' {
			if i == len(chars)-1 || chars[i+1] == '_' {
				return false
			}
			continue
		}
		if !unicode.IsLower(c) && !unicode.IsDigit(c) {
			return false
		}
	}
	return true
}

func (file *sourceFile) validateSourceFile(test bool) error {
	if file.Unit.Native {
		return nil
	}
	base := filepath.Base(file.Path)
	if file.RelativeDir != "" && file.RelativeDir != "." {
		for _, segment := range strings.Split(filepath.ToSlash(file.RelativeDir), "/") {
			if !token.IsIdentifier(segment) {
				return fmt.Errorf("%s:1: namespace directory segment %q must be an identifier", file.Path, segment)
			}
		}
	}
	if file.ExpectedNamespace != "" && file.NamespaceName != file.ExpectedNamespace {
		return fmt.Errorf("%s:1: namespace %s does not match its directory; expected namespace %s", file.Path, file.NamespaceName, file.ExpectedNamespace)
	}
	if !snakeSourceFilename(base) {
		return fmt.Errorf("%s:1: source filename must use snake_case.ghi", file.Path)
	}
	if test {
		return nil
	}
	types := []*namespaceDeclaration{}
	categories := map[string]bool{}
	for _, decl := range file.Unit.orderedDeclarations() {
		switch decl.Kind {
		case "class", "interface", "enum", "type":
			types = append(types, decl)
			categories["type"] = true
		case "func":
			categories["function"] = true
		case "const":
			categories["constant"] = true
		case "var":
			categories["variable"] = true
		}
	}
	if len(types) > 1 {
		return fmt.Errorf("%s:%d: a type file must declare exactly one named type", file.Path, types[1].Line)
	}
	if len(categories) > 1 {
		return fmt.Errorf("%s:1: cannot mix namespace types, functions, constants or variables in one file", file.Path)
	}
	if len(types) == 1 {
		want := sourceTypeFilename(types[0].Name)
		if base != want {
			return fmt.Errorf("%s:%d: type %s must be declared in %s", file.Path, types[0].Line, types[0].Name, want)
		}
	}
	return nil
}

func expectedDirectoryNamespace(prefix, relative string) string {
	if relative == "." || relative == "" {
		if prefix != "" {
			return prefix
		}
		return "main"
	}
	suffix := strings.ReplaceAll(filepath.ToSlash(relative), "/", ".")
	if prefix != "" {
		return prefix + "." + suffix
	}
	return suffix
}

func (p *program) validateSourceFiles() error {
	for _, ns := range p.Ordered {
		if ns == p.Runtime {
			continue
		}
		for _, file := range ns.Files {
			if err := file.validateSourceFile(file.Test); err != nil {
				return err
			}
		}
	}
	return nil
}
