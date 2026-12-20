package hobot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/haspadar/hobot/internal/htmlextract"
	"github.com/haspadar/hobot/internal/jsonpointer"
	"maps"
	"slices"
)

func readNamedResults(ctx context.Context, document Result, selections map[string]ResultSelection, read func(ResultSelection) (json.RawMessage, error)) (Result, error) {
	values := make(map[string]json.RawMessage, len(selections))
	size := 0
	for _, name := range slices.Sorted(maps.Keys(selections)) {
		if err := ctx.Err(); err != nil {
			return document, err
		}
		value, err := read(selections[name])
		if err != nil {
			return document, resultError(name, err)
		}
		size += len(value)
		if size > maxOutput {
			return document, fmt.Errorf("named result values exceed %d bytes", maxOutput)
		}
		values[name] = value
	}
	if err := ctx.Err(); err != nil {
		return document, err
	}
	document.Body = ""
	document.BodyEncoding = ""
	document.Results = values
	return document, nil
}

func hasHTMLSelections(selections namedSelections) bool {
	for _, selection := range selections {
		if selection.Type == "html_value" {
			return true
		}
	}
	return false
}

func onlyHTMLSelections(selections namedSelections) bool {
	if len(selections) == 0 {
		return false
	}
	for _, selection := range selections {
		if selection.Type != "html_value" {
			return false
		}
	}
	return true
}

func readJSONSelection(ctx context.Context, document jsonpointer.Document, selection ResultSelection) (json.RawMessage, error) {
	value, err := document.Read(ctx, *selection.Pointer, maxOutput)
	if string(selection.Optional) == "true" && errors.Is(err, jsonpointer.ErrMissingPath) {
		return json.RawMessage("null"), nil
	}
	if err == nil && selection.HTMLTextPaths != nil {
		return htmlextract.HTMLTextValues(ctx, value, *selection.HTMLTextPaths)
	}
	return value, err
}
