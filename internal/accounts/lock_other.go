//go:build !unix

package accounts

import "os"

// No advisory locks here: running two servers on one directory is the
// operator's responsibility on this platform.
func lockFile(*os.File) error { return nil }
