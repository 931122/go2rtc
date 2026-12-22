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

// onvifBackchannelMedia offers standard ONVIF G.711 8kHz backchannel codecs
// (PCMU/8000 PT=0 first, matching Synology Surveillance Station and GetAudioDecoderConfigurationOptions).
// Keeping the list at 8kHz G.711 avoids pkg/transcode preferring 16kHz L16 over PCMU/8000.
func onvifBackchannelMedia() *core.Media {
	return &core.Media{
		Kind:      core.KindAudio,
		Direction: core.DirectionRecvonly,
		Codecs: []*core.Codec{
			{Name: core.CodecPCMU, ClockRate: 8000, PayloadType: 0},
			{Name: core.CodecPCMA, ClockRate: 8000, PayloadType: 8},
		},
	}
}
