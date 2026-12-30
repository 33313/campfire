package backup

import (
	"errors"
	"fmt"
	"io"
	"os"
)

const keptFree = 256 << 20

var ErrNoRoom = errors.New("not enough free disk space")

var freeSpace = availableBytes

func CheckRoom(dir string, size int64, zipped bool) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	needed := uint64(max(size, 0))
	if zipped {
		needed *= 2
	}
	usable, err := usableSpace(dir)
	if err != nil || needed <= usable {
		return err
	}
	return fmt.Errorf("%w. This import needs %s and can use %s in %s", ErrNoRoom, inUnits(needed), inUnits(usable), dir)
}

func usableSpace(dir string) (uint64, error) {
	free, err := freeSpace(dir)
	return free - min(free, keptFree), err
}

func inUnits(n uint64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.1fGB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%.1fMB", float64(n)/(1<<20))
}

type roomyWriter struct {
	io.Writer
	dir string
}

func (w roomyWriter) Write(p []byte) (int, error) {
	usable, err := usableSpace(w.dir)
	if err != nil {
		return 0, err
	}
	if uint64(len(p)) > usable {
		return 0, ErrNoRoom
	}
	return w.Writer.Write(p)
}
