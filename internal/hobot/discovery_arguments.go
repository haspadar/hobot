package hobot

import (
	"errors"
	"flag"
	"fmt"
	"strconv"
	"strings"
)

// discoveryArguments keeps flag values attached while accepting options on either
// side of the target. Normalize a positional target to the compatibility flag so
// both forms use the same validation and discovery path.
func discoveryArguments(flags *flag.FlagSet, args []string) ([]string, error) {
	var normalized []string
	targets := 0
	positionalOnly := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !positionalOnly && arg == "--" {
			positionalOnly = true
			continue
		}
		if positionalOnly || !strings.HasPrefix(arg, "-") || arg == "-" {
			targets++
			normalized = append(normalized, "--url", arg)
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
		if (name == "help" || name == "h") && !hasValue {
			flags.Usage()
			return nil, flag.ErrHelp
		}
		option := flags.Lookup(name)
		if option == nil {
			return nil, unknownDiscoveryOption(name)
		}
		if name == "url" {
			targets++
		}
		normalized = append(normalized, arg)
		boolean, ok := option.Value.(interface{ IsBoolFlag() bool })
		if ok && boolean.IsBoolFlag() {
			if hasValue {
				if _, err := strconv.ParseBool(value); err != nil {
					return nil, fmt.Errorf("-%s requires a boolean value", name)
				}
			}
			continue
		}
		if !hasValue {
			i++
			if i == len(args) {
				return nil, fmt.Errorf("-%s requires a value", name)
			}
			normalized = append(normalized, args[i])
			value = args[i]
		}
		if err := validateDiscoverySelection(name, value); err != nil {
			return nil, err
		}
	}
	if targets > 1 {
		return nil, errors.New("specify one URL, either positional or --url, without repetition")
	}
	return normalized, nil
}

func unknownDiscoveryOption(name string) error {
	// Only fixed, previously supported names may be echoed. Arbitrary option
	// names can themselves contain URLs, credentials or other sensitive values.
	switch name {
	case "plan", "select", "output", "enable-curl", "max-attempts",
		"proxy_limit", "proxy-config", "config", "timeout-ms", "idle-timeout-ms", "budget":
		return fmt.Errorf("flag provided but not defined: -%s", name)
	default:
		return errors.New("unknown discovery option; help: hobot discover --help")
	}
}

func validateDiscoverySelection(name, value string) error {
	switch name {
	case "transport":
		if value != "all" && value != "http" {
			return errors.New("transport must be all or http")
		}
	case "proxy-limit":
		limit, err := strconv.Atoi(value)
		if err != nil || limit < 0 || limit > maxDiagnosticProxies {
			return errors.New("proxy-limit must be 0..256")
		}
	}
	return nil
}
