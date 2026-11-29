//go:build !linux

package securemem

// excludeFromDumps does nothing: the kernel has no dump-exclusion advice
// that applies here.
func excludeFromDumps([]byte) {}
