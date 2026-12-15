package hobot

import "golang.org/x/sys/unix"

const discoveryGetTermios = unix.TIOCGETA
const discoverySetTermios = unix.TIOCSETA
