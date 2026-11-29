//go:build !unix

package securemem

// lockMemory is a no-op where mlock does not exist (Windows, js/wasm): the
// Buffer is ordinary memory that Destroy still wipes.
const mlockSupported = false

func lockMemory([]byte) bool { return false }

func unlockMemory([]byte) {}
