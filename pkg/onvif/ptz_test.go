package onvif

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFindPanTilt(t *testing.T) {
	body1 := []byte(`<tptz:ContinuousMove><tptz:ProfileToken>cam1</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="-0.5" y="0.25" space="http://example"/></tptz:Velocity></tptz:ContinuousMove>`)
	x, y, ok := FindPanTilt(body1)
	require.True(t, ok)
	require.InDelta(t, -0.5, x, 1e-9)
	require.InDelta(t, 0.25, y, 1e-9)

	body2 := []byte(`<PanTilt y='-1' x='0' />`)
	x, y, ok = FindPanTilt(body2)
	require.True(t, ok)
	require.InDelta(t, 0.0, x, 1e-9)
	require.InDelta(t, -1.0, y, 1e-9)

	_, _, ok = FindPanTilt([]byte(`<tptz:Stop><tptz:ProfileToken>cam1</tptz:ProfileToken></tptz:Stop>`))
	require.False(t, ok)
}

func TestParseISODuration(t *testing.T) {
	require.Equal(t, time.Second, ParseISODuration("PT1S"))
	require.Equal(t, 500*time.Millisecond, ParseISODuration("PT0.5S"))
	require.Equal(t, 90*time.Second, ParseISODuration("PT1M30S"))
	require.Equal(t, time.Duration(0), ParseISODuration("invalid"))
	require.Equal(t, time.Duration(0), ParseISODuration("PT"))
}

func TestCapabilitiesAndProfilesIncludePTZ(t *testing.T) {
	caps := string(GetCapabilitiesResponse("192.0.2.5:1984"))
	require.Contains(t, caps, "<tt:XAddr>http://192.0.2.5:1984/onvif/ptz_service</tt:XAddr>")

	svcs := string(GetServicesResponse("192.0.2.5:1984"))
	require.Contains(t, svcs, "http://www.onvif.org/ver20/ptz/wsdl")
	require.Contains(t, svcs, "http://192.0.2.5:1984/onvif/ptz_service")

	profs := string(GetProfilesResponseWithPTZ([]string{"cam_ptz", "cam_plain"}, func(name string) bool {
		return name == "cam_ptz"
	}))
	require.Contains(t, profs, `<tt:PTZConfiguration token="ptz_cam_ptz">`)
	require.False(t, strings.Contains(profs, `ptz_cam_plain`))
}
