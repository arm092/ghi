// Package fixture materializes concise multi-declaration test documents as
// actual strict Ghi source files. It never changes declaration accessibility.
package fixture

import (
	"go/ast"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type word struct {
	kind       token.Token
	text       string
	start, end int
}
type section struct {
	start, end int
	kind, name string
	exported   bool
}

func words(source string) []word {
	fset := token.NewFileSet()
	file := fset.AddFile("fixture.ghi", -1, len(source))
	var scan scanner.Scanner
	scan.Init(file, []byte(source), func(token.Position, string) {}, 0)
	var out []word
	for {
		pos, kind, text := scan.Scan()
		start := file.Offset(pos)
		end := start + len(text)
		if text == "" {
			end = start + len(kind.String())
		}
		if kind == token.EOF {
			break
		}
		if kind == token.SEMICOLON && text == "\n" {
			end = start
		}
		out = append(out, word{kind, text, start, end})
	}
	return out
}

func sections(source string) []section {
	ts := words(source)
	var out []section
	braces, parens, brackets := 0, 0, 0
	start := -1
	finish := func(end int) {
		if start >= 0 {
			j := start
			explicit := false
			for j < len(ts) && (ts[j].text == "public" || ts[j].text == "private" || ts[j].text == "protected" || ts[j].text == "abstract" || ts[j].text == "final") {
				if ts[j].text != "abstract" && ts[j].text != "final" {
					explicit = true
				}
				j++
			}
			if j < len(ts) {
				name := ""
				if j+1 < len(ts) && ts[j+1].kind == token.IDENT {
					name = ts[j+1].text
				}
				out = append(out, section{ts[start].start, end, ts[j].text, name, explicit})
			}
		}
		start = -1
	}
	for i, t := range ts {
		if braces == 0 && parens == 0 && brackets == 0 {
			if t.kind == token.SEMICOLON {
				finish(t.end)
				continue
			}
			if start >= 0 && i > 0 && ts[i-1].kind == token.RBRACE {
				finish(ts[i-1].end)
			}
			if start < 0 {
				start = i
			}
		}
		switch t.kind {
		case token.LBRACE:
			braces++
		case token.RBRACE:
			braces--
		case token.LPAREN:
			parens++
		case token.RPAREN:
			parens--
		case token.LBRACK:
			brackets++
		case token.RBRACK:
			brackets--
		}
	}
	finish(len(source))
	return out
}

func typeFile(name string) string {
	chars := []rune(name)
	var out strings.Builder
	for i, c := range chars {
		if i > 0 && unicode.IsUpper(c) && chars[i-1] != '_' && (unicode.IsLower(chars[i-1]) || unicode.IsDigit(chars[i-1]) || unicode.IsUpper(chars[i-1]) && i+1 < len(chars) && unicode.IsLower(chars[i+1])) {
			out.WriteByte('_')
		}
		out.WriteRune(unicode.ToLower(c))
	}
	s := strings.Trim(out.String(), "_")
	for strings.Contains(s, "__") {
		s = strings.ReplaceAll(s, "__", "_")
	}
	return s + ".ghi"
}

func aliasUsed(source, alias string) bool {
	ts := words(source)
	for i, t := range ts {
		if (t.text == "class" || t.text == "interface" || t.text == "type" || t.text == "func") && i+2 < len(ts) && ts[i+2].kind == token.LBRACK {
			depth := 1
			for j := i + 3; j < len(ts) && depth > 0; j++ {
				if depth == 1 && (j == i+3 || ts[j-1].kind == token.COMMA) && ts[j].text == alias {
					return false
				}
				switch ts[j].kind {
				case token.LBRACK:
					depth++
				case token.RBRACK:
					depth--
				}
			}
			break
		}
	}
	for i, t := range ts {
		if t.kind != token.IDENT || t.text != alias {
			continue
		}
		if i > 0 && ts[i-1].kind == token.PERIOD {
			continue
		}
		if i+1 < len(ts) && ts[i+1].kind == token.COLON {
			continue
		}
		if i > 0 && i+1 < len(ts) && ts[i+1].kind == token.IDENT {
			previous := ts[i-1]
			if previous.kind == token.LBRACE || previous.kind == token.SEMICOLON || previous.kind == token.LPAREN || previous.kind == token.COMMA || previous.text == "public" || previous.text == "private" || previous.text == "protected" {
				continue
			}
		}
		return true
	}
	return false
}

// ExplicitExports is used by the one-time corpus migration, never by test
// execution. Authored fixtures must state their intended public declarations.
func ExplicitExports(source string) string {
	if !strings.Contains(source, "namespace ") {
		return source
	}
	parts := sections(source)
	for i := len(parts) - 1; i >= 0; i-- {
		s := parts[i]
		if s.exported || !ast.IsExported(s.name) {
			continue
		}
		switch s.kind {
		case "class", "interface", "enum", "type", "func", "const", "var":
			source = source[:s.start] + "public " + source[s.start:]
		}
	}
	return source
}

// Split retains source byte/line positions in each fragment using whitespace
// masks. Import aliases are copied only to fragments that use them; unused
// imports stay in the original fragment so negative tests retain their errors.
func Split(files map[string]string) map[string]string {
	out := map[string]string{}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		source := files[name]
		if filepath.Ext(name) != ".ghi" || strings.Contains("/"+filepath.ToSlash(name), "/tests/") {
			out[name] = source
			continue
		}
		parts := sections(source)
		var header *section
		var imports, bodies []section
		for _, s := range parts {
			switch s.kind {
			case "namespace":
				copy := s
				header = &copy
			case "import":
				imports = append(imports, s)
			default:
				bodies = append(bodies, s)
			}
		}
		if header == nil {
			out[name] = source
			continue
		}
		groups := map[string][]section{}
		base := filepath.Base(name)
		stem := strings.TrimSuffix(base, ".ghi")
		kinds := map[string]bool{}
		for _, body := range bodies {
			kinds[body.kind] = true
		}
		for _, s := range bodies {
			target := base
			switch s.kind {
			case "class", "interface", "enum", "type":
				if s.name != "" {
					target = typeFile(s.name)
				}
			case "const":
				if len(kinds) > 1 {
					target = stem + "_constants.ghi"
				}
			case "var":
				if len(kinds) > 1 {
					target = stem + "_state.ghi"
				}
			}
			groups[target] = append(groups[target], s)
		}
		if len(groups) == 0 {
			out[name] = source
			continue
		}
		// Preserve the requested original filename for a function/empty fragment.
		if _, ok := groups[base]; !ok {
			groups[base] = nil
		}
		importTargets := map[int]map[string]bool{}
		for index, imp := range imports {
			ts := words(source[imp.start:imp.end])
			alias := ""
			if len(ts) > 1 {
				if ts[1].kind == token.STRING {
					path, _ := strconv.Unquote(ts[1].text)
					alias = path[strings.LastIndex(path, "/")+1:]
				} else {
					for _, t := range ts[1:] {
						if t.kind == token.IDENT {
							alias = t.text
						}
					}
				}
			}
			targets := map[string]bool{}
			if alias != "_" && alias != "" {
				for target, items := range groups {
					for _, body := range items {
						if aliasUsed(source[body.start:body.end], alias) {
							targets[target] = true
						}
					}
				}
			}
			if len(targets) == 0 {
				targets[base] = true
			}
			importTargets[index] = targets
		}
		if len(groups) == 1 {
			if _, unchanged := groups[base]; unchanged {
				out[name] = source
				continue
			}
		}
		for target, items := range groups {
			data := []byte(source)
			for i, c := range data {
				if c != '\n' && c != '\r' {
					data[i] = ' '
				}
			}
			keep := func(s section) { copy(data[s.start:s.end], source[s.start:s.end]) }
			keep(*header)
			if strings.HasPrefix(source, "\ufeff") {
				copy(data[:3], source[:3])
			}
			for index, imp := range imports {
				if importTargets[index][target] {
					keep(imp)
				}
			}
			for _, body := range items {
				keep(body)
			}
			path := filepath.Join(filepath.Dir(name), target)
			if _, exists := out[path]; exists {
				return files
			} // Invalid duplicate types remain invalid.
			out[path] = string(data)
		}
	}
	return out
}

// WriteFile accepts a test document, not necessarily a single production file.
// Contract tests that exercise real file boundaries write their source directly.
func WriteFile(path string, data []byte, mode os.FileMode) error {
	if filepath.Ext(path) != ".ghi" {
		return os.WriteFile(path, data, mode)
	}
	for name, source := range Split(map[string]string{filepath.Base(path): string(data)}) {
		target := filepath.Join(filepath.Dir(path), name)
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(target, []byte(source), mode); err != nil {
			return err
		}
	}
	return nil
}
