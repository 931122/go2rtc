package onvif

import (
	"regexp"
	"strconv"
	"time"
)

var (
	rePanTiltTag = regexp.MustCompile(`(?s)<(?:\w+:)?PanTilt\b([^>]+)/?>`)
	reAttrX      = regexp.MustCompile(`\bx\s*=\s*["']([^"']+)["']`)
	reAttrY      = regexp.MustCompile(`\by\s*=\s*["']([^"']+)["']`)
	reISODur     = regexp.MustCompile(`^PT(?:(\d+(?:\.\d+)?)H)?(?:(\d+(?:\.\d+)?)M)?(?:(\d+(?:\.\d+)?)S)?$`)
)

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
	e := NewEnvelope()
	e.Append(`<tptz:GetServiceCapabilitiesResponse>
	<tptz:Capabilities EFlip="false" Reverse="false" GetCompatibleConfigurations="false" MoveStatus="true" StatusPosition="true"/>
</tptz:GetServiceCapabilitiesResponse>`)
	return e.Bytes()
}

func GetPTZNodesResponse() []byte {
	e := NewEnvelope()
	e.Append(`<tptz:GetNodesResponse>`)
	appendPTZNode(e, "PTZNode")
	e.Append(`</tptz:GetNodesResponse>`)
	return e.Bytes()
}

func GetPTZNodeResponse() []byte {
	e := NewEnvelope()
	e.Append(`<tptz:GetNodeResponse>`)
	appendPTZNode(e, "PTZNode")
	e.Append(`</tptz:GetNodeResponse>`)
	return e.Bytes()
}

func appendPTZNode(e *Envelope, tag string) {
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
		</tt:PanTiltSpeedSpace>
	</tt:SupportedPTZSpaces>
	<tt:MaximumNumberOfPresets>0</tt:MaximumNumberOfPresets>
	<tt:HomeSupported>false</tt:HomeSupported>
</tptz:%s>`, tag, tag)
}

func GetPTZConfigurationsResponse(tokens []string) []byte {
	e := NewEnvelope()
	e.Append(`<tptz:GetConfigurationsResponse>`)
	if len(tokens) == 0 {
		appendPTZConfiguration(e, "tptz:PTZConfiguration", "ptz_cfg")
	} else {
		for _, tok := range tokens {
			appendPTZConfiguration(e, "tptz:PTZConfiguration", "ptz_"+tok)
		}
	}
	e.Append(`</tptz:GetConfigurationsResponse>`)
	return e.Bytes()
}

func GetPTZConfigurationResponse(token string) []byte {
	e := NewEnvelope()
	e.Append(`<tptz:GetConfigurationResponse>`)
	appendPTZConfiguration(e, "tptz:PTZConfiguration", token)
	e.Append(`</tptz:GetConfigurationResponse>`)
	return e.Bytes()
}

func GetPTZConfigurationOptionsResponse() []byte {
	e := NewEnvelope()
	e.Append(`<tptz:GetConfigurationOptionsResponse>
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
			</tt:PanTiltSpeedSpace>
		</tt:Spaces>
		<tt:PTZTimeout>
			<tt:Min>PT1S</tt:Min>
			<tt:Max>PT10S</tt:Max>
		</tt:PTZTimeout>
	</tptz:PTZConfigurationOptions>
</tptz:GetConfigurationOptionsResponse>`)
	return e.Bytes()
}

func GetPTZStatusResponse(x, y float64) []byte {
	e := NewEnvelope()
	e.Appendf(`<tptz:GetStatusResponse>
	<tptz:PTZStatus>
		<tt:Position>
			<tt:PanTilt x="%.4f" y="%.4f" space="http://www.onvif.org/ver10/tptz/PanTiltSpaces/PositionGenericSpace"/>
		</tt:Position>
		<tt:MoveStatus>
			<tt:PanTilt>IDLE</tt:PanTilt>
		</tt:MoveStatus>
		<tt:UtcTime>%s</tt:UtcTime>
	</tptz:PTZStatus>
</tptz:GetStatusResponse>`, x, y, time.Now().UTC().Format(time.RFC3339))
	return e.Bytes()
}

func GetPTZPresetsResponse() []byte {
	e := NewEnvelope()
	e.Append(`<tptz:GetPresetsResponse />`)
	return e.Bytes()
}

func PTZEmptyResponse(operation string) []byte {
	e := NewEnvelope()
	e.Appendf(`<tptz:%sResponse />`, operation)
	return e.Bytes()
}
