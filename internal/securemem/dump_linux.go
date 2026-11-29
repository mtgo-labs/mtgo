//go:build linux

package securemem

import "golang.org/x/sys/unix"

// excludeFromDumps marks b's pages MADV_DONTDUMP so a crash dump — or a
// process-memory scrape that honors the flag — does not capture the secret.
func excludeFromDumps(b []byte) {
	_ = unix.Madvise(b, unix.MADV_DONTDUMP)
}
