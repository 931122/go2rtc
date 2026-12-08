package onvif

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestWSProbeAndMatch(t *testing.T) {
	probe := []byte(`<s:Envelope><s:Header><a:MessageID>urn:uuid:1234</a:MessageID></s:Header><s:Body><d:Probe/></s:Body></s:Envelope>`)
	if !isWSProbe(probe) {
		t.Fatal("expected probe to be detected")
	}

	resp := buildProbeMatch("urn:uuid:1234", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "192.0.2.5", 1984)
	if isWSProbe(resp) {
		t.Fatal("ProbeMatch must not be treated as Probe")
	}

	var v any
	if err := xml.Unmarshal(resp, &v); err != nil {
		t.Fatalf("invalid XML: %v", err)
	}

	s := string(resp)
	for _, want := range []string{
		"<a:RelatesTo>urn:uuid:1234</a:RelatesTo>",
		"<d:XAddrs>http://192.0.2.5:1984/onvif/device_service</d:XAddrs>",
		"onvif://www.onvif.org/type/ptz",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in %s", want, s)
		}
	}

	respEsc := buildProbeMatch(`urn:uuid:1&<2>`, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "192.0.2.5", 1984)
	if err := xml.Unmarshal(respEsc, &v); err != nil {
		t.Fatalf("invalid escaped XML: %v", err)
	}
	if !strings.Contains(string(respEsc), "urn:uuid:1&amp;&lt;2&gt;") {
		t.Fatalf("expected escaped RelatesTo in %s", string(respEsc))
	}
	if !isVirtualInterface("hassio") || !isVirtualInterface("docker0") || isVirtualInterface("enp6s18") {
		t.Fatal("unexpected virtual interface classification")
	}
}
