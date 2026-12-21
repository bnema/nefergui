package text

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// mapFont maps a font file read-only. The mapping lives as long as the process,
// like the face that uses it. It reports false for anything but a plain file of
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
