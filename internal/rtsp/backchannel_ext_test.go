package rtsp

import (
	"bufio"
	"io"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/AlexxIT/go2rtc/internal/streams"
	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/rtsp"
	"github.com/AlexxIT/go2rtc/pkg/tcp"
)

type mockBackchannelProducer struct {
	core.Connection
}

func (m *mockBackchannelProducer) GetTrack(media *core.Media, codec *core.Codec) (*core.Receiver, error) {
	return core.NewReceiver(media, codec), nil
}

func (m *mockBackchannelProducer) AddTrack(media *core.Media, codec *core.Codec, track *core.Receiver) error {
	sender := core.NewSender(media, codec)
	sender.HandleRTP(track)
	m.Senders = append(m.Senders, sender)
	return nil
}

func (m *mockBackchannelProducer) Start() error {
	return nil
}

func TestONVIFBackchannelHeaderAndMedia(t *testing.T) {
	req := &tcp.Request{
		Header: map[string][]string{
			"Require": {"www.onvif.org/ver20/backchannel"},
		},
	}
	if !hasONVIFBackchannelHeader(req) {
		t.Fatal("expected ONVIF backchannel header to be detected")
	}
	if hasONVIFBackchannelHeader(&tcp.Request{}) {
		t.Fatal("empty request must not trigger ONVIF backchannel")
	}

	m := onvifBackchannelMedia()
	if m.Kind != core.KindAudio || m.Direction != core.DirectionRecvonly || len(m.Codecs) == 0 {
		t.Fatalf("unexpected backchannel media: %+v", m)
	}
	if m.Codecs[0].Name != core.CodecPCMU || m.Codecs[0].ClockRate != 8000 || m.Codecs[0].PayloadType != 0 {
		t.Fatalf("expected PCMU/8000 PT=0 first, got %+v", m.Codecs[0])
	}
}

func TestRTSPServerONVIFBackchannelNegotiation(t *testing.T) {
	const scheme = "mockonvifbc"
	streams.HandleFunc(scheme, func(string) (core.Producer, error) {
		return &mockBackchannelProducer{
			Connection: core.Connection{
				ID: core.NewID(),
				Medias: []*core.Media{
					{
						Kind:      core.KindVideo,
						Direction: core.DirectionRecvonly,
						Codecs:    []*core.Codec{{Name: core.CodecH265, ClockRate: 90000, PayloadType: 96}},
					},
					{
						Kind:      core.KindAudio,
						Direction: core.DirectionRecvonly,
						Codecs:    []*core.Codec{{Name: core.CodecAAC, ClockRate: 16000, PayloadType: 97}},
					},
					{
						Kind:           core.KindAudio,
						Direction:      core.DirectionSendonly,
						AllowTranscode: true,
						Codecs: []*core.Codec{
							{Name: core.CodecPCMU, ClockRate: 8000, PayloadType: 0},
							{Name: core.CodecAAC, ClockRate: 16000, PayloadType: 104, FmtpLine: "profile-level-id=15; streamtype=5; mode=AAC-hbr; config=1408;SizeLength=13; IndexLength=3; IndexDeltaLength=3; Profile=1;"},
						},
					},
				},
			},
		}, nil
	})

	const streamName = "test_onvif_bc_cam"
	streams.New(streamName, scheme+":cam")
	origMedias := defaultMedias
	defaultMedias = ParseQuery(url.Values{"video": {""}, "audio": {""}})
	t.Cleanup(func() {
		defaultMedias = origMedias
		streams.Delete(streamName)
	})

	serverConn, clientConn := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		tcpHandler(rtsp.NewServer(serverConn))
	}()

	_ = clientConn.SetDeadline(time.Now().Add(3 * time.Second))
	_, err := clientConn.Write([]byte(
		"DESCRIBE rtsp://127.0.0.1:8554/" + streamName + " RTSP/1.0\r\n" +
			"CSeq: 1\r\n" +
			"Accept: application/sdp\r\n" +
			"Require: www.onvif.org/ver20/backchannel\r\n\r\n",
	))
	if err != nil {
		t.Fatalf("write DESCRIBE: %v", err)
	}

	br := bufio.NewReader(clientConn)
	var sb strings.Builder
	var contentLen int
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("read header: %v", err)
		}
		sb.WriteString(line)
		if strings.HasPrefix(strings.ToLower(line), "content-length:") {
			contentLen = core.Atoi(strings.TrimSpace(line[len("content-length:"):]))
		}
		if line == "\r\n" {
			break
		}
	}
	body := make([]byte, contentLen)
	if _, err := io.ReadFull(br, body); err != nil {
		t.Fatalf("read SDP: %v", err)
	}
	sdp := string(body)

	// Also verify SETUP on the backchannel track (trackID=2) returns interleaved=4-5 matching Receiver.ID=4.
	_, err = clientConn.Write([]byte(
		"SETUP rtsp://127.0.0.1:8554/" + streamName + "/trackID=2 RTSP/1.0\r\n" +
			"CSeq: 2\r\n" +
			"Require: www.onvif.org/ver20/backchannel\r\n" +
			"Transport: RTP/AVP/TCP;unicast;interleaved=4-5\r\n\r\n",
	))
	if err != nil {
		t.Fatalf("write SETUP: %v", err)
	}
	var setupResp strings.Builder
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("read SETUP header: %v", err)
		}
		setupResp.WriteString(line)
		if line == "\r\n" {
			break
		}
	}

	_ = clientConn.Close()
	<-done

	if !strings.Contains(sb.String(), "RTSP/1.0 200 OK") {
		t.Fatalf("unexpected RTSP status: %s", sb.String())
	}
	if !strings.Contains(sdp, "a=rtpmap:0 PCMU/8000") || !strings.Contains(sdp, "a=sendonly") || !strings.Contains(sdp, "a=control:trackID=2") {
		t.Fatalf("expected PCMU/8000 sendonly trackID=2 in SDP, got:\n%s", sdp)
	}
	if !strings.Contains(setupResp.String(), "RTSP/1.0 200 OK") || !strings.Contains(setupResp.String(), "interleaved=4-5") {
		t.Fatalf("unexpected SETUP response:\n%s", setupResp.String())
	}
}
