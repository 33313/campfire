//go:build !windows

package main

import (
	"os"
	"syscall"
)

func restart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return restartAt(exe)
}

func restartAt(exe string) error {
	return syscall.Exec(exe, os.Args, os.Environ())
}
