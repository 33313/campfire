//go:build linux || darwin || freebsd

package backup

import (
	"math"
	"syscall"
)

func availableBytes(dir string) (uint64, error) {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(dir, &fs); err != nil {
		return 0, err
	}
	if fs.Blocks == 0 {
		return math.MaxUint64, nil
	}
	return uint64(max(fs.Bavail, 0)) * uint64(fs.Bsize), nil
}
