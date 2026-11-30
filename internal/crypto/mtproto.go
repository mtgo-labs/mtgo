package crypto

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"

	"github.com/mtgo-labs/mtgo/tg"
	tgerr "github.com/mtgo-labs/mtgo/tgerr"
)

var bufPool = sync.Pool{
	New: func() any { return new(bytes.Buffer) },
}

// KDF derives the AES key and IV used for message encryption from the
// authorization key and message key. The outgoing parameter determines which
// offset into authKey is used: offset 0 for client-to-server messages and
// offset 8 for server-to-client messages.
//
// Returns the 32-byte aesKey and 32-byte aesIV.
//
// See https://core.telegram.org/mtproto/description#defining-aes-key-and-initialization-vector.
func KDF(authKey, msgKey []byte, outgoing bool) (aesKey, aesIV [32]byte) {
	x := 0
	if !outgoing {
		x = 8
	}

	var tmpA [52]byte
	copy(tmpA[:], msgKey)
	copy(tmpA[len(msgKey):], authKey[x:x+36])
	sha256A := sha256.Sum256(tmpA[:])

	var tmpB [52]byte
	copy(tmpB[:], authKey[x+40:x+76])
	copy(tmpB[36:], msgKey)
	sha256B := sha256.Sum256(tmpB[:])

	copy(aesKey[0:8], sha256A[:8])
	copy(aesKey[8:24], sha256B[8:24])
	copy(aesKey[24:32], sha256A[24:32])

	copy(aesIV[0:8], sha256B[:8])
	copy(aesIV[8:24], sha256A[8:24])
	copy(aesIV[24:32], sha256B[24:32])

	return aesKey, aesIV
}

// encryptedPaddingLen returns the padding length for a plaintext of length
// bufLen: at least 12 bytes, 16-aligned, plus a random 0..15 extra 16-byte
// blocks so the ciphertext length is not a deterministic client fingerprint.
// Max is 27+240=267 bytes, within the MTProto-2.0 12..1024 bound.
func encryptedPaddingLen(bufLen int, randByte byte) int {
	pad := (16 - (bufLen % 16)) % 16
	if pad < 12 {
		pad += 16
	}
	pad += int(randByte&0x0F) * 16
	return pad
}

const maxEncryptedPadding = 267

// Pack serializes, pads, and encrypts a message for transmission. It assembles
// the plaintext (salt + sessionID + encoded message + random padding), computes
// msgKey as SHA-256(authKey[88:120] + plaintext)[8:24], derives the AES key/IV
// via KDF, encrypts with AES-IGE, and returns authKeyID + msgKey + ciphertext.
//
// See https://core.telegram.org/mtproto/description#encrypted-message.
// The body is encoded once, straight into the plaintext buffer (the 4-byte
// length prefix is patched in place afterwards). Previously the body went
// through a temporary bytes.Buffer inside MTProtoMessage.Encode, a second
// pooled buffer, the plaintext buffer, a pooled ciphertext buffer and a pooled
// "result" buffer before the final copy into the returned slice.
func Pack(message *tg.MTProtoMessage, salt int64, sessionID, authKey, authKeyID []byte) ([]byte, error) {
	pt := bufPool.Get().(*bytes.Buffer)
	pt.Reset()
	defer bufPool.Put(pt)

	tg.WriteLong(pt, salt)
	pt.Write(sessionID)
	tg.WriteLong(pt, message.MsgID)
	tg.WriteInt(pt, message.SeqNo)
	lenAt := pt.Len()
	tg.WriteInt(pt, 0) // body length placeholder, patched once the body is encoded
	if err := tg.EncodeTLObject(pt, message.Body); err != nil {
		return nil, fmt.Errorf("crypto/mtproto: %w", err)
	}
	binary.LittleEndian.PutUint32(pt.Bytes()[lenAt:lenAt+4], uint32(pt.Len()-lenAt-4))
	return seal(pt, authKey, authKeyID)
}

// seal finishes an outbound packet from the pooled plaintext buffer pt, which
// holds salt || sessionID || message. It appends the random padding, derives
// the key, and returns
//
//	authKeyID(8) || msgKey(16) || AES-IGE(plaintext)
//
// in a single allocation that the ciphertext is written into directly.
func seal(pt *bytes.Buffer, authKey, authKeyID []byte) ([]byte, error) {
	var jb [1]byte
	if _, err := rand.Read(jb[:]); err != nil {
		return nil, fmt.Errorf("crypto/mtproto: padding random: %w", err)
	}
	var padding [maxEncryptedPadding]byte
	paddingLen := encryptedPaddingLen(pt.Len(), jb[0])
	if _, err := rand.Read(padding[:paddingLen]); err != nil {
		return nil, fmt.Errorf("crypto/mtproto: padding random: %w", err)
	}
	pt.Write(padding[:paddingLen])

	// sha256.New keeps its state on the stack here (0 allocs), and streaming
	// the prefix avoids copying 32 bytes of the auth key into the pooled
	// plaintext buffer.
	hk := sha256.New()
	hk.Write(authKey[88:120])
	hk.Write(pt.Bytes())
	var msgKeyLarge [32]byte
	hk.Sum(msgKeyLarge[:0])
	msgKey := msgKeyLarge[8:24]

	keyArr, ivArr := KDF(authKey, msgKey, true)

	plaintext := pt.Bytes()
	out := make([]byte, 24+len(plaintext))
	copy(out[:8], authKeyID)
	copy(out[8:24], msgKey)
	if err := igeEncryptInto(out[24:], plaintext, keyArr[:], ivArr[:]); err != nil {
		return nil, err
	}
	return out, nil
}

// PackRaw is like [Pack] but accepts pre-serialized body bytes instead of a
// *tg.MTProtoMessage. It manually writes the MTProto envelope (msgID, seqNo,
// body length prefix) followed by bodyBytes, then applies padding, msgKey
// computation, and AES-IGE encryption identically to [Pack].
func PackRaw(msgID int64, seqNo uint32, bodyBytes []byte, salt int64, sessionID, authKey, authKeyID []byte) ([]byte, error) {
	pt := bufPool.Get().(*bytes.Buffer)
	pt.Reset()
	defer bufPool.Put(pt)

	tg.WriteLong(pt, salt)
	pt.Write(sessionID)
	tg.WriteLong(pt, msgID)
	tg.WriteInt(pt, seqNo)
	tg.WriteInt(pt, uint32(len(bodyBytes)))
	pt.Write(bodyBytes)
	return seal(pt, authKey, authKeyID)
}

// verifyMsgKeyAnyway runs the msg_key verification for a frame that has
// already failed an earlier check. The MTProto security guidelines require
// it: skipping the derivation and the hash on one failure path but not the
// other would let a timing probe learn which check rejected a frame. The
// result is discarded.
func verifyMsgKeyAnyway(authKey, data []byte) {
	if len(data) < 24 || len(data[24:]) == 0 || len(data[24:])%16 != 0 {
		return
	}
	keyArr, ivArr := KDF(authKey, data[8:24], false)
	decrypted, err := IGEDecrypt(data[24:], keyArr[:], ivArr[:])
	if err != nil {
		return
	}
	hc := sha256.New()
	hc.Write(authKey[96:128])
	hc.Write(decrypted)
	var msgKeyCheck [32]byte
	hc.Sum(msgKeyCheck[:0])
	subtle.ConstantTimeCompare(data[8:24], msgKeyCheck[8:24])
	ReleaseAESBuf(decrypted)
}

// UnpackEnvelope decrypts and validates an incoming MTProto message but only
// decodes the envelope (msgID, seqNo, raw body bytes) without TL deserialization.
func UnpackEnvelope(data []byte, sessionID, authKey, authKeyID []byte) (*tg.MTProtoMessageRaw, []byte, error) {
	if len(data) < 24 {
		return nil, nil, &tgerr.SecurityCheckMismatch{Name: "data too short"}
	}

	if subtle.ConstantTimeCompare(data[:8], authKeyID) != 1 {
		verifyMsgKeyAnyway(authKey, data)
		return nil, nil, &tgerr.SecurityCheckMismatch{Name: "b.read(8) == auth_key_id"}
	}

	msgKey := data[8:24]
	encrypted := data[24:]

	keyArr, ivArr := KDF(authKey, msgKey, false)

	if len(encrypted) == 0 || len(encrypted)%16 != 0 {
		return nil, nil, &tgerr.SecurityCheckMismatch{Name: "encrypted data not aligned to 16"}
	}

	decrypted, err := IGEDecrypt(encrypted, keyArr[:], ivArr[:])
	if err != nil {
		return nil, nil, err
	}

	if len(decrypted) < 16 {
		ReleaseAESBuf(decrypted)
		return nil, nil, &tgerr.SecurityCheckMismatch{Name: "decrypted data too short"}
	}

	hc := sha256.New()
	hc.Write(authKey[96:128])
	hc.Write(decrypted)
	var msgKeyCheck [32]byte
	hc.Sum(msgKeyCheck[:0])
	if subtle.ConstantTimeCompare(msgKey, msgKeyCheck[8:24]) != 1 {
		ReleaseAESBuf(decrypted)
		return nil, nil, &tgerr.SecurityCheckMismatch{Name: "msg_key check failed"}
	}

	if subtle.ConstantTimeCompare(decrypted[8:16], sessionID) != 1 {
		ReleaseAESBuf(decrypted)
		return nil, nil, &tgerr.SecurityCheckMismatch{Name: "session_id mismatch"}
	}

	if len(decrypted) < 32 {
		ReleaseAESBuf(decrypted)
		return nil, nil, &tgerr.SecurityCheckMismatch{Name: "decrypted data too short for header"}
	}
	bodyLen := int32(decrypted[28]) | int32(decrypted[29])<<8 |
		int32(decrypted[30])<<16 | int32(decrypted[31])<<24
	if bodyLen < 0 {
		ReleaseAESBuf(decrypted)
		return nil, nil, &tgerr.SecurityCheckMismatch{Name: "negative body length"}
	}
	paddingLen := len(decrypted) - 32 - int(bodyLen)
	if paddingLen < 12 || paddingLen > 1024 {
		ReleaseAESBuf(decrypted)
		return nil, nil, &tgerr.SecurityCheckMismatch{Name: "padding length"}
	}

	// Read the 16-byte envelope (msg_id, seq_no, body length) straight from
	// the decrypted buffer and take a single owned copy of the body.
	// Previously the whole payload was copied into a pooled tg.Reader, then
	// the body copied again by ReadRawBytesCopy, then copied a third time
	// before the reader was released: three passes where one is required
	// (the caller keeps `raw` after returning `decrypted` to the pool). The
	// padding check above bounds bodyLen: 32+bodyLen <= len(decrypted)-12.
	if bodyLen > maxEnvelopeBodyLen {
		ReleaseAESBuf(decrypted)
		return nil, nil, fmt.Errorf("crypto/mtproto: decode envelope: %w: %d bytes", errMessageBodyLarge, bodyLen)
	}
	body := make([]byte, bodyLen)
	copy(body, decrypted[32:32+bodyLen])
	raw := &tg.MTProtoMessageRaw{
		MsgID:   int64(binary.LittleEndian.Uint64(decrypted[16:24])),
		SeqNo:   binary.LittleEndian.Uint32(decrypted[24:28]),
		BodyRaw: body,
	}

	return raw, decrypted, nil
}

// maxEnvelopeBodyLen mirrors tg's cap on a single MTProto message body.
const maxEnvelopeBodyLen = 1 << 24

var errMessageBodyLarge = errors.New("message body too large")
