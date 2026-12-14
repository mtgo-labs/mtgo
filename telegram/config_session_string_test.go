package telegram

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

// Tests for the session string codecs in config.go: per-format round trips,
// format auto-detection, cross-format conversion, and MTGO1 validation.

// makeTestSession creates a session with deterministic fields for testing.
func makeTestSession() *sessionStringData {
	authKey := make([]byte, 256)
	for i := range authKey {
		authKey[i] = byte(i) // deterministic test key
	}
	return &sessionStringData{
		DCID:          2,
		ServerAddress: "149.154.167.51",
		Port:          443,
		AuthKey:       authKey,
		AppID:         2040,
		TestMode:      false,
		UserID:        123456789,
		IsBot:         true,
		APIHash:       "0123456789abcdef0123456789abcdef",
		PhoneNumber:   "+9996621234",
	}
}

// makeRandomSession creates a session with a random auth key.
func makeRandomSession() *sessionStringData {
	authKey := make([]byte, 256)
	rand.Read(authKey) //nolint:gosec // test helper
	return &sessionStringData{
		DCID:          4,
		ServerAddress: "149.154.167.91",
		Port:          443,
		AuthKey:       authKey,
		AppID:         611335,
		TestMode:      false,
		UserID:        9876543210,
		IsBot:         false,
		APIHash:       "89abcdef0123456789abcdef01234567",
		PhoneNumber:   "+1234567890",
	}
}

func TestRoundTripTelethon(t *testing.T) {
	s := makeTestSession()
	encoded, err := encodeTelethonSession(s)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	decoded, err := decodeTelethonSession(encoded)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	assertAuthKeyEqual(t, s.AuthKey, decoded.AuthKey)
	if s.DCID != decoded.DCID {
		t.Errorf("DCID: got %d, want %d", decoded.DCID, s.DCID)
	}
	if s.ServerAddress != decoded.ServerAddress {
		t.Errorf("ServerAddress: got %s, want %s", decoded.ServerAddress, s.ServerAddress)
	}
	if s.Port != decoded.Port {
		t.Errorf("Port: got %d, want %d", decoded.Port, s.Port)
	}
}

func TestRoundTripPyrogram(t *testing.T) {
	s := makeTestSession()
	encoded, err := encodePyrogramSession(s)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	decoded, err := decodePyrogramSession(encoded)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	assertAuthKeyEquals(t, s.AuthKey, decoded.AuthKey)
	if s.DCID != decoded.DCID {
		t.Errorf("DCID: got %d, want %d", decoded.DCID, s.DCID)
	}
	if s.AppID != decoded.AppID {
		t.Errorf("AppID: got %d, want %d", decoded.AppID, s.AppID)
	}
	if s.UserID != decoded.UserID {
		t.Errorf("UserID: got %d, want %d", decoded.UserID, s.UserID)
	}
	if s.IsBot != decoded.IsBot {
		t.Errorf("IsBot: got %v, want %v", decoded.IsBot, s.IsBot)
	}
}

func TestRoundTripGramJS(t *testing.T) {
	s := makeTestSession()
	encoded, err := encodeGramJSSession(s)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	decoded, err := decodeGramJSSession(encoded)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	assertAuthKeyEquals(t, s.AuthKey, decoded.AuthKey)
	if s.DCID != decoded.DCID {
		t.Errorf("DCID: got %d, want %d", decoded.DCID, s.DCID)
	}
	if s.ServerAddress != decoded.ServerAddress {
		t.Errorf("ServerAddress: got %s, want %s", decoded.ServerAddress, s.ServerAddress)
	}
	if s.Port != decoded.Port {
		t.Errorf("Port: got %d, want %d", decoded.Port, s.Port)
	}
}

// TestGramJSBinaryIPv4 verifies decoding a GramJS string whose server address
// is stored as a 4-byte binary IPv4 (a variant some converters emit) yields a
// dotted-quad address rather than garbage. Standard GramJS uses a string IP,
// which is covered by TestRoundTripGramJS.
func TestGramJSBinaryIPv4(t *testing.T) {
	s := makeTestSession()
	authKey := s.AuthKey

	// Build: dc[1] + addrLen[2 BE]=4 + ipv4[4] + port[2 BE] + authkey[256].
	buf := make([]byte, 0, 1+2+4+2+256)
	buf = append(buf, byte(s.DCID))
	buf = append(buf, 0x00, 0x04)                    // addrLen = 4
	buf = append(buf, 149, 154, 167, 51)             // DC2 IPv4 as binary
	buf = append(buf, byte(s.Port>>8), byte(s.Port)) // port, big-endian
	buf = append(buf, authKey...)

	encoded := "1" + base64.StdEncoding.EncodeToString(buf)

	decoded, err := decodeGramJSSession(encoded)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.ServerAddress != "149.154.167.51" {
		t.Errorf("ServerAddress: got %q, want 149.154.167.51", decoded.ServerAddress)
	}
	if decoded.Port != s.Port {
		t.Errorf("Port: got %d, want %d", decoded.Port, s.Port)
	}
	if decoded.DCID != s.DCID {
		t.Errorf("DCID: got %d, want %d", decoded.DCID, s.DCID)
	}
	assertAuthKeyEquals(t, authKey, decoded.AuthKey)

	// Auto-detect must still classify it as GramJS.
	if f := detectSessionFormat(encoded); f != formatGramJS {
		t.Errorf("detectSessionFormat: got %s, want %s", f, formatGramJS)
	}
}

func TestRoundTripMtcute(t *testing.T) {
	s := makeTestSession()
	encoded, err := encodeMtcuteSession(s)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	decoded, err := decodeMtcuteSession(encoded)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	assertAuthKeyEquals(t, s.AuthKey, decoded.AuthKey)
	if s.DCID != decoded.DCID {
		t.Errorf("DCID: got %d, want %d", decoded.DCID, s.DCID)
	}
	if s.UserID != decoded.UserID {
		t.Errorf("UserID: got %d, want %d", decoded.UserID, s.UserID)
	}
	if s.IsBot != decoded.IsBot {
		t.Errorf("IsBot: got %v, want %v", decoded.IsBot, s.IsBot)
	}
}

func TestRoundTripMTKruto(t *testing.T) {
	s := makeTestSession()
	encoded, err := encodeMTKrutoSession(s)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	decoded, err := decodeMTKrutoSession(encoded)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	assertAuthKeyEquals(t, s.AuthKey, decoded.AuthKey)
	if s.DCID != decoded.DCID {
		t.Errorf("DCID: got %d, want %d", decoded.DCID, s.DCID)
	}
	if s.AppID != decoded.AppID {
		t.Errorf("AppID: got %d, want %d", decoded.AppID, s.AppID)
	}
	if s.UserID != decoded.UserID {
		t.Errorf("UserID: got %d, want %d", decoded.UserID, s.UserID)
	}
	if s.IsBot != decoded.IsBot {
		t.Errorf("IsBot: got %v, want %v", decoded.IsBot, s.IsBot)
	}
}

func TestRoundTripGogram(t *testing.T) {
	s := makeTestSession()
	encoded, err := encodeGogramSession(s)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	decoded, err := decodeGogramSession(encoded)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	assertAuthKeyEquals(t, s.AuthKey, decoded.AuthKey)
	if s.DCID != decoded.DCID {
		t.Errorf("DCID: got %d, want %d", decoded.DCID, s.DCID)
	}
	if s.ServerAddress != decoded.ServerAddress {
		t.Errorf("ServerAddress: got %s, want %s", decoded.ServerAddress, s.ServerAddress)
	}
	if s.AppID != decoded.AppID {
		t.Errorf("AppID: got %d, want %d", decoded.AppID, s.AppID)
	}
}

func TestRoundTripGotgproto(t *testing.T) {
	s := makeTestSession()
	encoded, err := encodeGotgprotoSession(s)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	decoded, err := decodeGotgprotoSession(encoded)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	assertAuthKeyEquals(t, s.AuthKey, decoded.AuthKey)
	if s.DCID != decoded.DCID {
		t.Errorf("DCID: got %d, want %d", decoded.DCID, s.DCID)
	}
}

func TestCrossFormatConversion(t *testing.T) {
	original := makeRandomSession()

	// encodeSessionString in each format, decode, and verify auth key survives the round trip.
	for _, f := range allSessionFormats {
		encoded, err := encodeSessionString(original, f)
		if err != nil {
			t.Errorf("encode %s: %v", f, err)
			continue
		}
		decoded, err := decodeSessionStringByFormat(encoded, f)
		if err != nil {
			t.Errorf("decode %s: %v", f, err)
			continue
		}
		if len(decoded.AuthKey) != 256 {
			t.Errorf("%s: auth key length %d", f, len(decoded.AuthKey))
			continue
		}
		assertAuthKeyEqualsMsg(t, original.AuthKey, decoded.AuthKey, string(f))
	}
}

func TestConvertChain(t *testing.T) {
	original := makeTestSession()

	// Telethon → Pyrogram → GramJS → Telethon: auth key must survive.
	telethonStr, _ := encodeTelethonSession(original)

	pyrogramStr, err := convertSessionString(telethonStr, formatPyrogram)
	if err != nil {
		t.Fatalf("telethon→pyrogram: %v", err)
	}

	gramjsStr, err := convertSessionString(pyrogramStr, formatGramJS)
	if err != nil {
		t.Fatalf("pyrogram→gramjs: %v", err)
	}

	telethonStr2, err := convertSessionString(gramjsStr, formatTelethon)
	if err != nil {
		t.Fatalf("gramjs→telethon: %v", err)
	}

	decoded, err := decodeTelethonSession(telethonStr2)
	if err != nil {
		t.Fatalf("final decode: %v", err)
	}
	assertAuthKeyEquals(t, original.AuthKey, decoded.AuthKey)
}

func TestConvertAllFormats(t *testing.T) {
	original := makeTestSession()
	telethonStr, _ := encodeTelethonSession(original)

	for _, target := range allSessionFormats {
		// The mtgo format requires user_id, api_hash, and phone, none of
		// which Telethon strings carry; covered by TestMTGOFormatWiring.
		if target == formatMTGO {
			continue
		}
		output, err := convertSessionString(telethonStr, target)
		if err != nil {
			t.Errorf("convert to %s: %v", target, err)
			continue
		}
		// Decode it back and verify the auth key.
		decoded, _, err := decodeSessionString(output)
		if err != nil {
			t.Errorf("decode %s output: %v", target, err)
			continue
		}
		assertAuthKeyEqualsMsg(t, original.AuthKey, decoded.AuthKey, "convert→"+string(target))
	}
}

func TestDetectFormat(t *testing.T) {
	s := makeTestSession()

	tests := []struct {
		format sessionFormat
		encode func(*sessionStringData) (string, error)
	}{
		{formatTelethon, encodeTelethonSession},
		{formatPyrogram, encodePyrogramSession},
		{formatGramJS, encodeGramJSSession},
		{formatMtcute, encodeMtcuteSession},
		{formatMTKruto, encodeMTKrutoSession},
		{formatGogram, encodeGogramSession},
		{formatGotgproto, encodeGotgprotoSession},
		{formatMTGO, encodeMTGOSession},
	}

	for _, tt := range tests {
		encoded, err := tt.encode(s)
		if err != nil {
			t.Fatalf("encode %s: %v", tt.format, err)
		}
		detected := detectSessionFormat(encoded)
		if detected != tt.format {
			t.Errorf("detect %s: got %s", tt.format, detected)
		}
	}
}

func TestRLE(t *testing.T) {
	tests := []struct {
		input []byte
	}{
		{[]byte{1, 2, 3}},
		{[]byte{0, 0, 0, 1, 2}},
		{[]byte{1, 0, 0, 0, 0, 0, 2}},
		{make([]byte, 300)}, // all zeros, > 255
		{[]byte{}},
	}

	for _, tt := range tests {
		encoded := rleEncode(tt.input)
		decoded := rleDecode(encoded)
		if len(decoded) != len(tt.input) {
			t.Errorf("length mismatch: got %d, want %d", len(decoded), len(tt.input))
			continue
		}
		for i := range tt.input {
			if decoded[i] != tt.input[i] {
				t.Errorf("byte %d: got %d, want %d", i, decoded[i], tt.input[i])
				break
			}
		}
	}
}

func TestEmptySession(t *testing.T) {
	_, _, err := decodeSessionString("")
	if err == nil {
		t.Error("expected error for empty session")
	}
}

func TestInvalidAuthKey(t *testing.T) {
	s := &sessionStringData{DCID: 2, AuthKey: make([]byte, 100)}
	_, err := encodeTelethonSession(s)
	if err == nil {
		t.Error("expected error for short auth key")
	}
}

// --- Interop tests: verify compatibility with real-world session formats ---

// TestTelethonAlwaysV1 verifies that encodeTelethonSession always emits the v1 prefix
// ("1") and never embeds api_id in the wire format — matching real Telethon
// (sessions/string.py, CURRENT_VERSION = "1", struct ">B{}sH256s"). AppID
// therefore does not survive a Telethon round trip.
func TestTelethonAlwaysV1(t *testing.T) {
	s := makeTestSession() // AppID = 2040

	encoded, err := encodeTelethonSession(s)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if encoded[0] != '1' {
		t.Fatalf("expected prefix '1', got %q", string(encoded[0]))
	}

	decoded, err := decodeTelethonSession(encoded)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	assertAuthKeyEquals(t, s.AuthKey, decoded.AuthKey)
	if decoded.AppID != 0 {
		t.Errorf("AppID: got %d, want 0 (api_id is not stored in Telethon strings)", decoded.AppID)
	}

	if f := detectSessionFormat(encoded); f != formatTelethon {
		t.Errorf("detectSessionFormat: got %s, want %s", f, formatTelethon)
	}

	autoDecoded, detectedFmt, err := decodeSessionString(encoded)
	if err != nil {
		t.Fatalf("auto-decode: %v", err)
	}
	if detectedFmt != formatTelethon {
		t.Errorf("auto-detected: got %s, want %s", detectedFmt, formatTelethon)
	}
	assertAuthKeyEquals(t, s.AuthKey, autoDecoded.AuthKey)
}

// TestTelethonV1Prefix verifies that encoding without AppID produces v1.
func TestTelethonV1Prefix(t *testing.T) {
	s := makeTestSession()
	s.AppID = 0
	encoded, err := encodeTelethonSession(s)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if encoded[0] != '1' {
		t.Fatalf("expected prefix '1' for v1 (AppID=0), got %q", string(encoded[0]))
	}
	decoded, err := decodeTelethonSession(encoded)
	if err != nil {
		t.Fatalf("decode v1: %v", err)
	}
	assertAuthKeyEquals(t, s.AuthKey, decoded.AuthKey)
	if decoded.AppID != 0 {
		t.Errorf("AppID: got %d, want 0", decoded.AppID)
	}
}

// TestMtcuteDCVersion verifies the encoded DC option uses version 2
// (matching real mtcute and mtgo).
func TestMtcuteDCVersion(t *testing.T) {
	s := makeTestSession()
	encoded, err := encodeMtcuteSession(s)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}

	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("base64 decode: %v", err)
	}

	// Skip version (1B) + flags (4B), then read DC option TL bytes.
	off := 5
	dcData, _, err := readTLBytes(payload, off)
	if err != nil {
		t.Fatalf("read DC option: %v", err)
	}
	if len(dcData) < 1 {
		t.Fatalf("DC option too short")
	}
	if dcData[0] != 2 {
		t.Errorf("DC option version: got %d, want 2", dcData[0])
	}
}

// TestGotgprotoRawJSONData verifies the encoded outer Data field is raw
// JSON (not a double-base64-encoded string). Real gotgproto stores Data
// as a nested JSON object, not a base64 string.
func TestGotgprotoRawJSONData(t *testing.T) {
	s := makeTestSession()
	encoded, err := encodeGotgprotoSession(s)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}

	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("base64 decode: %v", err)
	}

	var outer map[string]json.RawMessage
	if err := json.Unmarshal(raw, &outer); err != nil {
		t.Fatalf("unmarshal outer: %v", err)
	}

	dataRaw, ok := outer["Data"]
	if !ok {
		t.Fatal("missing Data field")
	}

	// Data must NOT be a string — it should be a JSON object.
	var asStr string
	if err := json.Unmarshal(dataRaw, &asStr); err == nil {
		t.Fatalf("Data is a base64 string (double-encoded), expected raw JSON object")
	}

	// Data must parse as a JSON object with a Data envelope.
	var innerWrapper map[string]json.RawMessage
	if err := json.Unmarshal(dataRaw, &innerWrapper); err != nil {
		t.Fatalf("Data is not a JSON object: %v", err)
	}
	if _, ok := innerWrapper["Data"]; !ok {
		t.Fatal("inner Data envelope missing")
	}

	// Round-trip must still work.
	decoded, err := decodeGotgprotoSession(encoded)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	assertAuthKeyEquals(t, s.AuthKey, decoded.AuthKey)
}

// TestTelethonV1Compat decodes a real Telethon v1 string (no api_id,
// prefix "1") and verifies fields.
func TestTelethonV1Compat(t *testing.T) {
	// Build a Telethon v1 string manually: "1" + base64url(dc + ipv4 + port + authkey)
	s := makeTestSession()
	s.AppID = 0 // v1 has no api_id
	encoded, err := encodeTelethonSession(s)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}

	// Must be v1 (prefix "1", no api_id).
	if encoded[0] != '1' {
		t.Fatalf("expected prefix '1', got %q", string(encoded[0]))
	}

	payload, err := base64.URLEncoding.DecodeString(encoded[1:])
	if err != nil {
		t.Fatalf("base64 decode: %v", err)
	}
	// v1 IPv4: dc(1) + ip(4) + port(2) + authkey(256) = 263 bytes.
	if len(payload) != 263 {
		t.Errorf("v1 payload: got %d bytes, want 263", len(payload))
	}
}

// TestCrossFormatFromTelethon verifies that a Telethon string (built from a
// session carrying AppID) converts to every other format with the auth key
// preserved.
func TestCrossFormatFromTelethon(t *testing.T) {
	s := makeTestSession()
	telethonStr, err := encodeTelethonSession(s)
	if err != nil {
		t.Fatalf("encode telethon: %v", err)
	}
	if telethonStr[0] != '1' {
		t.Fatalf("expected prefix '1', got %q", string(telethonStr[0]))
	}

	for _, target := range allSessionFormats {
		// The mtgo format requires user_id, api_hash, and phone, none of
		// which Telethon strings carry; covered by TestMTGOFormatWiring.
		if target == formatMTGO {
			continue
		}
		output, err := convertSessionString(telethonStr, target)
		if err != nil {
			t.Errorf("convert telethon→%s: %v", target, err)
			continue
		}
		decoded, _, err := decodeSessionString(output)
		if err != nil {
			t.Errorf("decode %s: %v", target, err)
			continue
		}
		assertAuthKeyEqualsMsg(t, s.AuthKey, decoded.AuthKey, "telethon→"+string(target))
	}
}

// assertAuthKeyEquals checks that two auth keys are identical.
func assertAuthKeyEquals(t *testing.T, want, got []byte) {
	t.Helper()
	assertAuthKeyEqualsMsg(t, want, got, "")
}

func assertAuthKeyEqualsMsg(t *testing.T, want, got []byte, label string) {
	t.Helper()
	if len(want) != len(got) {
		t.Errorf("%s: auth key length: got %d, want %d", label, len(got), len(want))
		return
	}
	for i := range want {
		if want[i] != got[i] {
			t.Errorf("%s: auth key byte %d: got %d, want %d", label, i, got[i], want[i])
			return
		}
	}
}

// assertAuthKeyEqual is an alias for compatibility.
func assertAuthKeyEqual(t *testing.T, want, got []byte) {
	t.Helper()
	assertAuthKeyEqualsMsg(t, want, got, "")
}

func TestMTGORoundTrip(t *testing.T) {
	tests := []struct {
		name string
		s    *sessionStringData
	}{
		{"user", &sessionStringData{
			DCID: 4, AuthKey: testKey(0x41), AppID: 22333936,
			UserID: 123456789, IsBot: false,
			APIHash:     "89abcdef0123456789abcdef01234567",
			PhoneNumber: "+9996621234",
		}},
		{"bot", &sessionStringData{
			DCID: 2, AuthKey: testKey(0x5a), AppID: 611335,
			UserID: 9876543210, IsBot: true,
			APIHash: "0123456789abcdef0123456789abcdef",
		}},
		{"test-mode", &sessionStringData{
			DCID: 3, AuthKey: testKey(0x9c), AppID: 1,
			UserID: 1, TestMode: true,
			APIHash:     "fedcba9876543210fedcba9876543210",
			PhoneNumber: "+1",
		}},
		{"max-phone", &sessionStringData{
			DCID: 5, AuthKey: testKey(0x11), AppID: 2147483647,
			UserID:      1<<53 - 1,
			APIHash:     "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			PhoneNumber: strings.Repeat("x", mtgoMaxPhone),
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encoded, err := encodeMTGOSession(tt.s)
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			if !strings.HasPrefix(encoded, "MTGO1.") {
				t.Fatalf("missing MTGO1 prefix: %q", encoded)
			}
			decoded, err := decodeMTGOSession(encoded)
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if decoded.DCID != tt.s.DCID || decoded.AppID != tt.s.AppID ||
				decoded.UserID != tt.s.UserID || decoded.IsBot != tt.s.IsBot ||
				decoded.TestMode != tt.s.TestMode ||
				decoded.APIHash != tt.s.APIHash ||
				decoded.PhoneNumber != tt.s.PhoneNumber {
				t.Fatalf("field mismatch: %+v", decoded)
			}
			assertAuthKeyEquals(t, tt.s.AuthKey, decoded.AuthKey)
			if t.Failed() {
				return
			}
			// Re-encode: canonical form must be stable.
			reencoded, err := encodeMTGOSession(decoded)
			if err != nil {
				t.Fatalf("re-encode: %v", err)
			}
			if reencoded != encoded {
				t.Fatalf("non-canonical round trip:\n first: %s\n again: %s", encoded, reencoded)
			}
		})
	}
}

func TestMTGODecodeDoesNotAliasInput(t *testing.T) {
	s := &sessionStringData{
		DCID: 4, AuthKey: testKey(0x42), AppID: 611335, UserID: 12345,
		APIHash: "0123456789abcdef0123456789abcdef",
	}
	encoded, err := encodeMTGOSession(s)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeMTGOSession(encoded)
	if err != nil {
		t.Fatal(err)
	}
	s.AuthKey[0] ^= 0xff
	if decoded.AuthKey[0] == s.AuthKey[0] {
		t.Fatal("decoded auth key aliases encoder input")
	}
}

func TestMTGOFormatWiring(t *testing.T) {
	s := makeTestSession()
	encoded, err := encodeSessionString(s, formatMTGO)
	if err != nil {
		t.Fatal(err)
	}
	if detectSessionFormat(encoded) != formatMTGO {
		t.Fatalf("detect: got %s", detectSessionFormat(encoded))
	}
	decoded, format, err := decodeSessionString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if format != formatMTGO || decoded.APIHash != s.APIHash || decoded.PhoneNumber != s.PhoneNumber {
		t.Fatalf("decoded=%+v format=%s", decoded, format)
	}
	if decoded.ServerAddress == "" || decoded.Port != 443 {
		t.Fatalf("defaults not filled: %+v", decoded)
	}
}

func TestMTGOConvertToPyrogram(t *testing.T) {
	s := makeTestSession()
	mtgoStr, err := encodeMTGOSession(s)
	if err != nil {
		t.Fatal(err)
	}
	pyroStr, err := convertSessionString(mtgoStr, formatPyrogram)
	if err != nil {
		t.Fatal(err)
	}
	pyro, err := decodePyrogramSession(pyroStr)
	if err != nil {
		t.Fatal(err)
	}
	if pyro.DCID != s.DCID || pyro.AppID != s.AppID || pyro.UserID != s.UserID || pyro.IsBot != s.IsBot {
		t.Fatalf("pyro=%+v", pyro)
	}
	assertAuthKeyEquals(t, s.AuthKey, pyro.AuthKey)
}

func TestMTGOInvalidSessions(t *testing.T) {
	// Single-byte varints for user_id/phone length and a 2-byte phone make
	// the payload length 281 (not a multiple of 3), so the padded-base64
	// case below is meaningful.
	s := &sessionStringData{
		DCID: 1, AuthKey: testKey(0x21), AppID: 1, UserID: 1,
		APIHash:     "0123456789abcdef0123456789abcdef",
		PhoneNumber: "+1",
	}
	valid, err := encodeMTGOSession(s)
	if err != nil {
		t.Fatal(err)
	}

	payload := valid[strings.IndexByte(valid, '.')+1:]
	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(data)%3 == 0 {
		t.Fatal("test payload length must not be a multiple of 3")
	}

	corrupt := func(mutate func([]byte) []byte) string {
		dup := append([]byte(nil), data...)
		return "MTGO1." + base64.RawURLEncoding.EncodeToString(mutate(dup))
	}
	padded := "MTGO1." + padBase64(payload)
	if padded == valid {
		t.Fatal("padBase64 did not add padding")
	}

	tests := []struct {
		name string
		str  string
	}{
		{"empty", ""},
		{"missing prefix", payload},
		{"missing version", "MTGO." + payload},
		{"non-numeric version", "MTGOx." + payload},
		{"unsupported version", "MTGO2." + payload},
		{"leading zero version", "MTGO01." + payload},
		{"empty payload", "MTGO1."},
		{"invalid base64", "MTGO1.!!!"},
		{"padded base64", padded},
		{"truncated", valid[:len(valid)-4]},
		{"trailing bytes", valid + "AA"},
		{"unknown flags", corrupt(func(d []byte) []byte { d[1] |= 1 << 7; return d })},
		{"zero user id", corrupt(func(d []byte) []byte { d[2] = 0; return d })},
		{"bad phone length", corrupt(func(d []byte) []byte { d[3] = 255; return d })},
		{"truncated auth key", corrupt(func(d []byte) []byte { return d[:len(d)-1] })},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := decodeMTGOSession(tt.str); err == nil {
				t.Fatalf("decoded invalid session %q", tt.str)
			}
		})
	}
}

func TestMTGOEncodeValidation(t *testing.T) {
	s := makeTestSession()
	tests := []struct {
		name   string
		mutate func(*sessionStringData)
	}{
		{"nil", func(s *sessionStringData) { *s = sessionStringData{} }},
		{"short auth key", func(s *sessionStringData) { s.AuthKey = s.AuthKey[:255] }},
		{"zero user id", func(s *sessionStringData) { s.UserID = 0 }},
		{"negative user id", func(s *sessionStringData) { s.UserID = -1 }},
		{"too large user id", func(s *sessionStringData) { s.UserID = 1 << 53 }},
		{"zero dc", func(s *sessionStringData) { s.DCID = 0 }},
		{"large dc", func(s *sessionStringData) { s.DCID = 256 }},
		{"zero api id", func(s *sessionStringData) { s.AppID = 0 }},
		{"empty api hash", func(s *sessionStringData) { s.APIHash = "" }},
		{"short api hash", func(s *sessionStringData) { s.APIHash = "abc" }},
		{"non-hex api hash", func(s *sessionStringData) { s.APIHash = strings.Repeat("g", 32) }},
		{"oversize phone", func(s *sessionStringData) { s.PhoneNumber = strings.Repeat("x", mtgoMaxPhone+1) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dup := *s
			dup.AuthKey = append([]byte(nil), s.AuthKey...)
			tt.mutate(&dup)
			if _, err := encodeMTGOSession(&dup); err == nil {
				t.Fatal("encoded invalid session")
			}
		})
	}
}

func testKey(b byte) []byte {
	key := make([]byte, 256)
	for i := range key {
		key[i] = b + byte(i)
	}
	return key
}
