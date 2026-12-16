//go:build !darwin && !linux

package hobot

import (
	"errors"
	"os"
)

func trySolverLock(*os.File) (bool, error) {
	return false, errors.New("managed solvers require Linux or macOS; configure explicit external solver endpoints")
}

func releaseSolverLock(*os.File) {}
