//go:build !linux && !darwin && !freebsd && !windows

package backup

import "math"

func availableBytes(string) (uint64, error) { return math.MaxUint64, nil }
