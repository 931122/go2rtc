package miss

import (
	"encoding/binary"
	"math/bits"
	"sync/atomic"
	"testing"

	"github.com/AlexxIT/go2rtc/pkg/xiaomi/crypto"
)

func TestHandleControlCmdShortPacketNoPanic(t *testing.T) {
	key := make([]byte, 32)
	p := &Producer{client: &Client{key: key}}

	p.handleControlCmd(cmdEncoded, nil)
	p.handleControlCmd(cmdEncoded, []byte{1, 2, 3, 4, 5, 6, 7})
	p.handleControlCmd(bits.ReverseBytes32(cmdEncoded), []byte{1, 2})

	if got := p.LastMotorResp(); len(got) != 0 {
		t.Fatalf("expected empty motorResp, got %q", got)
	}
}

func TestHandleControlCmdMotorResp(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	p := &Producer{client: &Client{key: key}}

	want := `{"ret":0,"angle":120,"elevation":15}`
	plain := binary.BigEndian.AppendUint32(nil, cmdMotorRes)
	plain = append(plain, want...)
	plain = append(plain, 0)
	enc, err := crypto.Encode(plain, key)
	if err != nil {
		t.Fatal(err)
	}
	p.handleControlCmd(bits.ReverseBytes32(cmdEncoded), enc)
	if got := string(p.LastMotorResp()); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	want2 := `{"ret":0}`
	p.handleControlCmd(cmdMotorRes, append([]byte(want2), 0))
	if got := string(p.LastMotorResp()); got != want2 {
		t.Fatalf("got %q, want %q", got, want2)
	}
}

func TestProducerOnCloseOnce(t *testing.T) {
	p := &Producer{client: &Client{}}
	var called atomic.Int32
	p.OnClose(func() {
		called.Add(1)
	})
	p.triggerClose()
	p.triggerClose()
	if got := called.Load(); got != 1 {
		t.Fatalf("expected OnClose called once, got %d", got)
	}
}
