//go:build unix

package toolkit

import (
	"os"
	"syscall"
)

// A FIFO can replace a regular file between the metadata check and open.
const preflightReadFlags = os.O_RDONLY | syscall.O_NONBLOCK
