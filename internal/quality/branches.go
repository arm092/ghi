package quality

import "strings"

func duplicateBranchFindings(tokens []Token) []Finding {
	result := []Finding{}
	for i, token := range tokens {
		if token.Kind != "if" {
			continue
		}
		body := nextKind(tokens, i+1, "{")
		if body < 0 || tokens[body].Matching <= body {
			continue
		}
		end := tokens[body].Matching
		elseIndex := nextSignificant(tokens, end+1)
		if elseIndex >= len(tokens) || tokens[elseIndex].Kind != "else" {
			continue
		}
		next := nextSignificant(tokens, elseIndex+1)
		if next >= len(tokens) {
			continue
		}
		if tokens[next].Kind == "if" {
			secondBody := nextKind(tokens, next+1, "{")
			if secondBody > next && signature(tokens[i+1:body]) == signature(tokens[next+1:secondBody]) {
				result = append(result, Finding{Rule: "identical_condition", Message: "adjacent if branches use identical token conditions", Line: tokens[next].Line, Column: tokens[next].Column, Start: tokens[next].Start, End: tokens[next].End})
			}
			continue
		}
		if tokens[next].Kind == "{" && tokens[next].Matching > next && signature(tokens[body+1:end]) == signature(tokens[next+1:tokens[next].Matching]) {
			result = append(result, Finding{Rule: "identical_branch", Message: "if and else branches have identical token bodies", Line: tokens[next].Line, Column: tokens[next].Column, Start: tokens[next].Start, End: tokens[next].End})
		}
	}
	return result
}

func nextSignificant(tokens []Token, start int) int {
	for start < len(tokens) && (tokens[start].Kind == "COMMENT" || tokens[start].Kind == ";") {
		start++
	}
	return start
}

func signature(tokens []Token) string {
	parts := make([]string, 0, len(tokens))
	for _, token := range tokens {
		if token.Kind == "COMMENT" || token.Kind == ";" && token.Implicit {
			continue
		}
		parts = append(parts, token.Kind+":"+token.Text)
	}
	return strings.Join(parts, "\x00")
}
