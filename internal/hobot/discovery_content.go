package hobot

import (
	"flag"
	"fmt"
	"regexp"
	"strings"
)

type discoveryContentCheck struct {
	flag    string
	index   int
	value   string
	pattern *regexp.Regexp
}

type discoveryContentChecks []discoveryContentCheck

func addDiscoveryContentFlags(flags *flag.FlagSet) *discoveryContentChecks {
	checks := new(discoveryContentChecks)
	descriptions := []struct{ name, help string }{
		{"contains", "case-sensitive substring required in the body (repeatable, AND; requires a URL)"},
		{"not-contains", "case-sensitive substring forbidden in the body (repeatable, AND; requires a URL)"},
		{"matches", "Go regexp required to match the body (repeatable, AND; requires a URL)"},
		{"not-matches", "Go regexp forbidden to match the body (repeatable, AND; requires a URL)"},
	}
	for _, description := range descriptions {
		count := 0
		flags.Func(description.name, description.help, func(value string) error {
			count++
			*checks = append(*checks, discoveryContentCheck{flag: "--" + description.name, index: count, value: value})
			// Validate after parsing: flag.Func errors include the raw argument.
			return nil
		})
	}
	return checks
}

func (checks discoveryContentChecks) validate() error {
	for i := range checks {
		check := &checks[i]
		if check.value == "" {
			return fmt.Errorf("%s #%d requires a nonempty value", check.flag, check.index)
		}
		if check.flag == "--matches" || check.flag == "--not-matches" {
			pattern, err := regexp.Compile(check.value)
			if err != nil {
				return fmt.Errorf("%s #%d requires a valid Go regexp", check.flag, check.index)
			}
			check.pattern = pattern
		}
	}
	return nil
}

func (checks discoveryContentChecks) firstFailure(body string) string {
	for _, check := range checks {
		matched := false
		switch check.flag {
		case "--contains":
			matched = strings.Contains(body, check.value)
		case "--not-contains":
			matched = !strings.Contains(body, check.value)
		case "--matches":
			matched = check.pattern.MatchString(body)
		case "--not-matches":
			matched = !check.pattern.MatchString(body)
		}
		if !matched {
			return fmt.Sprintf("%s #%d", check.flag, check.index)
		}
	}
	return ""
}
