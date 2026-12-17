package onvif

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestFindPanTilt(t *testing.T) {
	body1 := []byte(`<tptz:ContinuousMove><tptz:ProfileToken>cam1</tptz:ProfileToken><tptz:Velocity><tt:PanTilt x="-0.5" y="0.25" space="http://example"/></tptz:Velocity></tptz:ContinuousMove>`)
	x, y, ok := FindPanTilt(body1)
	if !ok || math.Abs(x-(-0.5)) > 1e-9 || math.Abs(y-0.25) > 1e-9 {
		t.Fatalf("unexpected PanTilt: x=%v y=%v ok=%v", x, y, ok)
	}

	body2 := []byte(`<PanTilt y='-1' x='0' />`)
	x, y, ok = FindPanTilt(body2)
	if !ok || math.Abs(x) > 1e-9 || math.Abs(y-(-1.0)) > 1e-9 {
		t.Fatalf("unexpected PanTilt: x=%v y=%v ok=%v", x, y, ok)
	}

	if _, _, ok = FindPanTilt([]byte(`<tptz:Stop><tptz:ProfileToken>cam1</tptz:ProfileToken></tptz:Stop>`)); ok {
		t.Fatal("expected ok=false when PanTilt absent")
	}
}

func TestParseISODuration(t *testing.T) {
	cases := []struct {
		in   string
		want time.Duration
	}{
		{"PT1S", time.Second},
		{"PT0.5S", 500 * time.Millisecond},
		{"PT1M30S", 90 * time.Second},
		{"invalid", 0},
		{"PT", 0},
	}
	for _, tc := range cases {
		if got := ParseISODuration(tc.in); got != tc.want {
			t.Fatalf("ParseISODuration(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestCapabilitiesAndProfilesIncludePTZ(t *testing.T) {
	caps := string(ExtGetCapabilitiesResponse("192.0.2.5:1984"))
	if !strings.Contains(caps, "<tt:XAddr>http://192.0.2.5:1984/onvif/ptz_service</tt:XAddr>") {
		t.Fatalf("missing ptz_service XAddr in capabilities: %s", caps)
	}

	svcs := string(ExtGetServicesResponse("192.0.2.5:1984"))
	if !strings.Contains(svcs, "http://www.onvif.org/ver20/ptz/wsdl") || !strings.Contains(svcs, "http://192.0.2.5:1984/onvif/ptz_service") {
		t.Fatalf("missing ptz service in GetServices: %s", svcs)
	}

	profs := string(GetProfilesResponseWithPTZ([]string{"cam_ptz", "cam_plain"}, func(name string) bool {
		return name == "cam_ptz"
	}))
	if !strings.Contains(profs, `<tt:PTZConfiguration token="ptz_cam_ptz">`) {
		t.Fatalf("expected PTZConfiguration for cam_ptz: %s", profs)
	}
	if strings.Contains(profs, `ptz_cam_plain`) {
		t.Fatalf("unexpected PTZConfiguration for cam_plain: %s", profs)
	}
}
