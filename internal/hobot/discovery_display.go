package hobot

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Keep the display private to the discovery browser processes. xvfb-run
// owns the Xauthority cookie and removes it when its child reaches EOF.
func virtualDisplay(ctx context.Context) ([]string, func(), error) {
	cmd := exec.Command("xvfb-run", "-a", "sh", "-c", `printf '%s\n%s\n' "$DISPLAY" "$XAUTHORITY"; cat >/dev/null`)
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = input.Close()
		return nil, nil, err
	}
	if err = cmd.Start(); err != nil {
		_ = input.Close()
		_ = stdout.Close()
		return nil, nil, err
	}
	closeDisplay := func() {
		_ = input.Close()
		_ = stdout.Close()
		timer := time.AfterFunc(250*time.Millisecond, func() { _ = cmd.Process.Kill() })
		defer timer.Stop()
		_ = cmd.Wait()
	}
	stop := context.AfterFunc(ctx, func() { _ = stdout.Close() })
	defer stop()
	reader := bufio.NewReader(stdout)
	display, e1 := reader.ReadString('\n')
	auth, e2 := reader.ReadString('\n')
	if e1 != nil || e2 != nil || ctx.Err() != nil || !strings.HasPrefix(display, ":") || !strings.HasPrefix(auth, "/") {
		closeDisplay()
		return nil, nil, errors.New("virtual display unavailable")
	}
	return []string{"DISPLAY=" + strings.TrimSpace(display), "XAUTHORITY=" + strings.TrimSpace(auth), "WAYLAND_DISPLAY="}, closeDisplay, nil
}

func (r *diagnosticRun) captureBrowserHeaders(ctx context.Context, target string) (map[string]string, error) {
	if !r.headed {
		// Capture identity independently of the browser ladder. Never use these
		// headed headers to override a headless navigation (or vice versa).
		capture := diagnosticRun{headed: true}
		headers, err := capture.captureBrowserHeaders(ctx, target)
		if capture.closeDisplay != nil {
			capture.closeDisplay()
		}
		if err == nil || ctx.Err() != nil {
			return headers, err
		}
		browser := diagnosticChromium("", false)
		defer browser.Close()
		return browser.captureDocumentHeaders(ctx, target)
	}
	// Restart with the same display only if the final browser stage is needed.
	if runtime.GOOS != "linux" || os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" {
		browser := diagnosticChromium("", true)
		headers, err := browser.captureDocumentHeaders(ctx, target)
		browser.Close()
		if err == nil || runtime.GOOS != "linux" || ctx.Err() != nil {
			return headers, err
		}
	}
	env, closeDisplay, err := virtualDisplay(ctx)
	if err != nil {
		return nil, err
	}
	r.closeDisplay = closeDisplay
	r.display = env
	browser := diagnosticChromium("", true, env...)
	defer browser.Close()
	return browser.captureDocumentHeaders(ctx, target)
}
