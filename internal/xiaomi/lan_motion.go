package xiaomi

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AlexxIT/go2rtc/internal/api"
	ionvif "github.com/AlexxIT/go2rtc/internal/onvif"
	"github.com/AlexxIT/go2rtc/internal/streams"
)

const (
	lanMotionPollInterval = 2 * time.Second
	lanMotionHoldDuration = 6 * time.Second
)

type lanMotionDevice struct {
	did     string
	ip      string
	model   string
	userID  string
	region  string
	streams []string

	mu           sync.RWMutex
	lanPoll      bool
	tokenHex     string
	peopleNumber int
	motion       bool
	lanOK        bool
	lastError    string
	lastEvent    string
	holdUntil    time.Time
	holdTimer    *time.Timer
	holdGen      uint64
	lastHumanAt  time.Time
	lastPoll     time.Time
	lastChange   time.Time
	reqID        atomic.Int32
}

type lanMotionStatus struct {
	DID          string   `json:"did"`
	IP           string   `json:"ip"`
	Model        string   `json:"model"`
	Streams      []string `json:"streams"`
	LanPoll      bool     `json:"lan_poll"`
	PeopleNumber int      `json:"people_number"`
	Motion       bool     `json:"motion"`
	LanOK        bool     `json:"lan_ok"`
	LastEvent    string   `json:"last_event,omitempty"`
	LastError    string   `json:"last_error,omitempty"`
	LastPoll     string   `json:"last_poll,omitempty"`
	LastChange   string   `json:"last_change,omitempty"`
}

var (
	lanMotionMu      sync.RWMutex
	lanMotionDevices = map[string]*lanMotionDevice{}
)

func shouldPollLANMotion(q url.Values) bool {
	v := strings.ToLower(strings.TrimSpace(q.Get("lan_motion")))
	return v == "1" || v == "true"
}

func startLANMotionMonitors() {
	discovered := discoverLANMotionDevices()
	if len(discovered) == 0 {
		return
	}

	lanMotionMu.Lock()
	for did, dev := range discovered {
		if _, exists := lanMotionDevices[did]; exists {
			continue
		}
		lanMotionDevices[did] = dev
		if dev.lanPoll {
			go dev.run()
		} else {
			ionvif.PublishMotionEvent(dev.streams, false)
			log.Info().
				Str("did", dev.did).
				Str("ip", dev.ip).
				Str("model", dev.model).
				Strs("streams", dev.streams).
				Msg("[xiaomi] external motion receiver registered (LAN polling disabled; set lan_motion=1 to enable)")
		}
	}
	lanMotionMu.Unlock()
}

func discoverLANMotionDevices() map[string]*lanMotionDevice {
	res := map[string]*lanMotionDevice{}
	for _, streamName := range streams.GetAllNames() {
		rawURL, ok := findUnderlyingXiaomiURL(streamName, map[string]bool{}, 0)
		if !ok {
			continue
		}
		rawURL, _, _ = strings.Cut(rawURL, "#")
		u, err := url.Parse(rawURL)
		if err != nil || u.User == nil {
			continue
		}
		q := u.Query()
		did := q.Get("did")
		model := q.Get("model")
		ip := u.Hostname()
		if did == "" || ip == "" {
			continue
		}
		region, _ := u.User.Password()
		dev, ok := res[did]
		if !ok {
			dev = &lanMotionDevice{
				did:    did,
				ip:     ip,
				model:  model,
				userID: u.User.Username(),
				region: region,
			}
			res[did] = dev
		}
		if shouldPollLANMotion(q) {
			dev.lanPoll = true
		}
		dev.streams = append(dev.streams, streamName)
	}
	for _, dev := range res {
		sort.Strings(dev.streams)
	}
	return res
}

func findUnderlyingXiaomiURL(streamName string, visited map[string]bool, depth int) (string, bool) {
	if streamName == "" || depth > 4 || visited[streamName] {
		return "", false
	}
	visited[streamName] = true
	st := streams.Get(streamName)
	if st == nil {
		return "", false
	}
	sources := st.Sources()
	for _, src := range sources {
		if strings.HasPrefix(src, "xiaomi://") {
			return src, true
		}
	}
	for _, src := range sources {
		if m := reLocalRTSPRef.FindStringSubmatch(src); len(m) == 2 {
			if u, ok := findUnderlyingXiaomiURL(m[1], visited, depth+1); ok {
				return u, true
			}
		}
		if rest, ok := strings.CutPrefix(src, "ffmpeg:"); ok {
			ref, _, _ := strings.Cut(rest, "#")
			if u, ok := findUnderlyingXiaomiURL(ref, visited, depth+1); ok {
				return u, true
			}
		}
	}
	return "", false
}

func (d *lanMotionDevice) ensureToken() (string, error) {
	d.mu.RLock()
	tok := d.tokenHex
	d.mu.RUnlock()
	if tok != "" {
		return tok, nil
	}

	// Fetch device LAN token from cloud ONCE and cache in memory; never polled again.
	const params = `{"getVirtualModel":false,"getHuamiDevices":0}`
	res, err := cloudRequest(d.userID, d.region, "/home/device_list", params)
	if err != nil {
		return "", err
	}
	var dl struct {
		List []struct {
			DID   string `json:"did"`
			Token string `json:"token"`
		} `json:"list"`
	}
	if err = json.Unmarshal(res, &dl); err != nil {
		return "", err
	}
	for _, item := range dl.List {
		if item.DID == d.did && len(item.Token) == 32 {
			d.mu.Lock()
			d.tokenHex = item.Token
			d.mu.Unlock()
			return item.Token, nil
		}
	}
	return "", fmt.Errorf("xiaomi: device token not found for did=%s", d.did)
}

func (d *lanMotionDevice) run() {
	log.Info().Str("did", d.did).Str("ip", d.ip).Str("model", d.model).Strs("streams", d.streams).Msg("[xiaomi] LAN miio human-motion monitor started")

	// Seed initial false state in ONVIF event manager.
	ionvif.PublishMotionEvent(d.streams, false)

	failCount := 0
	for {
		tok, err := d.ensureToken()
		if err != nil {
			d.recordError(err)
			time.Sleep(15 * time.Second)
			continue
		}

		count, err := d.queryPeopleNumber(tok)
		if err != nil {
			failCount++
			d.recordError(err)
			if failCount >= 10 {
				// Device token may have rotated after re-pairing; clear cache once to self-heal.
				d.clearToken()
				failCount = 0
			}
			sleep := lanMotionPollInterval
			if failCount >= 3 {
				sleep = 5 * time.Second
			}
			time.Sleep(sleep)
			continue
		}

		failCount = 0
		d.updatePeopleNumber(count, time.Now().UTC())
		time.Sleep(lanMotionPollInterval)
	}
}

func (d *lanMotionDevice) clearToken() {
	d.mu.Lock()
	d.tokenHex = ""
	d.mu.Unlock()
}

func (d *lanMotionDevice) recordError(err error) {
	d.mu.Lock()
	d.lanOK = false
	d.lastError = err.Error()
	d.lastPoll = time.Now().UTC()
	d.mu.Unlock()
}

func (d *lanMotionDevice) updatePeopleNumber(count int, now time.Time) {
	d.mu.Lock()
	d.peopleNumber = count
	d.lanOK = true
	d.lastError = ""
	d.lastPoll = now

	prev := d.motion
	next := prev
	if count > 0 {
		d.lastHumanAt = now
		d.lastEvent = "people_motion"
		next = true
	} else if prev && now.Sub(d.lastHumanAt) >= lanMotionHoldDuration && !now.Before(d.holdUntil) {
		next = false
	}

	changed := next != prev
	if changed {
		d.motion = next
		d.lastChange = now
	}
	streamsCopy := append([]string(nil), d.streams...)
	d.mu.Unlock()

	if changed {
		log.Info().Str("did", d.did).Int("people", count).Bool("motion", next).Msg("[xiaomi] LAN human motion state changed")
		ionvif.PublishMotionEvent(streamsCopy, next)
	}
}

func (d *lanMotionDevice) setExternalMotion(active bool, eventName string, hold time.Duration) {
	now := time.Now().UTC()
	d.mu.Lock()
	if d.holdTimer != nil {
		d.holdTimer.Stop()
		d.holdTimer = nil
	}
	d.holdGen++
	gen := d.holdGen
	d.motion = active
	if active {
		if hold <= 0 {
			hold = 10 * time.Second
		}
		if hold > 5*time.Minute {
			hold = 5 * time.Minute
		}
		d.holdUntil = now.Add(hold)
		d.lastHumanAt = now
		if eventName != "" {
			d.lastEvent = eventName
		} else {
			d.lastEvent = "external"
		}
		d.holdTimer = time.AfterFunc(hold, func() {
			d.expireExternalMotion(gen)
		})
	} else {
		d.holdUntil = time.Time{}
	}
	d.lastChange = now
	streamsCopy := append([]string(nil), d.streams...)
	d.mu.Unlock()

	log.Info().Str("did", d.did).Bool("motion", active).Str("event", eventName).Msg("[xiaomi] external motion event triggered")
	ionvif.PublishMotionEvent(streamsCopy, active)
}

func (d *lanMotionDevice) expireExternalMotion(gen uint64) {
	now := time.Now().UTC()
	d.mu.Lock()
	if !d.motion || d.holdGen != gen {
		d.mu.Unlock()
		return
	}
	if d.lanPoll && d.peopleNumber > 0 {
		d.mu.Unlock()
		return
	}
	d.motion = false
	d.holdTimer = nil
	d.holdUntil = time.Time{}
	d.lastChange = now
	streamsCopy := append([]string(nil), d.streams...)
	d.mu.Unlock()

	log.Info().Str("did", d.did).Msg("[xiaomi] external motion event hold expired")
	ionvif.PublishMotionEvent(streamsCopy, false)
}

func (d *lanMotionDevice) status() lanMotionStatus {
	d.mu.RLock()
	defer d.mu.RUnlock()
	st := lanMotionStatus{
		DID:          d.did,
		IP:           d.ip,
		Model:        d.model,
		Streams:      append([]string(nil), d.streams...),
		LanPoll:      d.lanPoll,
		PeopleNumber: d.peopleNumber,
		Motion:       d.motion,
		LanOK:        d.lanOK,
		LastEvent:    d.lastEvent,
		LastError:    d.lastError,
	}
	if !d.lastPoll.IsZero() {
		st.LastPoll = d.lastPoll.Format(time.RFC3339)
	}
	if !d.lastChange.IsZero() {
		st.LastChange = d.lastChange.Format(time.RFC3339)
	}
	return st
}

func (d *lanMotionDevice) queryPeopleNumber(tokenHex string) (int, error) {
	id := d.reqID.Add(1)
	if id <= 0 || id > 1000000 {
		d.reqID.Store(1)
		id = 1
	}
	reqJSON := fmt.Sprintf(`{"id":%d,"method":"get_properties","params":[{"did":"%s","siid":8,"piid":14}]}`, id, d.did)
	respJSON, err := miioLANCall(d.ip, tokenHex, reqJSON)
	if err != nil {
		return 0, err
	}
	return parsePeopleNumberResp(respJSON)
}

func parsePeopleNumberResp(respJSON []byte) (int, error) {
	var resp struct {
		Result []struct {
			SIID  int `json:"siid"`
			PIID  int `json:"piid"`
			Value int `json:"value"`
			Code  int `json:"code"`
		} `json:"result"`
	}
	if err := json.Unmarshal(respJSON, &resp); err != nil {
		return 0, err
	}
	for _, r := range resp.Result {
		if r.SIID == 8 && r.PIID == 14 {
			if r.Code != 0 {
				return 0, fmt.Errorf("miio prop 8.14 code=%d", r.Code)
			}
			return r.Value, nil
		}
	}
	return 0, fmt.Errorf("miio prop 8.14 missing in response")
}

func miioMD5(parts ...[]byte) []byte {
	h := md5.New()
	for _, p := range parts {
		h.Write(p)
	}
	return h.Sum(nil)
}

func miioPKCS7Pad(b []byte) []byte {
	n := aes.BlockSize - (len(b) % aes.BlockSize)
	return append(b, bytes.Repeat([]byte{byte(n)}, n)...)
}

func miioPKCS7Unpad(b []byte) []byte {
	if len(b) == 0 {
		return b
	}
	n := int(b[len(b)-1])
	if n > 0 && n <= aes.BlockSize && n <= len(b) {
		return b[:len(b)-n]
	}
	return b
}

var miioHelloPacket = []byte{
	0x21, 0x31, 0x00, 0x20,
	0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
	0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
	0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
	0xff, 0xff, 0xff, 0xff,
}

func miioLANCall(ip, tokenHex, reqJSON string) ([]byte, error) {
	return miioLANCallTimeout(ip, tokenHex, reqJSON, 2*time.Second)
}

func miioLANCallTimeout(ip, tokenHex, reqJSON string, timeout time.Duration) ([]byte, error) {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	tok, err := hex.DecodeString(tokenHex)
	if err != nil || len(tok) != 16 {
		return nil, fmt.Errorf("miio: invalid token length")
	}
	key := miioMD5(tok)
	iv := miioMD5(key, tok)

	conn, err := net.DialTimeout("udp4", net.JoinHostPort(ip, "54321"), timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	if _, err = conn.Write(miioHelloPacket); err != nil {
		return nil, err
	}
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil || n < 32 {
		return nil, fmt.Errorf("miio: hello failed: %w", err)
	}
	devID := binary.BigEndian.Uint32(buf[8:12])
	stamp := binary.BigEndian.Uint32(buf[12:16])

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	plain := miioPKCS7Pad([]byte(reqJSON))
	enc := make([]byte, len(plain))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(enc, plain)

	pkt := make([]byte, 32+len(enc))
	binary.BigEndian.PutUint16(pkt[0:2], 0x2131)
	binary.BigEndian.PutUint16(pkt[2:4], uint16(len(pkt)))
	binary.BigEndian.PutUint32(pkt[8:12], devID)
	binary.BigEndian.PutUint32(pkt[12:16], stamp+1)
	copy(pkt[16:32], tok)
	copy(pkt[32:], enc)
	copy(pkt[16:32], miioMD5(pkt))

	if _, err = conn.Write(pkt); err != nil {
		return nil, err
	}
	n, err = conn.Read(buf)
	if err != nil || n <= 32 {
		return nil, fmt.Errorf("miio: response failed: %w", err)
	}
	payloadLen := n - 32
	if payloadLen%aes.BlockSize != 0 {
		return nil, fmt.Errorf("miio: invalid encrypted payload size %d", payloadLen)
	}
	dec := make([]byte, payloadLen)
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(dec, buf[32:n])
	return bytes.TrimRight(miioPKCS7Unpad(dec), "\x00"), nil
}

func apiXiaomiEvents(w http.ResponseWriter, r *http.Request) {
	did := r.URL.Query().Get("did")

	switch r.Method {
	case http.MethodGet:
		lanMotionMu.RLock()
		if did != "" {
			dev := lanMotionDevices[did]
			lanMotionMu.RUnlock()
			if dev == nil {
				http.Error(w, "device not monitored", http.StatusNotFound)
				return
			}
			api.ResponseJSON(w, dev.status())
			return
		}
		list := make([]lanMotionStatus, 0, len(lanMotionDevices))
		for _, dev := range lanMotionDevices {
			list = append(list, dev.status())
		}
		lanMotionMu.RUnlock()
		sort.Slice(list, func(i, j int) bool { return list[i].DID < list[j].DID })
		api.ResponseJSON(w, map[string]any{"devices": list})

	case http.MethodPost:
		if did == "" {
			http.Error(w, "missing did", http.StatusBadRequest)
			return
		}
		lanMotionMu.RLock()
		dev := lanMotionDevices[did]
		lanMotionMu.RUnlock()
		if dev == nil {
			http.Error(w, "device not monitored", http.StatusNotFound)
			return
		}
		m := strings.ToLower(r.URL.Query().Get("motion"))
		if m != "true" && m != "false" && m != "1" && m != "0" {
			http.Error(w, "invalid motion param (use true or false)", http.StatusBadRequest)
			return
		}
		active := m == "true" || m == "1"
		eventName := strings.TrimSpace(r.URL.Query().Get("event"))
		if len(eventName) > 64 {
			eventName = eventName[:64]
		}
		var hold time.Duration
		if holdSec := r.URL.Query().Get("hold"); holdSec != "" {
			if sec, err := time.ParseDuration(holdSec + "s"); err == nil && sec > 0 {
				hold = sec
			}
		}
		dev.setExternalMotion(active, eventName, hold)
		api.ResponseJSON(w, dev.status())

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
