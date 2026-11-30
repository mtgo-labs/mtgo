//go:build !unix

package securemem

// mlockSupported is false where mlock does not exist (Windows, js/wasm): the
// Buffer is ordinary memory that Destroy still wipes.
const mlockSupported = false

func lockMemory(size int) (b []byte, locked bool) {
	return make([]byte, size), false
}

func unlockMemory([]byte) {}
