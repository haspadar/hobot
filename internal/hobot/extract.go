package hobot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/haspadar/hobot/internal/htmlextract"
)

const maxExtractInput = 8 << 20

type extractionRequest struct {
	HTMLMaxNodes int             `json:"html_max_nodes,omitempty"`
	HTML         *string         `json:"html"`
	Texts        json.RawMessage `json:"texts"`
	Results      json.RawMessage `json:"results"`
}

func (h *FetchHandler) serveExtraction(w http.ResponseWriter, r *http.Request) {
	if h.slots != nil {
		select {
		case h.slots <- struct{}{}:
			defer func() { <-h.slots }()
		default:
			writeError(w, http.StatusServiceUnavailable, "operation concurrency limit reached")
			return
		}
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxExtractInput))
	decoder.DisallowUnknownFields()
	var request extractionRequest
	if err := decoder.Decode(&request); err != nil {
		writeExtractionInputError(w, err)
		return
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			writeError(w, http.StatusBadRequest, "expected one JSON document")
		} else {
			writeExtractionInputError(w, fmt.Errorf("expected one JSON document: %w", err))
		}
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if request.Texts != nil {
		h.serveTextExtraction(ctx, w, request)
		return
	}
	h.serveHTMLExtraction(ctx, w, request)
}

func (h *FetchHandler) serveHTMLExtraction(ctx context.Context, w http.ResponseWriter, request extractionRequest) {
	var selections namedSelections
	if request.Results != nil {
		if err := json.Unmarshal(request.Results, &selections); err != nil {
			writeExtractionInputError(w, err)
			return
		}
	}
	if request.HTML == nil || !onlyHTMLSelections(selections) {
		writeError(w, http.StatusBadRequest, "html and named html_value results are required")
		return
	}
	if len(*request.HTML) > htmlextract.MaxSource {
		writeError(w, http.StatusRequestEntityTooLarge, "HTML source too large")
		return
	}
	operation := Operation{Results: selections, HTMLMaxNodes: request.HTMLMaxNodes}
	if err := operation.validateSelections(nil); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	document, err := htmlextract.ParseWithNodeLimit(ctx, *request.HTML, request.HTMLMaxNodes)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	result, err := readNamedResults(ctx, Result{}, selections, func(selection ResultSelection) (json.RawMessage, error) {
		return document.Read(ctx, *selection.Schema)
	})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, struct {
		Results map[string]json.RawMessage `json:"results"`
	}{result.Results})
}

func writeExtractionInputError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "request too large")
		return
	}
	writeError(w, http.StatusBadRequest, err.Error())
}
