package text

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// mapFont maps a font file read-only. A mapping that a face draws from lives as
// long as the process, like that face; any other is released with unmapFont. A
// font file truncated in place while mapped makes reading past its new end
// raise SIGBUS, which ends the process; a file replaced by rename, as package
// managers do, keeps the old contents mapped. It reports false for anything but a plain file of
// an accepted size, which the caller then reads.
func mapFont(r io.Reader) ([]byte, bool) {
	f, ok := r.(*os.File)
	if !ok {
		return nil, false
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxFontBytes {
		return nil, false
	}
	data, err := unix.Mmap(int(f.Fd()), 0, int(info.Size()), unix.PROT_READ, unix.MAP_PRIVATE)
	return data, err == nil
}

// unmapFont releases a mapping of mapFont that nothing refers to any more.
func unmapFont(data []byte) error { return unix.Munmap(data) }
