package cs2

// pushDropOldestIfControl prevents a full control channel (pushSize == 0) from stalling the CS2 worker loop.
func (c *dataChannel) pushDropOldestIfControl(item []byte) {
	if c.pushSize != 0 {
		return
	}
	select {
	case <-c.popBuf:
	default:
	}
	select {
	case c.popBuf <- item:
	default:
	}
}
