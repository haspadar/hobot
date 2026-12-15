package hobot

import (
	"bytes"
	"os"
	"testing"
)

func TestRunHelpPolicy(t *testing.T) {
	for _, command := range []string{"serve", "fetch", "discover"} {
		for _, arg := range []string{"--help", "-h", "--unknown"} {
			t.Run(command+arg, func(t *testing.T) {
				stderr, err := os.CreateTemp(t.TempDir(), "stderr")
				if err != nil {
					t.Fatal(err)
				}
				previous := os.Stderr
				os.Stderr = stderr
				defer func() { os.Stderr = previous; _ = stderr.Close() }()
				code := Run([]string{command, arg})
				if arg == "--unknown" {
					if code == 0 {
						t.Fatal("unknown flag succeeded")
					}
					return
				}
				if code != 0 {
					t.Fatalf("help exit=%d", code)
				}
				data, err := os.ReadFile(stderr.Name())
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Contains(data, []byte("Usage")) || bytes.Contains(data, []byte("flag: help requested")) {
					t.Fatalf("help output: %s", data)
				}
			})
		}
	}
}
