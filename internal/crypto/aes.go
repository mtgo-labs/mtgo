package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"fmt"
	"sync"
)

var igeBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 0, 4096)
		return &buf
	},
}

// GetAESBlock creates a new cipher.Block for the given key.
//
// Each MTProto message derives a unique AES key via KDF (msg_key is a
// per-message SHA-256 digest), so caching cipher.Block instances keyed on the
// AES key would grow unbounded with zero cache hits on the hot path. Just
// create a fresh block every call — AES key expansion is cheap and the block
// is immediately eligible for GC after use.
func GetAESBlock(key []byte) (cipher.Block, error) {
	if len(key) != 16 && len(key) != 24 && len(key) != 32 {
		return nil, fmt.Errorf("crypto/aes: invalid key size %d", len(key))
	}
	return aes.NewCipher(key)
}

func getAESBuf(size int) []byte {
	bp := igeBufPool.Get().(*[]byte)
	buf := *bp
	if cap(buf) < size {
		buf = make([]byte, size)
	} else {
		buf = buf[:size]
	}
	*bp = buf
	return buf
}

// ReleaseAESBuf returns a buffer obtained from IGEEncrypt or IGEDecrypt
// back to the pool. Call this after the buffer is no longer needed.
func ReleaseAESBuf(buf []byte) {
	if buf == nil {
		return
	}
	clear(buf)
	igeBufPool.Put(&buf)
}

func xorInPlace(dst, a, b []byte) {
	for i := range a {
		dst[i] = a[i] ^ b[i]
	}
}

// [REVIEW PROTOTYPE C] xor16 sets the first 16 bytes of dst to a XOR b.
// dst, a and b must be at least 16 bytes long.
//
// IGE chains two XORs around every AES block. With AES-NI a block encrypts in
// ~7-11 ns, so the byte-at-a-time loop of xorInPlace (16 iterations, 3 memory
// accesses each) cost about as much as the AES itself: 23-27% of PackRaw and
// 25% of UnpackEnvelope at >= 16 KiB. Two 64-bit lanes do the same work in
// 8 memory operations. The three index hints below are each one bounds check
// that proves the length for the whole slice.
func xor16(dst, a, b []byte) {
	_ = b[15]
	_ = a[15]
	_ = dst[15]
	binary.LittleEndian.PutUint64(dst[0:8], binary.LittleEndian.Uint64(a[0:8])^binary.LittleEndian.Uint64(b[0:8]))
	binary.LittleEndian.PutUint64(dst[8:16], binary.LittleEndian.Uint64(a[8:16])^binary.LittleEndian.Uint64(b[8:16]))
}

// IGEEncrypt encrypts data using AES-256 in Infinite Garble Extension (IGE)
// mode. The data length must be a multiple of 16. The key must be 32 bytes and
// iv must be 32 bytes (split into two 16-byte halves for IGE chaining).
// Returns the encrypted ciphertext. The caller must call ReleaseAESBuf when
// the returned buffer is no longer needed.
//
// See https://core.telegram.org/mtproto/description#encrypted-message.
func IGEEncrypt(data, key, iv []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, nil
	}
	if len(data)%16 != 0 {
		return nil, fmt.Errorf("crypto/aes: IGE data length %d is not a multiple of 16", len(data))
	}
	block, err := GetAESBlock(key)
	if err != nil {
		return nil, err
	}
	result := getAESBuf(len(data))
	igeEncryptBlocks(block, result, data, iv)
	return result, nil
}

// [REVIEW PROTOTYPE B] igeEncryptInto is IGEEncrypt writing the ciphertext into
// dst instead of into a pooled buffer, so a caller that owns the destination
// (the packet being sealed) needs no intermediate ciphertext buffer, no copy
// and no wipe. len(dst) must be >= len(data); dst and data must be entirely
// disjoint (the chaining keeps a reference to each plaintext block).
func igeEncryptInto(dst, data, key, iv []byte) error {
	if len(data) == 0 {
		return nil
	}
	if len(data)%16 != 0 {
		return fmt.Errorf("crypto/aes: IGE data length %d is not a multiple of 16", len(data))
	}
	if len(dst) < len(data) {
		return fmt.Errorf("crypto/aes: IGE destination is %d bytes, shorter than the %d bytes of data", len(dst), len(data))
	}
	block, err := GetAESBlock(key)
	if err != nil {
		return err
	}
	igeEncryptBlocks(block, dst, data, iv)
	return nil
}

// igeEncryptBlocks requires dst and data to be entirely disjoint. The output
// block doubles as the AES scratch: cipher.Block permits src and dst to be the
// same slice, which also keeps the two 16-byte temporaries on the stack (a
// slice handed to an interface method escapes, and the previous version paid
// two 16-byte heap allocations per call for them).
func igeEncryptBlocks(block cipher.Block, dst, data, iv []byte) {
	var iv1Buf, iv2Buf [16]byte
	iv1 := iv1Buf[:] // c_(i-1)
	iv2 := iv2Buf[:] // p_(i-1)
	copy(iv1, iv[:16])
	copy(iv2, iv[16:])

	for i := 0; i < len(data); i += 16 {
		p := data[i : i+16]
		c := dst[i : i+16]
		xor16(c, p, iv1) // p_i ^ c_(i-1)
		block.Encrypt(c, c)
		xor16(c, c, iv2) // E(.) ^ p_(i-1) = c_i
		iv1 = c
		iv2 = p
	}
}

// IGEDecrypt decrypts data using AES-256 in Infinite Garble Extension (IGE)
// mode. The data length must be a multiple of 16. The key must be 32 bytes and
// iv must be 32 bytes (split into two 16-byte halves for IGE chaining).
// Returns the decrypted plaintext. The caller must call ReleaseAESBuf when
// the returned buffer is no longer needed.
//
// See https://core.telegram.org/mtproto/description#encrypted-message.
func IGEDecrypt(data, key, iv []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, nil
	}
	if len(data)%16 != 0 {
		return nil, fmt.Errorf("crypto/aes: IGE data length %d is not a multiple of 16", len(data))
	}
	block, err := GetAESBlock(key)
	if err != nil {
		return nil, err
	}
	result := getAESBuf(len(data))
	igeDecryptBlocks(block, result, data, iv)
	return result, nil
}

// igeDecryptBlocks requires dst and data to be entirely disjoint; see
// igeEncryptBlocks for the scratch-in-output trick.
func igeDecryptBlocks(block cipher.Block, dst, data, iv []byte) {
	var iv1Buf, iv2Buf [16]byte
	iv1 := iv1Buf[:] // c_(i-1)
	iv2 := iv2Buf[:] // p_(i-1)
	copy(iv1, iv[:16])
	copy(iv2, iv[16:])

	for i := 0; i < len(data); i += 16 {
		c := data[i : i+16]
		p := dst[i : i+16]
		xor16(p, c, iv2) // c_i ^ p_(i-1)
		block.Decrypt(p, p)
		xor16(p, p, iv1) // D(.) ^ c_(i-1) = p_i
		iv1 = c
		iv2 = p
	}
}

func incrementIV(iv []byte) {
	for i := 15; i >= 0; i-- {
		iv[i]++
		if iv[i] != 0 {
			break
		}
	}
}

// CTREncrypt encrypts data using AES-256 in counter (CTR) mode with a 16-byte
// IV that is incremented as a big-endian integer. Returns the encrypted ciphertext.
func CTREncrypt(data, key, iv []byte) ([]byte, error) {
	return ctrCrypt(data, key, iv)
}

// CTRDecrypt decrypts data using AES-256 in counter (CTR) mode with a 16-byte
// IV that is incremented as a big-endian integer. Returns the decrypted plaintext.
func CTRDecrypt(data, key, iv []byte) ([]byte, error) {
	return ctrCrypt(data, key, iv)
}

func ctrCrypt(data, key, iv []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, nil
	}
	block, err := GetAESBlock(key)
	if err != nil {
		return nil, err
	}

	ivCopy := make([]byte, 16)
	copy(ivCopy, iv)

	var keystream [16]byte
	block.Encrypt(keystream[:], ivCopy)

	// CTREncrypt/CTRDecrypt allocate a fresh output buffer because they typically
	// operate on small data (MTProxy headers, obfuscation). IGEEncrypt/IGEDecrypt
	// use pooled buffers (getAESBuf) because they handle full message payloads
	// which benefit from reuse (#40).
	out := make([]byte, len(data))
	pos := 0
	for i := 0; i < len(data); i++ {
		out[i] = data[i] ^ keystream[pos]
		pos++
		if pos >= 16 {
			pos = 0
			incrementIV(ivCopy)
			block.Encrypt(keystream[:], ivCopy)
		}
	}
	return out, nil
}

// CTRCipher implements a stateful AES-256 CTR-mode stream cipher that can
// process data incrementally across multiple calls while maintaining the
// keystream position and IV counter.
//
// [REVIEW PROTOTYPE C] The keystream is produced by cipher.NewCTR. For an
// *aes.Block that is the standard library's assembly multi-block CTR (the same
// path TLS uses). The previous hand-written loop XORed one byte at a time and
// re-checked the block position for every byte.
type CTRCipher struct {
	stream cipher.Stream
}

// NewCTRCipher creates a new CTRCipher initialized with the given 32-byte key
// and 16-byte IV. The cipher is ready to process data immediately.
func NewCTRCipher(key, iv []byte) (*CTRCipher, error) {
	block, err := GetAESBlock(key)
	if err != nil {
		return nil, err
	}
	// ivCopy keeps the previous zero-padding behaviour for short IVs and
	// ignores anything beyond 16 bytes, as before.
	ivCopy := make([]byte, 16)
	copy(ivCopy, iv)
	return &CTRCipher{stream: cipher.NewCTR(block, ivCopy)}, nil
}

// Process XORs data with the CTR keystream, advancing the IV counter and
// keystream position as needed. It can be called multiple times with
// successive chunks of data; the cipher state is preserved between calls.
// Returns the resulting ciphertext or plaintext (CTR is symmetric).
func (c *CTRCipher) Process(data []byte) []byte {
	if len(data) == 0 {
		return nil
	}
	out := make([]byte, len(data))
	c.ProcessTo(data, out)
	return out
}

// ProcessTo XORs data with the CTR keystream and writes the result into out.
// out must have length >= len(data). The cipher state is preserved between calls.
func (c *CTRCipher) ProcessTo(data, out []byte) {
	if len(data) == 0 {
		return
	}
	c.stream.XORKeyStream(out, data)
}
