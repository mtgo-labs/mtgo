package session

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"sync"
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/internal/crypto"
	"github.com/mtgo-labs/mtgo/tg"
)

// mockAuthServer plays the server's side of the DH handshake over an
// in-memory transport. It holds the private key matching the public key the
// client is told to trust, so it can read p_q_inner_data, and it builds every
// answer from the specification with its own code rather than with the
// package's helpers. That makes these tests a check of the handshake against
// the spec end to end, which no test did before.
type mockAuthServer struct {
	tb           testing.TB
	priv         *rsa.PrivateKey
	fingerprints []int64

	nonce       [16]byte
	serverNonce [16]byte
	p, q        *big.Int
	b           *big.Int
	g           int32
	prime       *big.Int
	serverTime  int32

	// Options.
	retries     int                         // dh_gen_retry answers before dh_gen_ok
	fail        bool                        // answer dh_gen_fail instead of dh_gen_ok
	mutateInner func(*tg.ServerDHInnerData) // tamper server_DH_inner_data
	wrongHash   bool                        // send a wrong new_nonce_hash1

	// What the server observed.
	clientMsgIDs []int64     // msg_id of every client frame, oldest first
	innerData    tg.TLObject // decoded p_q_inner_data
	newNonce     [32]byte
	clientInner  []*tg.ClientDHInnerData
	keys         [][]byte // auth key derived from each client_dh_inner_data
	replies      [][]byte
	tmpKey       []byte
	tmpIV        []byte
	clientErrors []error
}

var (
	testRSAPrivateOnce sync.Once
	testRSAKey         *rsa.PrivateKey
	testRSAKeyErr      error
)

// testRSAPrivateKey returns the handshake tests' shared key pair. Generating
// a 2048-bit key takes long enough that doing it per test dominates the run.
func testRSAPrivateKey(t testing.TB) *rsa.PrivateKey {
	t.Helper()
	testRSAPrivateOnce.Do(func() {
		testRSAKey, testRSAKeyErr = rsa.GenerateKey(rand.Reader, 2048)
	})
	if testRSAKeyErr != nil {
		t.Fatalf("generate test RSA key: %v", testRSAKeyErr)
	}
	return testRSAKey
}

func nextPrime(from int64) *big.Int {
	for n := big.NewInt(from); ; n.Add(n, big.NewInt(1)) {
		if n.ProbablyPrime(20) {
			return n
		}
	}
}

func newMockAuthServer(t testing.TB, configure func(*mockAuthServer)) *mockAuthServer {
	t.Helper()
	priv := testRSAPrivateKey(t)
	server := &mockAuthServer{
		priv:         priv,
		p:            nextPrime(40009),
		q:            nextPrime(40039),
		g:            3,
		prime:        crypto.GetDHPrime(),
		serverTime:   int32(time.Now().Unix()),
		fingerprints: []int64{crypto.ComputeFingerprint(&crypto.ServerKey{N: priv.N, E: big.NewInt(int64(priv.E))})},
	}
	if _, err := rand.Read(server.nonce[:]); err != nil {
		t.Fatal(err)
	}
	if _, err := rand.Read(server.serverNonce[:]); err != nil {
		t.Fatal(err)
	}
	serverB := make([]byte, 256)
	if _, err := rand.Read(serverB); err != nil {
		t.Fatal(err)
	}
	server.b = new(big.Int).SetBytes(serverB)
	if configure != nil {
		configure(server)
	}
	return server
}

// trust returns what a client needs to talk to this server: the key set that
// trusts the mock's public key, and the function that seals p_q_inner_data
// with it.
func (m *mockAuthServer) trust() (*crypto.RSAKeySet, func(data []byte, fingerprint int64) ([]byte, error)) {
	key := &crypto.ServerKey{N: m.priv.N, E: big.NewInt(int64(m.priv.E))}
	keySet := crypto.NewRSAKeySet()
	if err := keySet.VerifyAndAccept(crypto.ComputeFingerprint(key), key); err != nil {
		m.tb.Fatalf("trust the mock key: %v", err)
	}
	pub := &m.priv.PublicKey
	return keySet, func(data []byte, _ int64) ([]byte, error) { return rsaPadSeal(pub, data) }
}

// clientAuth returns an Auth that trusts the mock's key and seals
// p_q_inner_data with it.
func (m *mockAuthServer) clientAuth(dc int, testMode bool) *Auth {
	keySet, seal := m.trust()
	a := &Auth{DC: dc, TestMode: testMode}
	a.SetKeySet(keySet)
	a.rsaEncrypt = seal
	return a
}

// err records a protocol violation the client committed. Send cannot fail the
// test directly (the client would only see an opaque transport error), so the
// violations are collected and the test checks them.
func (m *mockAuthServer) errf(format string, args ...any) error {
	err := fmt.Errorf("mock server: "+format, args...)
	m.clientErrors = append(m.clientErrors, err)
	return err
}

func (m *mockAuthServer) checkViolations() error {
	if len(m.clientErrors) == 0 {
		return nil
	}
	return errors.Join(m.clientErrors...)
}

func (m *mockAuthServer) pq() *big.Int {
	return new(big.Int).Mul(m.p, m.q)
}

// Send implements authTransport: it reads one client frame and queues the
// server's answer.
func (m *mockAuthServer) Send(data []byte) error {
	if len(data) < 20 || !bytes.Equal(data[:8], make([]byte, 8)) {
		return m.errf("not an unencrypted frame (%d bytes)", len(data))
	}
	n := int(binary.LittleEndian.Uint32(data[16:20]))
	if n > len(data)-20 {
		return m.errf("declared length %d exceeds %d-byte frame", n, len(data))
	}
	m.clientMsgIDs = append(m.clientMsgIDs, int64(binary.LittleEndian.Uint64(data[8:16])))
	obj, err := decodeHandshakeRequest(data[20 : 20+n])
	if err != nil {
		return m.errf("decode client frame: %v", err)
	}
	switch v := obj.(type) {
	case *tg.ReqPQMultiRequest:
		// The client picks the nonce; the server echoes it from here on.
		m.nonce = v.Nonce
		m.reply(&tg.ResPQ{
			Nonce:                       m.nonce,
			ServerNonce:                 m.serverNonce,
			PQ:                          string(m.pq().Bytes()),
			ServerPublicKeyFingerprints: m.fingerprints,
		})
	case *tg.ReqDHParamsRequest:
		return m.onReqDHParams(v)
	case *tg.SetClientDHParamsRequest:
		return m.onSetClientDHParams(v)
	default:
		return m.errf("unexpected %T", obj)
	}
	return nil
}

// The temp-key handshake takes the wider session Transport; these keep the
// mock usable there as well.

func (m *mockAuthServer) Close() error                     { return nil }
func (m *mockAuthServer) IsConnected() bool                { return true }
func (m *mockAuthServer) SetWriteDeadline(time.Time) error { return nil }
func (m *mockAuthServer) SetReadDeadline(time.Time) error  { return nil }

func (m *mockAuthServer) Recv() ([]byte, error) {
	if len(m.replies) == 0 {
		return nil, errors.New("mock server: nothing to send")
	}
	reply := m.replies[0]
	m.replies = m.replies[1:]
	return reply, nil
}

// reply frames a server message the way the client's recvUnencrypted reads it:
// auth_key_id (zero), msg_id, length, payload.
func (m *mockAuthServer) reply(obj tg.TLObject) {
	var payload bytes.Buffer
	if err := obj.Encode(&payload); err != nil {
		m.tb.Fatalf("encode %T: %v", obj, err)
	}
	frame := make([]byte, 20, 20+payload.Len())
	binary.LittleEndian.PutUint64(frame[8:16], uint64(makeServerMsgID()))
	binary.LittleEndian.PutUint32(frame[16:20], uint32(payload.Len()))
	m.replies = append(m.replies, append(frame, payload.Bytes()...))
}

func (m *mockAuthServer) onReqDHParams(v *tg.ReqDHParamsRequest) error {
	if v.Nonce != m.nonce || v.ServerNonce != m.serverNonce {
		return m.errf("req_DH_params nonces do not match the handshake")
	}
	if v.P != string(m.p.Bytes()) || v.Q != string(m.q.Bytes()) {
		return m.errf("req_DH_params p,q = %x,%x, want %x,%x", v.P, v.Q, m.p.Bytes(), m.q.Bytes())
	}
	inner, err := rsaPadOpen(m.priv, []byte(v.EncryptedData))
	if err != nil {
		return m.errf("open p_q_inner_data: %v", err)
	}
	m.innerData = inner
	switch d := inner.(type) {
	case *tg.PQInnerDataDC:
		m.newNonce = d.NewNonce
	case *tg.PQInnerDataTempDC:
		m.newNonce = d.NewNonce
	default:
		return m.errf("p_q_inner_data is %T, want a data_dc variant", inner)
	}
	if err := m.checkPQInner(inner); err != nil {
		return err
	}

	// tmp_aes_key := SHA1(new_nonce + server_nonce) + SHA1(server_nonce + new_nonce)[0..12)
	// tmp_aes_iv := SHA1(server_nonce + new_nonce)[12..20) + SHA1(new_nonce + new_nonce) + new_nonce[0..4)
	newNonce, serverNonce := m.newNonce[:], m.serverNonce[:]
	h1 := sha1.Sum(append(append([]byte{}, newNonce...), serverNonce...))
	h2 := sha1.Sum(append(append([]byte{}, serverNonce...), newNonce...))
	h3 := sha1.Sum(append(append([]byte{}, newNonce...), newNonce...))
	m.tmpKey = append(append([]byte{}, h1[:]...), h2[:12]...)
	m.tmpIV = append(append(append([]byte{}, h2[12:20]...), h3[:]...), newNonce[:4]...)

	gA := new(big.Int).Exp(big.NewInt(int64(m.g)), m.b, m.prime)
	dhInner := &tg.ServerDHInnerData{
		Nonce:       m.nonce,
		ServerNonce: m.serverNonce,
		G:           m.g,
		DHPrime:     string(m.prime.Bytes()),
		GA:          string(gA.Bytes()),
		ServerTime:  m.serverTime,
	}
	if m.mutateInner != nil {
		m.mutateInner(dhInner)
	}
	encrypted, err := crypto.IGEEncrypt(answerWithHash(encode(dhInner)), m.tmpKey, m.tmpIV)
	if err != nil {
		return m.errf("encrypt server_DH_inner_data: %v", err)
	}
	defer crypto.ReleaseAESBuf(encrypted)
	m.reply(&tg.ServerDHParamsOk{
		Nonce:           m.nonce,
		ServerNonce:     m.serverNonce,
		EncryptedAnswer: string(encrypted),
	})
	return nil
}

// checkPQInner verifies the RSA-sealed p_q_inner_data against the handshake:
// pq must be the product offered in resPQ, p and q its factors, and the
// nonces those of this handshake.
func (m *mockAuthServer) checkPQInner(inner tg.TLObject) error {
	var pq, p, q string
	var nonce, serverNonce [16]byte
	switch d := inner.(type) {
	case *tg.PQInnerDataDC:
		pq, p, q, nonce, serverNonce = d.PQ, d.P, d.Q, d.Nonce, d.ServerNonce
	case *tg.PQInnerDataTempDC:
		pq, p, q, nonce, serverNonce = d.PQ, d.P, d.Q, d.Nonce, d.ServerNonce
	default:
		return m.errf("p_q_inner_data is %T, want a data_dc variant", inner)
	}
	if pq != string(m.pq().Bytes()) || p != string(m.p.Bytes()) || q != string(m.q.Bytes()) {
		return m.errf("p_q_inner_data pq,p,q = %x,%x,%x, want %x,%x,%x",
			pq, p, q, m.pq().Bytes(), m.p.Bytes(), m.q.Bytes())
	}
	if nonce != m.nonce || serverNonce != m.serverNonce {
		return m.errf("p_q_inner_data nonces do not match the handshake")
	}
	return nil
}

func (m *mockAuthServer) onSetClientDHParams(v *tg.SetClientDHParamsRequest) error {
	if v.Nonce != m.nonce || v.ServerNonce != m.serverNonce {
		return m.errf("set_client_DH_params nonces do not match the handshake")
	}
	plain, err := crypto.IGEDecrypt([]byte(v.EncryptedData), m.tmpKey, m.tmpIV)
	if err != nil {
		return m.errf("decrypt client_dh_inner_data: %v", err)
	}
	defer crypto.ReleaseAESBuf(plain)
	innerBytes, err := openDataWithHash(plain)
	if err != nil {
		return m.errf("open client_dh_inner_data: %v", err)
	}
	inner, err := decodeClientDHInner(innerBytes)
	if err != nil {
		return m.errf("decode client_dh_inner_data: %v", err)
	}
	// A retry must quote the aux_hash of the key the server just declined.
	wantRetry := int64(0)
	if n := len(m.keys); n > 0 {
		wantRetry = authKeyAuxHash(m.keys[n-1])
	}
	if inner.RetryID != wantRetry {
		return m.errf("retry_id = %d, want %d", inner.RetryID, wantRetry)
	}
	gB := new(big.Int).SetBytes([]byte(inner.GB))
	key := new(big.Int).Exp(gB, m.b, m.prime).FillBytes(make([]byte, 256))
	m.clientInner = append(m.clientInner, inner)
	m.keys = append(m.keys, key)

	switch {
	case m.fail:
		m.reply(&tg.DHGenFail{Nonce: m.nonce, ServerNonce: m.serverNonce, NewNonceHash3: nonceHash(m.newNonce, key, 3)})
	case len(m.keys) <= m.retries:
		m.reply(&tg.DHGenRetry{Nonce: m.nonce, ServerNonce: m.serverNonce, NewNonceHash2: nonceHash(m.newNonce, key, 2)})
	default:
		hash := nonceHash(m.newNonce, key, 1)
		if m.wrongHash {
			hash[0] ^= 0xFF
		}
		m.reply(&tg.DHGenOk{Nonce: m.nonce, ServerNonce: m.serverNonce, NewNonceHash1: hash})
	}
	return nil
}

// The handshake's service constructors are not in the generated Registry
// (the session hand-parses them too), so the mock decodes by constructor id.
func decodeHandshakeRequest(payload []byte) (tg.TLObject, error) {
	r := tg.NewReader(payload)
	defer tg.ReleaseReader(r)
	id, err := r.ReadUint32()
	if err != nil {
		return nil, err
	}
	switch id {
	case tg.ReqPQMultiTypeID:
		nonce, err := r.ReadInt128()
		if err != nil {
			return nil, err
		}
		return &tg.ReqPQMultiRequest{Nonce: nonce}, nil
	case tg.ReqDHParamsTypeID:
		var req tg.ReqDHParamsRequest
		if req.Nonce, err = r.ReadInt128(); err != nil {
			return nil, err
		}
		if req.ServerNonce, err = r.ReadInt128(); err != nil {
			return nil, err
		}
		if req.P, err = r.ReadString(); err != nil {
			return nil, err
		}
		if req.Q, err = r.ReadString(); err != nil {
			return nil, err
		}
		if req.PublicKeyFingerprint, err = r.ReadInt64(); err != nil {
			return nil, err
		}
		if req.EncryptedData, err = r.ReadString(); err != nil {
			return nil, err
		}
		return &req, nil
	case tg.SetClientDHParamsTypeID:
		nonce, err := r.ReadInt128()
		if err != nil {
			return nil, err
		}
		serverNonce, err := r.ReadInt128()
		if err != nil {
			return nil, err
		}
		encrypted, err := r.ReadString()
		if err != nil {
			return nil, err
		}
		return &tg.SetClientDHParamsRequest{Nonce: nonce, ServerNonce: serverNonce, EncryptedData: encrypted}, nil
	}
	return nil, fmt.Errorf("unknown constructor %#08x", id)
}

func decodePQInner(withPadding []byte) (obj tg.TLObject, err error) {
	r := tg.NewReader(withPadding)
	defer tg.ReleaseReader(r)
	id, err := r.ReadUint32()
	if err != nil {
		return nil, err
	}
	switch id {
	case tg.PQInnerDataDCTypeID:
		return tg.DecodePQInnerDataDC(r)
	case tg.PQInnerDataTempDCTypeID:
		return tg.DecodePQInnerDataTempDC(r)
	}
	return nil, fmt.Errorf("unknown constructor %#08x", id)
}

func decodeClientDHInner(data []byte) (*tg.ClientDHInnerData, error) {
	r := tg.NewReader(data)
	defer tg.ReleaseReader(r)
	id, err := r.ReadUint32()
	if err != nil {
		return nil, err
	}
	if id != tg.ClientDHInnerDataTypeID {
		return nil, fmt.Errorf("constructor %#08x, want client_dh_inner_data", id)
	}
	return tg.DecodeClientDHInnerData(r)
}

func encode(obj tg.TLObject) []byte {
	var buf bytes.Buffer
	if err := obj.Encode(&buf); err != nil {
		panic("encode: " + err.Error())
	}
	return buf.Bytes()
}

// answerWithHash is the spec's answer_with_hash: SHA1(data) + data, padded to
// a multiple of 16 bytes.
func answerWithHash(data []byte) []byte {
	h := sha1.Sum(data)
	answer := append(h[:], data...)
	return append(answer, make([]byte, (16-len(answer)%16)%16)...)
}

// openDataWithHash reverses answerWithHash.
func openDataWithHash(dataWithHash []byte) ([]byte, error) {
	if len(dataWithHash) < 20 {
		return nil, errors.New("data_with_hash shorter than a SHA1")
	}
	hash := dataWithHash[:sha1.Size]
	for padding := 0; padding < 16; padding++ {
		end := len(dataWithHash) - padding
		if end < sha1.Size {
			break
		}
		if data := dataWithHash[sha1.Size:end]; bytes.Equal(sha1Sum(data), hash) {
			return data, nil
		}
	}
	return nil, errors.New("no data length matches the SHA1 prefix")
}

func sha1Sum(data ...[]byte) []byte {
	h := sha1.New()
	for _, d := range data {
		h.Write(d)
	}
	return h.Sum(nil)
}

// authKeyAuxHash is the low 64 bits of SHA1(auth_key) in little-endian order.
func authKeyAuxHash(authKey []byte) int64 {
	return int64(binary.LittleEndian.Uint64(sha1Sum(authKey)[:8]))
}

// nonceHash is new_nonce_hash_N for N in 1..3:
// SHA1(new_nonce + N + auth_key_aux_hash)[4..20).
func nonceHash(newNonce [32]byte, authKey []byte, number byte) [16]byte {
	buf := append(append([]byte{}, newNonce[:]...), number)
	buf = append(buf, sha1Sum(authKey)[:8]...)
	var out [16]byte
	copy(out[:], sha1Sum(buf)[4:20])
	return out
}

// rsaPadSeal is RSA_PAD from the spec, the client's side of step 6. The
// padded integer must be below the modulus for the RSA operation to be
// invertible, so the random key is redrawn until it is.
func rsaPadSeal(pub *rsa.PublicKey, data []byte) ([]byte, error) {
	if len(data) > 144 {
		return nil, errors.New("rsa pad: data exceeds 144 bytes")
	}
	withPadding := make([]byte, 192)
	copy(withPadding, data)
	if _, err := rand.Read(withPadding[len(data):]); err != nil {
		return nil, err
	}
	for {
		padded, err := rsaPadOnce(pub, withPadding)
		if err != nil {
			return nil, err
		}
		if new(big.Int).SetBytes(padded).Cmp(pub.N) < 0 {
			return new(big.Int).Exp(new(big.Int).SetBytes(padded), big.NewInt(int64(pub.E)), pub.N).
				FillBytes(make([]byte, 256)), nil
		}
	}
}

// rsaPadOnce is one RSA_PAD attempt with a fresh 32-byte key.
func rsaPadOnce(pub *rsa.PublicKey, withPadding []byte) ([]byte, error) {
	tempKey := make([]byte, 32)
	if _, err := rand.Read(tempKey); err != nil {
		return nil, err
	}
	dataWithHash := make([]byte, 0, 224)
	for i := len(withPadding) - 1; i >= 0; i-- {
		dataWithHash = append(dataWithHash, withPadding[i])
	}
	h := sha256.New()
	h.Write(tempKey)
	h.Write(withPadding)
	dataWithHash = h.Sum(dataWithHash)

	encrypted, err := crypto.IGEEncrypt(dataWithHash, tempKey, make([]byte, 32))
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(encrypted)
	padded := make([]byte, 0, 256)
	for i := range tempKey {
		padded = append(padded, tempKey[i]^digest[i])
	}
	padded = append(padded, encrypted...)
	crypto.ReleaseAESBuf(encrypted)
	return padded, nil
}

// rsaPadOpen is the server's side of step 6.
func rsaPadOpen(priv *rsa.PrivateKey, data []byte) (tg.TLObject, error) {
	if len(data) != 256 {
		return nil, fmt.Errorf("%d bytes, want 256", len(data))
	}
	m := new(big.Int).Exp(new(big.Int).SetBytes(data), priv.D, priv.N)
	padded := m.FillBytes(make([]byte, 256))
	tempKeyXor, encrypted := padded[:32], padded[32:]
	digest := sha256.Sum256(encrypted)
	tempKey := make([]byte, 32)
	for i := range tempKey {
		tempKey[i] = tempKeyXor[i] ^ digest[i]
	}
	withHash, err := crypto.IGEDecrypt(encrypted, tempKey, make([]byte, 32))
	if err != nil {
		return nil, err
	}
	defer crypto.ReleaseAESBuf(withHash)
	reversed, hash := withHash[:192], withHash[192:224]
	withPadding := make([]byte, 192)
	for i := range withPadding {
		withPadding[i] = reversed[191-i]
	}
	h := sha256.New()
	h.Write(tempKey)
	h.Write(withPadding)
	if !bytes.Equal(h.Sum(nil), hash) {
		return nil, errors.New("SHA256 of data_with_padding does not match")
	}
	return decodePQInner(withPadding)
}

func TestAuthCreateCompletesHandshake(t *testing.T) {
	server := newMockAuthServer(t, nil)

	result, err := server.clientAuth(2, false).Create(server)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := server.checkViolations(); err != nil {
		t.Fatalf("the client broke the protocol: %v", err)
	}

	inner, ok := server.innerData.(*tg.PQInnerDataDC)
	if !ok {
		t.Fatalf("client sent %T, want *tg.PQInnerDataDC", server.innerData)
	}
	if inner.DC != 2 {
		t.Errorf("p_q_inner_data.dc = %d, want 2", inner.DC)
	}
	if inner.PQ != string(server.pq().Bytes()) {
		t.Errorf("p_q_inner_data.pq = %x, want %x", inner.PQ, server.pq().Bytes())
	}

	// Both sides derived the same key from the client's g_b.
	if len(result.AuthKey) != 256 {
		t.Fatalf("auth_key is %d bytes, want 256", len(result.AuthKey))
	}
	if !bytes.Equal(result.AuthKey, server.keys[0]) {
		t.Fatal("auth_key differs from the key the server derived")
	}
	// The initial salt is new_nonce[0:8] XOR server_nonce[0:8].
	var wantSalt [8]byte
	for i := range wantSalt {
		wantSalt[i] = server.newNonce[i] ^ server.serverNonce[i]
	}
	if result.ServerSalt != int64(binary.LittleEndian.Uint64(wantSalt[:])) {
		t.Errorf("server salt = %#x, want %#x", result.ServerSalt, binary.LittleEndian.Uint64(wantSalt[:]))
	}
	if result.ServerTime != server.serverTime {
		t.Errorf("server time = %d, want %d", result.ServerTime, server.serverTime)
	}
	if len(server.clientInner) != 1 || server.clientInner[0].RetryID != 0 {
		t.Errorf("client sent %d client_dh_inner_data messages; first retry_id = %d, want one with retry_id 0",
			len(server.clientInner), server.clientInner[0].RetryID)
	}
}

func TestAuthCreateTempRequestsTemporaryKey(t *testing.T) {
	server := newMockAuthServer(t, nil)

	result, err := server.clientAuth(2, true).CreateTemp(server, 3600)
	if err != nil {
		t.Fatalf("CreateTemp: %v", err)
	}
	if err := server.checkViolations(); err != nil {
		t.Fatalf("the client broke the protocol: %v", err)
	}

	inner, ok := server.innerData.(*tg.PQInnerDataTempDC)
	if !ok {
		t.Fatalf("client sent %T, want *tg.PQInnerDataTempDC", server.innerData)
	}
	if inner.ExpiresIn != 3600 {
		t.Errorf("expires_in = %d, want 3600", inner.ExpiresIn)
	}
	// Test mode addresses the DC as dc + 10000.
	if inner.DC != 10002 {
		t.Errorf("p_q_inner_data.dc = %d, want 10002 for DC 2 in test mode", inner.DC)
	}
	if !bytes.Equal(result.AuthKey, server.keys[0]) {
		t.Fatal("auth_key differs from the key the server derived")
	}
}

func TestAuthCreateRecoversFromDHGenRetry(t *testing.T) {
	server := newMockAuthServer(t, func(m *mockAuthServer) { m.retries = 1 })

	result, err := server.clientAuth(2, false).Create(server)
	if err != nil {
		t.Fatalf("Create after one dh_gen_retry: %v", err)
	}
	if err := server.checkViolations(); err != nil {
		t.Fatalf("the client broke the protocol: %v", err)
	}

	if len(server.clientInner) != 2 {
		t.Fatalf("client sent %d client_dh_inner_data messages, want 2", len(server.clientInner))
	}
	// The retry quotes the aux_hash of the declined key and brings a new g_b.
	if want := authKeyAuxHash(server.keys[0]); server.clientInner[1].RetryID != want {
		t.Errorf("retry_id = %d, want %d (aux_hash of the declined key)", server.clientInner[1].RetryID, want)
	}
	if server.clientInner[0].GB == server.clientInner[1].GB {
		t.Error("the retry reused the declined g_b")
	}
	if !bytes.Equal(result.AuthKey, server.keys[1]) {
		t.Fatal("auth_key is not the key agreed on retry")
	}
}

func TestAuthCreateRejectsUntrustedServerKey(t *testing.T) {
	server := newMockAuthServer(t, func(m *mockAuthServer) { m.fingerprints = []int64{12345} })

	_, err := server.clientAuth(2, false).Create(server)
	var keyErr *KeyVerificationError
	if !errors.As(err, &keyErr) || !errors.Is(err, ErrKeyVerificationFailed) {
		t.Fatalf("Create with an untrusted fingerprint: err = %v, want a KeyVerificationError", err)
	}
	if keyErr.Reason != "fingerprint_mismatch" {
		t.Errorf("reason = %q, want fingerprint_mismatch", keyErr.Reason)
	}
	if server.innerData != nil {
		t.Error("the client sent p_q_inner_data to a key it does not trust")
	}
}

func TestAuthCreateRejectsTamperedServerDHParams(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*tg.ServerDHInnerData)
		want   error // nil: any error
	}{
		{"non-canonical prime", func(d *tg.ServerDHInnerData) {
			other := new(big.Int).Add(crypto.GetDHPrime(), big.NewInt(2))
			d.DHPrime = string(other.Bytes())
		}, ErrDHPrimeInvalid},
		{"short prime", func(d *tg.ServerDHInnerData) { d.DHPrime = string(crypto.GetDHPrime().Bytes()[1:]) }, nil},
		{"generator out of range", func(d *tg.ServerDHInnerData) { d.G = 9 }, nil},
		{"g_a equals 1", func(d *tg.ServerDHInnerData) { d.GA = string([]byte{1}) }, ErrGAOutOfRange},
		{"g_a below the range floor", func(d *tg.ServerDHInnerData) {
			d.GA = string(new(big.Int).Lsh(big.NewInt(1), 1024).Bytes())
		}, ErrGAOutOfRange},
		{"inner nonce mismatch", func(d *tg.ServerDHInnerData) { d.Nonce[0] ^= 1 }, ErrDHNonceMismatch},
		{"inner server_nonce mismatch", func(d *tg.ServerDHInnerData) { d.ServerNonce[0] ^= 1 }, ErrServerNonceMismatch},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := newMockAuthServer(t, func(m *mockAuthServer) { m.mutateInner = tc.mutate })

			result, err := server.clientAuth(2, false).Create(server)
			if err == nil {
				t.Fatalf("Create accepted %s", tc.name)
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Errorf("Create on %s: err = %v, want %v", tc.name, err, tc.want)
			}
			if result != nil {
				t.Error("Create returned a key it had rejected")
			}
			// No key material is sent on once the parameters are rejected.
			if len(server.keys) != 0 {
				t.Error("the client sent set_client_DH_params for rejected parameters")
			}
		})
	}
}

func TestAuthCreateRejectsBadFinalAnswer(t *testing.T) {
	t.Run("wrong new_nonce_hash1", func(t *testing.T) {
		server := newMockAuthServer(t, func(m *mockAuthServer) { m.wrongHash = true })
		result, err := server.clientAuth(2, false).Create(server)
		if !errors.Is(err, ErrNewNonceHashMismatch) {
			t.Fatalf("Create: err = %v, want ErrNewNonceHashMismatch", err)
		}
		if result != nil {
			t.Error("Create returned a key whose hash the server could not prove")
		}
	})
	t.Run("dh_gen_fail", func(t *testing.T) {
		server := newMockAuthServer(t, func(m *mockAuthServer) { m.fail = true })
		result, err := server.clientAuth(2, false).Create(server)
		if !errors.Is(err, ErrDHGenFail) {
			t.Fatalf("Create: err = %v, want ErrDHGenFail", err)
		}
		if result != nil {
			t.Error("Create returned a key after dh_gen_fail")
		}
	})
	t.Run("endless dh_gen_retry", func(t *testing.T) {
		server := newMockAuthServer(t, func(m *mockAuthServer) { m.retries = 1 << 30 })
		if _, err := server.clientAuth(2, false).Create(server); !errors.Is(err, ErrDHGenRetry) {
			t.Fatalf("Create: err = %v, want ErrDHGenRetry after the retry budget", err)
		}
		// maxRetries in createKey.
		if len(server.clientInner) != 5 {
			t.Errorf("client sent %d client_dh_inner_data messages, want the 5 allowed", len(server.clientInner))
		}
	})
}

func TestAuthCreateRejectsMalformedFrames(t *testing.T) {
	cases := []struct {
		name  string
		frame func() []byte
	}{
		{"non-zero auth_key_id", func() []byte {
			frame := make([]byte, 20)
			frame[0] = 1
			return frame
		}},
		{"shorter than the header", func() []byte { return make([]byte, 19) }},
		{"declared length beyond the frame", func() []byte {
			frame := make([]byte, 20)
			binary.LittleEndian.PutUint32(frame[16:20], 21)
			return frame
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			conn := &scriptedAuthTransport{replies: [][]byte{tc.frame()}}
			_, err := (&Auth{DC: 2}).Create(conn)
			if err == nil {
				t.Fatalf("Create accepted a frame that is %s", tc.name)
			}
		})
	}
}

// scriptedAuthTransport returns canned frames in order.
type scriptedAuthTransport struct {
	replies [][]byte
}

func (s *scriptedAuthTransport) Send([]byte) error { return nil }

func (s *scriptedAuthTransport) Recv() ([]byte, error) {
	if len(s.replies) == 0 {
		return nil, errors.New("scripted transport: nothing left")
	}
	reply := s.replies[0]
	s.replies = s.replies[1:]
	return reply, nil
}
