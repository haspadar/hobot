package hobot

import "golang.org/x/sys/unix"

const discoveryGetTermios = unix.TCGETS
const discoverySetTermios = unix.TCSETS
