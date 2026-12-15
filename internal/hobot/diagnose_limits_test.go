package hobot

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

func TestDiagnoseLimitsPrecedence(t *testing.T) {

	for _, tc := range []struct {
		name   string
		config string
		budget time.Duration
	}{
		{"defaults", "", 5 * time.Minute},
		{"config", `{"diagnose":{"budget":"2m"}}`, 2 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if tc.config != "" {
				setDiagnosticConfig(t, tc.config)
			}
			if err := diagnoseCommand([]string{"--print-config"}, &out, io.Discard); err != nil {
				t.Fatal(err)
			}
			var got configuration
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out.String(), "max_attempts") || got.Diagnose.Budget.Duration != tc.budget {
				t.Fatalf("limits=%+v", got.Diagnose)
			}
		})
	}
}

func TestDiagnoseRejectsRemovedAttemptConfiguration(t *testing.T) {
	for _, value := range []int{0, 1, 64, 256, 257} {
		setDiagnosticConfig(t, fmt.Sprintf(`{"diagnose":{"max_attempts":%d}}`, value))
		err := diagnoseCommand([]string{"--print-config"}, io.Discard, io.Discard)
		if err == nil || err.Error() != "invalid config fields or types" {
			t.Fatalf("значение=%d ошибка=%v", value, err)
		}
	}
}

func TestDiagnoseRejectsRemovedAttemptFlag(t *testing.T) {
	for _, args := range [][]string{{"--max-attempts", "1"}, {"--max-attempts=1"}} {
		var stderr bytes.Buffer
		err := diagnoseCommand(args, io.Discard, &stderr)
		if err == nil || !strings.Contains(err.Error(), "flag provided but not defined: -max-attempts") {
			t.Fatalf("error=%v stderr=%s", err, &stderr)
		}
	}
}

func TestDiagnoseHelpOmitsAttemptFlag(t *testing.T) {
	var stderr bytes.Buffer
	err := diagnoseCommand([]string{"--help"}, io.Discard, &stderr)
	if !errors.Is(err, flag.ErrHelp) || stderr.Len() == 0 || strings.Contains(stderr.String(), "max-attempts") {
		t.Fatalf("error=%v help=%s", err, &stderr)
	}
}

func TestDiagnosticOverridesAreConfigOnly(t *testing.T) {
	for _, name := range []string{"proxy-limit", "proxy_limit", "proxy-config", "config", "timeout-ms", "idle-timeout-ms", "budget"} {
		t.Run(name, func(t *testing.T) {
			err := diagnoseCommand([]string{"--" + name + "=2", "--print-config"}, io.Discard, io.Discard)
			if err == nil || !strings.Contains(err.Error(), "flag provided but not defined: -"+name) {
				t.Fatalf("expected unknown override flag, got %v", err)
			}
		})
	}
}

func TestDiagnosticHelpExplainsDirectRoute(t *testing.T) {
	var stderr bytes.Buffer
	err := diagnoseCommand([]string{"--help"}, io.Discard, &stderr)
	if !errors.Is(err, flag.ErrHelp) || !strings.Contains(stderr.String(), "diagnose.proxy_limit") || !strings.Contains(stderr.String(), "direct_last=true") {
		t.Fatalf("missing route policy: %v, %s", err, stderr.String())
	}
}
