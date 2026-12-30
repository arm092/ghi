package quality

import (
	"fmt"
	"sort"
)

// safeParameterFix changes only unreferenced simple parameters of concrete
// top-level functions. It never removes a parameter or alters call arguments.
func safeParameterFix(source []byte, tokens []Token) ([]byte, error) {
	counts := map[string]int{}
	for _, token := range tokens {
		if token.Kind == "IDENT" {
			counts[token.Text]++
		}
	}
	type edit struct{ start, end int }
	edits := []edit{}
	for i := 0; i+3 < len(tokens); i++ {
		if tokens[i].Kind != "func" || tokens[i+1].Kind != "IDENT" || tokens[i+2].Kind != "(" {
			continue
		}
		// A public parameter name is part of the named-call API.
		prev := i - 1
		for prev >= 0 && tokens[prev].Kind == "COMMENT" {
			prev--
		}
		if prev >= 0 && tokens[prev].Text == "public" {
			continue
		}
		nested := false
		for j := 0; j < i; j++ {
			if tokens[j].Kind == "{" && tokens[j].Matching > i {
				nested = true
				break
			}
		}
		if nested {
			continue
		}
		open := i + 2
		close := tokens[open].Matching
		if close <= open || close >= len(tokens) {
			continue
		}
		body := nextKind(tokens, close+1, "{")
		if body < 0 || tokens[body].Matching <= body {
			continue
		}
		defaulted := false
		grouped := false
		segmentStart := open + 1
		for j := open + 1; j < close; j++ {
			if tokens[j].Kind == "=" {
				defaulted = true
			}
			if tokens[j].Kind == "," {
				// A segment with only a name shares its type with a later segment.
				if j-segmentStart < 2 {
					grouped = true
				}
				segmentStart = j + 1
			}
		}
		if defaulted || grouped {
			continue
		}
		for j := open + 1; j+1 < close; j++ {
			if j != open+1 && tokens[j-1].Kind != "," {
				continue
			}
			name := tokens[j]
			if name.Kind != "IDENT" || name.Text == "_" || counts[name.Text] != 1 {
				continue
			}
			// The complete parameter must be `name simpleType`.
			if tokens[j+1].Kind != "IDENT" || j+2 != close && tokens[j+2].Kind != "," {
				continue
			}
			if name.Start < 0 || name.End > len(source) || name.End <= name.Start || string(source[name.Start:name.End]) != name.Text {
				return nil, fmt.Errorf("parameter token does not match original source")
			}
			edits = append(edits, edit{name.Start, name.End})
		}
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	result := append([]byte(nil), source...)
	for _, edit := range edits {
		result = append(append(append([]byte(nil), result[:edit.start]...), '_'), result[edit.end:]...)
	}
	return result, nil
}
