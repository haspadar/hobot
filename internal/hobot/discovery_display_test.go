//go:build !windows

package hobot

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVirtualDisplayStartupCancellation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "xvfb-run"), []byte("#!/bin/sh\nexec /bin/sleep 5\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, closeDisplay, err := virtualDisplay(ctx)
	if closeDisplay != nil {
		closeDisplay()
	}
	if err == nil || ctx.Err() == nil || time.Since(start) > time.Second {
		t.Fatalf("startup took %v, error %v", time.Since(start), err)
	}
}
