package quality

import (
	"strings"
	"unicode"
)

// These checks intentionally use the compiler's validated original token stream.
// They do not claim resolved symbols or control flow across arbitrary statements.
func lintTokens(tokens []Token, namingStyle string) []Finding {
	result := []Finding{}
	identCount := map[string]int{}
	for _, token := range tokens {
		if token.Kind == "IDENT" {
			identCount[token.Text]++
		}
	}
	add := func(rule string, token Token, message string) {
		result = append(result, Finding{Rule: rule, Message: message, Line: token.Line, Column: token.Column, Start: token.Start, End: token.End})
	}
	depth := 0
	for i, token := range tokens {
		switch token.Kind {
		case "{":
			depth++
		case "}":
			depth--
		}
		if token.Kind == "IDENT" && token.Text != "_" && identCount[token.Text] == 1 && i+1 < len(tokens) && tokens[i+1].Kind == ":=" {
			add("unused_local", token, "local name has no other identifier occurrence in this file")
		}
		if token.Kind == "import" {
			alias := importAlias(tokens, i)
			if alias >= 0 && tokens[alias].Text != "_" && tokens[alias].Text != "." && identCount[tokens[alias].Text] == 1 {
				add("unused_import", tokens[alias], "import alias has no other identifier occurrence in this file")
			}
		}
		if token.Kind == "IDENT" && token.Text == "catch" {
			open := nextKind(tokens, i+1, "{")
			if open >= 0 && tokens[open].Matching > open {
				empty := true
				for j := open + 1; j < tokens[open].Matching; j++ {
					if tokens[j].Kind != "COMMENT" && tokens[j].Kind != ";" {
						empty = false
						break
					}
				}
				if empty {
					add("empty_catch", token, "catch block is empty")
				}
			}
		}
		if token.Kind == "func" || token.Kind == "IDENT" && token.Text == "constructor" {
			open := nextKind(tokens, i+1, "(")
			if open >= 0 && open <= i+2 && tokens[open].Matching > open {
				close := tokens[open].Matching
				if nextKind(tokens, close+1, "{") >= 0 {
					for j := open + 1; j < close; j++ {
						if token.Text == "constructor" && promotionVisibility(tokens[j].Text) {
							continue
						}
						if tokens[j].Kind == "IDENT" && (j == open+1 || tokens[j-1].Kind == ",") && tokens[j].Text != "_" && identCount[tokens[j].Text] == 1 {
							add("unused_parameter", tokens[j], "parameter name has no other identifier occurrence in this file")
						}
					}
				}
			}
		}
		if token.Kind == "func" && i+1 < len(tokens) && tokens[i+1].Kind == "IDENT" {
			name := tokens[i+1].Text
			if badName(name, namingStyle, false) && (depth > 0 || !unicode.IsUpper([]rune(name)[0])) {
				add("naming", tokens[i+1], "function name does not match configured style")
			}
		}
		if token.Kind == "IDENT" && token.Text == "class" && i+1 < len(tokens) && tokens[i+1].Kind == "IDENT" {
			if badName(tokens[i+1].Text, namingStyle, true) {
				add("naming", tokens[i+1], "class name should use PascalCase")
			}
		}
	}
	result = append(result, blockFindings(tokens)...)
	result = append(result, duplicateBranchFindings(tokens)...)
	return result
}

func importAlias(tokens []Token, start int) int {
	if start+1 >= len(tokens) {
		return -1
	}
	// Only explicit aliases are unambiguous without namespace resolution.
	if start+2 < len(tokens) && tokens[start+1].Kind == "IDENT" && tokens[start+2].Kind == "STRING" {
		return start + 1
	}
	return -1
}

func nextKind(tokens []Token, start int, kind string) int {
	for i := start; i < len(tokens); i++ {
		if tokens[i].Kind == kind {
			return i
		}
		if tokens[i].Kind == ";" {
			return -1
		}
	}
	return -1
}

func badName(name, style string, class bool) bool {
	if name == "_" || name == "" {
		return false
	}
	if class {
		return strings.Contains(name, "_") || !unicode.IsUpper([]rune(name)[0])
	}
	if style == "snake" {
		for _, r := range name {
			if unicode.IsUpper(r) {
				return true
			}
		}
		return false
	}
	return strings.Contains(name, "_")
}

func blockFindings(tokens []Token) []Finding {
	result := []Finding{}
	for open, token := range tokens {
		if token.Kind != "{" || token.Matching <= open {
			continue
		}
		close := token.Matching
		// Switch cases are separate control-flow paths inside one brace pair.
		switchBody := false
		for i := open + 1; i < close; i++ {
			if tokens[i].Kind == "case" || tokens[i].Kind == "default" {
				switchBody = true
				break
			}
		}
		if switchBody {
			continue
		}
		for i := open + 1; i < close; i++ {
			if tokens[i].Kind == "{" && tokens[i].Matching > i {
				i = tokens[i].Matching
				continue
			}
			if tokens[i].Kind != "return" && !(tokens[i].Kind == "IDENT" && tokens[i].Text == "throw") {
				continue
			}
			end := i + 1
			for end < close && tokens[end].Kind != ";" {
				if (tokens[end].Kind == "(" || tokens[end].Kind == "[" || tokens[end].Kind == "{") && tokens[end].Matching > end {
					end = tokens[end].Matching
				}
				end++
			}
			for end < close && (tokens[end].Kind == ";" || tokens[end].Kind == "COMMENT") {
				end++
			}
			if end < close {
				result = append(result, Finding{Rule: "unreachable", Message: "statement follows unconditional return or throw in the same block", Line: tokens[end].Line, Column: tokens[end].Column, Start: tokens[end].Start, End: tokens[end].End})
			}
			break
		}
	}
	return result
}
