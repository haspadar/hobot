package hobot

import (
	"flag"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestConfigurationNestedDocuments(t *testing.T) {
	for _, data := range []string{
		`{"diagnose":{"solvers":[{"name":"a","NAME":"b","url":"http://localhost"}]}}`,
		`{"diagnose":{"solvers":[{"name":"a","url":"http://localhost","url":"secret"}]}}`,
		`{"diagnose":{"solvers":[null]}}`,
		`{"diagnose":{"solvers":[{"name":null,"url":"http://localhost"}]}}`,
		`{"pools":{"pair":[null]}}`,
		`{"diagnose":{"solvers":[],"ſolvers":[]}}`,
		`{"ſerve":{},"serve":{}}`,
	} {
		t.Run(data, func(t *testing.T) {
			_, err := loadConfiguration(configFile(t, data))
			if err == nil {
				t.Fatal("ambiguous or null configuration accepted")
			}
			if strings.Contains(err.Error(), "secret") {
				t.Fatal("configuration value disclosed")
			}
		})
	}
}

func TestConfigurationDictionaryNames(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		t.Run(map[bool]string{false: "config", true: "legacy"}[legacy], func(t *testing.T) {
			for _, tc := range []struct {
				data  string
				valid bool
			}{
				{`{"proxies":{"East":"http://127.0.0.1:8001","east":"http://127.0.0.1:8002"},"pools":{"Group":["East"],"group":["east"]}}`, true},
				{`{"proxies":{"East":"http://127.0.0.1:8001","East":"http://127.0.0.1:8002"}}`, false},
				{`{"pools":{"Group":["East"],"Group":["east"]}}`, false},
				{`{"proxies":{},"PROXIES":{}}`, false},
				{`{"pools":{"Group":[null]}}`, false},
			} {
				path := configFile(t, tc.data)
				var c proxyConfig
				var err error
				if legacy {
					c, err = loadProxyConfig(path)
				} else {
					var loaded configuration
					loaded, err = loadConfiguration(path)
					c = loaded.proxyConfig()
				}
				if (err == nil) != tc.valid {
					t.Fatalf("valid=%v error=%v for %s", tc.valid, err, tc.data)
				}
				if tc.valid {
					routes, err := c.routes()
					if err != nil {
						t.Fatal(err)
					}
					if len(routes.endpoints) != 2 || routes.endpoints["East"].Port() != "8001" || routes.endpoints["east"].Port() != "8002" || len(routes.pools) != 2 {
						t.Fatal("dictionary names merged")
					}
				}
			}
		})
	}
}

func TestConfigurationConditionsAppliedOnce(t *testing.T) {
	setDiagnosticConfig(t, `{}`)
	c := shippedConfiguration()
	flags := flag.NewFlagSet("discover", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	options := addConfigurationFlags(flags)
	checks := addDiscoveryContentFlags(flags)
	if err := parseConfiguration(flags, []string{"--matches", "abc", "--contains", "def", "--matches", "ghi"}, &c, options); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, check := range *checks {
		got = append(got, fmt.Sprintf("%s:%d:%s", check.flag, check.index, check.value))
	}
	want := []string{"--matches:1:abc", "--contains:1:def", "--matches:2:ghi"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("conditions: %v", got)
	}
}

func TestConfigurationAllPrecedenceLevels(t *testing.T) {
	t.Setenv("HOBOT_HOST_CONCURRENCY", "")
	for _, tc := range []struct {
		name, env string
		args      []string
		want      int
	}{
		{"bundled", "", nil, shippedConfiguration().Serve.HostConcurrency},
		{"file", "", []string{"--config"}, 7},
		{"environment", "9", []string{"--config"}, 9},
		{"explicit", "9", []string{"--config", "--host-concurrency=11"}, 11},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOBOT_HOST_CONCURRENCY", tc.env)
			var args []string
			for _, arg := range tc.args {
				args = append(args, arg)
				if arg == "--config" {
					args = append(args, configFile(t, `{"serve":{"host_concurrency":7}}`))
				}
			}
			c, err := parsedServeConfig(t, args...)
			if err != nil {
				t.Fatal(err)
			}
			if c.Serve.HostConcurrency != tc.want {
				t.Fatalf("got %d, want %d", c.Serve.HostConcurrency, tc.want)
			}
		})
	}
}
