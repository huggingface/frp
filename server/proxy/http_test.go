package proxy

import (
	"io"
	"net"
	"testing"
	"time"

	frpIo "github.com/fatedier/golib/io"
)

// TestWithCompressionClosedConnDoesNotReadNextConn checks that a goroutine that
// still reads a closed work connection cannot get the data of the next work
// connection. frpIo.WithCompression put the snappy reader of a closed
// connection into a sync.Pool, the next connection took it, and the old reader
// then decrypted the new connection with its AES-CFB stream.
func TestWithCompressionClosedConnDoesNotReadNextConn(t *testing.T) {
	wrap := func(c net.Conn) io.ReadWriteCloser {
		rwc, err := frpIo.WithEncryption(c, []byte("token"))
		if err != nil {
			t.Fatal(err)
		}
		return withCompression(rwc)
	}
	buf := make([]byte, 64)

	for i := 0; i < 20; i++ {
		a1, a2 := net.Pipe()
		oldConn, oldPeer := wrap(a1), wrap(a2)
		go func() { _, _ = oldPeer.Write([]byte("old")) }()
		n, err := oldConn.Read(buf)
		if err != nil || string(buf[:n]) != "old" {
			t.Fatalf("read on the first connection: %q, %v", buf[:n], err)
		}
		oldConn.Close()

		b1, b2 := net.Pipe()
		_ = b1.SetReadDeadline(time.Now().Add(5 * time.Second))
		newConn, newPeer := wrap(b1), wrap(b2)
		go func() { _, _ = newPeer.Write([]byte("new")) }()

		// A late read on the closed connection must fail, not return "new".
		if n, err := oldConn.Read(buf); err == nil || n > 0 {
			t.Fatalf("read on the closed connection returned %q, %v", buf[:n], err)
		}
		n, err = newConn.Read(buf)
		if err != nil || string(buf[:n]) != "new" {
			t.Fatalf("read on the second connection: %q, %v", buf[:n], err)
		}

		oldPeer.Close()
		newConn.Close()
		newPeer.Close()
	}
}
