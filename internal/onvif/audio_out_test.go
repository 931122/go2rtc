package onvif

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVirtualCameraAudioOutBackchannelONVIF(t *testing.T) {
	cams := buildVirtualCameras([]virtualCameraConfig{
		{
			Name:        "EZVIZ_4K",
			Listen:      ":1987",
			Streams:     []string{"ezviz_hd"},
			Backchannel: true,
		},
		{
			Name:    "NoTalkCam",
			Listen:  ":1988",
			Streams: []string{"cam_plain"},
		},
	})
	if len(cams) != 2 {
		t.Fatalf("expected 2 cameras, got %d", len(cams))
	}
	talkCam, plainCam := cams[0], cams[1]

	call := func(cam *virtualCamera, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.Host = "192.0.2.10:1987"
		w := httptest.NewRecorder()
		cam.httpHandler().ServeHTTP(w, r)
		return w
	}

	var v any
	for _, tc := range []struct {
		name string
		cam  *virtualCamera
		path string
		body string
		want []string
		deny []string
	}{
		{
			name: "Capabilities AudioOutputs=1",
			cam:  talkCam,
			path: "/onvif/device_service",
			body: `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tds:GetCapabilities/></s:Body></s:Envelope>`,
			want: []string{"<tt:AudioOutputs>1</tt:AudioOutputs>"},
		},
		{
			name: "Capabilities AudioOutputs=0 when disabled",
			cam:  plainCam,
			path: "/onvif/device_service",
			body: `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tds:GetCapabilities/></s:Body></s:Envelope>`,
			want: []string{"<tt:AudioOutputs>0</tt:AudioOutputs>"},
		},
		{
			name: "GetServices includes DeviceIO",
			cam:  talkCam,
			path: "/onvif/device_service",
			body: `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tds:GetServices/></s:Body></s:Envelope>`,
			want: []string{"http://www.onvif.org/ver10/deviceIO/wsdl"},
		},
		{
			name: "DeviceIO GetServiceCapabilities",
			cam:  talkCam,
			path: "/onvif/device_service",
			body: `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><GetServiceCapabilities xmlns="http://www.onvif.org/ver10/deviceIO/wsdl"/></s:Body></s:Envelope>`,
			want: []string{`AudioOutputs="1"`},
		},
		{
			name: "GetProfiles includes AudioOutput and AudioDecoder",
			cam:  talkCam,
			path: "/onvif/media_service",
			body: `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><trt:GetProfiles/></s:Body></s:Envelope>`,
			want: []string{`<tt:AudioOutputConfiguration token="aoc">`, `<tt:AudioDecoderConfiguration token="adc">`},
		},
		{
			name: "GetProfiles omits AudioOutput when disabled",
			cam:  plainCam,
			path: "/onvif/media_service",
			body: `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><trt:GetProfiles/></s:Body></s:Envelope>`,
			deny: []string{"AudioOutputConfiguration", "AudioDecoderConfiguration"},
		},
		{
			name: "Media GetAudioOutputs",
			cam:  talkCam,
			path: "/onvif/media_service",
			body: `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><GetAudioOutputs xmlns="http://www.onvif.org/ver10/media/wsdl"/></s:Body></s:Envelope>`,
			want: []string{`<trt:AudioOutputs token="audio_output_0"/>`},
		},
		{
			name: "Media GetAudioOutputConfigurations",
			cam:  talkCam,
			path: "/onvif/media_service",
			body: `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><GetAudioOutputConfigurations xmlns="http://www.onvif.org/ver10/media/wsdl"/></s:Body></s:Envelope>`,
			want: []string{`<trt:Configurations token="aoc">`, `<tt:OutputToken>audio_output_0</tt:OutputToken>`, `<tt:OutputLevel>100</tt:OutputLevel>`},
		},
		{
			name: "DeviceIO GetAudioOutputConfiguration",
			cam:  talkCam,
			path: "/onvif/device_service",
			body: `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><GetAudioOutputConfiguration xmlns="http://www.onvif.org/ver10/deviceIO/wsdl"><AudioOutputToken>audio_output_0</AudioOutputToken></GetAudioOutputConfiguration></s:Body></s:Envelope>`,
			want: []string{`<tmd:AudioOutputConfiguration token="aoc">`, `<tt:OutputToken>audio_output_0</tt:OutputToken>`},
		},
		{
			name: "Media GetAudioOutputConfigurationOptions",
			cam:  talkCam,
			path: "/onvif/media_service",
			body: `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><GetAudioOutputConfigurationOptions xmlns="http://www.onvif.org/ver10/media/wsdl"/></s:Body></s:Envelope>`,
			want: []string{`<tt:OutputTokensAvailable>audio_output_0</tt:OutputTokensAvailable>`, `<tt:SendPrimacyOptions>`, `<tt:OutputLevelRange>`},
		},
		{
			name: "Media GetAudioDecoderConfigurations",
			cam:  talkCam,
			path: "/onvif/media_service",
			body: `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><GetAudioDecoderConfigurations xmlns="http://www.onvif.org/ver10/media/wsdl"/></s:Body></s:Envelope>`,
			want: []string{`<trt:Configurations token="adc">`},
		},
		{
			name: "Media GetAudioDecoderConfigurationOptions",
			cam:  talkCam,
			path: "/onvif/media_service",
			body: `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><GetAudioDecoderConfigurationOptions xmlns="http://www.onvif.org/ver10/media/wsdl"/></s:Body></s:Envelope>`,
			want: []string{`<tt:G711DecOptions>`, `<tt:Items>64</tt:Items>`, `<tt:Items>8</tt:Items>`},
		},
		{
			name: "Media AddAudioOutputConfiguration",
			cam:  talkCam,
			path: "/onvif/media_service",
			body: `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><AddAudioOutputConfiguration xmlns="http://www.onvif.org/ver10/media/wsdl"/></s:Body></s:Envelope>`,
			want: []string{`<trt:AddAudioOutputConfigurationResponse`},
		},
	} {
		w := call(tc.cam, tc.path, tc.body)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: code=%d body=%s", tc.name, w.Code, w.Body.String())
		}
		if err := xml.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatalf("%s: invalid XML: %v\n%s", tc.name, err, w.Body.String())
		}
		bodyStr := w.Body.String()
		for _, want := range tc.want {
			if !strings.Contains(bodyStr, want) {
				t.Fatalf("%s: missing %q in %s", tc.name, want, bodyStr)
			}
		}
		for _, deny := range tc.deny {
			if strings.Contains(bodyStr, deny) {
				t.Fatalf("%s: unexpected %q in %s", tc.name, deny, bodyStr)
			}
		}
	}
}
