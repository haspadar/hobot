package hobot

import "flag"

// Selecting the configuration source must not apply user callbacks. The inert
// flag set shares only names and boolean arity with the real parser; explicit
// values are applied to the loaded configuration by the real parser once.
type configurationSelectionValue struct {
	boolean bool
	target  *string
}

func (v configurationSelectionValue) String() string   { return "" }
func (v configurationSelectionValue) IsBoolFlag() bool { return v.boolean }
func (v configurationSelectionValue) Set(value string) error {
	if v.target != nil {
		*v.target = value
	}
	return nil
}

func selectConfiguration(flags *flag.FlagSet, args []string, options *configurationFlags) error {
	selection := flag.NewFlagSet(flags.Name(), flag.ContinueOnError)
	selection.SetOutput(flags.Output())
	selection.Usage = flags.Usage
	flags.VisitAll(func(f *flag.Flag) {
		value := configurationSelectionValue{}
		if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok {
			value.boolean = b.IsBoolFlag()
		}
		switch f.Name {
		case "config":
			value.target = &options.path
		case "proxy-config":
			value.target = &options.legacy
		}
		selection.Var(value, f.Name, f.Usage)
	})
	return selection.Parse(args)
}
