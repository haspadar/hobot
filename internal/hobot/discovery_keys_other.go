//go:build !darwin && !linux

package hobot

import "os"

func discoveryKeys(*os.File) (<-chan byte, func()) { return nil, nil }
