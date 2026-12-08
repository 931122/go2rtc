package onvif

import (
	"bytes"
	"html"
	"regexp"
	"time"
)

const ServiceGetServiceCapabilities = "GetServiceCapabilities"

const (
	DeviceGetCapabilities          = "GetCapabilities"
	DeviceGetDeviceInformation     = "GetDeviceInformation"
	DeviceGetDiscoveryMode         = "GetDiscoveryMode"
	DeviceGetDNS                   = "GetDNS"
	DeviceGetHostname              = "GetHostname"
	DeviceGetNetworkDefaultGateway = "GetNetworkDefaultGateway"
	DeviceGetNetworkInterfaces     = "GetNetworkInterfaces"
	DeviceGetNetworkProtocols      = "GetNetworkProtocols"
	DeviceGetNTP                   = "GetNTP"
	DeviceGetScopes                = "GetScopes"
	DeviceGetServices              = "GetServices"
	DeviceGetSystemDateAndTime     = "GetSystemDateAndTime"
	DeviceSetSystemDateAndTime     = "SetSystemDateAndTime"
	DeviceSystemReboot             = "SystemReboot"
)

const (
	MediaGetAudioEncoderConfigurations       = "GetAudioEncoderConfigurations"
	MediaGetAudioSources                     = "GetAudioSources"
	MediaGetAudioSourceConfigurations        = "GetAudioSourceConfigurations"
	MediaGetProfile                          = "GetProfile"
	MediaGetProfiles                         = "GetProfiles"
	MediaGetSnapshotUri                      = "GetSnapshotUri"
	MediaGetStreamUri                        = "GetStreamUri"
	MediaGetVideoEncoderConfiguration        = "GetVideoEncoderConfiguration"
	MediaGetVideoEncoderConfigurations       = "GetVideoEncoderConfigurations"
	MediaGetVideoEncoderConfigurationOptions = "GetVideoEncoderConfigurationOptions"
	MediaGetVideoSources                     = "GetVideoSources"
	MediaGetVideoSourceConfiguration         = "GetVideoSourceConfiguration"
	MediaGetVideoSourceConfigurations        = "GetVideoSourceConfigurations"
)

const (
	PTZGetNodes                = "GetNodes"
	PTZGetNode                 = "GetNode"
	PTZGetConfigurations       = "GetConfigurations"
	PTZGetConfiguration        = "GetConfiguration"
	PTZGetConfigurationOptions = "GetConfigurationOptions"
	PTZGetStatus               = "GetStatus"
	PTZContinuousMove          = "ContinuousMove"
	PTZRelativeMove            = "RelativeMove"
	PTZAbsoluteMove            = "AbsoluteMove"
	PTZStop                    = "Stop"
	PTZGetPresets              = "GetPresets"
	PTZGotoHomePosition        = "GotoHomePosition"
)

const (
	EventsGetEventProperties            = "GetEventProperties"
	EventsCreatePullPointSubscription   = "CreatePullPointSubscription"
	EventsPullMessages                  = "PullMessages"
	EventsSetSynchronizationPoint       = "SetSynchronizationPoint"
	EventsRenew                         = "Renew"
	EventsUnsubscribe                   = "Unsubscribe"
)

func GetRequestAction(b []byte) string {
	// <soap-env:Body><ns0:GetCapabilities xmlns:ns0="http://www.onvif.org/ver10/device/wsdl">
	// <v:Body><GetSystemDateAndTime xmlns="http://www.onvif.org/ver10/device/wsdl" /></v:Body>
	re := regexp.MustCompile(`Body[^<]+<([^ />]+)`)
	m := re.FindSubmatch(b)
	if len(m) != 2 {
		return ""
	}
	if i := bytes.IndexByte(m[1], ':'); i > 0 {
		return string(m[1][i+1:])
	}
	return string(m[1])
}

func GetCapabilitiesResponse(host string) []byte {
	e := NewEnvelope()
	e.Appendf(`<tds:GetCapabilitiesResponse>
	<tds:Capabilities>
		<tt:Device>
			<tt:XAddr>http://%s/onvif/device_service</tt:XAddr>
			<tt:Network>
				<tt:IPFilter>false</tt:IPFilter>
				<tt:ZeroConfiguration>false</tt:ZeroConfiguration>
				<tt:IPVersion6>false</tt:IPVersion6>
				<tt:DynDNS>false</tt:DynDNS>
			</tt:Network>
			<tt:System>
				<tt:DiscoveryResolve>false</tt:DiscoveryResolve>
				<tt:DiscoveryBye>false</tt:DiscoveryBye>
				<tt:RemoteDiscovery>false</tt:RemoteDiscovery>
				<tt:SystemBackup>false</tt:SystemBackup>
				<tt:SystemLogging>false</tt:SystemLogging>
				<tt:FirmwareUpgrade>false</tt:FirmwareUpgrade>
				<tt:SupportedVersions><tt:Major>2</tt:Major><tt:Minor>5</tt:Minor></tt:SupportedVersions>
			</tt:System>
			<tt:IO>
				<tt:InputConnectors>0</tt:InputConnectors>
				<tt:RelayOutputs>0</tt:RelayOutputs>
			</tt:IO>
			<tt:Security>
				<tt:TLS1.1>false</tt:TLS1.1>
				<tt:TLS1.2>false</tt:TLS1.2>
				<tt:OnboardKeyGeneration>false</tt:OnboardKeyGeneration>
				<tt:AccessPolicyConfig>false</tt:AccessPolicyConfig>
				<tt:X.509Token>false</tt:X.509Token>
				<tt:SAMLToken>false</tt:SAMLToken>
				<tt:KerberosToken>false</tt:KerberosToken>
				<tt:RELToken>false</tt:RELToken>
			</tt:Security>
		</tt:Device>
		<tt:Events>
			<tt:XAddr>http://%s/onvif/event_service</tt:XAddr>
			<tt:WSSubscriptionPolicySupport>false</tt:WSSubscriptionPolicySupport>
			<tt:WSPullPointSupport>true</tt:WSPullPointSupport>
			<tt:WSPausableSubscriptionManagerInterfaceSupport>false</tt:WSPausableSubscriptionManagerInterfaceSupport>
		</tt:Events>
		<tt:Media>
			<tt:XAddr>http://%s/onvif/media_service</tt:XAddr>
			<tt:StreamingCapabilities>
				<tt:RTPMulticast>false</tt:RTPMulticast>
				<tt:RTP_TCP>true</tt:RTP_TCP>
				<tt:RTP_RTSP_TCP>true</tt:RTP_RTSP_TCP>
			</tt:StreamingCapabilities>
		</tt:Media>
		<tt:PTZ>
			<tt:XAddr>http://%s/onvif/ptz_service</tt:XAddr>
		</tt:PTZ>
		<tt:Extension>
			<tt:DeviceIO>
				<tt:XAddr>http://%s/onvif/device_service</tt:XAddr>
				<tt:VideoSources>1</tt:VideoSources>
				<tt:VideoOutputs>0</tt:VideoOutputs>
				<tt:AudioSources>1</tt:AudioSources>
				<tt:AudioOutputs>0</tt:AudioOutputs>
				<tt:RelayOutputs>0</tt:RelayOutputs>
			</tt:DeviceIO>
		</tt:Extension>
	</tds:Capabilities>
</tds:GetCapabilitiesResponse>`, host, host, host, host, host)
	return e.Bytes()
}

func GetDeviceServiceCapabilitiesResponse() []byte {
	e := NewEnvelope()
	e.Append(`<tds:GetServiceCapabilitiesResponse>
	<tds:Capabilities>
		<tds:Network IPFilter="false" ZeroConfiguration="false" IPVersion6="false" DynDNS="false"/>
		<tds:Security TLS1.0="false" TLS1.1="false" TLS1.2="false" OnboardKeyGeneration="false" AccessPolicyConfig="false" DefaultAccessPolicy="false" Dot1X="false" RemoteUserHandling="false" X.509Token="false" SAMLToken="false" KerberosToken="false" UsernameToken="true" HttpDigest="false" RELToken="false"/>
		<tds:System DiscoveryResolve="false" DiscoveryBye="false" RemoteDiscovery="false" SystemBackup="false" SystemLogging="false" FirmwareUpgrade="false"/>
	</tds:Capabilities>
</tds:GetServiceCapabilitiesResponse>`)
	return e.Bytes()
}

func GetNetworkProtocolsResponse(httpPort, rtspPort int) []byte {
	if httpPort <= 0 {
		httpPort = 1984
	}
	if rtspPort <= 0 {
		rtspPort = 8554
	}
	e := NewEnvelope()
	e.Appendf(`<tds:GetNetworkProtocolsResponse>
	<tds:NetworkProtocols>
		<tt:Name>HTTP</tt:Name>
		<tt:Enabled>true</tt:Enabled>
		<tt:Port>%d</tt:Port>
	</tds:NetworkProtocols>
	<tds:NetworkProtocols>
		<tt:Name>RTSP</tt:Name>
		<tt:Enabled>true</tt:Enabled>
		<tt:Port>%d</tt:Port>
	</tds:NetworkProtocols>
</tds:GetNetworkProtocolsResponse>`, httpPort, rtspPort)
	return e.Bytes()
}

func GetServicesResponse(host string) []byte {
	e := NewEnvelope()
	e.Appendf(`<tds:GetServicesResponse>
	<tds:Service>
		<tds:Namespace>http://www.onvif.org/ver10/device/wsdl</tds:Namespace>
		<tds:XAddr>http://%s/onvif/device_service</tds:XAddr>
		<tds:Version><tt:Major>2</tt:Major><tt:Minor>5</tt:Minor></tds:Version>
	</tds:Service>
	<tds:Service>
		<tds:Namespace>http://www.onvif.org/ver10/media/wsdl</tds:Namespace>
		<tds:XAddr>http://%s/onvif/media_service</tds:XAddr>
		<tds:Version><tt:Major>2</tt:Major><tt:Minor>5</tt:Minor></tds:Version>
	</tds:Service>
	<tds:Service>
		<tds:Namespace>http://www.onvif.org/ver20/ptz/wsdl</tds:Namespace>
		<tds:XAddr>http://%s/onvif/ptz_service</tds:XAddr>
		<tds:Version><tt:Major>2</tt:Major><tt:Minor>5</tt:Minor></tds:Version>
	</tds:Service>
	<tds:Service>
		<tds:Namespace>http://www.onvif.org/ver10/events/wsdl</tds:Namespace>
		<tds:XAddr>http://%s/onvif/event_service</tds:XAddr>
		<tds:Version><tt:Major>2</tt:Major><tt:Minor>5</tt:Minor></tds:Version>
	</tds:Service>
</tds:GetServicesResponse>`, host, host, host, host)
	return e.Bytes()
}

func GetSystemDateAndTimeResponse() []byte {
	loc := time.Now()
	utc := loc.UTC()

	e := NewEnvelope()
	e.Appendf(`<tds:GetSystemDateAndTimeResponse>
	<tds:SystemDateAndTime>
		<tt:DateTimeType>NTP</tt:DateTimeType>
		<tt:DaylightSavings>true</tt:DaylightSavings>
		<tt:TimeZone>
			<tt:TZ>%s</tt:TZ>
		</tt:TimeZone>
		<tt:UTCDateTime>
			<tt:Time><tt:Hour>%d</tt:Hour><tt:Minute>%d</tt:Minute><tt:Second>%d</tt:Second></tt:Time>
			<tt:Date><tt:Year>%d</tt:Year><tt:Month>%d</tt:Month><tt:Day>%d</tt:Day></tt:Date>
		</tt:UTCDateTime>
		<tt:LocalDateTime>
			<tt:Time><tt:Hour>%d</tt:Hour><tt:Minute>%d</tt:Minute><tt:Second>%d</tt:Second></tt:Time>
			<tt:Date><tt:Year>%d</tt:Year><tt:Month>%d</tt:Month><tt:Day>%d</tt:Day></tt:Date>
		</tt:LocalDateTime>
	</tds:SystemDateAndTime>
</tds:GetSystemDateAndTimeResponse>`,
		GetPosixTZ(loc),
		utc.Hour(), utc.Minute(), utc.Second(), utc.Year(), utc.Month(), utc.Day(),
		loc.Hour(), loc.Minute(), loc.Second(), loc.Year(), loc.Month(), loc.Day(),
	)
	return e.Bytes()
}

func GetDeviceInformationResponse(manuf, model, firmware, serial string) []byte {
	e := NewEnvelope()
	e.Appendf(`<tds:GetDeviceInformationResponse>
	<tds:Manufacturer>%s</tds:Manufacturer>
	<tds:Model>%s</tds:Model>
	<tds:FirmwareVersion>%s</tds:FirmwareVersion>
	<tds:SerialNumber>%s</tds:SerialNumber>
	<tds:HardwareId>1.00</tds:HardwareId>
</tds:GetDeviceInformationResponse>`,
		html.EscapeString(manuf),
		html.EscapeString(model),
		html.EscapeString(firmware),
		html.EscapeString(serial),
	)
	return e.Bytes()
}

func GetScopesResponse(name, hardware string) []byte {
	if name == "" {
		name = "go2rtc"
	}
	if hardware == "" {
		hardware = name
	}
	e := NewEnvelope()
	e.Appendf(`<tds:GetScopesResponse>
	<tds:Scopes><tt:ScopeDef>Fixed</tt:ScopeDef><tt:ScopeItem>onvif://www.onvif.org/name/%s</tt:ScopeItem></tds:Scopes>
	<tds:Scopes><tt:ScopeDef>Fixed</tt:ScopeDef><tt:ScopeItem>onvif://www.onvif.org/hardware/%s</tt:ScopeItem></tds:Scopes>
	<tds:Scopes><tt:ScopeDef>Fixed</tt:ScopeDef><tt:ScopeItem>onvif://www.onvif.org/location/local</tt:ScopeItem></tds:Scopes>
	<tds:Scopes><tt:ScopeDef>Fixed</tt:ScopeDef><tt:ScopeItem>onvif://www.onvif.org/Profile/Streaming</tt:ScopeItem></tds:Scopes>
	<tds:Scopes><tt:ScopeDef>Fixed</tt:ScopeDef><tt:ScopeItem>onvif://www.onvif.org/Profile/S</tt:ScopeItem></tds:Scopes>
	<tds:Scopes><tt:ScopeDef>Fixed</tt:ScopeDef><tt:ScopeItem>onvif://www.onvif.org/type/ptz</tt:ScopeItem></tds:Scopes>
	<tds:Scopes><tt:ScopeDef>Fixed</tt:ScopeDef><tt:ScopeItem>onvif://www.onvif.org/type/Network_Video_Transmitter</tt:ScopeItem></tds:Scopes>
</tds:GetScopesResponse>`, html.EscapeString(name), html.EscapeString(hardware))
	return e.Bytes()
}

func GetNetworkInterfacesResponse(name, mac, ip string, prefix int) []byte {
	if name == "" {
		name = "eth0"
	}
	if mac == "" {
		mac = "00:00:00:00:00:00"
	}
	if prefix <= 0 || prefix > 32 {
		prefix = 24
	}
	e := NewEnvelope()
	e.Appendf(`<tds:GetNetworkInterfacesResponse>
	<tds:NetworkInterfaces token="%s">
		<tt:Enabled>true</tt:Enabled>
		<tt:Info>
			<tt:Name>%s</tt:Name>
			<tt:HwAddress>%s</tt:HwAddress>
			<tt:MTU>1500</tt:MTU>
		</tt:Info>
		<tt:IPv4>
			<tt:Enabled>true</tt:Enabled>
			<tt:Config>
				<tt:Manual>
					<tt:Address>%s</tt:Address>
					<tt:PrefixLength>%d</tt:PrefixLength>
				</tt:Manual>
				<tt:DHCP>false</tt:DHCP>
			</tt:Config>
		</tt:IPv4>
	</tds:NetworkInterfaces>
</tds:GetNetworkInterfacesResponse>`, name, name, mac, ip, prefix)
	return e.Bytes()
}

func GetProfilesResponse(names []string) []byte {
	return GetProfilesResponseWithPTZ(names, nil)
}

type StreamConfig struct {
	Name    string
	Width   int
	Height  int
	FPS     int
	Bitrate int
	HasPTZ  bool
	HasZoom bool
}

func (c StreamConfig) normalized() StreamConfig {
	if c.Width <= 0 {
		c.Width = 1920
	}
	if c.Height <= 0 {
		c.Height = 1080
	}
	if c.FPS <= 0 {
		c.FPS = 20
	}
	if c.Bitrate <= 0 {
		if c.Width >= 1280 {
			c.Bitrate = 4096
		} else {
			c.Bitrate = 1024
		}
	}
	return c
}

func GetProfilesResponseWithPTZ(names []string, hasPTZ func(string) bool) []byte {
	cfgs := make([]StreamConfig, 0, len(names))
	for _, name := range names {
		cfgs = append(cfgs, StreamConfig{
			Name:   name,
			HasPTZ: hasPTZ != nil && hasPTZ(name),
		})
	}
	return GetProfilesResponseWithConfig(cfgs)
}

func GetProfilesResponseWithConfig(cfgs []StreamConfig) []byte {
	e := NewEnvelope()
	e.Append(`<trt:GetProfilesResponse>`)
	for _, cfg := range cfgs {
		appendProfile(e, "Profiles", cfg.normalized())
	}
	e.Append(`</trt:GetProfilesResponse>`)
	return e.Bytes()
}

func GetProfileResponse(name string) []byte {
	return GetProfileResponseWithPTZ(name, false)
}

func GetProfileResponseWithPTZ(name string, hasPTZ bool) []byte {
	return GetProfileResponseWithConfig(StreamConfig{Name: name, HasPTZ: hasPTZ})
}

func GetProfileResponseWithConfig(cfg StreamConfig) []byte {
	e := NewEnvelope()
	e.Append(`<trt:GetProfileResponse>`)
	appendProfile(e, "Profile", cfg.normalized())
	e.Append(`</trt:GetProfileResponse>`)
	return e.Bytes()
}

func appendProfile(e *Envelope, tag string, cfg StreamConfig) {
	// go2rtc name = ONVIF Profile Name = ONVIF Profile token
	e.Appendf(`<trt:%s token="%s" fixed="true">`, tag, cfg.Name)
	e.Appendf(`<tt:Name>%s</tt:Name>`, cfg.Name)
	appendVideoSourceConfiguration(e, "tt:VideoSourceConfiguration", cfg)
	appendAudioSourceConfiguration(e, "AudioSourceConfiguration")
	appendVideoEncoderConfiguration(e, "tt:VideoEncoderConfiguration", cfg)
	appendAudioEncoderConfiguration(e, "AudioEncoderConfiguration")
	if cfg.HasPTZ {
		appendPTZConfiguration(e, "tt:PTZConfiguration", "ptz_"+cfg.Name, cfg.HasZoom)
	}
	e.Appendf(`</trt:%s>`, tag)
}

func appendAudioSourceConfiguration(e *Envelope, tag string) {
	e.Appendf(`<tt:%s token="asc">
	<tt:Name>AudioSourceCfg</tt:Name>
	<tt:UseCount>1</tt:UseCount>
	<tt:SourceToken>audio_source_0</tt:SourceToken>
</tt:%s>`, tag, tag)
}

func appendAudioEncoderConfiguration(e *Envelope, tag string) {
	e.Appendf(`<tt:%s token="aec">
	<tt:Name>AudioEncoderCfg</tt:Name>
	<tt:UseCount>1</tt:UseCount>
	<tt:Encoding>G711</tt:Encoding>
	<tt:Bitrate>64</tt:Bitrate>
	<tt:SampleRate>8</tt:SampleRate>
	<tt:Multicast>
		<tt:Address><tt:Type>IPv4</tt:Type><tt:IPv4Address>0.0.0.0</tt:IPv4Address></tt:Address>
		<tt:Port>0</tt:Port>
		<tt:TTL>0</tt:TTL>
		<tt:AutoStart>false</tt:AutoStart>
	</tt:Multicast>
	<tt:SessionTimeout>PT10S</tt:SessionTimeout>
</tt:%s>`, tag, tag)
}

func appendPTZConfiguration(e *Envelope, tag, token string, hasZoom bool) {
	if token == "" {
		token = "ptz_cfg"
	}
	zoomDefaults := ""
	zoomSpeed := ""
	zoomLimits := ""
	if hasZoom {
		zoomDefaults = `
	<tt:DefaultAbsoluteZoomPositionSpace>http://www.onvif.org/ver10/tptz/ZoomSpaces/PositionGenericSpace</tt:DefaultAbsoluteZoomPositionSpace>
	<tt:DefaultRelativeZoomTranslationSpace>http://www.onvif.org/ver10/tptz/ZoomSpaces/TranslationGenericSpace</tt:DefaultRelativeZoomTranslationSpace>
	<tt:DefaultContinuousZoomVelocitySpace>http://www.onvif.org/ver10/tptz/ZoomSpaces/VelocityGenericSpace</tt:DefaultContinuousZoomVelocitySpace>`
		zoomSpeed = `
		<tt:Zoom x="0.5" space="http://www.onvif.org/ver10/tptz/ZoomSpaces/ZoomGenericSpeedSpace"/>`
		zoomLimits = `
	<tt:ZoomLimits>
		<tt:Range>
			<tt:URI>http://www.onvif.org/ver10/tptz/ZoomSpaces/PositionGenericSpace</tt:URI>
			<tt:XRange><tt:Min>0.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
		</tt:Range>
	</tt:ZoomLimits>`
	}
	e.Appendf(`<%s token="%s">
	<tt:Name>PTZConfig</tt:Name>
	<tt:UseCount>1</tt:UseCount>
	<tt:NodeToken>ptz_node</tt:NodeToken>
	<tt:DefaultAbsolutePantTiltPositionSpace>http://www.onvif.org/ver10/tptz/PanTiltSpaces/PositionGenericSpace</tt:DefaultAbsolutePantTiltPositionSpace>
	<tt:DefaultRelativePanTiltTranslationSpace>http://www.onvif.org/ver10/tptz/PanTiltSpaces/TranslationGenericSpace</tt:DefaultRelativePanTiltTranslationSpace>
	<tt:DefaultContinuousPanTiltVelocitySpace>http://www.onvif.org/ver10/tptz/PanTiltSpaces/VelocityGenericSpace</tt:DefaultContinuousPanTiltVelocitySpace>%s
	<tt:DefaultPTZSpeed>
		<tt:PanTilt x="0.5" y="0.5" space="http://www.onvif.org/ver10/tptz/PanTiltSpaces/GenericSpeedSpace"/>%s
	</tt:DefaultPTZSpeed>
	<tt:DefaultPTZTimeout>PT5S</tt:DefaultPTZTimeout>
	<tt:PanTiltLimits>
		<tt:Range>
			<tt:URI>http://www.onvif.org/ver10/tptz/PanTiltSpaces/PositionGenericSpace</tt:URI>
			<tt:XRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:XRange>
			<tt:YRange><tt:Min>-1.0</tt:Min><tt:Max>1.0</tt:Max></tt:YRange>
		</tt:Range>
	</tt:PanTiltLimits>%s
</%s>`, tag, token, zoomDefaults, zoomSpeed, zoomLimits, tag)
}

func GetVideoSourcesResponse(names []string) []byte {
	cfgs := make([]StreamConfig, 0, len(names))
	for _, name := range names {
		cfgs = append(cfgs, StreamConfig{Name: name})
	}
	return GetVideoSourcesResponseWithConfig(cfgs)
}

func GetVideoSourcesResponseWithConfig(cfgs []StreamConfig) []byte {
	// go2rtc name = ONVIF VideoSource token
	e := NewEnvelope()
	e.Append(`<trt:GetVideoSourcesResponse>`)
	for _, raw := range cfgs {
		cfg := raw.normalized()
		e.Appendf(`<trt:VideoSources token="%s">
	<tt:Framerate>%d.000000</tt:Framerate>
	<tt:Resolution><tt:Width>%d</tt:Width><tt:Height>%d</tt:Height></tt:Resolution>
</trt:VideoSources>`, cfg.Name, cfg.FPS, cfg.Width, cfg.Height)
	}
	e.Append(`</trt:GetVideoSourcesResponse>`)
	return e.Bytes()
}

func GetVideoSourceConfigurationsResponse(names []string) []byte {
	cfgs := make([]StreamConfig, 0, len(names))
	for _, name := range names {
		cfgs = append(cfgs, StreamConfig{Name: name})
	}
	return GetVideoSourceConfigurationsResponseWithConfig(cfgs)
}

func GetVideoSourceConfigurationsResponseWithConfig(cfgs []StreamConfig) []byte {
	e := NewEnvelope()
	e.Append(`<trt:GetVideoSourceConfigurationsResponse>`)
	for _, cfg := range cfgs {
		appendVideoSourceConfiguration(e, "trt:Configurations", cfg.normalized())
	}
	e.Append(`</trt:GetVideoSourceConfigurationsResponse>`)
	return e.Bytes()
}

func GetVideoSourceConfigurationResponse(name string) []byte {
	return GetVideoSourceConfigurationResponseWithConfig(StreamConfig{Name: name})
}

func GetVideoSourceConfigurationResponseWithConfig(cfg StreamConfig) []byte {
	e := NewEnvelope()
	e.Append(`<trt:GetVideoSourceConfigurationResponse>`)
	appendVideoSourceConfiguration(e, "trt:Configuration", cfg.normalized())
	e.Append(`</trt:GetVideoSourceConfigurationResponse>`)
	return e.Bytes()
}

func appendVideoSourceConfiguration(e *Envelope, tag string, cfg StreamConfig) {
	// go2rtc name = ONVIF VideoSourceConfiguration token
	e.Appendf(`<%s token="%s">
	<tt:Name>VSC_%s</tt:Name>
	<tt:UseCount>1</tt:UseCount>
	<tt:SourceToken>%s</tt:SourceToken>
	<tt:Bounds x="0" y="0" width="%d" height="%d"></tt:Bounds>
</%s>`, tag, cfg.Name, cfg.Name, cfg.Name, cfg.Width, cfg.Height, tag)
}

func GetVideoEncoderConfigurationsResponse() []byte {
	return GetVideoEncoderConfigurationsResponseWithConfig([]StreamConfig{{Name: "vec"}})
}

func GetVideoEncoderConfigurationsResponseWithConfig(cfgs []StreamConfig) []byte {
	e := NewEnvelope()
	e.Append(`<trt:GetVideoEncoderConfigurationsResponse>`)
	if len(cfgs) == 0 {
		appendVideoEncoderConfiguration(e, "trt:Configurations", StreamConfig{Name: "vec"}.normalized())
	} else {
		for _, cfg := range cfgs {
			appendVideoEncoderConfiguration(e, "trt:Configurations", cfg.normalized())
		}
	}
	e.Append(`</trt:GetVideoEncoderConfigurationsResponse>`)
	return e.Bytes()
}

func GetVideoEncoderConfigurationResponse() []byte {
	return GetVideoEncoderConfigurationResponseWithConfig(StreamConfig{Name: "vec"})
}

func GetVideoEncoderConfigurationResponseWithConfig(cfg StreamConfig) []byte {
	e := NewEnvelope()
	e.Append(`<trt:GetVideoEncoderConfigurationResponse>`)
	appendVideoEncoderConfiguration(e, "trt:Configuration", cfg.normalized())
	e.Append(`</trt:GetVideoEncoderConfigurationResponse>`)
	return e.Bytes()
}

func appendVideoEncoderConfiguration(e *Envelope, tag string, cfg StreamConfig) {
	token := "vec"
	if cfg.Name != "" && cfg.Name != "vec" {
		token = "vec_" + cfg.Name
	}
	// empty `RateControl` important for UniFi Protect
	e.Appendf(`<%s token="%s">
		<tt:Name>%s</tt:Name>
        <tt:UseCount>1</tt:UseCount>
		<tt:Encoding>H264</tt:Encoding>
		<tt:Resolution><tt:Width>%d</tt:Width><tt:Height>%d</tt:Height></tt:Resolution>
        <tt:Quality>5</tt:Quality>
		<tt:RateControl><tt:FrameRateLimit>%d</tt:FrameRateLimit><tt:EncodingInterval>1</tt:EncodingInterval><tt:BitrateLimit>%d</tt:BitrateLimit></tt:RateControl>
        <tt:H264><tt:GovLength>40</tt:GovLength><tt:H264Profile>Main</tt:H264Profile></tt:H264>
		<tt:Multicast>
			<tt:Address><tt:Type>IPv4</tt:Type><tt:IPv4Address>0.0.0.0</tt:IPv4Address></tt:Address>
			<tt:Port>0</tt:Port>
			<tt:TTL>0</tt:TTL>
			<tt:AutoStart>false</tt:AutoStart>
		</tt:Multicast>
        <tt:SessionTimeout>PT10S</tt:SessionTimeout>
	</%s>`, tag, token, token, cfg.Width, cfg.Height, cfg.FPS, cfg.Bitrate, tag)
}

func GetVideoEncoderConfigurationOptionsResponse(cfgs []StreamConfig) []byte {
	e := NewEnvelope()
	e.Append(`<trt:GetVideoEncoderConfigurationOptionsResponse>
	<trt:Options>
		<tt:QualityRange><tt:Min>1</tt:Min><tt:Max>6</tt:Max></tt:QualityRange>
		<tt:H264>`)
	seen := map[[2]int]bool{}
	for _, raw := range cfgs {
		cfg := raw.normalized()
		key := [2]int{cfg.Width, cfg.Height}
		if seen[key] {
			continue
		}
		seen[key] = true
		e.Appendf(`
			<tt:ResolutionsAvailable><tt:Width>%d</tt:Width><tt:Height>%d</tt:Height></tt:ResolutionsAvailable>`, cfg.Width, cfg.Height)
	}
	if len(seen) == 0 {
		e.Append(`
			<tt:ResolutionsAvailable><tt:Width>1920</tt:Width><tt:Height>1080</tt:Height></tt:ResolutionsAvailable>`)
	}
	e.Append(`
			<tt:GovLengthRange><tt:Min>1</tt:Min><tt:Max>100</tt:Max></tt:GovLengthRange>
			<tt:FrameRateRange><tt:Min>1</tt:Min><tt:Max>30</tt:Max></tt:FrameRateRange>
			<tt:EncodingIntervalRange><tt:Min>1</tt:Min><tt:Max>100</tt:Max></tt:EncodingIntervalRange>
			<tt:H264ProfilesSupported>Main</tt:H264ProfilesSupported>
			<tt:H264ProfilesSupported>High</tt:H264ProfilesSupported>
		</tt:H264>
	</trt:Options>
</trt:GetVideoEncoderConfigurationOptionsResponse>`)
	return e.Bytes()
}

func GetVideoSourceConfigurationOptionsResponse(cfgs []StreamConfig) []byte {
	maxW, maxH := 1920, 1080
	for _, raw := range cfgs {
		cfg := raw.normalized()
		if cfg.Width > maxW {
			maxW = cfg.Width
		}
		if cfg.Height > maxH {
			maxH = cfg.Height
		}
	}
	e := NewEnvelope()
	e.Appendf(`<trt:GetVideoSourceConfigurationOptionsResponse>
	<trt:Options>
		<tt:BoundsRange>
			<tt:XRange><tt:Min>0</tt:Min><tt:Max>0</tt:Max></tt:XRange>
			<tt:YRange><tt:Min>0</tt:Min><tt:Max>0</tt:Max></tt:YRange>
			<tt:WidthRange><tt:Min>320</tt:Min><tt:Max>%d</tt:Max></tt:WidthRange>
			<tt:HeightRange><tt:Min>240</tt:Min><tt:Max>%d</tt:Max></tt:HeightRange>
		</tt:BoundsRange>`, maxW, maxH)
	for _, cfg := range cfgs {
		e.Appendf(`
		<tt:VideoSourceTokensAvailable>%s</tt:VideoSourceTokensAvailable>`, cfg.Name)
	}
	e.Append(`
	</trt:Options>
</trt:GetVideoSourceConfigurationOptionsResponse>`)
	return e.Bytes()
}

func GetStreamUriResponse(uri string) []byte {
	e := NewEnvelope()
	e.Appendf(`<trt:GetStreamUriResponse><trt:MediaUri><tt:Uri>%s</tt:Uri></trt:MediaUri></trt:GetStreamUriResponse>`, uri)
	return e.Bytes()
}

func GetSnapshotUriResponse(uri string) []byte {
	e := NewEnvelope()
	e.Appendf(`<trt:GetSnapshotUriResponse><trt:MediaUri><tt:Uri>%s</tt:Uri></trt:MediaUri></trt:GetSnapshotUriResponse>`, uri)
	return e.Bytes()
}

func StaticResponse(operation string) []byte {
	switch operation {
	case DeviceGetSystemDateAndTime:
		return GetSystemDateAndTimeResponse()
	case MediaGetVideoEncoderConfiguration:
		return GetVideoEncoderConfigurationResponse()
	case MediaGetVideoEncoderConfigurations:
		return GetVideoEncoderConfigurationsResponse()
	}

	e := NewEnvelope()
	e.Append(responses[operation])
	return e.Bytes()
}

func NotAuthorizedResponse() []byte {
	e := NewEnvelope()
	e.Append(`<s:Fault>
	<s:Code>
		<s:Value>s:Sender</s:Value>
		<s:Subcode>
			<s:Value xmlns:ter="http://www.onvif.org/ver10/error">ter:NotAuthorized</s:Value>
		</s:Subcode>
	</s:Code>
	<s:Reason>
		<s:Text xml:lang="en">NotAuthorized</s:Text>
	</s:Reason>
</s:Fault>`)
	return e.Bytes()
}

var responses = map[string]string{
	ServiceGetServiceCapabilities: `<trt:GetServiceCapabilitiesResponse>
	<trt:Capabilities SnapshotUri="true" Rotation="false" VideoSourceMode="false" OSD="false" TemporaryOSDText="false" EXICompression="false">
		<trt:StreamingCapabilities RTPMulticast="false" RTP_TCP="false" RTP_RTSP_TCP="true" NonAggregateControl="false" NoRTSPStreaming="false" />
	</trt:Capabilities>
</trt:GetServiceCapabilitiesResponse>`,

	DeviceGetDiscoveryMode:         `<tds:GetDiscoveryModeResponse><tds:DiscoveryMode>Discoverable</tds:DiscoveryMode></tds:GetDiscoveryModeResponse>`,
	DeviceGetDNS:                   `<tds:GetDNSResponse><tds:DNSInformation /></tds:GetDNSResponse>`,
	DeviceGetHostname:              `<tds:GetHostnameResponse><tds:HostnameInformation /></tds:GetHostnameResponse>`,
	DeviceGetNetworkDefaultGateway: `<tds:GetNetworkDefaultGatewayResponse><tds:NetworkGateway /></tds:GetNetworkDefaultGatewayResponse>`,
	DeviceGetNTP:                   `<tds:GetNTPResponse><tds:NTPInformation /></tds:GetNTPResponse>`,
	DeviceSetSystemDateAndTime:     `<tds:SetSystemDateAndTimeResponse />`,
	DeviceSystemReboot:             `<tds:SystemRebootResponse><tds:Message>OK</tds:Message></tds:SystemRebootResponse>`,

	DeviceGetNetworkInterfaces: `<tds:GetNetworkInterfacesResponse />`,
	DeviceGetNetworkProtocols:  `<tds:GetNetworkProtocolsResponse />`,
	DeviceGetScopes: `<tds:GetScopesResponse>
	<tds:Scopes><tt:ScopeDef>Fixed</tt:ScopeDef><tt:ScopeItem>onvif://www.onvif.org/name/go2rtc</tt:ScopeItem></tds:Scopes>
	<tds:Scopes><tt:ScopeDef>Fixed</tt:ScopeDef><tt:ScopeItem>onvif://www.onvif.org/location/github</tt:ScopeItem></tds:Scopes>
	<tds:Scopes><tt:ScopeDef>Fixed</tt:ScopeDef><tt:ScopeItem>onvif://www.onvif.org/Profile/Streaming</tt:ScopeItem></tds:Scopes>
	<tds:Scopes><tt:ScopeDef>Fixed</tt:ScopeDef><tt:ScopeItem>onvif://www.onvif.org/Profile/S</tt:ScopeItem></tds:Scopes>
	<tds:Scopes><tt:ScopeDef>Fixed</tt:ScopeDef><tt:ScopeItem>onvif://www.onvif.org/type/ptz</tt:ScopeItem></tds:Scopes>
	<tds:Scopes><tt:ScopeDef>Fixed</tt:ScopeDef><tt:ScopeItem>onvif://www.onvif.org/type/Network_Video_Transmitter</tt:ScopeItem></tds:Scopes>
</tds:GetScopesResponse>`,

	MediaGetAudioEncoderConfigurations: `<trt:GetAudioEncoderConfigurationsResponse>
	<trt:Configurations token="aec">
		<tt:Name>AudioEncoderCfg</tt:Name>
		<tt:UseCount>1</tt:UseCount>
		<tt:Encoding>G711</tt:Encoding>
		<tt:Bitrate>64</tt:Bitrate>
		<tt:SampleRate>8</tt:SampleRate>
		<tt:Multicast>
			<tt:Address><tt:Type>IPv4</tt:Type><tt:IPv4Address>0.0.0.0</tt:IPv4Address></tt:Address>
			<tt:Port>0</tt:Port>
			<tt:TTL>0</tt:TTL>
			<tt:AutoStart>false</tt:AutoStart>
		</tt:Multicast>
		<tt:SessionTimeout>PT10S</tt:SessionTimeout>
	</trt:Configurations>
</trt:GetAudioEncoderConfigurationsResponse>`,
	MediaGetAudioSources: `<trt:GetAudioSourcesResponse>
	<trt:AudioSources token="audio_source_0">
		<tt:Channels>1</tt:Channels>
	</trt:AudioSources>
</trt:GetAudioSourcesResponse>`,
	MediaGetAudioSourceConfigurations: `<trt:GetAudioSourceConfigurationsResponse>
	<trt:Configurations token="asc">
		<tt:Name>AudioSourceCfg</tt:Name>
		<tt:UseCount>1</tt:UseCount>
		<tt:SourceToken>audio_source_0</tt:SourceToken>
	</trt:Configurations>
</trt:GetAudioSourceConfigurationsResponse>`,

	MediaGetVideoEncoderConfigurationOptions: `<trt:GetVideoEncoderConfigurationOptionsResponse>
   <trt:Options>
       <tt:QualityRange><tt:Min>1</tt:Min><tt:Max>6</tt:Max></tt:QualityRange>
	   <tt:H264>
		   <tt:ResolutionsAvailable><tt:Width>1920</tt:Width><tt:Height>1080</tt:Height></tt:ResolutionsAvailable>
		   <tt:GovLengthRange><tt:Min>0</tt:Min><tt:Max>100</tt:Max></tt:GovLengthRange>
		   <tt:FrameRateRange><tt:Min>1</tt:Min><tt:Max>30</tt:Max></tt:FrameRateRange>
		   <tt:EncodingIntervalRange><tt:Min>1</tt:Min><tt:Max>100</tt:Max></tt:EncodingIntervalRange>
           <tt:H264ProfilesSupported>Main</tt:H264ProfilesSupported>
	   </tt:H264>
   </trt:Options>
</trt:GetVideoEncoderConfigurationOptionsResponse>`,
}
