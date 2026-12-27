package htmlextract

import (
	"context"
	"fmt"
	"net/url"
)

// Query parsing is inert and bounded by the source size and shared work budget.
// ParseQuery errors must not be discarded by URL.Query's partial-value API.
func (d *Document) queryParam(ctx context.Context, text string, c *compiled, path string, b *budget) (any, error) {
	if err := d.spend(ctx, 1+len(text)/64); err != nil {
		return nil, err
	}
	u, err := url.Parse(text)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid query_param URL", path)
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid query_param query", path)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	values := query[c.param]
	if len(values) == 0 {
		if c.required {
			return nil, fmt.Errorf("%s: required URL parameter %q missing", path, c.param)
		}
		return nil, b.add(4)
	}
	value := values[len(values)-1]
	return value, b.add(len(value) + 2)
}
