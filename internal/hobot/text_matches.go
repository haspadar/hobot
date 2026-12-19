package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"regexp/syntax"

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
	program, err := syntax.Compile(tree.Simplify())
	if err != nil {
		return nil, 0, err
	}
	if len(program.Inst) > 4096 {
		return nil, 0, fmt.Errorf("pattern exceeds 4096 RE2 instructions")
	}
	re, err := regexp.Compile(pattern)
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
	indices := re.FindAllIndex(source, 10001)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(indices) > 10000 {
		return nil, fmt.Errorf("text matches exceed 10000")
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
