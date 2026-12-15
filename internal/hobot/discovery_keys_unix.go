//go:build darwin || linux

package hobot

import (
	"os"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// Read only a foreground interactive stdin, never a pipe or /dev/tty fallback.
// Keep ISIG and all original control characters: Ctrl+C remains a real signal.
// The poll loop owns reads, has a bounded shutdown, and restores the exact state.
func discoveryKeys(input *os.File) (<-chan byte, func()) {
	fd := int(input.Fd())
	if !term.IsTerminal(fd) {
		return nil, nil
	}
	foreground, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP)
	if err != nil || foreground != unix.Getpgrp() {
		return nil, nil
	}
	old, err := unix.IoctlGetTermios(fd, discoveryGetTermios)
	if err != nil {
		return nil, nil
	}
	state := *old
	state.Lflag &^= unix.ICANON | unix.ECHO
	state.Cc[unix.VMIN] = 1
	state.Cc[unix.VTIME] = 0
	if unix.IoctlSetTermios(fd, discoverySetTermios, &state) != nil {
		return nil, nil
	}
	keys := make(chan byte, 8)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		defer close(keys)
		for {
			select {
			case <-stop:
				return
			default:
			}
			fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
			_, err := unix.Poll(fds, 40)
			if err == unix.EINTR {
				continue
			}
			if err != nil || fds[0].Revents&(unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0 {
				return
			}
			if fds[0].Revents&unix.POLLIN == 0 {
				continue
			}
			// Recheck shutdown immediately before reading, so the loop never reads after
			// release. Do not prefetch bytes that belong to the invoking shell.
			select {
			case <-stop:
				return
			default:
			}
			var b [1]byte
			n, err := unix.Read(fd, b[:])
			if err != nil || n == 0 {
				return
			}
			select {
			case keys <- b[0]:
			case <-stop:
				return
			}
		}
	}()
	return keys, func() { close(stop); <-done; _ = unix.IoctlSetTermios(fd, discoverySetTermios, old) }
}
