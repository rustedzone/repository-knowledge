//go:build !unix

package toolkit

import "os"

const preflightReadFlags = os.O_RDONLY
