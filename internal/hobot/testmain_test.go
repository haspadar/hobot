package hobot

import (
	"os"
	"testing"
)

// Keep local test requests away from the developer's configured proxies.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "hobot-test-home-*")
	if err != nil {
		panic(err)
	}
	defer func() {
		if err := os.RemoveAll(home); err != nil {
			panic(err)
		}
	}()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		if err := os.Setenv(key, home); err != nil {
			panic(err)
		}
	}
	m.Run()
}
