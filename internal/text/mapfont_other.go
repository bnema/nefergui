//go:build !linux

package text

import "io"

func mapFont(io.Reader) ([]byte, bool) { return nil, false }

func unmapFont([]byte) error { return nil }
