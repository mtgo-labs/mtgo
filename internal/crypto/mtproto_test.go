package crypto

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

// testAuthKey is non-uniform, so the outgoing (x=0) and incoming (x=8)
// derivations differ. An all-zero key made them coincide, which let a round
// trip through the wrong direction pass.
func testAuthKey() []byte {
	key := make([]byte, 256)
	for i := range key {
		key[i] = byte(i*11 + 5)
	}
	return key
}

func testKeyID() []byte {
	sum := sha256.Sum256(testAuthKey())
	return sum[:8]
}

var testSessionID = []byte{1, 2, 3, 4, 5, 6, 7, 8}

// msgKey is the MTProto 2.0 message key for one direction, straight from the
// spec: bytes 8..24 of SHA256(authKey[88+x : 120+x] || plaintext), x = 0 for
// client-to-server and x = 8 for server-to-client.
func msgKey(authKey, plaintext []byte, outgoing bool) []byte {
	x := 0
	if !outgoing {
		x = 8
	}
	h := sha256.New()
	h.Write(authKey[88+x : 120+x])
	h.Write(plaintext)
	return h.Sum(nil)[8:24]
}

// sealServerFrame encrypts plaintext as the server would (x = 8) and prepends
// the auth key id and message key.
func sealServerFrame(authKey, authKeyID, plaintext []byte) []byte {
	key := msgKey(authKey, plaintext, false)
	aesKey, aesIV := KDF(authKey, key, false)
	encrypted, err := IGEEncrypt(plaintext, aesKey[:], aesIV[:])
	if err != nil {
		panic("sealServerFrame: " + err.Error())
	}
	defer ReleaseAESBuf(encrypted)
	frame := make([]byte, 0, 24+len(encrypted))
	frame = append(frame, authKeyID...)
	frame = append(frame, key...)
	frame = append(frame, encrypted...)
	return frame
}

// serverFrame builds a server-to-client frame from the specification rather
// than with Pack, which only produces the other direction.
func serverFrame(authKey, authKeyID, sessionID, body []byte, msgID int64, seqNo uint32) []byte {
	plaintext := make([]byte, 0, 48+len(body))
	plaintext = binary.LittleEndian.AppendUint64(plaintext, 7) // server salt
	plaintext = append(plaintext, sessionID...)
	plaintext = binary.LittleEndian.AppendUint64(plaintext, uint64(msgID))
	plaintext = binary.LittleEndian.AppendUint32(plaintext, seqNo)
	plaintext = binary.LittleEndian.AppendUint32(plaintext, uint32(len(body)))
	plaintext = append(plaintext, body...)
	pad := 16 - len(plaintext)%16
	if pad < 12 {
		pad += 16
	}
	plaintext = append(plaintext, make([]byte, pad+32)...)
	return sealServerFrame(authKey, authKeyID, plaintext)
}

// decryptAsServer is what the server does with a client frame (x = 0):
// decrypt with the outgoing derivation and verify msg_key. The returned
// plaintext is pooled; the caller must ReleaseAESBuf it.
func decryptAsServer(authKey, frame []byte) ([]byte, error) {
	if len(frame) < 24 || len(frame[24:])%16 != 0 {
		return nil, errors.New("malformed client frame")
	}
	aesKey, aesIV := KDF(authKey, frame[8:24], true)
	plaintext, err := IGEDecrypt(frame[24:], aesKey[:], aesIV[:])
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(msgKey(authKey, plaintext, true), frame[8:24]) {
		ReleaseAESBuf(plaintext)
		return nil, errors.New("outgoing msg_key mismatch")
	}
	return plaintext, nil
}

func encodeTL(t *testing.T, obj tg.TLObject) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := obj.Encode(&buf); err != nil {
		t.Fatalf("encode %T: %v", obj, err)
	}
	return buf.Bytes()
}

// checkPlain verifies a decrypted client plaintext against the spec layout:
// salt, session id, msg_id, seq_no, length, body, then 12..1024 bytes of
// padding, all block aligned.
func checkPlain(t *testing.T, plaintext, body []byte, wantMsgID int64, wantSeqNo uint32, wantSalt int64) {
	t.Helper()
	if len(plaintext) < 32 || len(plaintext)%16 != 0 {
		t.Fatalf("plaintext length %d is not a block-aligned header", len(plaintext))
	}
	if got := int64(binary.LittleEndian.Uint64(plaintext[0:8])); got != wantSalt {
		t.Fatalf("salt = %d, want %d", got, wantSalt)
	}
	if !bytes.Equal(plaintext[8:16], testSessionID) {
		t.Fatalf("session id = %x, want %x", plaintext[8:16], testSessionID)
	}
	if got := int64(binary.LittleEndian.Uint64(plaintext[16:24])); got != wantMsgID {
		t.Fatalf("msg_id = %d, want %d", got, wantMsgID)
	}
	if got := binary.LittleEndian.Uint32(plaintext[24:28]); got != wantSeqNo {
		t.Fatalf("seq_no = %d, want %d", got, wantSeqNo)
	}
	bodyLen := int(binary.LittleEndian.Uint32(plaintext[28:32]))
	if bodyLen != len(body) {
		t.Fatalf("body length = %d, want %d", bodyLen, len(body))
	}
	if !bytes.Equal(plaintext[32:32+bodyLen], body) {
		t.Fatal("body does not round-trip")
	}
	if padLen := len(plaintext) - 32 - bodyLen; padLen < 12 || padLen > 1024 {
		t.Fatalf("padding = %d bytes, want 12..1024", padLen)
	}
}

func TestKDF(t *testing.T) {
	authKey := make([]byte, 1024)
	for i := range authKey {
		authKey[i] = byte(i)
	}
	msgKeyValue := make([]byte, 16)
	for i := range msgKeyValue {
		msgKeyValue[i] = byte(255 - i)
	}

	aesKeyOut, aesIVOut := KDF(authKey, msgKeyValue, true)
	aesKeyIn, _ := KDF(authKey, msgKeyValue, false)

	if bytes.Equal(aesKeyOut[:], aesKeyIn[:]) {
		t.Fatal("outgoing and incoming keys should differ")
	}

	// Verify against spec calculation
	x := 0
	sha256A := sha256.Sum256(append(msgKeyValue, authKey[x:x+36]...))
	sha256B := sha256.Sum256(append(authKey[x+40:x+76], msgKeyValue...))

	expectedKey := make([]byte, 0, 32)
	expectedKey = append(expectedKey, sha256A[:8]...)
	expectedKey = append(expectedKey, sha256B[8:24]...)
	expectedKey = append(expectedKey, sha256A[24:32]...)
	expectedIV := make([]byte, 0, 32)
	expectedIV = append(expectedIV, sha256B[:8]...)
	expectedIV = append(expectedIV, sha256A[8:24]...)
	expectedIV = append(expectedIV, sha256B[24:32]...)

	if !bytes.Equal(aesKeyOut[:], expectedKey) {
		t.Fatal("outgoing key mismatch")
	}
	if !bytes.Equal(aesIVOut[:], expectedIV) {
		t.Fatal("outgoing IV mismatch")
	}
}

func TestKDFIncoming(t *testing.T) {
	authKey := testAuthKey()
	msgKeyValue := make([]byte, 16)
	for i := range msgKeyValue {
		msgKeyValue[i] = byte(i)
	}

	key, iv := KDF(authKey, msgKeyValue, false)

	// Spec, x = 8: sha256_a = SHA256(msg_key || auth_key[x : x+36]) and
	// sha256_b = SHA256(auth_key[40+x : 76+x] || msg_key).
	sha256A := sha256.Sum256(append(append([]byte{}, msgKeyValue...), authKey[8:44]...))
	sha256B := sha256.Sum256(append(append([]byte{}, authKey[48:84]...), msgKeyValue...))

	var wantKey, wantIV [32]byte
	copy(wantKey[0:8], sha256A[:8])
	copy(wantKey[8:24], sha256B[8:24])
	copy(wantKey[24:32], sha256A[24:32])
	copy(wantIV[0:8], sha256B[:8])
	copy(wantIV[8:24], sha256A[8:24])
	copy(wantIV[24:32], sha256B[24:32])

	if key != wantKey {
		t.Fatalf("incoming key = %x, want %x", key, wantKey)
	}
	if iv != wantIV {
		t.Fatalf("incoming IV = %x, want %x", iv, wantIV)
	}
}

func TestPackProducesClientDirectionFrame(t *testing.T) {
	authKey, authKeyID := testAuthKey(), testKeyID()
	msg := &tg.MTProtoMessage{MsgID: 0x600000000000000B, SeqNo: 1, Body: tg.TLBool(true)}
	body := encodeTL(t, msg.Body)

	packed, err := Pack(msg, 123456789, testSessionID, authKey, authKeyID)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(packed[:8], authKeyID) {
		t.Fatalf("auth_key_id = %x, want %x", packed[:8], authKeyID)
	}

	// The server must be able to read it with the outgoing derivation.
	plaintext, err := decryptAsServer(authKey, packed)
	if err != nil {
		t.Fatalf("frame did not decrypt with the outgoing (x=0) derivation: %v", err)
	}
	defer ReleaseAESBuf(plaintext)
	checkPlain(t, plaintext, body, msg.MsgID, msg.SeqNo, 123456789)
}

func TestPackRawProducesClientDirectionFrame(t *testing.T) {
	authKey, authKeyID := testAuthKey(), testKeyID()
	body := make([]byte, 500)
	for i := range body {
		body[i] = byte(i)
	}

	packed, err := PackRaw(0x600000000000000B, 1, body, 123456789, testSessionID, authKey, authKeyID)
	if err != nil {
		t.Fatal(err)
	}
	plaintext, err := decryptAsServer(authKey, packed)
	if err != nil {
		t.Fatalf("frame did not decrypt with the outgoing (x=0) derivation: %v", err)
	}
	defer ReleaseAESBuf(plaintext)
	checkPlain(t, plaintext, body, 0x600000000000000B, 1, 123456789)
}

func TestUnpackAcceptsServerFrame(t *testing.T) {
	authKey, authKeyID := testAuthKey(), testKeyID()
	body := encodeTL(t, tg.TLBool(true))
	frame := serverFrame(authKey, authKeyID, testSessionID, body, 0x6000000000000001, 3)

	msg, decrypted, err := Unpack(frame, testSessionID, authKey, authKeyID)
	if err != nil {
		t.Fatalf("Unpack failed on a spec-built server frame: %v", err)
	}
	defer ReleaseAESBuf(decrypted)
	if msg.MsgID != 0x6000000000000001 || msg.SeqNo != 3 {
		t.Fatalf("envelope = (%d, %d), want (1, 3)", msg.MsgID, msg.SeqNo)
	}
	if _, ok := msg.Body.(tg.TLBool); !ok {
		t.Fatalf("body = %T, want tg.TLBool", msg.Body)
	}
}

func TestUnpackEnvelopeAcceptsServerFrame(t *testing.T) {
	authKey, authKeyID := testAuthKey(), testKeyID()
	body := encodeTL(t, tg.TLBool(true))
	frame := serverFrame(authKey, authKeyID, testSessionID, body, 0x6000000000000001, 3)

	raw, decrypted, err := UnpackEnvelope(frame, testSessionID, authKey, authKeyID)
	if err != nil {
		t.Fatalf("UnpackEnvelope failed on a spec-built server frame: %v", err)
	}
	defer ReleaseAESBuf(decrypted)
	if raw.MsgID != 0x6000000000000001 || raw.SeqNo != 3 {
		t.Fatalf("envelope = (%d, %d), want (1, 3)", raw.MsgID, raw.SeqNo)
	}
	if !bytes.Equal(raw.BodyRaw, body) {
		t.Fatalf("body = %x, want %x", raw.BodyRaw, body)
	}
}

func TestUnpackRejectsClientDirectionFrame(t *testing.T) {
	// What the client encrypts for the server must not decrypt as inbound.
	authKey, authKeyID := testAuthKey(), testKeyID()
	packed, err := PackRaw(0x600000000000000B, 1, []byte{1, 2, 3, 4}, 0, testSessionID, authKey, authKeyID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := UnpackEnvelope(packed, testSessionID, authKey, authKeyID); err == nil {
		t.Fatal("UnpackEnvelope accepted a client-direction frame")
	}
	if _, _, err := Unpack(packed, testSessionID, authKey, authKeyID); err == nil {
		t.Fatal("Unpack accepted a client-direction frame")
	}
}

func TestUnpackRejects(t *testing.T) {
	authKey, authKeyID := testAuthKey(), testKeyID()
	frame := serverFrame(authKey, authKeyID, testSessionID, encodeTL(t, tg.TLBool(true)), 0x6000000000000001, 3)

	t.Run("auth_key_id", func(t *testing.T) {
		tampered := bytes.Clone(frame)
		tampered[0] ^= 0xFF
		if _, _, err := Unpack(tampered, testSessionID, authKey, authKeyID); err == nil {
			t.Fatal("Unpack: expected error on auth_key_id mismatch")
		}
		if _, _, err := UnpackEnvelope(tampered, testSessionID, authKey, authKeyID); err == nil {
			t.Fatal("UnpackEnvelope: expected error on auth_key_id mismatch")
		}
	})

	t.Run("session_id", func(t *testing.T) {
		wrongSessionID := bytes.Clone(testSessionID)
		wrongSessionID[0] = 0xFF
		if _, _, err := Unpack(frame, wrongSessionID, authKey, authKeyID); err == nil {
			t.Fatal("Unpack: expected error on session_id mismatch")
		}
		if _, _, err := UnpackEnvelope(frame, wrongSessionID, authKey, authKeyID); err == nil {
			t.Fatal("UnpackEnvelope: expected error on session_id mismatch")
		}
	})

	t.Run("tampered_ciphertext", func(t *testing.T) {
		tampered := bytes.Clone(frame)
		tampered[len(tampered)-1] ^= 0x01
		if _, _, err := UnpackEnvelope(tampered, testSessionID, authKey, authKeyID); err == nil {
			t.Fatal("UnpackEnvelope: expected error on tampered ciphertext")
		}
	})

	t.Run("truncated", func(t *testing.T) {
		if _, _, err := UnpackEnvelope(frame[:10], testSessionID, authKey, authKeyID); err == nil {
			t.Fatal("UnpackEnvelope: expected error on a 10-byte frame")
		}
	})

	t.Run("misaligned", func(t *testing.T) {
		misaligned := append(bytes.Clone(frame), 0)
		if _, _, err := UnpackEnvelope(misaligned, testSessionID, authKey, authKeyID); err == nil {
			t.Fatal("UnpackEnvelope: expected error on a non-block-aligned frame")
		}
	})
}

func TestUnpackEnvelopePaddingBounds(t *testing.T) {
	authKey, authKeyID := testAuthKey(), testKeyID()
	build := func(total, declaredBodyLen int) []byte {
		plaintext := make([]byte, total)
		copy(plaintext[8:16], testSessionID)
		binary.LittleEndian.PutUint64(plaintext[16:24], 0x6000000000000001)
		binary.LittleEndian.PutUint32(plaintext[28:32], uint32(declaredBodyLen))
		return sealServerFrame(authKey, authKeyID, plaintext)
	}
	// 32-byte header + 16 bytes of which 5 are declared body: 11 bytes of padding.
	if _, _, err := UnpackEnvelope(build(48, 5), testSessionID, authKey, authKeyID); err == nil {
		t.Fatal("UnpackEnvelope accepted 11 bytes of padding (minimum is 12)")
	}
	// 32-byte header + 1040 bytes of which 5 are declared body: 1035 bytes of padding.
	if _, _, err := UnpackEnvelope(build(1072, 5), testSessionID, authKey, authKeyID); err == nil {
		t.Fatal("UnpackEnvelope accepted 1035 bytes of padding (maximum is 1024)")
	}
	// A negative body length must be rejected rather than wrapped.
	if _, _, err := UnpackEnvelope(build(48, -1), testSessionID, authKey, authKeyID); err == nil {
		t.Fatal("UnpackEnvelope accepted a negative body length")
	}
}

func TestEncryptedPaddingLen(t *testing.T) {
	for _, l := range []int{0, 1, 8, 16, 17, 50, 100, 255, 500, 1000} {
		minPad := encryptedPaddingLen(l, 0x00)
		maxPad := encryptedPaddingLen(l, 0x0F)

		if minPad < 12 {
			t.Errorf("l=%d: minPad=%d < 12", l, minPad)
		}
		if maxPad > 1024 {
			t.Errorf("l=%d: maxPad=%d > 1024", l, maxPad)
		}
		if (l+minPad)%16 != 0 {
			t.Errorf("l=%d minPad=%d: (l+pad)%%16=%d != 0", l, minPad, (l+minPad)%16)
		}
		if (l+maxPad)%16 != 0 {
			t.Errorf("l=%d maxPad=%d: (l+pad)%%16=%d != 0", l, maxPad, (l+maxPad)%16)
		}
		// Jitter span: max (low nibble 0xF) minus min (low nibble 0) = 15*16.
		if maxPad-minPad != 240 {
			t.Errorf("l=%d: jitter=%d, want 240", l, maxPad-minPad)
		}
	}
}

func TestPackRawLargeBodyRoundTrip(t *testing.T) {
	authKey, authKeyID := testAuthKey(), testKeyID()
	bodyBytes := make([]byte, 500)
	for i := range bodyBytes {
		bodyBytes[i] = byte(i)
	}

	msgID := int64(0x600000000000000B)
	seqNo := uint32(1)
	salt := int64(123456789)

	// Run several iterations to exercise different random padding values.
	for i := 0; i < 20; i++ {
		packed, err := PackRaw(msgID, seqNo, bodyBytes, salt, testSessionID, authKey, authKeyID)
		if err != nil {
			t.Fatalf("iter %d: PackRaw: %v", i, err)
		}
		plaintext, err := decryptAsServer(authKey, packed)
		if err != nil {
			t.Fatalf("iter %d: client frame rejected: %v", i, err)
		}
		checkPlain(t, plaintext, bodyBytes, msgID, seqNo, salt)
		ReleaseAESBuf(plaintext)

		frame := serverFrame(authKey, authKeyID, testSessionID, bodyBytes, msgID, seqNo)
		raw, decrypted, err := UnpackEnvelope(frame, testSessionID, authKey, authKeyID)
		if err != nil {
			t.Fatalf("iter %d: UnpackEnvelope failed on a spec-built server frame: %v", i, err)
		}
		if raw.MsgID != msgID {
			t.Fatalf("iter %d: MsgID mismatch: got %d, want %d", i, raw.MsgID, msgID)
		}
		if !bytes.Equal(raw.BodyRaw, bodyBytes) {
			t.Fatalf("iter %d: body bytes mismatch", i)
		}
		ReleaseAESBuf(decrypted)
	}
}
