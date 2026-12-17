package cs2

import (
	"bytes"
	"encoding/binary"
	"testing"
)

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
