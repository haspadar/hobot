//go:build darwin || linux

package hobot

import (
	"golang.org/x/sys/unix"
	"golang.org/x/term"
	"os"
)

func discoveryForeground(input, output *os.File) bool {
	for _, f := range []*os.File{input, output} {
		fd := int(f.Fd())
		if !term.IsTerminal(fd) {
			return false
		}
		group, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP)
		if err != nil || group != unix.Getpgrp() {
			return false
		}
	}
	return true
}
