package transport

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"net"
	"net/url"
	"time"

	"github.com/mtgo-labs/mtgo/internal/crypto"
)

// WrapObfuscatedWS wraps an already-connected WebSocket bytestream with the
// MTProto obfuscated2 framing layer (initiator mode, 0xEE marker).
//
// This is intended for custom WebSocket dialers that obtain the underlying
// stream themselves (e.g. a browser WebSocket via syscall/js in GOOS=js builds,
// which performs its own TLS and HTTP upgrade) and only need the obfuscation
// layer applied on top. The returned net.Conn is suitable for use with
// NewTCPIntermediateNoHeader.
//
// On error the connection is closed; on success the caller owns the returned
// conn.
func WrapObfuscatedWS(conn net.Conn) (net.Conn, error) {
	obfsConn, err := dialObfuscated2(conn, 0xEE)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return &wsConnCloser{Conn: obfsConn}, nil
}

// DialWebsocket connects to addr over the WebSocket transport and returns a
// net.Conn carrying obfuscated2-framed MTProto payloads.
func DialWebsocket(ctx context.Context, addr string) (net.Conn, error) {
	rawConn, err := dialWebsocketTCP(ctx, addr)
	if err != nil {
		return nil, err
	}

	wsConn, err := wsDial(rawConn, addr)
	if err != nil {
		rawConn.Close()
		return nil, fmt.Errorf("ws: dial: %w", err)
	}

	return WrapObfuscatedWS(wsConn)
}

func dialWebsocketTCP(ctx context.Context, addr string) (net.Conn, error) {
	u, err := url.Parse(addr)
	if err != nil {
		return nil, fmt.Errorf("ws: parse addr: %w", err)
	}

	host := u.Hostname()
	port := u.Port()
	if port == "" {
		if u.Scheme == "wss" {
			port = "443"
		} else {
			port = "80"
		}
	}
	addrHost := net.JoinHostPort(host, port)

	if u.Scheme == "wss" {
		// Use tls.Dialer.DialContext so ctx governs both the TCP connect and the
		// TLS handshake; tls.DialWithDialer ignores ctx and can block for up to
		// the dialer's Timeout even after the session is closed.
		d := &tls.Dialer{
			NetDialer: &net.Dialer{
				Timeout:   30 * time.Second,
				KeepAlive: 30 * time.Second,
			},
			Config: &tls.Config{
				ServerName: host,
				MinVersion: tls.VersionTLS12,
			},
		}
		conn, err := d.DialContext(ctx, "tcp", addrHost)
		if err != nil {
			return nil, fmt.Errorf("ws: tls dial: %w", err)
		}
		_ = SetTCPNoDelay(conn, true)
		return conn, nil
	}

	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addrHost)
	if err != nil {
		return nil, err
	}
	_ = SetTCPNoDelay(conn, true)
	return conn, nil
}

type wsConnCloser struct {
	net.Conn
}

type obfsConn struct {
	net.Conn
	enc     *crypto.CTRCipher
	dec     *crypto.CTRCipher
	readBuf []byte
}

func (c *obfsConn) Read(p []byte) (int, error) {
	if cap(c.readBuf) < len(p) {
		c.readBuf = make([]byte, len(p))
	}
	buf := c.readBuf[:len(p)]
	n, err := c.Conn.Read(buf)
	if n > 0 {
		c.dec.ProcessTo(buf[:n], p[:n])
	}
	return n, err
}

func (c *obfsConn) Write(p []byte) (int, error) {
	encrypted := c.enc.Process(p)
	if _, err := c.Conn.Write(encrypted); err != nil {
		return 0, err
	}
	return len(p), nil
}

func dialObfuscated2(conn net.Conn, marker byte) (*obfsConn, error) {
	nonce := make([]byte, 64)
	for {
		if _, err := rand.Read(nonce); err != nil {
			return nil, fmt.Errorf("obfuscated2: generate nonce: %w", err)
		}
		if invalidObfuscated2Nonce(nonce) {
			continue
		}
		break
	}

	nonce[56] = marker
	nonce[57] = marker
	nonce[58] = marker
	nonce[59] = marker

	encKey := make([]byte, 32)
	encIV := make([]byte, 16)
	copy(encKey, nonce[8:40])
	copy(encIV, nonce[40:56])

	reversed := make([]byte, 48)
	for i := 0; i < 48; i++ {
		reversed[i] = nonce[55-i]
	}
	decKey := make([]byte, 32)
	decIV := make([]byte, 16)
	copy(decKey, reversed[0:32])
	copy(decIV, reversed[32:48])

	enc, err := crypto.NewCTRCipher(encKey, encIV)
	if err != nil {
		return nil, fmt.Errorf("obfuscated2: create enc cipher: %w", err)
	}
	dec, err := crypto.NewCTRCipher(decKey, decIV)
	if err != nil {
		return nil, fmt.Errorf("obfuscated2: create dec cipher: %w", err)
	}

	encrypted := enc.Process(nonce)
	copy(nonce[56:64], encrypted[56:64])

	if _, err := conn.Write(nonce); err != nil {
		return nil, fmt.Errorf("obfuscated2: write nonce: %w", err)
	}

	return &obfsConn{Conn: conn, enc: enc, dec: dec}, nil
}

func invalidObfuscated2Nonce(nonce []byte) bool {
	if len(nonce) < 8 {
		return true
	}
	if nonce[0] == 0xEF {
		return true
	}

	prefix := binary.LittleEndian.Uint32(nonce[:4])
	switch prefix {
	case 0x02010316, 0xDDDDDDDD, 0xEEEEEEEE,
		0x54534F50, 0x20544547, 0x44414548, 0x4954504F:
		return true
	}

	return nonce[4] == 0 && nonce[5] == 0 && nonce[6] == 0 && nonce[7] == 0
}
