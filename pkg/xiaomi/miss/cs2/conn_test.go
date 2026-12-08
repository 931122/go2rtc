package cs2

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"
)

const testTimeout = 2 * time.Second

func newTestConn(t *testing.T, isTCP bool) (*Conn, net.Conn) {
	t.Helper()

	workerEnd, testEnd := net.Pipe()

	c := &Conn{
		Conn:  workerEnd,
		isTCP: isTCP,
		channels: [4]*dataChannel{
			newDataChannel(0, 10), nil, newDataChannel(250, 100), nil,
		},
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		c.worker()
	}()

	t.Cleanup(func() {
		_ = testEnd.Close()
		_ = workerEnd.Close()

		select {
		case <-done:
		case <-time.After(testTimeout):
			t.Error("worker didn't stop")
		}
	})

	return c, testEnd
}

func writeConn(t *testing.T, conn net.Conn, b []byte) {
	t.Helper()

	if err := conn.SetDeadline(time.Now().Add(testTimeout)); err != nil {
		t.Fatal(err)
	}
	_, err := conn.Write(b)
	if err != nil {
		t.Fatal(err)
	}
}

func readConn(t *testing.T, conn net.Conn, n int) []byte {
	t.Helper()

	if err := conn.SetDeadline(time.Now().Add(testTimeout)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, n)
	_, err := io.ReadFull(conn, buf)
	if err != nil {
		t.Fatal(err)
	}
	return buf
}

func drwFrame(ch byte, seq uint16, payload []byte) []byte {
	buf := make([]byte, 8+len(payload))
	buf[0] = magic
	buf[1] = msgDrw
	buf[4] = magicDrw
	buf[5] = ch
	binary.BigEndian.PutUint16(buf[6:], seq)
	copy(buf[8:], payload)
	return buf
}

func TestWorkerUnknownChannelUDP(t *testing.T) {
	_, conn := newTestConn(t, false)

	// Channel 3 is nil in channels, channel 9 is out of its bounds.
	for i, ch := range []byte{3, 9} {
		writeConn(t, conn, drwFrame(ch, 1, []byte("junk")))

		if i == 0 {
			// First packet triggers the 1s keepalive PING.
			if want, got := []byte{magic, msgPing, 0, 0}, readConn(t, conn, 4); !bytes.Equal(got, want) {
				t.Fatalf("readConn(t, conn, 4) = %x, want %x", got, want)
			}
		}

		ack := readConn(t, conn, 10)
		if got := ack[0]; got != byte(magic) {
			t.Fatalf("ack[0] = %v, want %v", got, byte(magic))
		}
		if got := ack[1]; got != byte(msgDrwAck) {
			t.Fatalf("ack[1] = %v, want %v", got, byte(msgDrwAck))
		}
		if want, got := ch, ack[5]; got != want {
			t.Fatalf("ack[5] = %v, want %v", got, want)
		}
	}

	// Worker must still be alive after the unknown channels.
	writeConn(t, conn, []byte{magic, msgPing, 0, 0})
	if want, got := []byte{magic, msgPong, 0, 0}, readConn(t, conn, 4); !bytes.Equal(got, want) {
		t.Fatalf("readConn(t, conn, 4) = %x, want %x", got, want)
	}
}

func TestWorkerUnknownChannelTCP(t *testing.T) {
	_, conn := newTestConn(t, true)

	writeConn(t, conn, drwFrame(3, 1, []byte("junk")))

	// TCP worker sends a keepalive PING before dropping the packet.
	if want, got := []byte{magic, msgPing, 0, 0}, readConn(t, conn, 4); !bytes.Equal(got, want) {
		t.Fatalf("readConn(t, conn, 4) = %x, want %x", got, want)
	}

	// No ACK must follow: the next message is the reply to our PING.
	writeConn(t, conn, []byte{magic, msgPing, 0, 0})
	if want, got := []byte{magic, msgPong, 0, 0}, readConn(t, conn, 4); !bytes.Equal(got, want) {
		t.Fatalf("readConn(t, conn, 4) = %x, want %x", got, want)
	}
}

func TestWorkerKnownChannelUDP(t *testing.T) {
	c, conn := newTestConn(t, false)

	payload := []byte("command-payload")
	body := make([]byte, 4+len(payload))
	binary.BigEndian.PutUint32(body, uint32(len(payload)))
	copy(body[4:], payload)

	writeConn(t, conn, drwFrame(0, 0, body))

	if want, got := []byte{magic, msgPing, 0, 0}, readConn(t, conn, 4); !bytes.Equal(got, want) {
		t.Fatalf("readConn(t, conn, 4) = %x, want %x", got, want)
	}

	ack := readConn(t, conn, 10)
	if got := ack[1]; got != byte(msgDrwAck) {
		t.Fatalf("ack[1] = %v, want %v", got, byte(msgDrwAck))
	}
	if got := ack[5]; got != byte(0) {
		t.Fatalf("ack[5] = %v, want %v", got, byte(0))
	}

	got, ok := c.channels[0].Pop()
	if !ok {
		t.Fatalf("ok = false, want true")
	}
	if want, got := payload, got; !((got == nil) == (want == nil) && bytes.Equal(got, want)) {
		t.Fatalf("got = %x, want %x", got, want)
	}
}

func TestControlChannelDropsOldestWhenFull(t *testing.T) {
	ch := newDataChannel(0, 2)
	for _, msg := range []string{"m1", "m2", "m3"} {
		body := make([]byte, 4+len(msg))
		binary.BigEndian.PutUint32(body, uint32(len(msg)))
		copy(body[4:], msg)
		if err := ch.Push(body); err != nil {
			t.Fatalf("Push(%s): %v", msg, err)
		}
	}

	got1, ok := ch.Pop()
	if !ok || !bytes.Equal(got1, []byte("m2")) {
		t.Fatalf("got1 = %q ok=%v, want m2", got1, ok)
	}

	got2, ok := ch.Pop()
	if !ok || !bytes.Equal(got2, []byte("m3")) {
		t.Fatalf("got2 = %q ok=%v, want m3", got2, ok)
	}
}

func TestWriteCommandAckConcurrentNoRace(t *testing.T) {
	c, conn := newTestConn(t, false)

	// Simulate rapid ACK replies from peer while WriteCommand is called concurrently.
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 256)
		for i := 0; i < 10; i++ {
			_, err := conn.Read(buf)
			if err != nil {
				return
			}
			writeConn(t, conn, []byte{magic, msgDrwAck, 0, 6, magicDrw, 0, 0, 1, 0, byte(i)})
		}
	}()

	for i := 0; i < 10; i++ {
		if err := c.WriteCommand(0x112, []byte(`{"operation":1}`)); err != nil {
			t.Fatalf("WriteCommand(%d): %v", i, err)
		}
	}
	<-done
}
