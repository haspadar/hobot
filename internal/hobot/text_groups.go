package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"regexp/syntax"
)

const (
	maxTextInputs = 10000
	maxTextWork   = 16 << 20
)

type groupPattern struct {
	expression *regexp.Regexp
	cost       int
}

// Unlike repeated suffix searches, a first match retains the original input
// boundary, so anchors and empty matches are safe here.
func compileGroupPattern(pattern string) (groupPattern, error) {
	if len(pattern) == 0 || len(pattern) > 1024 {
		return groupPattern{}, fmt.Errorf("pattern requires 1..1024 bytes")
	}
	tree, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return groupPattern{}, err
	}
	program, err := syntax.Compile(tree.Simplify())
	if err != nil {
		return groupPattern{}, err
	}
	if len(program.Inst) > 4096 {
		return groupPattern{}, fmt.Errorf("pattern exceeds 4096 RE2 instructions")
	}
	expression, err := regexp.Compile(pattern)
	if err != nil {
		return groupPattern{}, err
	}
	if expression.NumSubexp() == 0 {
		return groupPattern{}, fmt.Errorf("regex_groups requires at least one capture group")
	}
	return groupPattern{expression: expression, cost: len(program.Inst)}, nil
}

func decodeTextInputs(raw json.RawMessage) ([]string, int, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('[') {
		return nil, 0, fmt.Errorf("texts must be an array of strings")
	}
	texts := make([]string, 0)
	size := 0
	for decoder.More() {
		if len(texts) == maxTextInputs {
			return nil, 0, fmt.Errorf("texts exceeds %d inputs", maxTextInputs)
		}
		var text *string
		if err := decoder.Decode(&text); err != nil || text == nil {
			return nil, 0, fmt.Errorf("texts[%d] must be a string", len(texts))
		}
		size += len(*text)
		if size > maxOutput {
			return nil, 0, &http.MaxBytesError{Limit: maxOutput}
		}
		texts = append(texts, *text)
	}
	if _, err := decoder.Token(); err != nil {
		return nil, 0, err
	}
	return texts, size, nil
}

type compiledGroupSelections struct {
	selections namedSelections
	patterns   map[string]groupPattern
}

func validateGroupSelections(request extractionRequest) (compiledGroupSelections, error) {
	if request.HTML != nil || request.HTMLMaxNodes != 0 {
		return compiledGroupSelections{}, fmt.Errorf("texts cannot combine with html or html_max_nodes")
	}
	// Decode this mode with its own narrow wire type: a forbidden field remains
	// forbidden even when its value is empty, false or null.
	var selections map[string]struct {
		Type    string `json:"type"`
		Pattern string `json:"pattern"`
	}
	decoder := json.NewDecoder(bytes.NewReader(request.Results))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&selections); err != nil {
		return compiledGroupSelections{}, err
	}
	if len(selections) == 0 || len(selections) > maxResults {
		return compiledGroupSelections{}, fmt.Errorf("results must contain 1..%d entries", maxResults)
	}
	groups := compiledGroupSelections{
		selections: make(namedSelections, len(selections)),
		patterns:   make(map[string]groupPattern, len(selections)),
	}
	for name, selection := range selections {
		if name == "" || len(name) > 64 {
			return compiledGroupSelections{}, fmt.Errorf("invalid result name")
		}
		if selection.Type != "regex_groups" {
			return compiledGroupSelections{}, fmt.Errorf("result %q: texts requires regex_groups", name)
		}
		pattern, ok := groups.patterns[selection.Pattern]
		if !ok {
			var err error
			pattern, err = compileGroupPattern(selection.Pattern)
			if err != nil {
				return compiledGroupSelections{}, fmt.Errorf("result %q: %w", name, err)
			}
		}
		groups.patterns[selection.Pattern] = pattern
		groups.selections[name] = ResultSelection{Type: selection.Type, Pattern: selection.Pattern}
	}
	return groups, nil
}

func (h *FetchHandler) serveTextExtraction(ctx context.Context, w http.ResponseWriter, request extractionRequest) {
	groups, err := validateGroupSelections(request)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	texts, size, err := decodeTextInputs(request.Texts)
	if err != nil {
		writeExtractionInputError(w, err)
		return
	}
	// Charge the full source plus EOF/lookahead conservatively across every
	// selection before matching. The reader also bounds actual work and observes
	// cancellation; regexp itself treats reader errors as EOF.
	var work int64
	for _, selection := range groups.selections {
		work += int64(size+len(texts)) * int64(groups.patterns[selection.Pattern].cost) * 2
	}
	if work > maxTextWork {
		writeError(w, http.StatusUnprocessableEntity, "text match work exceeds 16777216 instruction-bytes")
		return
	}
	budget := maxTextWork
	result, err := readNamedResults(ctx, Result{}, groups.selections, func(selection ResultSelection) (json.RawMessage, error) {
		return readTextGroups(ctx, texts, groups.patterns[selection.Pattern], &budget)
	})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, struct {
		Results map[string]json.RawMessage `json:"results"`
	}{result.Results})
}

func readTextGroups(ctx context.Context, texts []string, pattern groupPattern, budget *int) (json.RawMessage, error) {
	output := []byte{'['}
	for i, text := range texts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		reader := &textMatchReader{source: []byte(text), cost: pattern.cost, budget: budget, check: ctx.Err}
		indices := pattern.expression.FindReaderSubmatchIndex(reader)
		if reader.err != nil {
			return nil, reader.err
		}
		var groups []any
		if indices != nil {
			groups = make([]any, pattern.expression.NumSubexp())
			for group := range groups {
				start, end := indices[2*(group+1)], indices[2*(group+1)+1]
				if start >= 0 {
					groups[group] = text[start:end]
				}
			}
		}
		encoded, err := json.Marshal(groups)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			output = append(output, ',')
		}
		if len(output)+len(encoded)+1 > maxOutput {
			return nil, fmt.Errorf("text groups exceed output limit")
		}
		output = append(output, encoded...)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return append(output, ']'), nil
}
