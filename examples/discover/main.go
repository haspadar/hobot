// Run from the repository root. This example contacts only its own loopback fixture.
package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	binary := flag.String("hobot", "/tmp/hobot", "path to the built Hobot binary")
	transport := flag.String("transport", "all", "discovery family: all or http")
	javascript := flag.Bool("javascript", false, "JS page: plain fails, browser succeeds")
	asJSON := flag.Bool("json", false, "discovery report as JSON")
	flag.Parse()
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if *javascript {
			_, _ = io.WriteString(w, `<!doctype html><main id="ready"></main><script>document.querySelector('#ready').textContent=['stable','fixture'].join(' ')</script>`)
			return
		}
		_, _ = io.WriteString(w, `<!doctype html><main id="ready">stable fixture</main><script id="data" type="application/json">{"name":"fixture"}</script>`)
	}))
	defer fixture.Close()
	directory, err := os.MkdirTemp("", "hobot-discover-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(directory) }()
	args := []string{"discover", fixture.URL + "/page", "--contains", ">stable fixture</main>", "--flare-solverr=", "--transport", *transport}
	if *asJSON {
		args = append(args, "--json")
	}
	command := exec.Command(*binary, args...)
	command.Env = append(os.Environ(), "HOME="+directory, "XDG_CONFIG_HOME="+directory, "AppData="+directory, "TMPDIR="+directory, "HOBOT_REPORT_DIR="+directory)
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	return command.Run()
}
