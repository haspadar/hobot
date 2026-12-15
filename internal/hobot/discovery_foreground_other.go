//go:build !darwin && !linux

package hobot

import "os"

func discoveryForeground(*os.File, *os.File) bool { return false }
