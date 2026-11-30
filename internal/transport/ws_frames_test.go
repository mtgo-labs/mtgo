package transport

import (
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"
)

// writeServerFrame writes one WebSocket frame the way a server sends it:
// unmasked, with FIN set as asked.
func writeServerFrame(t *testing.T, w io.Writer, op byte, fin bool, payload []byte) {
	t.Helper()
	first := op
	if fin {
		first |= wsFin
	}
	n := len(payload)
	var hdr []byte
	switch {
	case n <= 125:
		hdr = append(hdr, first, byte(n))
	case n <= 65535:
		hdr = append(hdr, first, wsLen16, byte(n>>8), byte(n))
	default:
		hdr = append(hdr, first, wsLen64)
		hdr = binary.BigEndian.AppendUint64(hdr, uint64(n))
	}
	if _, err := w.Write(append(hdr, payload...)); err != nil {
		t.Errorf("write frame: %v", err)
	}
}

// A fragmented message is assembled across continuation frames; interleaved
// control frames do not disturb it. Continuation frames used to be dropped
// silently, truncating the message.
func TestWSReadAssemblesFragmentedMessage(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	c := newWSConn(client, nil)

	go func() {
		defer server.Close()
		writeServerFrame(t, server, wsOpBinary, false, []byte("hello"))
		writeServerFrame(t, server, wsOpPing, true, []byte("p"))
		pong := make([]byte, 2+4+1) // masked pong: header, mask, payload
		if _, err := io.ReadFull(server, pong); err != nil {
			t.Errorf("read pong: %v", err)
			return
		}
		writeServerFrame(t, server, wsOpContinuation, false, []byte(" wo"))
		writeServerFrame(t, server, wsOpContinuation, true, []byte("rld"))
	}()

	buf := make([]byte, 64)
	n, err := c.Read(buf)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if string(buf[:n]) != "hello world" {
		t.Fatalf("message = %q, want hello world", buf[:n])
	}
}

// A continuation frame without a fragmented message in progress is a
// protocol violation, not a frame to skip.
func TestWSReadRejectsStrayContinuation(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	c := newWSConn(client, nil)

	go func() {
		defer server.Close()
		writeServerFrame(t, server, wsOpContinuation, true, []byte("x"))
	}()

	if _, err := c.Read(make([]byte, 8)); err == nil {
		t.Fatal("Read accepted a stray continuation frame")
	}
}

// The close frame's write is bounded, so Close finishes even when the peer
// stopped reading.
func TestWSCloseBoundsTheCloseFrameWrite(t *testing.T) {
	client, server := net.Pipe() // nothing ever reads server's side
	defer server.Close()
	c := newWSConn(client, nil)
	c.controlWriteTimeout = 50 * time.Millisecond

	started := time.Now()
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("Close took %v on a black-holed connection", elapsed)
	}
}

// The upgrade handshake is bounded: a server that accepts the TCP connection
// and then goes quiet must not hang the dial.
func TestWSDialTimesOutOnSilentServer(t *testing.T) {
	old := wsHandshakeTimeout
	wsHandshakeTimeout = 150 * time.Millisecond
	defer func() { wsHandshakeTimeout = old }()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	go func() {
		conn, _ := ln.Accept()
		if conn != nil {
			time.Sleep(500 * time.Millisecond) // outlive the handshake budget
			conn.Close()
		}
	}()

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	started := time.Now()
	if _, err = wsDial(conn, "ws://"+ln.Addr().String()+"/ws"); err == nil {
		t.Fatal("wsDial succeeded against a silent server")
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("wsDial took %v against a silent server", elapsed)
	}
}
