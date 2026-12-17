package miss

import (
	"bytes"
	"encoding/binary"
	"math/bits"
	"sync"

	"github.com/AlexxIT/go2rtc/pkg/xiaomi/crypto"
)

type producerExt struct {
	mu        sync.Mutex
	onClose   func()
	closeOnce sync.Once
	motorResp []byte
}

var producerExts sync.Map // map[*Producer]*producerExt

func (p *Producer) extState(create bool) *producerExt {
	if v, ok := producerExts.Load(p); ok {
		return v.(*producerExt)
	}
	if !create {
		return nil
	}
	v, _ := producerExts.LoadOrStore(p, &producerExt{})
	return v.(*producerExt)
}

func (p *Producer) Client() *Client {
	return p.client
}

func (p *Producer) OnClose(fn func()) {
	st := p.extState(true)
	st.mu.Lock()
	st.onClose = fn
	st.mu.Unlock()
}

func (p *Producer) triggerClose() {
	st := p.extState(false)
	if st == nil {
		return
	}
	st.closeOnce.Do(func() {
		st.mu.Lock()
		fn := st.onClose
		st.onClose = nil
		st.mu.Unlock()
		producerExts.Delete(p)
		if fn != nil {
			fn()
		}
	})
}

func (p *Producer) LastMotorResp() []byte {
	st := p.extState(false)
	if st == nil {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return bytes.Clone(st.motorResp)
}

func (p *Producer) handleControlCmd(cmd uint32, data []byte) {
	if cmd == cmdEncoded || bits.ReverseBytes32(cmd) == cmdEncoded {
		if len(data) < 8 || p.client == nil || len(p.client.key) != 32 {
			return
		}
		dec, err := crypto.Decode(data, p.client.key)
		if err != nil || len(dec) <= 4 {
			return
		}
		innerBE := binary.BigEndian.Uint32(dec[:4])
		innerLE := binary.LittleEndian.Uint32(dec[:4])
		if innerBE == cmdMotorRes || innerLE == cmdMotorRes {
			st := p.extState(true)
			st.mu.Lock()
			st.motorResp = bytes.Clone(bytes.TrimRight(dec[4:], "\x00"))
			st.mu.Unlock()
		}
		return
	}
	if cmd == cmdMotorRes || bits.ReverseBytes32(cmd) == cmdMotorRes {
		st := p.extState(true)
		st.mu.Lock()
		st.motorResp = bytes.Clone(bytes.TrimRight(data, "\x00"))
		st.mu.Unlock()
	}
}

// startControlDrain drains incoming control messages (e.g. 0x0113 motor resp, 0x0114 network status)
// so ch0 never stalls the CS2 worker loop, while caching the latest motor response.
func (p *Producer) startControlDrain() {
	if p.client == nil {
		return
	}
	go func() {
		for {
			cmd, data, err := p.client.ReadCommand()
			if err != nil {
				return
			}
			p.handleControlCmd(cmd, data)
		}
	}()
}

// MotorControl sends a raw JSON motor/PTZ payload via MISS cmdMotorReq (0x0112).
func (c *Client) MotorControl(payload []byte) error {
	data := binary.BigEndian.AppendUint32(nil, cmdMotorReq)
	data = append(data, payload...)
	return c.WriteCommand(data)
}
