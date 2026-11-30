package session

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mtgo-labs/mtgo/internal/crypto"
	"github.com/mtgo-labs/mtgo/internal/transport"
	"github.com/mtgo-labs/mtgo/tg"
)

const testUpdateObjectTypeID = 0x1badb002

type testUpdateObject struct {
	Value int32
}

func (v *testUpdateObject) ConstructorID() uint32 { return testUpdateObjectTypeID }

func (v *testUpdateObject) Encode(b *bytes.Buffer) error {
	tg.WriteInt(b, testUpdateObjectTypeID)
	tg.WriteInt(b, uint32(v.Value))
	return nil
}

type testStorage struct {
	dcID    int
	authKey []byte
	apiID   int32
}

type blockingAuthStorage struct {
	*testStorage
	entered chan struct{}
	release chan struct{}
}

func (s *blockingAuthStorage) SetAuthKey(v []byte) error {
	if len(v) != 0 {
		close(s.entered)
		<-s.release
	}
	return s.testStorage.SetAuthKey(v)
}

func newTestStorage() *testStorage {
	return &testStorage{}
}

func (t *testStorage) DCID() (int, error)                   { return t.dcID, nil }
func (t *testStorage) SetDCID(v int) error                  { t.dcID = v; return nil }
func (t *testStorage) APIID() (int32, error)                { return t.apiID, nil }
func (t *testStorage) SetAPIID(v int32) error               { t.apiID = v; return nil }
func (t *testStorage) APIHash() (string, error)             { return "", nil }
func (t *testStorage) SetAPIHash(string) error              { return nil }
func (t *testStorage) TestMode() (bool, error)              { return false, nil }
func (t *testStorage) SetTestMode(bool) error               { return nil }
func (t *testStorage) AuthKey() ([]byte, error)             { return t.authKey, nil }
func (t *testStorage) SetAuthKey(v []byte) error            { t.authKey = v; return nil }
func (t *testStorage) UserID() (int64, error)               { return 0, nil }
func (t *testStorage) SetUserID(int64) error                { return nil }
func (t *testStorage) IsBot() (bool, error)                 { return false, nil }
func (t *testStorage) SetIsBot(bool) error                  { return nil }
func (t *testStorage) FirstName() (string, error)           { return "", nil }
func (t *testStorage) SetFirstName(string) error            { return nil }
func (t *testStorage) LastName() (string, error)            { return "", nil }
func (t *testStorage) SetLastName(string) error             { return nil }
func (t *testStorage) Username() (string, error)            { return "", nil }
func (t *testStorage) SetUsername(string) error             { return nil }
func (t *testStorage) Date() (int, error)                   { return 0, nil }
func (t *testStorage) SetDate(int) error                    { return nil }
func (t *testStorage) ServerAddress() (string, error)       { return "", nil }
func (t *testStorage) SetServerAddress(string) error        { return nil }
func (t *testStorage) Port() (int, error)                   { return 443, nil }
func (t *testStorage) SetPort(int) error                    { return nil }
func (t *testStorage) State() ([]byte, error)               { return nil, nil }
func (t *testStorage) SetState([]byte) error                { return nil }
func (t *testStorage) ExportSessionString() (string, error) { return "", nil }
func (t *testStorage) Close() error                         { return nil }
func (t *testStorage) SessionID() (string, error)           { return "test", nil }
func (t *testStorage) SetSessionID(string) error            { return nil }

func init() {
	tg.Registry[tg.PingTypeID] = func(r *tg.Reader) (tg.TLObject, error) {
		v := &tg.PingRequest{}
		pingID, err := r.ReadInt64()
		if err != nil {
			return nil, err
		}
		v.PingID = pingID
		return v, nil
	}
	tg.Registry[testUpdateObjectTypeID] = func(r *tg.Reader) (tg.TLObject, error) {
		value, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		return &testUpdateObject{Value: value}, nil
	}
}

func TestNewSession(t *testing.T) {
	dc := DataCenter{ID: 2, TestMode: false}
	st := newTestStorage()
	s, err := NewSession(dc, st, "TestDevice", "1.0", "en", "en")
	if err != nil {
		t.Fatalf("NewSession() error: %v", err)
	}
	if s.DC().ID != 2 {
		t.Errorf("DC().ID = %d, want 2", s.DC().ID)
	}
	if s.SessionID() == 0 {
		t.Error("SessionID() is zero, want non-zero")
	}
	if s.IsConnected() {
		t.Error("IsConnected() = true, want false")
	}
	if s.AuthKey() != nil {
		t.Errorf("AuthKey() = %v, want nil (empty storage)", s.AuthKey())
	}
}

func TestComputeAuthKeyID(t *testing.T) {
	authKey := make([]byte, 256)
	for i := range authKey {
		authKey[i] = byte(i)
	}

	got := computeAuthKeyID(authKey)
	want := []byte{50, 209, 88, 110, 164, 87, 223, 200}
	if !bytes.Equal(got, want) {
		t.Fatalf("computeAuthKeyID() = %v, want %v", got, want)
	}
}

func TestSessionResultChannel(t *testing.T) {
	dc := DataCenter{ID: 1}
	st := newTestStorage()
	s, err := NewSession(dc, st, "Dev", "1.0", "en", "en")
	if err != nil {
		t.Fatalf("NewSession() error: %v", err)
	}

	msgID := int64(100)
	handle, err := s.pending.Register(msgID, false)
	if err != nil {
		t.Fatalf("Register() error: %v", err)
	}

	s.pending.Resolve(msgID, tg.TLBool(true))

	<-handle.Done()
	obj, _, err := handle.Result()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b, ok := obj.(tg.TLBool)
	if !ok || !bool(b) {
		t.Errorf("received data = %T %[1]v, want tg.TLBool(true)", obj)
	}

	if s.pending.Has(msgID) {
		t.Error("result still exists after resolve")
	}
}

func TestSessionAckTracking(t *testing.T) {
	dc := DataCenter{ID: 1}
	st := newTestStorage()
	s, err := NewSession(dc, st, "Dev", "1.0", "en", "en")
	if err != nil {
		t.Fatalf("NewSession() error: %v", err)
	}

	// Initialize ackCh so addAck can send to it.
	s.ackCh = make(chan int64, 1024)

	s.addAck(10)
	s.addAck(20)
	s.addAck(30)

	// Read acks back from the channel.
	var acks []int64
	for i := 0; i < 3; i++ {
		select {
		case id := <-s.ackCh:
			acks = append(acks, id)
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for ack %d", i)
		}
	}
	if len(acks) != 3 {
		t.Fatalf("got %d acks, want 3", len(acks))
	}
	if acks[0] != 10 || acks[1] != 20 || acks[2] != 30 {
		t.Errorf("acks = %v, want [10 20 30]", acks)
	}

	// Channel should be empty now.
	select {
	case <-s.ackCh:
		t.Error("unexpected extra ack in channel")
	default:
	}
}

func TestRequiresAck(t *testing.T) {
	if requiresAck(0) || requiresAck(2) {
		t.Fatal("even sequence numbers should not require acknowledgements")
	}
	if !requiresAck(1) || !requiresAck(3) {
		t.Fatal("odd sequence numbers should require acknowledgements")
	}
}

func TestRawContainerAcknowledgesOnlyContentMessages(t *testing.T) {
	s := newSessionWithAuthKey(t)
	s.ackCh = make(chan int64, 2)

	contentID := makeServerMsgID()
	serviceID := makeServerMsgID()
	body := encodeTLObject(t, &tg.MsgsAck{})
	var container bytes.Buffer
	tg.WriteInt(&container, 2)
	writeRawMTProtoMessage(&container, contentID, 1, body)
	writeRawMTProtoMessage(&container, serviceID, 2, body)

	s.handleRawContainer(container.Bytes())

	select {
	case got := <-s.ackCh:
		if got != contentID {
			t.Fatalf("ack msg_id = %d, want %d", got, contentID)
		}
	default:
		t.Fatal("content-related child was not acknowledged")
	}
	select {
	case got := <-s.ackCh:
		t.Fatalf("unexpected acknowledgement for msg_id=%d", got)
	default:
	}
}

func TestSessionRawMsgsAckCleansTrackedContainer(t *testing.T) {
	s := newSessionWithAuthKey(t)
	s.TrackContainer(1001, []int64{2001, 2002})

	var body bytes.Buffer
	tg.WriteVectorLong(&body, []int64{1001})
	s.handleRawMsgsAck(body.Bytes())

	if got := s.containerTracker.NackContainer(1001); len(got) != 0 {
		t.Fatalf("NackContainer() after raw ACK = %v, want empty", got)
	}
}

func TestSessionRawMsgResendReqNacksTrackedContainer(t *testing.T) {
	s := newSessionWithAuthKey(t)
	s.ackCh = make(chan int64, 1024)
	s.TrackContainer(1001, []int64{2001, 2002})

	var body bytes.Buffer
	tg.WriteVectorLong(&body, []int64{1001})
	s.handleRawMsgResendReq(5000, body.Bytes())

	// The tracked container must be cleaned up (NACKed).
	if got := s.containerTracker.AckContainer(1001); len(got) != 0 {
		t.Fatalf("AckContainer() after raw resend req = %v, want empty", got)
	}
	// Per the MTProto spec, an un-resendable msg_resend_req must NOT be acked
	// (the server does not ack its own outbound msg_ids); the client replies
	// with msgs_state_info instead. So ackCh must be empty.
	select {
	case got := <-s.ackCh:
		t.Fatalf("ackCh got %d, want no ack for un-resendable msg_resend_req", got)
	default:
	}
}

func TestSessionRawMsgResendReqDoesNotAckUnknown(t *testing.T) {
	s := newSessionWithAuthKey(t)
	s.ackCh = make(chan int64, 1024)

	var body bytes.Buffer
	// 9999 is neither tracked nor a known pending msg_id.
	tg.WriteVectorLong(&body, []int64{9999})
	s.handleRawMsgResendReq(5001, body.Bytes())

	select {
	case got := <-s.ackCh:
		t.Fatalf("ackCh got %d for unknown msg_id; expected no ack", got)
	default:
	}
}

type mockTransport struct {
	sendCh    chan []byte
	recvCh    chan []byte
	done      chan struct{}
	closeOnce sync.Once
}

type httpWaitMockTransport struct {
	*mockTransport
	waitFrame chan []byte
}

func (m *httpWaitMockTransport) HTTPWaitParams() (maxDelay, waitAfter, maxWait int32, enabled bool) {
	return 10, 20, 30_000, true
}

func (m *httpWaitMockTransport) StartHTTPWait(frame func(context.Context) ([]byte, error)) {
	encrypted, err := frame(context.Background())
	if err != nil {
		return
	}
	m.waitFrame <- encrypted
}

func newMockTransport() *mockTransport {
	return &mockTransport{
		sendCh: make(chan []byte, 100),
		recvCh: make(chan []byte, 100),
		done:   make(chan struct{}),
	}
}

func (m *mockTransport) Send(data []byte) error {
	cp := make([]byte, len(data))
	copy(cp, data)
	m.sendCh <- cp
	return nil
}

func (m *mockTransport) Recv() ([]byte, error) {
	select {
	case data, ok := <-m.recvCh:
		if !ok {
			return nil, fmt.Errorf("transport closed")
		}
		return data, nil
	case <-m.done:
		return nil, fmt.Errorf("transport closed")
	}
}

func (m *mockTransport) Close() error {
	m.closeOnce.Do(func() { close(m.done) })
	return nil
}

func (m *mockTransport) IsConnected() bool {
	select {
	case <-m.done:
		return false
	default:
		return true
	}
}

func (m *mockTransport) SetWriteDeadline(t time.Time) error {
	return nil
}

func (m *mockTransport) SetReadDeadline(t time.Time) error {
	return nil
}

type closeGateTransport struct {
	*mockTransport
	closeEntered chan struct{}
	releaseClose chan struct{}
	observeOnce  sync.Once
}

func newCloseGateTransport() *closeGateTransport {
	return &closeGateTransport{
		mockTransport: newMockTransport(),
		closeEntered:  make(chan struct{}),
		releaseClose:  make(chan struct{}),
	}
}

func (t *closeGateTransport) Close() error {
	t.observeOnce.Do(func() {
		close(t.closeEntered)
		<-t.releaseClose
	})
	return t.mockTransport.Close()
}

// makeAuthKey returns a fixed, non-uniform 256-byte authorization key. Every
// offset holds a different byte, so the client-to-server (x=0) and
// server-to-client (x=8) derivations are distinct: a direction mix-up in
// crypto.Pack or crypto.UnpackEnvelope fails to decrypt instead of passing.
// An all-zero key made the two directions identical and hid exactly that.
func makeAuthKey() []byte {
	key := make([]byte, 256)
	for i := range key {
		key[i] = byte(i*7 + 3)
	}
	return key
}

var serverMsgIDCounter int64

func makeServerMsgID() int64 {
	return (time.Now().Unix()<<32 | 1) + atomic.AddInt64(&serverMsgIDCounter, 1)<<2
}

// frameMsgKey is the MTProto 2.0 message key: bytes 8..24 of
// SHA256(authKey slice || plaintext).
func frameMsgKey(authKeyPart, plaintext []byte) []byte {
	h := sha256.New()
	h.Write(authKeyPart)
	h.Write(plaintext)
	return h.Sum(nil)[8:24]
}

// packServerFrame builds a server-to-client frame straight from the spec
// (https://core.telegram.org/mtproto/description#encrypted-message, x = 8),
// independently of crypto.Pack, which only produces the other direction.
// Inbound frames must come from here: one encrypted with crypto.Pack is a
// client frame and is rejected by the session's decrypt path.
func packServerFrame(s *Session, msgID int64, seqNo uint32, body []byte) []byte {
	return packServerFrameFor(s, s.sessionIDBytes(), msgID, seqNo, body)
}

// packServerFrameFor is packServerFrame for an explicit session id, the way
// the server tags a response with the id the query was sent under.
func packServerFrameFor(s *Session, sessionID []byte, msgID int64, seqNo uint32, body []byte) []byte {
	plaintext := make([]byte, 0, 48+len(body))
	plaintext = binary.LittleEndian.AppendUint64(plaintext, uint64(s.saltMgr.Load()))
	plaintext = append(plaintext, sessionID...)
	plaintext = binary.LittleEndian.AppendUint64(plaintext, uint64(msgID))
	plaintext = binary.LittleEndian.AppendUint32(plaintext, seqNo)
	plaintext = binary.LittleEndian.AppendUint32(plaintext, uint32(len(body)))
	plaintext = append(plaintext, body...)
	// 12..1024 bytes of padding, block aligned.
	pad := 16 - len(plaintext)%16
	if pad < 12 {
		pad += 16
	}
	plaintext = append(plaintext, make([]byte, pad+16*5)...)

	msgKey := frameMsgKey(s.authKey[96:128], plaintext)
	key, iv := crypto.KDF(s.authKey, msgKey, false)
	encrypted, err := crypto.IGEEncrypt(plaintext, key[:], iv[:])
	if err != nil {
		panic("packServerFrame: " + err.Error())
	}
	defer crypto.ReleaseAESBuf(encrypted)
	frame := make([]byte, 0, 24+len(encrypted))
	frame = append(frame, s.authKeyID...)
	frame = append(frame, msgKey...)
	frame = append(frame, encrypted...)
	return frame
}

// unpackClientRaw is what the server does with a frame crypto.Pack produced
// (x = 0): decrypt, verify msg_key and read the envelope without decoding the
// body.
func unpackClientRaw(s *Session, frame []byte) (*tg.MTProtoMessageRaw, error) {
	if len(frame) < 24 || len(frame[24:])%16 != 0 {
		return nil, fmt.Errorf("test: malformed client frame of %d bytes", len(frame))
	}
	key, iv := crypto.KDF(s.authKey, frame[8:24], true)
	plaintext, err := crypto.IGEDecrypt(frame[24:], key[:], iv[:])
	if err != nil {
		return nil, err
	}
	defer crypto.ReleaseAESBuf(plaintext)
	if !bytes.Equal(frameMsgKey(s.authKey[88:120], plaintext), frame[8:24]) {
		return nil, errors.New("test: client frame msg_key mismatch")
	}
	r := tg.NewReader(plaintext[16:])
	defer tg.ReleaseReader(r)
	return tg.DecodeMTProtoMessageRaw(r)
}

// unpackClientFrame is unpackClientRaw with the body decoded.
func unpackClientFrame(s *Session, frame []byte) (*tg.MTProtoMessage, error) {
	raw, err := unpackClientRaw(s, frame)
	if err != nil {
		return nil, err
	}
	r := tg.NewReader(raw.BodyRaw)
	defer tg.ReleaseReader(r)
	body, err := tg.ReadTLObject(r)
	if err != nil {
		return nil, err
	}
	return &tg.MTProtoMessage{MsgID: raw.MsgID, SeqNo: raw.SeqNo, Body: body}, nil
}

func makeEncryptedResponse(s *Session, msgID int64, seqNo uint32, body tg.TLObject) []byte {
	var buf bytes.Buffer
	if err := body.Encode(&buf); err != nil {
		panic("makeEncryptedResponse: " + err.Error())
	}
	return packServerFrame(s, msgID, seqNo, buf.Bytes())
}

func makeEncryptedRawResponse(s *Session, msgID int64, seqNo uint32, body []byte) []byte {
	return packServerFrame(s, msgID, seqNo, body)
}

func encodeTLObject(t *testing.T, obj tg.TLObject) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := tg.EncodeTLObject(&buf, obj); err != nil {
		t.Fatalf("encode %T: %v", obj, err)
	}
	return buf.Bytes()
}

func writeRawMTProtoMessage(b *bytes.Buffer, msgID int64, seqNo uint32, body []byte) {
	tg.WriteLong(b, msgID)
	tg.WriteInt(b, seqNo)
	tg.WriteInt(b, uint32(len(body)))
	b.Write(body)
}

func newSessionWithAuthKey(t testing.TB) *Session {
	t.Helper()
	dc := DataCenter{ID: 2}
	st := newTestStorage()
	authKey := makeAuthKey()
	st.SetAuthKey(authKey)
	s, err := NewSession(dc, st, "TestDevice", "1.0", "en", "en")
	if err != nil {
		t.Fatalf("NewSession() error: %v", err)
	}
	return s
}

// startTestWorkers initializes internal state and starts a readLoop + ackLoop
// for testing Send/SendRaw without going through the full Start/Run lifecycle.
// Returns a cleanup function that must be called to stop the goroutines.
func startTestWorkers(s *Session, mt *mockTransport) func() {
	ctx, cancel := context.WithCancel(context.Background())
	s.ackCh = make(chan int64, 1024)
	s.pingCbs = make(map[int64]chan struct{})
	s.done = make(chan struct{})
	s.updateQueue = make(chan tg.TLObject, updateQueueCapacity)
	s.sm.forceSetState(StateActive)
	started := make(chan struct{}, 3)
	go func() {
		started <- struct{}{}
		_ = s.readLoop(ctx)
	}()
	go func() {
		started <- struct{}{}
		_ = s.ackLoop(ctx)
	}()
	go func() {
		started <- struct{}{}
		_ = s.updateLoop(ctx)
	}()
	<-started
	<-started
	<-started
	return func() {
		cancel()
		close(s.done)
		mt.Close() // safe via closeOnce; unblocks readLoop's Recv()
	}
}

func TestSessionSetDispatchConfigNoOp(t *testing.T) {
	s := newSessionWithAuthKey(t)
	// Should not panic or modify any state.
	s.SetDispatchConfig(7, 33)
	s.SetDispatchConfig(0, 0)
	s.SetDispatchConfig(-1, -1)
}

func TestSetOnNewSession(t *testing.T) {
	s := newSessionWithAuthKey(t)

	called := make(chan struct {
		firstMsgID int64
		uniqueID   int64
		serverSalt int64
	}, 1)

	s.SetOnNewSession(func(firstMsgID, uniqueID, serverSalt int64) {
		called <- struct {
			firstMsgID int64
			uniqueID   int64
			serverSalt int64
		}{firstMsgID, uniqueID, serverSalt}
	})

	// Simulate the raw new_session_created handler path.
	// The body layout is: constructor(4) + first_msg_id(8) +
	// unique_id(8) + server_salt(8) = 28 bytes.
	body := make([]byte, 28)
	binary.LittleEndian.PutUint32(body[0:4], tg.NewSessionCreatedTypeID)
	binary.LittleEndian.PutUint64(body[4:12], 0x1122334455667788)
	binary.LittleEndian.PutUint64(body[12:20], 0x5ABBCCDDEEFF0011)
	binary.LittleEndian.PutUint64(body[20:28], 0x5EADBEEFCAFEBABE)

	handled := s.handleRawPacket(makeServerMsgID(), body)
	if !handled {
		t.Fatal("handleRawPacket did not handle new_session_created")
	}

	select {
	case result := <-called:
		if result.firstMsgID != 0x1122334455667788 {
			t.Errorf("firstMsgID = %x, want %x", result.firstMsgID, 0x1122334455667788)
		}
		if result.uniqueID != 0x5ABBCCDDEEFF0011 {
			t.Errorf("uniqueID = %x, want %x", result.uniqueID, 0x5ABBCCDDEEFF0011)
		}
		if result.serverSalt != 0x5EADBEEFCAFEBABE {
			t.Errorf("serverSalt = %x, want %x", result.serverSalt, 0x5EADBEEFCAFEBABE)
		}
	case <-time.After(time.Second):
		t.Fatal("callback was not called")
	}
}

func TestSetOnNewSessionNoCallback(t *testing.T) {
	s := newSessionWithAuthKey(t)

	// fireNewSession should not panic when no callback is set.
	s.fireNewSession(1, 2, 3)
}

func TestSetOnNewSessionNilCallback(t *testing.T) {
	s := newSessionWithAuthKey(t)

	s.SetOnNewSession(nil)
	// fireNewSession should not panic when callback is nil.
	s.fireNewSession(1, 2, 3)
}

func TestSetOnNewSessionDecodedPath(t *testing.T) {
	// Verify the decoded TL-object path also fires.
	s := newSessionWithAuthKey(t)

	called := make(chan struct {
		firstMsgID int64
		uniqueID   int64
		serverSalt int64
	}, 1)

	s.SetOnNewSession(func(firstMsgID, uniqueID, serverSalt int64) {
		called <- struct {
			firstMsgID int64
			uniqueID   int64
			serverSalt int64
		}{firstMsgID, uniqueID, serverSalt}
	})

	// Simulate the decoded path via fireNewSession (which is what
	// the decoded handler calls after StoreSimple).
	s.fireNewSession(42, 99, 777)

	select {
	case result := <-called:
		if result.firstMsgID != 42 {
			t.Errorf("firstMsgID = %d, want 42", result.firstMsgID)
		}
		if result.uniqueID != 99 {
			t.Errorf("uniqueID = %d, want 99", result.uniqueID)
		}
		if result.serverSalt != 777 {
			t.Errorf("serverSalt = %d, want 777", result.serverSalt)
		}
	case <-time.After(time.Second):
		t.Fatal("callback was not called")
	}
}

func TestSessionSendAndWait(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	msgID := s.msgFactory.AllocateMsgID()
	seqNo := s.msgFactory.AllocateSeqNo(true)
	pingID := time.Now().UnixNano()

	sendDone := make(chan error, 1)
	go func() {
		_, err := s.Send(context.Background(), msgID, uint32(seqNo), &tg.PingRequest{PingID: pingID}, 5*time.Second)
		sendDone <- err
	}()

	<-mt.sendCh

	respMsgID := makeServerMsgID()
	respSeqNo := s.msgFactory.AllocateSeqNo(false)
	pong := &tg.Pong{MsgID: msgID, PingID: pingID}
	encrypted := makeEncryptedResponse(s, respMsgID, uint32(respSeqNo), pong)
	mt.recvCh <- encrypted

	select {
	case err := <-sendDone:
		if err != nil {
			t.Fatalf("Send() error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Send() timed out")
	}
}

func TestSessionSendRawAndWait(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	msgID := s.msgFactory.AllocateMsgID()
	seqNo := s.msgFactory.AllocateSeqNo(true)
	pingID := time.Now().UnixNano()
	ping := &tg.PingRequest{PingID: pingID}

	var buf bytes.Buffer
	if err := ping.Encode(&buf); err != nil {
		t.Fatalf("encode ping: %v", err)
	}

	sendDone := make(chan struct {
		data []byte
		err  error
	}, 1)
	go func() {
		data, err := s.SendRaw(context.Background(), msgID, uint32(seqNo), buf.Bytes(), 5*time.Second)
		sendDone <- struct {
			data []byte
			err  error
		}{data, err}
	}()

	<-mt.sendCh

	respMsgID := makeServerMsgID()
	respSeqNo := s.msgFactory.AllocateSeqNo(false)
	pong := &tg.Pong{MsgID: msgID, PingID: pingID}
	encrypted := makeEncryptedResponse(s, respMsgID, uint32(respSeqNo), &tg.RPCResult{
		ReqMsgID: msgID,
		Result:   pong,
	})
	mt.recvCh <- encrypted

	select {
	case result := <-sendDone:
		if result.err != nil {
			t.Fatalf("SendRaw() error: %v", result.err)
		}
		want := encodeTLObject(t, pong)
		if !bytes.Equal(result.data, want) {
			t.Fatalf("SendRaw() returned %x, want raw rpc_result payload %x", result.data, want)
		}
		obj, err := tg.ReadTLObject(tg.NewReader(result.data))
		if err != nil {
			t.Fatalf("decode raw response: %v", err)
		}
		p, ok := obj.(*tg.Pong)
		if !ok {
			t.Fatalf("expected *tg.Pong, got %T", obj)
		}
		if p.PingID != pingID {
			t.Errorf("pong.PingID = %d, want %d", p.PingID, pingID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SendRaw() timed out")
	}
}

func TestSessionSendRawReturnsGzipPackedPayloadWithoutDecode(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	msgID := s.msgFactory.AllocateMsgID()
	seqNo := s.msgFactory.AllocateSeqNo(true)

	sendDone := make(chan struct {
		data []byte
		err  error
	}, 1)
	go func() {
		data, err := s.SendRaw(context.Background(), msgID, uint32(seqNo), encodeTLObject(t, &tg.PingRequest{PingID: 1}), 5*time.Second)
		sendDone <- struct {
			data []byte
			err  error
		}{data, err}
	}()

	<-mt.sendCh

	var gzipPayload bytes.Buffer
	gz := &tg.GzipPacked{Data: &tg.Pong{MsgID: msgID, PingID: 1}}
	tg.WriteInt(&gzipPayload, tg.GzipPackedID)
	if err := gz.Encode(&gzipPayload); err != nil {
		t.Fatalf("encode gzip payload: %v", err)
	}
	var rpcResult bytes.Buffer
	tg.WriteInt(&rpcResult, tg.RPCResultTypeID)
	tg.WriteLong(&rpcResult, msgID)
	rpcResult.Write(gzipPayload.Bytes())
	mt.recvCh <- makeEncryptedRawResponse(s, makeServerMsgID(), uint32(s.msgFactory.AllocateSeqNo(false)), rpcResult.Bytes())

	select {
	case result := <-sendDone:
		if result.err != nil {
			t.Fatalf("SendRaw() error: %v", result.err)
		}
		if len(result.data) < 4 {
			t.Fatalf("SendRaw() returned short payload: %x", result.data)
		}
		if got := tg.ReadInt(bytes.NewReader(result.data[:4])); got != tg.GzipPackedID {
			t.Fatalf("raw payload constructor = %08x, want gzip_packed %08x", got, tg.GzipPackedID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SendRaw() timed out")
	}
}

func TestSessionSendRawReturnsUnknownPayloadWithoutTLDecode(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	msgID := s.msgFactory.AllocateMsgID()
	seqNo := s.msgFactory.AllocateSeqNo(true)

	sendDone := make(chan struct {
		data []byte
		err  error
	}, 1)
	go func() {
		data, err := s.SendRaw(context.Background(), msgID, uint32(seqNo), encodeTLObject(t, &tg.PingRequest{PingID: 1}), 5*time.Second)
		sendDone <- struct {
			data []byte
			err  error
		}{data, err}
	}()

	<-mt.sendCh

	payload := []byte{0xff, 0xff, 0xff, 0xff, 0x01, 0x02, 0x03, 0x04}
	var rpcResult bytes.Buffer
	tg.WriteInt(&rpcResult, tg.RPCResultTypeID)
	tg.WriteLong(&rpcResult, msgID)
	rpcResult.Write(payload)
	mt.recvCh <- makeEncryptedRawResponse(s, makeServerMsgID(), uint32(s.msgFactory.AllocateSeqNo(false)), rpcResult.Bytes())

	select {
	case result := <-sendDone:
		if result.err != nil {
			t.Fatalf("SendRaw() error: %v", result.err)
		}
		if !bytes.Equal(result.data, payload) {
			t.Fatalf("SendRaw() returned %x, want unknown raw payload %x", result.data, payload)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SendRaw() timed out")
	}
}

func TestSessionSendRawRoutesTopLevelGzipPackedRPCResult(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	msgID := s.msgFactory.AllocateMsgID()
	seqNo := s.msgFactory.AllocateSeqNo(true)
	pong := &tg.Pong{MsgID: msgID, PingID: 1}

	sendDone := make(chan struct {
		data []byte
		err  error
	}, 1)
	go func() {
		data, err := s.SendRaw(context.Background(), msgID, uint32(seqNo), encodeTLObject(t, &tg.PingRequest{PingID: 1}), 5*time.Second)
		sendDone <- struct {
			data []byte
			err  error
		}{data, err}
	}()

	<-mt.sendCh

	var gzipBody bytes.Buffer
	tg.WriteInt(&gzipBody, tg.GzipPackedID)
	if err := (&tg.GzipPacked{Data: &tg.RPCResult{
		ReqMsgID: msgID,
		Result:   pong,
	}}).Encode(&gzipBody); err != nil {
		t.Fatalf("encode gzip body: %v", err)
	}
	mt.recvCh <- makeEncryptedRawResponse(s, makeServerMsgID(), uint32(s.msgFactory.AllocateSeqNo(false)), gzipBody.Bytes())

	select {
	case result := <-sendDone:
		if result.err != nil {
			t.Fatalf("SendRaw() error: %v", result.err)
		}
		want := encodeTLObject(t, pong)
		if !bytes.Equal(result.data, want) {
			t.Fatalf("SendRaw() returned %x, want raw rpc_result payload %x", result.data, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SendRaw() timed out")
	}
}

func TestSessionSendRawContainerSkipsRawPayloadDecodeAndDispatchesUpdate(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	updateCh := make(chan tg.TLObject, 1)
	s.SetUpdateHandler(func(obj tg.TLObject) {
		updateCh <- obj
	})

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	msgID := s.msgFactory.AllocateMsgID()
	seqNo := s.msgFactory.AllocateSeqNo(true)

	sendDone := make(chan struct {
		data []byte
		err  error
	}, 1)
	go func() {
		data, err := s.SendRaw(context.Background(), msgID, uint32(seqNo), encodeTLObject(t, &tg.PingRequest{PingID: 1}), 5*time.Second)
		sendDone <- struct {
			data []byte
			err  error
		}{data, err}
	}()

	<-mt.sendCh

	payload := []byte{0xff, 0xff, 0xff, 0xff, 0x01, 0x02, 0x03, 0x04}
	var rpcResult bytes.Buffer
	tg.WriteInt(&rpcResult, tg.RPCResultTypeID)
	tg.WriteLong(&rpcResult, msgID)
	rpcResult.Write(payload)

	update := encodeTLObject(t, &testUpdateObject{Value: 7})
	var container bytes.Buffer
	tg.WriteInt(&container, tg.MsgContainerID)
	tg.WriteInt(&container, 2)
	writeRawMTProtoMessage(&container, makeServerMsgID(), uint32(s.msgFactory.AllocateSeqNo(false)), rpcResult.Bytes())
	writeRawMTProtoMessage(&container, makeServerMsgID(), uint32(s.msgFactory.AllocateSeqNo(false)), update)

	mt.recvCh <- makeEncryptedRawResponse(s, makeServerMsgID(), uint32(s.msgFactory.AllocateSeqNo(false)), container.Bytes())

	select {
	case result := <-sendDone:
		if result.err != nil {
			t.Fatalf("SendRaw() error: %v", result.err)
		}
		if !bytes.Equal(result.data, payload) {
			t.Fatalf("SendRaw() returned %x, want unknown raw payload %x", result.data, payload)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SendRaw() timed out")
	}

	select {
	case obj := <-updateCh:
		got, ok := obj.(*testUpdateObject)
		if !ok {
			t.Fatalf("update = %T, want *testUpdateObject", obj)
		}
		if got.Value != 7 {
			t.Fatalf("update.Value = %d, want 7", got.Value)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("update dispatch timed out")
	}
}

func TestSessionSendDeliversRpcResultByRequestMsgID(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	msgID := s.msgFactory.AllocateMsgID()
	seqNo := s.msgFactory.AllocateSeqNo(true)
	pingID := time.Now().UnixNano()

	sendDone := make(chan error, 1)
	go func() {
		_, err := s.Send(context.Background(), msgID, uint32(seqNo), &tg.PingRequest{PingID: pingID}, 5*time.Second)
		sendDone <- err
	}()

	<-mt.sendCh

	respMsgID := makeServerMsgID()
	respSeqNo := s.msgFactory.AllocateSeqNo(false)
	pong := &tg.Pong{MsgID: msgID, PingID: pingID}
	encrypted := makeEncryptedResponse(s, respMsgID, uint32(respSeqNo), pong)
	mt.recvCh <- encrypted

	select {
	case err := <-sendDone:
		if err != nil {
			t.Fatalf("Send() error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Send() timed out")
	}
}

func TestSessionSendDecodesRPCResultPayloadFastPath(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	msgID := s.msgFactory.AllocateMsgID()
	seqNo := s.msgFactory.AllocateSeqNo(true)
	pingID := time.Now().UnixNano()

	sendDone := make(chan struct {
		obj tg.TLObject
		err error
	}, 1)
	go func() {
		obj, err := s.Send(context.Background(), msgID, uint32(seqNo), &tg.PingRequest{PingID: pingID}, 5*time.Second)
		sendDone <- struct {
			obj tg.TLObject
			err error
		}{obj, err}
	}()

	<-mt.sendCh

	pong := &tg.Pong{MsgID: msgID, PingID: pingID}
	mt.recvCh <- makeEncryptedResponse(s, makeServerMsgID(), uint32(s.msgFactory.AllocateSeqNo(false)), &tg.RPCResult{
		ReqMsgID: msgID,
		Result:   pong,
	})

	select {
	case result := <-sendDone:
		if result.err != nil {
			t.Fatalf("Send() error: %v", result.err)
		}
		got, ok := result.obj.(*tg.Pong)
		if !ok {
			t.Fatalf("Send() = %T, want *tg.Pong", result.obj)
		}
		if got.PingID != pingID {
			t.Fatalf("Pong.PingID = %d, want %d", got.PingID, pingID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Send() timed out")
	}
}

func TestSessionInvokeRetriesBadServerSalt(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	pingID := time.Now().UnixNano()
	invokeDone := make(chan struct {
		obj tg.TLObject
		err error
	}, 1)
	go func() {
		obj, err := s.Invoke(context.Background(), &tg.PingRequest{PingID: pingID}, 1, 5*time.Second)
		invokeDone <- struct {
			obj tg.TLObject
			err error
		}{obj: obj, err: err}
	}()

	firstSent := <-mt.sendCh
	firstMsg := unpackIncoming(firstSent, s)
	if firstMsg == nil {
		t.Fatal("first sent message did not decode")
	}

	newSalt := int64(0x0102030405060708)
	mt.recvCh <- makeEncryptedResponse(s, makeServerMsgID(), uint32(s.msgFactory.AllocateSeqNo(false)), &tg.BadServerSalt{
		BadMsgID:      firstMsg.MsgID,
		BadMsgSeqno:   int32(firstMsg.SeqNo),
		ErrorCode:     48,
		NewServerSalt: newSalt,
	})

	secondSent := <-mt.sendCh
	secondMsg := unpackIncoming(secondSent, s)
	if secondMsg == nil {
		t.Fatal("second sent message did not decode")
	}
	if secondMsg.MsgID == firstMsg.MsgID {
		t.Fatal("retry reused msg_id")
	}
	if s.saltMgr.Load() != newSalt {
		t.Fatalf("serverSalt = %x, want %x", s.saltMgr.Load(), newSalt)
	}

	mt.recvCh <- makeEncryptedResponse(s, makeServerMsgID(), uint32(s.msgFactory.AllocateSeqNo(false)), &tg.Pong{
		MsgID:  secondMsg.MsgID,
		PingID: pingID,
	})

	select {
	case got := <-invokeDone:
		if got.err != nil {
			t.Fatalf("Invoke() error: %v", got.err)
		}
		if _, ok := got.obj.(*tg.Pong); !ok {
			t.Fatalf("Invoke() = %T, want *tg.Pong", got.obj)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Invoke() timed out")
	}
}

func TestSessionInvokeTimeout(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	_, err := s.Invoke(context.Background(), &tg.PingRequest{PingID: 123}, 1, 50*time.Millisecond)
	if err == nil {
		t.Fatal("expected timeout error, got nil")
	}
}

func TestSessionInvokeZeroRetriesDoesNotSend(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	s.done = make(chan struct{})
	s.sm.forceSetState(StateActive)

	_, err := s.Invoke(context.Background(), &tg.PingRequest{PingID: 123}, 0, 50*time.Millisecond)
	if err == nil {
		t.Fatal("expected retries exhausted error, got nil")
	}
	select {
	case <-mt.sendCh:
		t.Fatal("Invoke() sent a request with retries=0")
	default:
	}
	close(s.done)
}

func TestSessionInvokeRawZeroRetriesDoesNotSend(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	s.done = make(chan struct{})
	s.sm.forceSetState(StateActive)

	_, err := s.InvokeRaw(context.Background(), &tg.PingRequest{PingID: 123}, 0, 50*time.Millisecond)
	if err == nil {
		t.Fatal("expected retries exhausted error, got nil")
	}
	select {
	case <-mt.sendCh:
		t.Fatal("InvokeRaw() sent a request with retries=0")
	default:
	}
	close(s.done)
}

func TestSessionInvokeRawRetriesShortRPCResult(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	resultCh := make(chan struct {
		data []byte
		err  error
	}, 1)
	go func() {
		data, err := s.InvokeRaw(context.Background(), &tg.PingRequest{PingID: 123}, 2, 5*time.Second)
		resultCh <- struct {
			data []byte
			err  error
		}{data, err}
	}()

	first := <-mt.sendCh
	firstMsg, err := unpackTestOutgoing(s, first)
	if err != nil {
		t.Fatalf("unpack first request: %v", err)
	}
	var emptyRPCResult bytes.Buffer
	if err := binary.Write(&emptyRPCResult, binary.LittleEndian, uint32(tg.RPCResultTypeID)); err != nil {
		t.Fatalf("write rpc_result constructor: %v", err)
	}
	if err := binary.Write(&emptyRPCResult, binary.LittleEndian, uint64(firstMsg.MsgID)); err != nil {
		t.Fatalf("write req_msg_id: %v", err)
	}
	mt.recvCh <- makeEncryptedRawResponse(s, makeServerMsgID(), 0, emptyRPCResult.Bytes())

	second := <-mt.sendCh
	secondMsg, err := unpackTestOutgoing(s, second)
	if err != nil {
		t.Fatalf("unpack second request: %v", err)
	}
	pong := &tg.Pong{MsgID: secondMsg.MsgID, PingID: 123}
	mt.recvCh <- makeEncryptedResponse(s, makeServerMsgID(), 0, &tg.RPCResult{
		ReqMsgID: secondMsg.MsgID,
		Result:   pong,
	})

	select {
	case result := <-resultCh:
		if result.err != nil {
			t.Fatalf("InvokeRaw() error: %v", result.err)
		}
		want := encodeTLObject(t, pong)
		if !bytes.Equal(result.data, want) {
			t.Fatalf("InvokeRaw() = %x, want %x", result.data, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("InvokeRaw() timed out")
	}
}

// TestSessionInvokeRawBackoffCancellable verifies that cancelling the caller's
// context during the retry backoff aborts InvokeRaw promptly, rather than
// blocking for the full backoff duration.
func TestSessionInvokeRawBackoffCancellable(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	ctx, cancel := context.WithCancel(context.Background())
	resultCh := make(chan struct {
		data []byte
		err  error
	}, 1)
	go func() {
		// retries=2 so a backoff is scheduled before the second attempt; a short
		// timeout makes the first attempt fail fast and set backoff=100ms.
		data, err := s.InvokeRaw(ctx, &tg.PingRequest{PingID: 123}, 2, 50*time.Millisecond)
		resultCh <- struct {
			data []byte
			err  error
		}{data, err}
	}()

	// Wait for the first attempt to be sent, then cancel during the backoff.
	<-mt.sendCh
	cancel()
	start := time.Now()

	select {
	case result := <-resultCh:
		elapsed := time.Since(start)
		if result.err == nil {
			t.Fatal("InvokeRaw() expected error after ctx cancel, got nil")
		}
		// The error must reflect cancellation, not a timeout/exhaustion.
		if !errors.Is(result.err, context.Canceled) {
			t.Fatalf("InvokeRaw() error = %v, want context.Canceled", result.err)
		}
		// The initial backoff is 100ms; with an uninterruptible time.Sleep the
		// call would block ~100ms before re-checking ctx. A cancellable select
		// returns near-instantly. Allow slack for scheduling but stay well under.
		if elapsed > 50*time.Millisecond {
			t.Fatalf("InvokeRaw() took %v to return after cancel; backoff not interruptible", elapsed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("InvokeRaw() did not return promptly after ctx cancel (backoff not interruptible)")
	}
}

// TestSessionInvokeBackoffCancellable is the Invoke counterpart.
func TestSessionInvokeBackoffCancellable(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	ctx, cancel := context.WithCancel(context.Background())
	resultCh := make(chan struct {
		obj tg.TLObject
		err error
	}, 1)
	go func() {
		obj, err := s.Invoke(ctx, &tg.PingRequest{PingID: 123}, 2, 50*time.Millisecond)
		resultCh <- struct {
			obj tg.TLObject
			err error
		}{obj, err}
	}()

	<-mt.sendCh
	cancel()
	start := time.Now()

	select {
	case result := <-resultCh:
		elapsed := time.Since(start)
		if !errors.Is(result.err, context.Canceled) {
			t.Fatalf("Invoke() error = %v, want context.Canceled", result.err)
		}
		if elapsed > 50*time.Millisecond {
			t.Fatalf("Invoke() took %v to return after cancel; backoff not interruptible", elapsed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Invoke() did not return promptly after ctx cancel (backoff not interruptible)")
	}
}

func TestRequestStopSynchronouslyClosesAndDetachesTransport(t *testing.T) {
	s := newSessionWithAuthKey(t)
	tp := newCloseGateTransport()
	s.SetTransport(tp)

	runCtx, runCancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	s.runMu.Lock()
	s.runCancel = runCancel
	s.runDone = runDone
	s.runMu.Unlock()

	returned := make(chan struct{})
	var gotDone <-chan struct{}
	go func() {
		gotDone = s.RequestStop()
		close(returned)
	}()
	select {
	case <-tp.closeEntered:
	case <-time.After(time.Second):
		t.Fatal("RequestStop did not close the transport")
	}
	select {
	case <-runCtx.Done():
	default:
		t.Fatal("RequestStop closed the transport before cancelling the run context")
	}
	s.mu.RLock()
	attached := s.transport
	s.mu.RUnlock()
	if attached != nil {
		t.Fatal("RequestStop did not detach the transport before Close")
	}
	late := newMockTransport()
	lateConnectDone := make(chan error, 1)
	go func() { lateConnectDone <- s.ConnectContext(context.Background(), late) }()
	select {
	case <-returned:
		t.Fatal("RequestStop returned before transport Close completed")
	default:
	}
	close(tp.releaseClose)
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("RequestStop did not return after transport Close completed")
	}
	if gotDone != runDone {
		t.Fatal("RequestStop returned the wrong lifecycle completion channel")
	}
	select {
	case err := <-lateConnectDone:
		if !errors.Is(err, ErrSessionClosed) {
			t.Fatalf("ConnectContext during RequestStop = %v, want ErrSessionClosed", err)
		}
	case <-time.After(time.Second):
		t.Fatal("late ConnectContext did not return after transport Close")
	}
	if late.IsConnected() {
		t.Fatal("ConnectContext left a late transport open during RequestStop")
	}
	close(runDone)
	if second := s.RequestStop(); second != runDone {
		t.Fatal("second RequestStop returned the wrong completion channel")
	}
	later := newMockTransport()
	s.SetTransport(later)
	if later.IsConnected() {
		t.Fatal("SetTransport attached a transport after RequestStop")
	}
}

func TestRequestStopWaitsForConcurrentHandleClose(t *testing.T) {
	s := newSessionWithAuthKey(t)
	tp := newCloseGateTransport()
	s.SetTransport(tp)
	s.done = make(chan struct{})

	ctx, cancel := context.WithCancel(context.Background())
	handleDone := make(chan error, 1)
	go func() {
		handleDone <- s.handleClose(ctx)
	}()
	cancel()
	select {
	case <-tp.closeEntered:
	case <-time.After(time.Second):
		t.Fatal("handleClose did not start transport Close")
	}

	requestEntered := make(chan struct{})
	requestReturned := make(chan struct{})
	go func() {
		close(requestEntered)
		s.RequestStop()
		close(requestReturned)
	}()
	<-requestEntered
	select {
	case <-requestReturned:
		t.Fatal("RequestStop returned while handleClose was still closing the transport")
	case <-time.After(50 * time.Millisecond):
	}
	close(tp.releaseClose)
	select {
	case <-requestReturned:
	case <-time.After(time.Second):
		t.Fatal("RequestStop did not return after concurrent transport Close completed")
	}
	select {
	case err := <-handleDone:
		if err != nil {
			t.Fatalf("handleClose() = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("handleClose did not return")
	}
}

func TestSessionStartStop(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	s.pingInterval = 1 * time.Hour

	// Response goroutine must be started BEFORE Start() because the initial
	// ping is now sent synchronously during runInit.
	go func() {
		sentData, ok := <-mt.sendCh
		if !ok {
			return
		}
		msg := unpackIncoming(sentData, s)
		if msg == nil {
			return
		}
		ping, ok := msg.Body.(*tg.PingRequest)
		if !ok {
			return
		}
		respMsgID := makeServerMsgID()
		respSeqNo := s.msgFactory.AllocateSeqNo(false)
		pong := &tg.Pong{MsgID: msg.MsgID, PingID: ping.PingID}
		encrypted := makeEncryptedResponse(s, respMsgID, uint32(respSeqNo), pong)
		mt.recvCh <- encrypted
	}()

	err := s.Start(3 * time.Second)
	if err != nil {
		t.Fatalf("Start() error: %v", err)
	}
	if !s.IsConnected() {
		t.Error("IsConnected() = false after Start()")
	}

	s.Stop()
	// Give a brief moment for connected to flip.
	time.Sleep(50 * time.Millisecond)
	if s.IsConnected() {
		t.Error("IsConnected() = true after Stop()")
	}
}

func TestSessionStopAfterStartFailure(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := s.StartContext(ctx); err == nil {
		t.Fatal("StartContext unexpectedly succeeded")
	}

	stopped := make(chan struct{})
	go func() {
		s.Stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("Stop blocked after StartContext failure")
	}

	select {
	case <-mt.done:
	default:
		t.Fatal("transport was not closed after initial ping failure")
	}
}

func TestConnectWithAuthContextSerializesAuthentication(t *testing.T) {
	s, err := NewSession(DataCenter{ID: 2}, newTestStorage(), "test", "1", "en", "en")
	if err != nil {
		t.Fatalf("NewSession() = %v", err)
	}
	firstEntered := make(chan struct{})
	firstRelease := make(chan struct{})
	secondEntered := make(chan struct{})
	firstDone := make(chan error, 1)
	secondDone := make(chan error, 1)
	go func() {
		firstDone <- s.ConnectWithAuthContext(t.Context(), newMockTransport(), func(Transport) (*AuthResult, error) {
			close(firstEntered)
			<-firstRelease
			return nil, errors.New("first auth failed")
		})
	}()
	<-firstEntered
	go func() {
		secondDone <- s.ConnectWithAuthContext(t.Context(), newMockTransport(), func(Transport) (*AuthResult, error) {
			close(secondEntered)
			return nil, errors.New("second auth failed")
		})
	}()
	select {
	case <-secondEntered:
		t.Fatal("concurrent ConnectWithAuthContext entered authFunc")
	case <-time.After(50 * time.Millisecond):
	}
	close(firstRelease)
	if err := <-firstDone; err == nil {
		t.Fatal("first ConnectWithAuthContext unexpectedly succeeded")
	}
	select {
	case <-secondEntered:
	case <-time.After(time.Second):
		t.Fatal("second ConnectWithAuthContext did not enter after first returned")
	}
	if err := <-secondDone; err == nil {
		t.Fatal("second ConnectWithAuthContext unexpectedly succeeded")
	}
}

func TestStopDuringConnectWithAuthPreventsStartupAndPersistence(t *testing.T) {
	st := newTestStorage()
	s, err := NewSession(DataCenter{ID: 2}, st, "test", "1", "en", "en")
	if err != nil {
		t.Fatalf("NewSession() = %v", err)
	}
	tp := newMockTransport()
	authEntered := make(chan struct{})
	authRelease := make(chan struct{})
	connectDone := make(chan error, 1)
	go func() {
		connectDone <- s.ConnectWithAuthContext(context.Background(), tp, func(Transport) (*AuthResult, error) {
			close(authEntered)
			<-authRelease
			return &AuthResult{AuthKey: make([]byte, 256), ServerTime: int32(time.Now().Unix())}, nil
		})
	}()
	<-authEntered

	stopDone := make(chan struct{})
	go func() {
		s.Stop()
		close(stopDone)
	}()
	select {
	case <-stopDone:
	case <-time.After(time.Second):
		t.Fatal("Stop blocked during authentication")
	}
	select {
	case <-tp.done:
	case <-time.After(time.Second):
		t.Fatal("Stop did not close authentication transport")
	}
	close(authRelease)
	select {
	case err := <-connectDone:
		if !errors.Is(err, ErrSessionClosed) {
			t.Fatalf("ConnectWithAuthContext() = %v, want ErrSessionClosed", err)
		}
	case <-time.After(time.Second):
		t.Fatal("ConnectWithAuthContext did not return after Stop")
	}
	if len(st.authKey) != 0 {
		t.Fatalf("persisted auth key length = %d, want 0", len(st.authKey))
	}
	if s.IsConnected() {
		t.Fatal("session became active after Stop")
	}
}

func TestStopWaitsForInFlightAuthKeyPersistence(t *testing.T) {
	st := &blockingAuthStorage{
		testStorage: newTestStorage(),
		entered:     make(chan struct{}),
		release:     make(chan struct{}),
	}
	s, err := NewSession(DataCenter{ID: 2}, st, "test", "1", "en", "en")
	if err != nil {
		t.Fatalf("NewSession() = %v", err)
	}
	tp := newMockTransport()
	connectDone := make(chan error, 1)
	go func() {
		connectDone <- s.ConnectWithAuthContext(context.Background(), tp, func(Transport) (*AuthResult, error) {
			return &AuthResult{AuthKey: make([]byte, 256), ServerTime: int32(time.Now().Unix())}, nil
		})
	}()
	<-st.entered

	stopDone := make(chan struct{})
	go func() {
		s.Stop()
		close(stopDone)
	}()
	select {
	case <-stopDone:
		t.Fatal("Stop returned while auth key persistence was in flight")
	case <-time.After(30 * time.Millisecond):
	}
	close(st.release)
	select {
	case err := <-connectDone:
		if !errors.Is(err, ErrSessionClosed) {
			t.Fatalf("ConnectWithAuthContext() = %v, want ErrSessionClosed", err)
		}
	case <-time.After(time.Second):
		t.Fatal("ConnectWithAuthContext did not return")
	}
	select {
	case <-stopDone:
	case <-time.After(time.Second):
		t.Fatal("Stop did not finish after auth persistence completed")
	}
	if len(st.authKey) != 0 {
		t.Fatalf("persisted auth key length = %d, want 0", len(st.authKey))
	}
}

func TestStopCancelsStartupPing(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	connectDone := make(chan error, 1)
	go func() {
		connectDone <- s.ConnectContext(context.Background(), mt)
	}()
	select {
	case <-mt.sendCh:
	case <-time.After(time.Second):
		t.Fatal("ConnectContext did not send startup ping")
	}
	stopDone := make(chan struct{})
	go func() {
		s.Stop()
		close(stopDone)
	}()
	select {
	case err := <-connectDone:
		if err == nil {
			t.Fatal("ConnectContext unexpectedly succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("Stop did not cancel startup ping")
	}
	select {
	case <-stopDone:
	case <-time.After(time.Second):
		t.Fatal("Stop did not return after startup cancellation")
	}
}

// dispatchUpdate only ever enqueues: even with every handler slot taken it
// returns at once, so the receive loop is never parked behind user code.
func TestDispatchUpdateReturnsWhenHandlersAreAtCapacity(t *testing.T) {
	s := newSessionWithAuthKey(t)
	for range cap(s.updateSem) {
		s.updateSem <- struct{}{}
	}

	called := make(chan tg.TLObject, 1)
	s.SetUpdateHandler(func(obj tg.TLObject) { called <- obj })

	done := make(chan struct{})
	go func() {
		s.dispatchUpdate(&tg.PingRequest{PingID: 1})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("dispatchUpdate did not return while handlers were at capacity")
	}
	select {
	case <-called:
		t.Fatal("the update was delivered although no handler slot was free")
	case <-time.After(20 * time.Millisecond):
	}
	if s.DroppedUpdates() != 0 {
		t.Fatalf("%d updates dropped although the queue still had room", s.DroppedUpdates())
	}
}

func TestSessionStartsEncryptedHTTPWaitAfterPing(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := &httpWaitMockTransport{
		mockTransport: newMockTransport(),
		waitFrame:     make(chan []byte, 1),
	}
	s.SetTransport(mt)
	s.pingInterval = time.Hour

	go func() {
		sentData := <-mt.sendCh
		message := unpackIncoming(sentData, s)
		ping, ok := message.Body.(*tg.PingRequest)
		if !ok {
			return
		}
		mt.recvCh <- makeEncryptedResponse(s, makeServerMsgID(), 0, &tg.Pong{
			MsgID:  message.MsgID,
			PingID: ping.PingID,
		})
	}()

	if err := s.Start(3 * time.Second); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer s.Stop()
	select {
	case encrypted := <-mt.waitFrame:
		message := unpackIncoming(encrypted, s)
		if message == nil {
			t.Fatal("http_wait frame did not decrypt")
		}
		wait, ok := message.Body.(*tg.HTTPWait)
		if !ok {
			t.Fatalf("poll body = %T, want *tg.HTTPWait", message.Body)
		}
		if wait.MaxDelay != 10 || wait.WaitAfter != 20 || wait.MaxWait != 30_000 {
			t.Fatalf("http_wait = %+v, want 10/20/30000", wait)
		}
	case <-time.After(time.Second):
		t.Fatal("encrypted http_wait was not started")
	}
}

func TestSessionAckLoopFlushesAcks(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	s.done = make(chan struct{})
	s.ackCh = make(chan int64, 1024)

	// Use a cancellable context so we can trigger the final flush.
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = s.ackLoop(ctx) }()

	s.addAck(1)
	s.addAck(2)
	s.addAck(1)
	s.addAck(2)

	// Give ackLoop time to consume acks from the channel.
	time.Sleep(50 * time.Millisecond)

	// Cancel the context to trigger ackLoop's best-effort final flush.
	cancel()

	select {
	case data := <-mt.sendCh:
		msg := unpackIncoming(data, s)
		if msg == nil {
			t.Fatal("service message did not decode")
		}
		ack, ok := msg.Body.(*tg.MsgsAck)
		if !ok {
			t.Fatalf("service message = %T, want *tg.MsgsAck", msg.Body)
		}
		if len(ack.MsgIds) != 2 || ack.MsgIds[0] != 1 || ack.MsgIds[1] != 2 {
			t.Fatalf("ack ids = %v, want [1 2]", ack.MsgIds)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ackLoop did not flush on context cancellation")
	}
	close(s.done)
}

func TestSessionStartIgnoresInvalidIncomingFrame(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	s.pingInterval = 1 * time.Hour

	go func() {
		sentData, ok := <-mt.sendCh
		if !ok {
			return
		}
		msg := unpackIncoming(sentData, s)
		if msg == nil {
			return
		}
		ping, ok := msg.Body.(*tg.PingRequest)
		if !ok {
			return
		}
		mt.recvCh <- []byte{}
		respMsgID := makeServerMsgID()
		respSeqNo := s.msgFactory.AllocateSeqNo(false)
		pong := &tg.Pong{MsgID: msg.MsgID, PingID: ping.PingID}
		mt.recvCh <- makeEncryptedResponse(s, respMsgID, uint32(respSeqNo), pong)
	}()

	if err := s.Start(3 * time.Second); err != nil {
		t.Fatalf("Start() error: %v", err)
	}

	s.Stop()
}

func TestSessionConnectNoAuthKey(t *testing.T) {
	dc := DataCenter{ID: 2}
	st := newTestStorage()
	s, err := NewSession(dc, st, "TestDevice", "1.0", "en", "en")
	if err != nil {
		t.Fatalf("NewSession() error: %v", err)
	}
	mt := newMockTransport()

	err = s.Connect(mt, 1*time.Second)
	if err == nil {
		t.Fatal("expected error when connecting without auth key")
	}
}

// unpackIncoming decodes a frame the client sent, the way the server would.
// It returns nil for anything the client did not encrypt correctly.
func unpackIncoming(data []byte, s *Session) *tg.MTProtoMessage {
	msg, err := unpackClientFrame(s, data)
	if err != nil {
		return nil
	}
	return msg
}

func unpackTestOutgoing(s *Session, data []byte) (*tg.MTProtoMessage, error) {
	return unpackClientFrame(s, data)
}

func TestQuickAck(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	quickAck := make([]byte, 4)
	binary.LittleEndian.PutUint32(quickAck, uint32(0x80000001))
	mt.recvCh <- quickAck

	msgID := s.msgFactory.AllocateMsgID()
	respMsgID := makeServerMsgID()
	respSeqNo := s.msgFactory.AllocateSeqNo(false)
	pong := &tg.Pong{MsgID: msgID, PingID: 42}

	sendDone := make(chan error, 1)
	go func() {
		_, err := s.Send(context.Background(), msgID, uint32(s.msgFactory.AllocateSeqNo(true)), &tg.PingRequest{PingID: 42}, 5*time.Second)
		sendDone <- err
	}()

	<-mt.sendCh
	time.Sleep(50 * time.Millisecond)

	mt.recvCh <- makeEncryptedResponse(s, respMsgID, uint32(respSeqNo), pong)

	select {
	case err := <-sendDone:
		if err != nil {
			t.Fatalf("Send() error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Send() timed out")
	}
}

func TestTransportErrorCodeKillsReadLoop(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.ackCh = make(chan int64, 1024)
	s.pingCbs = make(map[int64]chan struct{})
	s.done = make(chan struct{})
	s.sm.forceSetState(StateActive)
	go func() { _ = s.ackLoop(ctx) }()

	errCh := make(chan error, 1)
	go func() { errCh <- s.readLoop(ctx) }()
	defer func() {
		cancel()
		close(s.done)
		mt.Close()
	}()

	// Transport errors are 4-byte signed negative int32 values.
	// -404 = 0xFFFFFE6C = auth key not found.
	var errCodeVal int32 = -404
	errCode := make([]byte, 4)
	binary.LittleEndian.PutUint32(errCode, uint32(errCodeVal))
	mt.recvCh <- errCode

	select {
	case err := <-errCh:
		var te *transport.TransportError
		if !errors.As(err, &te) {
			t.Fatalf("expected *TransportError, got %T: %v", err, err)
		}
		if te.Code != -404 {
			t.Errorf("Code = %d, want -404", te.Code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("readLoop did not exit after transport error")
	}
}

type failingTransport struct {
	mu        sync.Mutex
	failErr   error
	sendCh    chan []byte
	recvCh    chan []byte
	closed    bool
	failCount int
}

func newFailingTransport() *failingTransport {
	return &failingTransport{
		sendCh: make(chan []byte, 100),
		recvCh: make(chan []byte, 100),
	}
}

func (f *failingTransport) Send(data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failErr != nil {
		f.failCount++
		return f.failErr
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	f.sendCh <- cp
	return nil
}

func (f *failingTransport) Recv() ([]byte, error) {
	data, ok := <-f.recvCh
	if !ok {
		return nil, fmt.Errorf("transport closed")
	}
	return data, nil
}

func (f *failingTransport) Close() error {
	f.closed = true
	close(f.recvCh)
	return nil
}

func (f *failingTransport) IsConnected() bool                { return !f.closed }
func (f *failingTransport) SetWriteDeadline(time.Time) error { return nil }
func (f *failingTransport) SetReadDeadline(time.Time) error  { return nil }

func (f *failingTransport) SetFail(err error) {
	f.mu.Lock()
	f.failErr = err
	f.mu.Unlock()
}

func (f *failingTransport) FailCount() int {
	f.mu.Lock()
	n := f.failCount
	f.mu.Unlock()
	return n
}

func TestWriteCircuitBreakerTrips(t *testing.T) {
	s := newSessionWithAuthKey(t)
	ft := newFailingTransport()
	s.SetTransport(ft)
	s.done = make(chan struct{})
	s.sm.forceSetState(StateActive)
	s.writeBreakerThreshold.Store(3)

	writeErr := fmt.Errorf("write failed")
	ft.SetFail(writeErr)

	for i := 0; i < 3; i++ {
		err := s.writeEncryptedDirect(context.TODO(), make([]byte, 10), time.Second)
		if err == nil {
			t.Fatalf("expected error on write %d", i+1)
		}
	}

	if !s.writeBreakerOpen.Load() {
		t.Fatal("expected writeBreakerOpen to be true after 3 failures")
	}

	err := s.writeEncryptedDirect(context.TODO(), make([]byte, 10), time.Second)
	if !errors.Is(err, ErrWriteCircuitOpen) {
		t.Fatalf("expected ErrWriteCircuitOpen, got %v", err)
	}

	close(s.done)
}

func TestWriteCircuitBreakerResetsOnSuccess(t *testing.T) {
	s := newSessionWithAuthKey(t)
	ft := newFailingTransport()
	s.SetTransport(ft)
	s.done = make(chan struct{})
	s.sm.forceSetState(StateActive)
	s.writeBreakerThreshold.Store(3)

	ft.SetFail(fmt.Errorf("write failed"))

	for i := 0; i < 2; i++ {
		_ = s.writeEncryptedDirect(context.TODO(), make([]byte, 10), time.Second)
	}

	if s.writeBreakerOpen.Load() {
		t.Fatal("breaker should not be open after 2 failures (threshold=3)")
	}

	ft.SetFail(nil)

	err := s.writeEncryptedDirect(context.TODO(), make([]byte, 10), time.Second)
	if err != nil {
		t.Fatalf("expected success after clearing fail, got %v", err)
	}

	if s.consecWriteFailures.Load() != 0 {
		t.Fatalf("consecWriteFailures=%d, want 0 after success", s.consecWriteFailures.Load())
	}

	ft.SetFail(fmt.Errorf("write failed"))
	for i := 0; i < 3; i++ {
		_ = s.writeEncryptedDirect(context.TODO(), make([]byte, 10), time.Second)
	}
	if !s.writeBreakerOpen.Load() {
		t.Fatal("breaker should be open after 3 more failures")
	}

	close(s.done)
}

func TestWriteCircuitBreakerDisabledWhenZero(t *testing.T) {
	s := newSessionWithAuthKey(t)
	ft := newFailingTransport()
	s.SetTransport(ft)
	s.done = make(chan struct{})
	s.sm.forceSetState(StateActive)
	s.writeBreakerThreshold.Store(0)

	ft.SetFail(fmt.Errorf("write failed"))

	for i := 0; i < 10; i++ {
		_ = s.writeEncryptedDirect(context.TODO(), make([]byte, 10), time.Second)
	}

	if s.writeBreakerOpen.Load() {
		t.Fatal("breaker should not open when threshold=0")
	}

	close(s.done)
}

type panicTransport struct {
	closed bool
}

func (p *panicTransport) Send(data []byte) error { return nil }
func (p *panicTransport) Recv() ([]byte, error) {
	panic("simulated transport panic")
}

func (p *panicTransport) Close() error {
	p.closed = true
	return nil
}
func (p *panicTransport) IsConnected() bool                { return !p.closed }
func (p *panicTransport) SetWriteDeadline(time.Time) error { return nil }
func (p *panicTransport) SetReadDeadline(time.Time) error  { return nil }

func TestReadLoopPanicRecoveryRejectsPending(t *testing.T) {
	s := newSessionWithAuthKey(t)
	pt := &panicTransport{}
	s.SetTransport(pt)
	s.pending.SetMaxPending(10)

	h1, _ := s.pending.Register(1, false)
	h2, _ := s.pending.Register(2, true)

	ctx, cancel := context.WithCancel(context.Background())
	s.ackCh = make(chan int64, 1024)
	s.pingCbs = make(map[int64]chan struct{})
	s.done = make(chan struct{})
	s.sm.forceSetState(StateActive)

	doneCh := make(chan error, 1)
	go func() {
		doneCh <- s.readLoop(ctx)
	}()

	select {
	case err := <-doneCh:
		if err == nil {
			t.Fatal("expected error from readLoop panic")
		}
		cancel()
	case <-time.After(3 * time.Second):
		cancel()
		t.Fatal("readLoop did not exit after panic")
	}

	select {
	case <-h1.Done():
		_, _, e := h1.Result()
		if !errors.Is(e, ErrSessionClosed) {
			t.Fatalf("h1 err=%v, want ErrSessionClosed", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("h1 not unblocked after panic recovery")
	}

	select {
	case <-h2.Done():
		_, _, e := h2.Result()
		if !errors.Is(e, ErrSessionClosed) {
			t.Fatalf("h2 err=%v, want ErrSessionClosed", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("h2 not unblocked after panic recovery")
	}

	close(s.done)
}

func TestClassifyError(t *testing.T) {
	tests := []struct {
		err  error
		want ErrorClass
	}{
		{ErrSessionClosed, ClassClosed},
		{ErrDraining, ClassClosed},
		{ErrWriteCircuitOpen, ClassPermanent},
		{fmt.Errorf("transport error: code %d", -404), ClassUnknown},
	}
	for _, tt := range tests {
		got := ClassifyError(tt.err)
		if got != tt.want {
			t.Errorf("ClassifyError(%v)=%s, want %s", tt.err, got, tt.want)
		}
	}
}

func TestClassifyErrorNil(t *testing.T) {
	if ClassifyError(nil) != ClassUnknown {
		t.Fatal("ClassifyError(nil) should be ClassUnknown")
	}
}

func TestErrorClassString(t *testing.T) {
	tests := []struct {
		c    ErrorClass
		want string
	}{
		{ClassTransient, "transient"},
		{ClassPermanent, "permanent"},
		{ClassClosed, "closed"},
		{ClassRateLimited, "rate_limited"},
		{ClassMigrate, "migrate"},
		{ClassUnknown, "unknown"},
	}
	for _, tt := range tests {
		if tt.c.String() != tt.want {
			t.Errorf("ErrorClass(%d).String()=%q, want %q", tt.c, tt.c.String(), tt.want)
		}
	}
}

func TestErrBusyBeforeTransportWrite(t *testing.T) {
	s := newSessionWithAuthKey(t)
	ft := newFailingTransport()
	s.SetTransport(ft)
	s.done = make(chan struct{})
	s.ackCh = make(chan int64, 1024)
	s.pingCbs = make(map[int64]chan struct{})
	s.sm.forceSetState(StateActive)
	s.pending.SetMaxPending(2)

	for i := int64(0); i < 2; i++ {
		_, _ = s.pending.Register(i, false)
	}

	msgID := s.msgFactory.AllocateMsgID()
	seqNo := s.msgFactory.AllocateSeqNo(true)

	_, err := s.Send(context.Background(), msgID, uint32(seqNo), &tg.PingRequest{PingID: 1}, time.Second)
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("Send() error=%v, want ErrBusy", err)
	}

	if ft.FailCount() > 0 {
		t.Fatal("transport Send should not have been called when ErrBusy is returned")
	}

	close(s.done)
}

func TestSlowUpdateHandlerDoesNotBlockRPC(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	updateCh := make(chan tg.TLObject, 1)
	s.SetUpdateHandler(func(obj tg.TLObject) {
		time.Sleep(500 * time.Millisecond)
		updateCh <- obj
	})

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	msgID := s.msgFactory.AllocateMsgID()
	seqNo := s.msgFactory.AllocateSeqNo(true)
	pingID := time.Now().UnixNano()

	sendDone := make(chan error, 1)
	go func() {
		_, err := s.Send(context.Background(), msgID, uint32(seqNo), &tg.PingRequest{PingID: pingID}, 5*time.Second)
		sendDone <- err
	}()

	<-mt.sendCh

	var container bytes.Buffer
	pong := &tg.Pong{MsgID: msgID, PingID: pingID}
	rpcResult := encodeTLObject(t, pong)
	var rpcBuf bytes.Buffer
	tg.WriteInt(&rpcBuf, tg.RPCResultTypeID)
	tg.WriteLong(&rpcBuf, msgID)
	rpcBuf.Write(rpcResult)

	update := encodeTLObject(t, &testUpdateObject{Value: 42})

	tg.WriteInt(&container, tg.MsgContainerID)
	tg.WriteInt(&container, 2)
	writeRawMTProtoMessage(&container, makeServerMsgID(), uint32(s.msgFactory.AllocateSeqNo(false)), rpcBuf.Bytes())
	writeRawMTProtoMessage(&container, makeServerMsgID(), uint32(s.msgFactory.AllocateSeqNo(false)), update)

	mt.recvCh <- makeEncryptedRawResponse(s, makeServerMsgID(), uint32(s.msgFactory.AllocateSeqNo(false)), container.Bytes())

	select {
	case err := <-sendDone:
		if err != nil {
			t.Fatalf("Send() error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Send() timed out — slow update handler blocked RPC delivery")
	}

	select {
	case <-updateCh:
	case <-time.After(2 * time.Second):
		t.Fatal("update was not delivered")
	}
}

func TestReceiveLoopNoBlockOnCallerTimeout(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	msgID := s.msgFactory.AllocateMsgID()
	seqNo := s.msgFactory.AllocateSeqNo(true)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := s.Send(ctx, msgID, uint32(seqNo), &tg.PingRequest{PingID: 1}, 50*time.Millisecond)
	if err == nil {
		t.Fatal("expected timeout error")
	}

	if s.pending.Count() != 0 {
		t.Fatalf("pending Count()=%d, want 0 after timeout", s.pending.Count())
	}
}

func TestWriteFailureCancelsPending(t *testing.T) {
	s := newSessionWithAuthKey(t)
	ft := newFailingTransport()
	s.SetTransport(ft)
	s.done = make(chan struct{})
	s.ackCh = make(chan int64, 1024)
	s.pingCbs = make(map[int64]chan struct{})
	s.sm.forceSetState(StateActive)

	ft.SetFail(fmt.Errorf("write failed"))

	msgID := s.msgFactory.AllocateMsgID()
	seqNo := s.msgFactory.AllocateSeqNo(true)

	_, err := s.Send(context.Background(), msgID, uint32(seqNo), &tg.PingRequest{PingID: 1}, time.Second)
	if err == nil {
		t.Fatal("expected error from Send with failing transport")
	}

	if s.pending.Has(msgID) {
		t.Fatal("pending handle should be removed after write failure")
	}

	close(s.done)
}

func TestRegisterBeforeWrite(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	msgID := s.msgFactory.AllocateMsgID()
	seqNo := s.msgFactory.AllocateSeqNo(true)
	pingID := time.Now().UnixNano()

	sendDone := make(chan error, 1)
	go func() {
		_, err := s.Send(context.Background(), msgID, uint32(seqNo), &tg.PingRequest{PingID: pingID}, 5*time.Second)
		sendDone <- err
	}()

	<-mt.sendCh

	if !s.pending.Has(msgID) {
		t.Fatal("pending handle should exist before response arrives")
	}

	respMsgID := makeServerMsgID()
	respSeqNo := s.msgFactory.AllocateSeqNo(false)
	pong := &tg.Pong{MsgID: msgID, PingID: pingID}
	encrypted := makeEncryptedResponse(s, respMsgID, uint32(respSeqNo), pong)
	mt.recvCh <- encrypted

	select {
	case err := <-sendDone:
		if err != nil {
			t.Fatalf("Send() error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Send() timed out")
	}
}

func TestSetWriteBreakerThreshold(t *testing.T) {
	s := newSessionWithAuthKey(t)
	s.SetWriteBreakerThreshold(5)
	if int(s.writeBreakerThreshold.Load()) != 5 {
		t.Fatalf("threshold=%d, want 5", s.writeBreakerThreshold.Load())
	}
}

func TestLockOrderingStress(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	s.pingInterval = 1 * time.Hour

	pingReady := make(chan struct{})
	go func() {
		sentData, ok := <-mt.sendCh
		if !ok {
			return
		}
		msg := unpackIncoming(sentData, s)
		if msg == nil {
			return
		}
		ping, ok := msg.Body.(*tg.PingRequest)
		if !ok {
			return
		}
		respMsgID := makeServerMsgID()
		respSeqNo := s.msgFactory.AllocateSeqNo(false)
		pong := &tg.Pong{MsgID: msg.MsgID, PingID: ping.PingID}
		encrypted := makeEncryptedResponse(s, respMsgID, uint32(respSeqNo), pong)
		mt.recvCh <- encrypted
		close(pingReady)
	}()

	err := s.Start(3 * time.Second)
	if err != nil {
		t.Fatalf("Start() error: %v", err)
	}
	<-pingReady

	var wg sync.WaitGroup
	const writers = 20
	const readers = 5
	wg.Add(writers + readers)

	for i := 0; i < writers; i++ {
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				msgID := s.msgFactory.AllocateMsgID()
				seqNo := s.msgFactory.AllocateSeqNo(true)
				_, _ = s.Send(context.Background(), msgID, uint32(seqNo), &tg.PingRequest{PingID: int64(id)*100 + int64(j)}, 50*time.Millisecond)
			}
		}(i)
	}

	for i := 0; i < readers; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_ = s.IsConnected()
				_ = s.AuthKey()
				time.Sleep(time.Millisecond)
			}
		}()
	}

	time.Sleep(20 * time.Millisecond)
	s.Stop()
	wg.Wait()
}

func TestGoleakSessionLifecycle(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)
	s.pingInterval = 1 * time.Hour

	go func() {
		sentData, ok := <-mt.sendCh
		if !ok {
			return
		}
		msg := unpackIncoming(sentData, s)
		if msg == nil {
			return
		}
		ping, ok := msg.Body.(*tg.PingRequest)
		if !ok {
			return
		}
		respMsgID := makeServerMsgID()
		respSeqNo := s.msgFactory.AllocateSeqNo(false)
		pong := &tg.Pong{MsgID: msg.MsgID, PingID: ping.PingID}
		encrypted := makeEncryptedResponse(s, respMsgID, uint32(respSeqNo), pong)
		mt.recvCh <- encrypted
	}()

	err := s.Start(3 * time.Second)
	if err != nil {
		t.Fatalf("Start() error: %v", err)
	}
	if !s.IsConnected() {
		t.Fatal("not connected after Start()")
	}

	s.Stop()
	time.Sleep(100 * time.Millisecond)

	if s.sm.State() != StateClosed {
		t.Fatalf("state=%s, want Closed", s.sm.State())
	}

	if s.pending.Count() != 0 {
		t.Fatalf("pending.Count()=%d, want 0 after Stop", s.pending.Count())
	}
}

func TestRejectAllUnblocksWaiters(t *testing.T) {
	pm := NewPendingManager()

	var handles []*CallHandle
	for i := int64(0); i < 10; i++ {
		h, err := pm.Register(i, i%2 == 0)
		if err != nil {
			t.Fatalf("Register(%d) error: %v", i, err)
		}
		handles = append(handles, h)
	}

	var wg sync.WaitGroup
	for _, h := range handles {
		wg.Add(1)
		go func(h *CallHandle) {
			defer wg.Done()
			<-h.Done()
		}(h)
	}

	pm.RejectAll(ErrSessionClosed)
	wg.Wait()

	for i, h := range handles {
		_, _, err := h.Result()
		if !errors.Is(err, ErrSessionClosed) {
			t.Fatalf("handle[%d] err=%v, want ErrSessionClosed", i, err)
		}
	}

	pm.mu.Lock()
	leaked := len(pm.pending)
	pm.mu.Unlock()
	if leaked != 0 {
		t.Fatalf("pending map has %d entries after RejectAll", leaked)
	}
}

func TestCompletedCallsFreePendingCapacity(t *testing.T) {
	pm := NewPendingManager()
	pm.SetMaxPending(5)

	for cycle := 0; cycle < 5; cycle++ {
		var handles []*CallHandle
		for i := int64(0); i < 5; i++ {
			h, err := pm.Register(int64(cycle)*5+i, false)
			if err != nil {
				t.Fatalf("cycle %d: Register(%d) error: %v", cycle, i, err)
			}
			handles = append(handles, h)
		}

		_, err := pm.Register(999, false)
		if !errors.Is(err, ErrBusy) {
			t.Fatalf("cycle %d: expected ErrBusy, got %v", cycle, err)
		}

		for _, h := range handles {
			pm.Cancel(int64(cycle)*5 + 0)
			_ = h
		}
		_ = handles

		for i := int64(0); i < 5; i++ {
			if i == 0 {
				pm.Cancel(int64(cycle)*5 + i)
			} else {
				pm.Resolve(int64(cycle)*5+i, &tg.Pong{})
			}
		}
	}
}

func TestWriteBreakerTrippedCancelsErrgroup(t *testing.T) {
	s := newSessionWithAuthKey(t)
	ft := newFailingTransport()
	s.SetTransport(ft)
	s.done = make(chan struct{})
	s.ackCh = make(chan int64, 1024)
	s.pingCbs = make(map[int64]chan struct{})
	s.sm.forceSetState(StateActive)
	s.writeBreakerThreshold.Store(2)

	parentCtx, parentCancel := context.WithCancel(context.Background())
	defer parentCancel()

	g := newErrGroup(parentCtx)
	g.Go(s.ackLoop)
	s.group = g

	ft.SetFail(fmt.Errorf("write failed"))

	// Two consecutive failures should open the breaker.
	err := s.writeEncryptedDirect(context.TODO(), make([]byte, 10), time.Second)
	if err == nil {
		t.Fatal("expected error")
	}
	err = s.writeEncryptedDirect(context.TODO(), make([]byte, 10), time.Second)
	if err == nil {
		t.Fatal("expected error")
	}

	if !s.writeBreakerOpen.Load() {
		t.Fatal("breaker should be open")
	}

	// Fail-fast: the errgroup context should be cancelled to trigger
	// immediate session shutdown + reconnect.
	select {
	case <-g.ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("errgroup context should be cancelled when breaker opens (fail-fast)")
	}

	// Subsequent writes should still get ErrWriteCircuitOpen.
	err = s.writeEncryptedDirect(context.TODO(), make([]byte, 10), time.Second)
	if !errors.Is(err, ErrWriteCircuitOpen) {
		t.Fatalf("expected ErrWriteCircuitOpen, got %v", err)
	}

	close(s.done)
}

func TestResetWriteBreaker(t *testing.T) {
	s := newSessionWithAuthKey(t)
	ft := newFailingTransport()
	s.SetTransport(ft)
	s.done = make(chan struct{})
	s.sm.forceSetState(StateActive)
	s.writeBreakerThreshold.Store(2)

	// Open the breaker.
	ft.SetFail(fmt.Errorf("write failed"))
	_ = s.writeEncryptedDirect(context.TODO(), make([]byte, 10), time.Second)
	_ = s.writeEncryptedDirect(context.TODO(), make([]byte, 10), time.Second)
	if !s.writeBreakerOpen.Load() {
		t.Fatal("breaker should be open")
	}

	// Reset should clear it.
	s.ResetWriteBreaker()
	if s.writeBreakerOpen.Load() {
		t.Fatal("breaker should be closed after reset")
	}
	if s.consecWriteFailures.Load() != 0 {
		t.Fatalf("consecWriteFailures=%d after reset", s.consecWriteFailures.Load())
	}

	// Writes should succeed again after reset.
	ft.SetFail(nil)
	err := s.writeEncryptedDirect(context.TODO(), make([]byte, 10), time.Second)
	if err != nil {
		t.Fatalf("expected success after reset, got %v", err)
	}

	close(s.done)
}

func TestUpdateQueuesSingleAck(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	updateCh := make(chan tg.TLObject, 1)
	s.SetUpdateHandler(func(obj tg.TLObject) {
		updateCh <- obj
	})

	ctx, cancel := context.WithCancel(context.Background())
	s.ackCh = make(chan int64, 1024)
	s.done = make(chan struct{})
	s.updateQueue = make(chan tg.TLObject, updateQueueCapacity)
	s.sm.forceSetState(StateActive)
	readDone := make(chan struct{})
	go func() {
		_ = s.readLoop(ctx)
		close(readDone)
	}()
	go func() { _ = s.updateLoop(ctx) }()
	defer func() {
		cancel()
		close(s.done)
		_ = mt.Close()
		<-readDone
	}()

	update := &tg.Updates{Updates: []tg.UpdateClass{}, Users: []tg.UserClass{}, Chats: []tg.ChatClass{}, Date: 12345, Seq: 1}
	serverMsgID := makeServerMsgID()
	encrypted := makeEncryptedResponse(s, serverMsgID, 1, update)
	mt.recvCh <- encrypted

	select {
	case <-updateCh:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for update")
	}

	select {
	case got := <-s.ackCh:
		if got != serverMsgID {
			t.Fatalf("ack msg_id = %d, want %d", got, serverMsgID)
		}
	default:
		t.Fatal("update acknowledgement was not queued")
	}
	select {
	case got := <-s.ackCh:
		t.Fatalf("duplicate acknowledgement queued for msg_id=%d", got)
	default:
	}
}

func TestBatchAckSentOnNonUpdates(t *testing.T) {
	s := newSessionWithAuthKey(t)
	mt := newMockTransport()
	s.SetTransport(mt)

	cleanup := startTestWorkers(s, mt)
	defer cleanup()

	ping := &tg.Pong{MsgID: 1, PingID: 42}
	serverMsgID := makeServerMsgID()
	encrypted := makeEncryptedResponse(s, serverMsgID, uint32(s.msgFactory.AllocateSeqNo(false)), ping)

	go func() {
		time.Sleep(50 * time.Millisecond)
		mt.recvCh <- encrypted
	}()

	for i := 0; i < 10; i++ {
		select {
		case data := <-mt.sendCh:
			msg, _, err := crypto.Unpack(data, s.sessionIDBytes(), s.authKey, s.authKeyID)
			if err != nil {
				continue
			}
			if msg == nil || msg.Body == nil {
				continue
			}
			ack, ok := msg.Body.(*tg.MsgsAck)
			if !ok {
				continue
			}
			for _, id := range ack.MsgIds {
				if id == serverMsgID {
					t.Fatalf("Pong should NOT trigger quick ACK (expected batched ack via ackLoop), but got immediate ack for msgID %d", id)
				}
			}
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func TestDCOptionPoolFindBest(t *testing.T) {
	pool := NewDCOptionPool(2, 16*time.Second)

	// Add 2 endpoints.
	dc1 := DataCenter{ID: 2}
	dc2 := DataCenter{ID: 2, IPv6: true}
	pool.AddOption(dc1)
	pool.AddOption(dc2)

	// Both are untested — should return one of them.
	best, err := pool.FindBest()
	if err != nil {
		t.Fatalf("FindBest: %v", err)
	}
	if best != dc1 && best != dc2 {
		t.Fatalf("FindBest returned unexpected endpoint: %v", best)
	}

	// Record success on dc1.
	pool.RecordSuccess(dc1)

	// Now dc1 is Ok, dc2 is Untested — should prefer dc1.
	best, err = pool.FindBest()
	if err != nil {
		t.Fatalf("FindBest after success: %v", err)
	}
	if best != dc1 {
		t.Fatalf("FindBest should prefer dc1 (Ok), got %v", best)
	}

	// Record failure on dc1.
	pool.RecordFailure(dc1)

	// Now dc1 is Error, dc2 is Untested — should prefer dc2.
	best, err = pool.FindBest()
	if err != nil {
		t.Fatalf("FindBest after failure: %v", err)
	}
	if best != dc2 {
		t.Fatalf("FindBest should prefer dc2 (Untested), got %v", best)
	}
}

func TestDCOptionPoolCandidates(t *testing.T) {
	pool := NewDCOptionPool(2, 100*time.Millisecond)
	dc1 := DataCenter{ID: 2}
	dc2 := DataCenter{ID: 2, IPv6: true}
	dc3 := DataCenter{ID: 3}

	pool.AddOption(dc1)
	pool.AddOption(dc2)
	pool.AddOption(dc3)
	pool.RecordSuccess(dc2)
	pool.RecordFailure(dc1)

	candidates, err := pool.Candidates(0)
	if err != nil {
		t.Fatalf("Candidates: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("Candidates len = %d, want 1 while dc1 is cooling down", len(candidates))
	}
	if candidates[0] != dc2 {
		t.Fatalf("Candidates should prefer healthy dc2 first, got %v", candidates)
	}

	dc3Candidates, err := pool.CandidatesForDC(3, 0)
	if err != nil {
		t.Fatalf("CandidatesForDC(3): %v", err)
	}
	if len(dc3Candidates) != 1 || dc3Candidates[0] != dc3 {
		t.Fatalf("CandidatesForDC(3) = %v, want [%v]", dc3Candidates, dc3)
	}

	time.Sleep(150 * time.Millisecond)
	candidates, err = pool.Candidates(0)
	if err != nil {
		t.Fatalf("Candidates after cool-down: %v", err)
	}
	if len(candidates) != 2 {
		t.Fatalf("Candidates len after cool-down = %d, want 2", len(candidates))
	}
	if candidates[1] != dc1 {
		t.Fatalf("Candidates should retry cooled-down failed endpoint last, got %v", candidates)
	}
}

func TestDataCenterDynamicAddress(t *testing.T) {
	dc := DataCenter{ID: 2, IPAddress: "203.0.113.10", PortValue: 1443}
	if got := dc.Address(); got != "203.0.113.10" {
		t.Fatalf("Address() = %q, want dynamic address", got)
	}
	if got := dc.Port(); got != 1443 {
		t.Fatalf("Port() = %d, want dynamic port", got)
	}
	if got := dc.String(); got != "DC2(203.0.113.10:1443)" {
		t.Fatalf("String() = %q", got)
	}
}

func TestDCOptionPoolCoolDown(t *testing.T) {
	pool := NewDCOptionPool(2, 100*time.Millisecond)

	dc := DataCenter{ID: 2}
	pool.AddOption(dc)

	// Record failure.
	pool.RecordFailure(dc)

	// Should fail — all endpoints in cool-down.
	_, err := pool.FindBest()
	if err == nil {
		t.Fatal("FindBest should fail when all endpoints in cool-down")
	}

	// Wait for cool-down to expire.
	time.Sleep(150 * time.Millisecond)

	// Should succeed now.
	best, err := pool.FindBest()
	if err != nil {
		t.Fatalf("FindBest after cool-down: %v", err)
	}
	if best != dc {
		t.Fatalf("FindBest returned unexpected endpoint: %v", best)
	}
}

func TestConnectionPoolGetPut(t *testing.T) {
	pool := NewConnectionPool(10 * time.Second)
	defer pool.Close()

	dc := DataCenter{ID: 2}
	conn := newMockTransport()

	// Cache miss.
	_, ok := pool.Get(2, dc)
	if ok {
		t.Fatal("Get should return false on cache miss")
	}

	// Put.
	pool.Put(2, dc, conn)

	// Cache hit.
	got, ok := pool.Get(2, dc)
	if !ok {
		t.Fatal("Get should return true on cache hit")
	}
	if got != conn {
		t.Fatal("Get returned wrong connection")
	}

	// Second get should miss (consumed).
	_, ok = pool.Get(2, dc)
	if ok {
		t.Fatal("Get should return false after consumption")
	}
	pool.Close()
	if !conn.IsConnected() {
		t.Fatal("consumed connection should be owned by caller, not closed by pool")
	}
	conn.Close()
}

func TestConnectionPoolExpiry(t *testing.T) {
	pool := NewConnectionPool(10 * time.Millisecond)
	defer pool.Close()

	dc := DataCenter{ID: 2}
	conn := newMockTransport()

	pool.Put(2, dc, conn)

	select {
	case <-conn.done:
	case <-time.After(time.Second):
		t.Fatal("expired connection was not closed automatically")
	}
	if pool.Count() != 0 {
		t.Fatalf("Count after automatic expiry = %d, want 0", pool.Count())
	}
}

func TestConnectionPoolEvict(t *testing.T) {
	pool := NewConnectionPool(10 * time.Second)
	defer pool.Close()

	dc := DataCenter{ID: 2}
	conn := newMockTransport()

	pool.Put(2, dc, conn)
	pool.Evict(2, dc)
	if conn.IsConnected() {
		t.Fatal("Evict should close the cached connection")
	}

	_, ok := pool.Get(2, dc)
	if ok {
		t.Fatal("Get should return false after Evict")
	}
}

func TestConnectionPoolPurge(t *testing.T) {
	pool := NewConnectionPool(10 * time.Second)
	defer pool.Close()

	dc := DataCenter{ID: 2}
	conn1 := newMockTransport()
	conn2 := newMockTransport()
	pool.Put(2, dc, conn1)
	pool.Put(2, DataCenter{ID: 2, IPv6: true}, conn2)

	if pool.Count() != 2 {
		t.Fatalf("Count before purge: %d, want 2", pool.Count())
	}

	pool.mu.Lock()
	for i := range pool.entries {
		pool.entries[i].CreatedAt = time.Now().Add(-time.Minute)
	}
	pool.mu.Unlock()

	purged := pool.Purge()
	if purged != 2 {
		t.Fatalf("Purge: %d, want 2", purged)
	}
	if pool.Count() != 0 {
		t.Fatalf("Count after purge: %d, want 0", pool.Count())
	}
	if conn1.IsConnected() || conn2.IsConnected() {
		t.Fatal("Purge should close expired cached connections")
	}
}

func TestConnectionPoolReplaceAndClear(t *testing.T) {
	pool := NewConnectionPool(10 * time.Second)
	dc := DataCenter{ID: 2}
	first := newMockTransport()
	second := newMockTransport()

	pool.Put(2, dc, first)
	pool.Put(2, dc, second)
	if first.IsConnected() {
		t.Fatal("replacing an endpoint should close the previous connection")
	}
	if pool.Count() != 1 {
		t.Fatalf("Count after replacement = %d, want 1", pool.Count())
	}

	pool.Clear()
	if second.IsConnected() {
		t.Fatal("Clear should close cached connections")
	}
	if pool.Count() != 0 {
		t.Fatalf("Count after Clear = %d, want 0", pool.Count())
	}

	third := newMockTransport()
	pool.Put(2, dc, third)
	if pool.Count() != 1 {
		t.Fatal("Clear should leave the pool reusable")
	}
	pool.Close()
	if third.IsConnected() {
		t.Fatal("Close should close cached connections")
	}

	fourth := newMockTransport()
	pool.Put(2, dc, fourth)
	if fourth.IsConnected() {
		t.Fatal("Put after Close should close the rejected connection")
	}
}
