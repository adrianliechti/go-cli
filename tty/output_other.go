//go:build !windows

package tty

import "os"

func setupOutput(*os.File) (func() error, error) { return nil, nil }
