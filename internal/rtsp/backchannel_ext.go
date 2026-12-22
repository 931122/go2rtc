package rtsp

import (
	"strings"

	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/tcp"
)

func hasONVIFBackchannelHeader(req *tcp.Request) bool {
	if req == nil || req.Header == nil {
		return false
	}
	return strings.Contains(strings.ToLower(req.Header.Get("Require")), "www.onvif.org/ver20/backchannel")
}

// onvifBackchannelMedia prioritizes G.711 u-law (PCMU/8000, PT=0) as expected by
// ONVIF Profile S/T NVRs such as Synology Surveillance Station.
func onvifBackchannelMedia() *core.Media {
	return &core.Media{
		Kind:      core.KindAudio,
		Direction: core.DirectionRecvonly,
		Codecs: []*core.Codec{
			{Name: core.CodecPCMU, ClockRate: 8000, PayloadType: 0},
			{Name: core.CodecPCMA, ClockRate: 8000, PayloadType: 8},
			{Name: core.CodecAAC, ClockRate: 16000, PayloadType: 97},
			{Name: core.CodecAAC, ClockRate: 8000, PayloadType: 97},
			{Name: core.CodecOpus, ClockRate: 48000, Channels: 2, PayloadType: 111},
			{Name: core.CodecPCM, ClockRate: 8000, PayloadType: 97},
			{Name: core.CodecPCM, ClockRate: 16000, PayloadType: 97},
		},
	}
}
