package hobot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
)

type solverSelectionKey struct{}

func (r Request) protected() bool { return r.Cloudflare || r.Solver != "" }

func validSolverName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for _, c := range name {
		if c > unicode.MaxASCII || (!unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '-' && c != '_') {
			return false
		}
	}
	return true
}

func (r *Request) UnmarshalJSON(data []byte) error {
	type wire Request
	var value wire
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	fields := make(map[string]json.RawMessage)
	fieldDecoder := json.NewDecoder(bytes.NewReader(data))
	if _, err := fieldDecoder.Token(); err != nil {
		return err
	}
	for fieldDecoder.More() {
		token, err := fieldDecoder.Token()
		if err != nil {
			return err
		}
		name, ok := token.(string)
		if !ok {
			return fmt.Errorf("request must be an object")
		}
		switch name {
		case "method", "url", "headers", "body", "solver", "cloudflare":
		default:
			return fmt.Errorf("unknown request field")
		}
		if _, exists := fields[name]; exists {
			return fmt.Errorf("duplicate request field")
		}
		var raw json.RawMessage
		if err := fieldDecoder.Decode(&raw); err != nil {
			return err
		}
		fields[name] = raw
	}
	_, value.cloudflareSet = fields["cloudflare"]
	if raw, ok := fields["cloudflare"]; ok && !bytes.Equal(raw, []byte("true")) && !bytes.Equal(raw, []byte("false")) {
		return fmt.Errorf("cloudflare must be a boolean")
	}
	if raw, ok := fields["solver"]; ok && (bytes.Equal(raw, []byte("null")) || value.Solver == "") {
		return fmt.Errorf("solver must be a nonempty alias")
	}
	*r = Request(value)
	return nil
}

// The diagnostic alias list is shared with serve so an exported request can be
// replayed without selecting a different service. The legacy endpoint overrides
// only the built-in default; explicit named endpoints remain authoritative.
func serviceSolvers(c configuration) []diagnosticSolver {
	var result []diagnosticSolver
	for _, entry := range c.Diagnose.Solvers {
		if entry.Name == "flaresolverr" && strings.TrimRight(entry.URL, "/") == managedFlareSolverr {
			entry.URL = c.Serve.FlareSolverr
		}
		if entry.URL != "" {
			result = append(result, entry)
		}
	}
	return result
}

func discoverySolverOverride(c configuration, endpoint string) (diagnosticSolver, error) {
	entries := serviceSolvers(c)
	for _, entry := range entries {
		if entry.URL == endpoint {
			return entry, nil
		}
	}
	for _, entry := range entries {
		if entry.Name == "flag" {
			return diagnosticSolver{}, fmt.Errorf("explicit solver endpoint conflicts with configured flag alias; configure a matching named endpoint")
		}
	}
	return diagnosticSolver{Name: "flag", URL: endpoint}, nil
}
