package onvif

import (
	"encoding/xml"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWSProbeAndMatch(t *testing.T) {
	probe := []byte(`<s:Envelope><s:Header><a:MessageID>urn:uuid:1234</a:MessageID></s:Header><s:Body><d:Probe/></s:Body></s:Envelope>`)
	require.True(t, isWSProbe(probe))

	resp := buildProbeMatch("urn:uuid:1234", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "192.0.2.5", 1984)
	require.False(t, isWSProbe(resp))

	var v any
	require.NoError(t, xml.Unmarshal(resp, &v))

	s := string(resp)
	require.Contains(t, s, "<a:RelatesTo>urn:uuid:1234</a:RelatesTo>")
	require.Contains(t, s, "<d:XAddrs>http://192.0.2.5:1984/onvif/device_service</d:XAddrs>")
	require.Contains(t, s, "onvif://www.onvif.org/type/ptz")

	// XML escaping for untrusted RelatesTo and virtual bridge filtering
	respEsc := buildProbeMatch(`urn:uuid:1&<2>`, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "192.0.2.5", 1984)
	require.NoError(t, xml.Unmarshal(respEsc, &v))
	require.Contains(t, string(respEsc), "urn:uuid:1&amp;&lt;2&gt;")
	require.True(t, isVirtualInterface("hassio"))
	require.True(t, isVirtualInterface("docker0"))
	require.False(t, isVirtualInterface("enp6s18"))
}
