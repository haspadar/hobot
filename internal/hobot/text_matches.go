package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"regexp/syntax"
	"unicode/utf8"

	"golang.org/x/net/html/charset"
)

func compileTextPattern(pattern string) (*regexp.Regexp, int, error) {
	if len(pattern) == 0 || len(pattern) > 1024 {
		return nil, 0, fmt.Errorf("pattern requires 1..1024 bytes")
	}
	tree, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return nil, 0, err
	}
	if err := validateTextTree(tree); err != nil {
		return nil, 0, err
	}
	program, err := syntax.Compile(tree.Simplify())
	if err != nil {
		return nil, 0, err
	}
	if len(program.Inst) > 4096 {
		return nil, 0, fmt.Errorf("pattern exceeds 4096 RE2 instructions")
	}
	re, err := regexp.Compile(pattern)
	if err == nil && re.MatchString("") {
		return nil, 0, fmt.Errorf("pattern must not match empty text")
	}
	return re, len(program.Inst), err
}

func readTextMatches(ctx context.Context, body []byte, contentType, pattern string) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	re, cost, err := compileTextPattern(pattern)
	if err != nil {
		return nil, err
	}
	if len(body) > maxJSONSource {
		return nil, fmt.Errorf("text source exceeds %d bytes", maxJSONSource)
	}
	if len(body) == 0 {
		return json.RawMessage(`[]`), nil
	}
	reader, err := charset.NewReader(bytes.NewReader(body), contentType)
	if err != nil {
		return nil, err
	}
	source, err := io.ReadAll(io.LimitReader(reader, maxJSONSource+1))
	if err != nil {
		return nil, err
	}
	if len(source) > maxJSONSource {
		return nil, fmt.Errorf("decoded text source exceeds %d bytes", maxJSONSource)
	}
	if int64(len(source)+1)*int64(cost) > 16<<20 {
		return nil, fmt.Errorf("text match work exceeds 16777216 instruction-bytes")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	indices := make([][]int, 0)
	budget := 16 << 20
	for offset := 0; offset < len(source); {
		reader := &textMatchReader{source: source[offset:], cost: cost, budget: &budget, check: ctx.Err}
		index := re.FindReaderIndex(reader)
		// regexp treats reader errors as EOF and may return a provisional match.
		if reader.err != nil {
			return nil, reader.err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if index == nil {
			break
		}
		indices = append(indices, []int{offset + index[0], offset + index[1]})
		if len(indices) > 10000 {
			return nil, fmt.Errorf("text matches exceed 10000")
		}
		offset += index[1]
	}
	values := make([]string, 0, len(indices))
	size := 2
	for _, index := range indices {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		value := string(source[index[0]:index[1]])
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		size += len(encoded) + 1
		if size > maxOutput {
			return nil, fmt.Errorf("text matches exceed output limit")
		}
		values = append(values, value)
	}
	return json.Marshal(values)
}

// Boundary assertions depend on the original input position, which suffix searches lose.
func validateTextTree(tree *syntax.Regexp) error {
	switch tree.Op {
	case syntax.OpBeginLine, syntax.OpEndLine, syntax.OpBeginText, syntax.OpEndText, syntax.OpWordBoundary, syntax.OpNoWordBoundary:
		return fmt.Errorf("pattern must not contain boundary assertions")
	}
	for _, sub := range tree.Sub {
		if err := validateTextTree(sub); err != nil {
			return err
		}
	}
	return nil
}

// Charge every read, including lookahead, EOF and repeated suffix scans. The RE2
// machine has at most cost instructions per rune; no unbounded search escapes this reader.
type textMatchReader struct {
	source []byte
	cost   int
	budget *int
	check  func() error
	err    error
}

func (r *textMatchReader) ReadRune() (rune, int, error) {
	if r.err != nil {
		return 0, 0, r.err
	}
	r.err = r.check()
	if r.err == nil && *r.budget < r.cost {
		r.err = fmt.Errorf("text match work exceeds 16777216 instruction-runes")
	}
	if r.err != nil {
		return 0, 0, r.err
	}
	*r.budget -= r.cost
	if len(r.source) == 0 {
		return 0, 0, io.EOF
	}
	value, size := utf8.DecodeRune(r.source)
	r.source = r.source[size:]
	return value, size, nil
}
