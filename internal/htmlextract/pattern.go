package htmlextract

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"regexp/syntax"
	"strings"
)

const maxPatternWork = 16 << 20

func (c *compiled) compileTextOptions(s Schema) error {
	if (s.Split != "" || s.MatchAll) && (c.kind != "text" || s.All) {
		return fmt.Errorf("split, remove_pattern and match_all require single text")
	}
	if s.RemovePattern != "" && (s.All || c.kind != "text" && c.kind != "spaced_text") {
		return fmt.Errorf("remove_pattern requires single text or spaced_text")
	}
	if len(s.Split) > 128 {
		return fmt.Errorf("split exceeds 128 bytes")
	}
	if s.MatchAll && (s.Pattern == "" || s.Split != "" || s.RemovePattern != "") {
		return fmt.Errorf("match_all requires pattern without split or remove_pattern")
	}
	c.split, c.matchAll = s.Split, s.MatchAll
	if s.RemovePattern != "" {
		c.remove = &compiled{kind: "text"}
		if err := c.remove.compileTextOptions(Schema{Pattern: s.RemovePattern}); err != nil {
			return fmt.Errorf("remove_pattern: %w", err)
		}
	}
	if s.PreserveWhitespace && c.kind != "text" {
		return fmt.Errorf("preserve_whitespace requires text")
	}
	c.preserveWhitespace = s.PreserveWhitespace
	if s.BRNewline && c.kind != "text" {
		return fmt.Errorf("br_newline requires text")
	}
	c.brNewline = s.BRNewline
	if s.Pattern == "" {
		if s.Group != 0 {
			return fmt.Errorf("group requires pattern")
		}
		return nil
	}
	if c.kind != "text" && c.kind != "attr" && c.kind != "spaced_text" {
		return fmt.Errorf("pattern requires text, attr or spaced_text")
	}
	if len(s.Pattern) > 1024 {
		return fmt.Errorf("pattern exceeds 1024 bytes")
	}
	parsed, err := syntax.Parse(s.Pattern, syntax.Perl)
	if err != nil {
		return fmt.Errorf("invalid pattern: %w", err)
	}
	program, err := syntax.Compile(parsed.Simplify())
	if err != nil {
		return fmt.Errorf("invalid pattern: %w", err)
	}
	if len(program.Inst) > 4096 {
		return fmt.Errorf("pattern exceeds 4096 instructions")
	}
	c.pattern, err = regexp.Compile(s.Pattern)
	if err != nil {
		return fmt.Errorf("invalid pattern: %w", err)
	}
	if s.Group < 0 || s.Group > c.pattern.NumSubexp() {
		return fmt.Errorf("group outside pattern captures")
	}
	c.group, c.patternCost = s.Group, len(program.Inst)
	return nil
}

type patternReader struct {
	*strings.Reader
	ctx      context.Context
	document *Document
	cost     int
	err      error
}

func (r *patternReader) ReadRune() (rune, int, error) {
	if r.err == nil {
		r.err = r.ctx.Err()
	}
	r.document.patternWork += r.cost
	if r.err == nil && r.document.patternWork > maxPatternWork {
		r.err = fmt.Errorf("pattern exceeds %d work units", maxPatternWork)
	}
	if r.err != nil {
		return 0, 0, r.err
	}
	return r.Reader.ReadRune()
}

func (d *Document) patternValue(ctx context.Context, text string, c *compiled, b *budget) (any, error) {
	if c.matchAll {
		return d.allPatternValues(ctx, text, c, b)
	}
	if c.pattern == nil {
		return d.finishText(ctx, text, c, b)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if (int64(len(text))+1)*int64(c.patternCost) > int64(maxPatternWork-d.patternWork) {
		return nil, fmt.Errorf("pattern exceeds %d work units", maxPatternWork)
	}
	reader := &patternReader{Reader: strings.NewReader(text), ctx: ctx, document: d, cost: c.patternCost}
	indices := c.pattern.FindReaderSubmatchIndex(reader)
	if reader.err != nil {
		return nil, reader.err
	}
	if indices == nil || indices[2*c.group] < 0 {
		if c.split != "" {
			return []string{}, b.add(2)
		}
		return nil, b.add(4)
	}
	value := text[indices[2*c.group]:indices[2*c.group+1]]
	return d.finishText(ctx, value, c, b)
}

// Whole-string operations reserve a conservative linear RE2 budget before execution.
func (d *Document) reservePattern(ctx context.Context, text string, c *compiled) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	units := (int64(len(text)) + 1) * int64(c.patternCost) * 2
	if units > int64(maxPatternWork-d.patternWork) {
		return fmt.Errorf("pattern exceeds %d work units", maxPatternWork)
	}
	d.patternWork += int(units)
	return nil
}

func (d *Document) allPatternValues(ctx context.Context, text string, c *compiled, b *budget) (any, error) {
	if err := d.reservePattern(ctx, text, c); err != nil {
		return nil, err
	}
	matches := c.pattern.FindAllStringSubmatchIndex(text, 10001)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(matches) > 10000 {
		return nil, fmt.Errorf("pattern exceeds 10000 matches")
	}
	values := make([]string, 0, len(matches))
	for _, indices := range matches {
		if indices[2*c.group] < 0 {
			continue
		}
		values = append(values, text[indices[2*c.group]:indices[2*c.group+1]])
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return nil, err
	}
	return values, b.add(len(encoded))
}

func (d *Document) finishText(ctx context.Context, text string, c *compiled, b *budget) (any, error) {
	if c.remove != nil {
		if err := d.reservePattern(ctx, text, c.remove); err != nil {
			return nil, err
		}
		text = c.remove.pattern.ReplaceAllLiteralString(text, " ")
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if c.split != "" {
		values := strings.SplitN(text, c.split, 10001)
		if len(values) > 10000 {
			return nil, fmt.Errorf("split exceeds 10000 items")
		}
		encoded, err := json.Marshal(values)
		if err != nil {
			return nil, err
		}
		return values, b.add(len(encoded))
	}
	return text, b.add(len(text) + 2)
}
