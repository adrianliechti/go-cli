//go:build !unix

package tty

import (
	"os"
	"time"
)

func queryBackground(_, _ *os.File, _ time.Duration) (light, known bool) { return false, false }
