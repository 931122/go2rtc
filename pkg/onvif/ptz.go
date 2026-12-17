package onvif

import (
	"regexp"
	"strconv"
	"time"
)

var (
	rePanTiltTag = regexp.MustCompile(`(?s)<(?:\w+:)?PanTilt\b([^>]+)/?>`)
	reZoomTag    = regexp.MustCompile(`(?s)<(?:\w+:)?Zoom\b([^>]+)/?>`)
	reAttrX      = regexp.MustCompile(`\bx\s*=\s*["']([^"']+)["']`)
	reAttrY      = regexp.MustCompile(`\by\s*=\s*["']([^"']+)["']`)
	reISODur     = regexp.MustCompile(`^PT(?:(\d+(?:\.\d+)?)H)?(?:(\d+(?:\.\d+)?)M)?(?:(\d+(?:\.\d+)?)S)?$`)
)

// FindZoom extracts the x attribute from a <Zoom x="..."/> element.
func FindZoom(b []byte) (x float64, ok bool) {
	m := reZoomTag.FindSubmatch(b)
	if len(m) != 2 {
		return 0, false
	}
	if mx := reAttrX.FindSubmatch(m[1]); len(mx) == 2 {
		if v, err := strconv.ParseFloat(string(mx[1]), 64); err == nil {
			return v, true
		}
	}
	return 0, false
}

// FindPanTilt extracts x and y attributes from a <PanTilt x="..." y="..."/> element.
func FindPanTilt(b []byte) (x, y float64, ok bool) {
	m := rePanTiltTag.FindSubmatch(b)
	if len(m) != 2 {
		return 0, 0, false
	}
	attrs := m[1]
	if mx := reAttrX.FindSubmatch(attrs); len(mx) == 2 {
		if v, err := strconv.ParseFloat(string(mx[1]), 64); err == nil {
			x = v
			ok = true
		}
	}
	if my := reAttrY.FindSubmatch(attrs); len(my) == 2 {
		if v, err := strconv.ParseFloat(string(my[1]), 64); err == nil {
			y = v
			ok = true
		}
	}
	return x, y, ok
}

// ParseISODuration parses basic ONVIF PTZ timeout values like PT1S, PT0.5S, PT1M30S.
func ParseISODuration(s string) time.Duration {
	m := reISODur.FindStringSubmatch(s)
	if len(m) != 4 || (m[1] == "" && m[2] == "" && m[3] == "") {
		return 0
	}
	var total float64
	if m[1] != "" {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			total += v * 3600
		}
	}
	if m[2] != "" {
		if v, err := strconv.ParseFloat(m[2], 64); err == nil {
			total += v * 60
		}
	}
	if m[3] != "" {
		if v, err := strconv.ParseFloat(m[3], 64); err == nil {
			total += v
		}
	}
	if total <= 0 {
		return 0
	}
	return time.Duration(total * float64(time.Second))
}

func GetPTZServiceCapabilitiesResponse() []byte {
	e := NewExtEnvelope()
	e.Append(`<tptz:GetServiceCapabilitiesResponse>
	<tptz:Capabilities EFlip="false" Reverse="false" GetCompatibleConfigurations="false" MoveStatus="true" StatusPosition="true"/>
</tptz:GetServiceCapabilitiesResponse>`)
	return e.Bytes()
}

func GetPTZNodesResponse() []byte {
	return GetPTZNodesResponseWithZoom(false)
}

func GetPTZNodesResponseWithZoom(hasZoom bool) []byte {
	e := NewExtEnvelope()
	e.Append(`<tptz:GetNodesResponse>`)
	appendPTZNode(e, "PTZNode", hasZoom)
	e.Append(`</tptz:GetNodesResponse>`)
	return e.Bytes()
}

func GetPTZNodeResponse() []byte {
	return GetPTZNodeResponseWithZoom(false)
}

func GetPTZNodeResponseWithZoom(hasZoom bool) []byte {
	e := NewExtEnvelope()
	e.Append(`<tptz:GetNodeResponse>`)
	appendPTZNode(e, "PTZNode", hasZoom)
	e.Append(`</tptz:GetNodeResponse>`)
	return e.Bytes()
}

func appendPTZNode(e *Envelope, tag string, hasZoom bool) {
	zoomSpaces := ""
	if hasZoom {
		zoomSpaces = `
		<tt:AbsoluteZoomPositionSpace>
			<tt:URI>http://www.onvif.org/ver10/tptz/ZoomSpaces/PositionGenericSpace</tt:URI>
			<tt:XRange><tt:Min>0.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
		</tt:AbsoluteZoomPositionSpace>
		<tt:RelativeZoomTranslationSpace>
			<tt:URI>http://www.onvif.org/ver10/tptz/ZoomSpaces/TranslationGenericSpace</tt:URI>
			<tt:XRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
		</tt:RelativeZoomTranslationSpace>
		<tt:ContinuousZoomVelocitySpace>
			<tt:URI>http://www.onvif.org/ver10/tptz/ZoomSpaces/VelocityGenericSpace</tt:URI>
			<tt:XRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
		</tt:ContinuousZoomVelocitySpace>
		<tt:ZoomSpeedSpace>
			<tt:URI>http://www.onvif.org/ver10/tptz/ZoomSpaces/ZoomGenericSpeedSpace</tt:URI>
			<tt:XRange><tt:Min>0.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
		</tt:ZoomSpeedSpace>`
	}
	e.Appendf(`<tptz:%s token="ptz_node" FixedHomePosition="false">
	<tt:Name>PTZNode</tt:Name>
	<tt:SupportedPTZSpaces>
		<tt:AbsolutePanTiltPositionSpace>
			<tt:URI>http://www.onvif.org/ver10/tptz/PanTiltSpaces/PositionGenericSpace</tt:URI>
			<tt:XRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
			<tt:YRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:YRange>
		</tt:AbsolutePanTiltPositionSpace>
		<tt:RelativePanTiltTranslationSpace>
			<tt:URI>http://www.onvif.org/ver10/tptz/PanTiltSpaces/TranslationGenericSpace</tt:URI>
			<tt:XRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
			<tt:YRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:YRange>
		</tt:RelativePanTiltTranslationSpace>
		<tt:ContinuousPanTiltVelocitySpace>
			<tt:URI>http://www.onvif.org/ver10/tptz/PanTiltSpaces/VelocityGenericSpace</tt:URI>
			<tt:XRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
			<tt:YRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:YRange>
		</tt:ContinuousPanTiltVelocitySpace>
		<tt:PanTiltSpeedSpace>
			<tt:URI>http://www.onvif.org/ver10/tptz/PanTiltSpaces/GenericSpeedSpace</tt:URI>
			<tt:XRange><tt:Min>0.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
		</tt:PanTiltSpeedSpace>%s
	</tt:SupportedPTZSpaces>
	<tt:MaximumNumberOfPresets>0</tt:MaximumNumberOfPresets>
	<tt:HomeSupported>false</tt:HomeSupported>
</tptz:%s>`, tag, zoomSpaces, tag)
}

func GetPTZConfigurationsResponse(tokens []string) []byte {
	return GetPTZConfigurationsResponseWithZoom(tokens, nil)
}

func GetPTZConfigurationsResponseWithZoom(tokens []string, zoomTokens map[string]bool) []byte {
	e := NewExtEnvelope()
	e.Append(`<tptz:GetConfigurationsResponse>`)
	if len(tokens) == 0 {
		appendPTZConfiguration(e, "tptz:PTZConfiguration", "ptz_cfg", false)
	} else {
		for _, tok := range tokens {
			appendPTZConfiguration(e, "tptz:PTZConfiguration", "ptz_"+tok, zoomTokens[tok])
		}
	}
	e.Append(`</tptz:GetConfigurationsResponse>`)
	return e.Bytes()
}

func GetPTZConfigurationResponse(token string) []byte {
	return GetPTZConfigurationResponseWithZoom(token, false)
}

func GetPTZConfigurationResponseWithZoom(token string, hasZoom bool) []byte {
	e := NewExtEnvelope()
	e.Append(`<tptz:GetConfigurationResponse>`)
	appendPTZConfiguration(e, "tptz:PTZConfiguration", token, hasZoom)
	e.Append(`</tptz:GetConfigurationResponse>`)
	return e.Bytes()
}

func GetPTZConfigurationOptionsResponse() []byte {
	return GetPTZConfigurationOptionsResponseWithZoom(false)
}

func GetPTZConfigurationOptionsResponseWithZoom(hasZoom bool) []byte {
	zoomSpaces := ""
	if hasZoom {
		zoomSpaces = `
			<tt:AbsoluteZoomPositionSpace>
				<tt:URI>http://www.onvif.org/ver10/tptz/ZoomSpaces/PositionGenericSpace</tt:URI>
				<tt:XRange><tt:Min>0.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
			</tt:AbsoluteZoomPositionSpace>
			<tt:RelativeZoomTranslationSpace>
				<tt:URI>http://www.onvif.org/ver10/tptz/ZoomSpaces/TranslationGenericSpace</tt:URI>
				<tt:XRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
			</tt:RelativeZoomTranslationSpace>
			<tt:ContinuousZoomVelocitySpace>
				<tt:URI>http://www.onvif.org/ver10/tptz/ZoomSpaces/VelocityGenericSpace</tt:URI>
				<tt:XRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
			</tt:ContinuousZoomVelocitySpace>
			<tt:ZoomSpeedSpace>
				<tt:URI>http://www.onvif.org/ver10/tptz/ZoomSpaces/ZoomGenericSpeedSpace</tt:URI>
				<tt:XRange><tt:Min>0.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
			</tt:ZoomSpeedSpace>`
	}
	e := NewExtEnvelope()
	e.Appendf(`<tptz:GetConfigurationOptionsResponse>
	<tptz:PTZConfigurationOptions>
		<tt:Spaces>
			<tt:AbsolutePanTiltPositionSpace>
				<tt:URI>http://www.onvif.org/ver10/tptz/PanTiltSpaces/PositionGenericSpace</tt:URI>
				<tt:XRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
				<tt:YRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:YRange>
			</tt:AbsolutePanTiltPositionSpace>
			<tt:RelativePanTiltTranslationSpace>
				<tt:URI>http://www.onvif.org/ver10/tptz/PanTiltSpaces/TranslationGenericSpace</tt:URI>
				<tt:XRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
				<tt:YRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:YRange>
			</tt:RelativePanTiltTranslationSpace>
			<tt:ContinuousPanTiltVelocitySpace>
				<tt:URI>http://www.onvif.org/ver10/tptz/PanTiltSpaces/VelocityGenericSpace</tt:URI>
				<tt:XRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
				<tt:YRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:YRange>
			</tt:ContinuousPanTiltVelocitySpace>
			<tt:PanTiltSpeedSpace>
				<tt:URI>http://www.onvif.org/ver10/tptz/PanTiltSpaces/GenericSpeedSpace</tt:URI>
				<tt:XRange><tt:Min>0.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
			</tt:PanTiltSpeedSpace>%s
		</tt:Spaces>
		<tt:PTZTimeout>
			<tt:Min>PT1S</tt:Min>
			<tt:Max>PT10S</tt:Max>
		</tt:PTZTimeout>
	</tptz:PTZConfigurationOptions>
</tptz:GetConfigurationOptionsResponse>`, zoomSpaces)
	return e.Bytes()
}

func GetPTZStatusResponse(x, y float64) []byte {
	return GetPTZStatusResponseWithZoom(x, y, 0, false)
}

func GetPTZStatusResponseWithZoom(x, y, zoom float64, hasZoom bool) []byte {
	zoomPos := ""
	zoomStatus := ""
	if hasZoom {
		zoomPos = "\n\t\t\t" + `<tt:Zoom x="` + strconv.FormatFloat(zoom, 'f', 4, 64) + `" space="http://www.onvif.org/ver10/tptz/ZoomSpaces/PositionGenericSpace"/>`
		zoomStatus = "\n\t\t\t<tt:Zoom>IDLE</tt:Zoom>"
	}
	e := NewExtEnvelope()
	e.Appendf(`<tptz:GetStatusResponse>
	<tptz:PTZStatus>
		<tt:Position>
			<tt:PanTilt x="%.4f" y="%.4f" space="http://www.onvif.org/ver10/tptz/PanTiltSpaces/PositionGenericSpace"/>%s
		</tt:Position>
		<tt:MoveStatus>
			<tt:PanTilt>IDLE</tt:PanTilt>%s
		</tt:MoveStatus>
		<tt:UtcTime>%s</tt:UtcTime>
	</tptz:PTZStatus>
</tptz:GetStatusResponse>`, x, y, zoomPos, zoomStatus, time.Now().UTC().Format(time.RFC3339))
	return e.Bytes()
}

func GetPTZPresetsResponse() []byte {
	e := NewExtEnvelope()
	e.Append(`<tptz:GetPresetsResponse />`)
	return e.Bytes()
}

func PTZEmptyResponse(operation string) []byte {
	e := NewExtEnvelope()
	e.Appendf(`<tptz:%sResponse />`, operation)
	return e.Bytes()
}
