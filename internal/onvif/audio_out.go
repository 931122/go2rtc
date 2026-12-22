package onvif

import (
	"bytes"

	"github.com/AlexxIT/go2rtc/pkg/onvif"
)

func isDeviceIOCapabilitiesRequest(body []byte) bool {
	return bytes.Contains(body, []byte("ver10/deviceIO/wsdl"))
}

func handleAudioOut(operation string, body []byte, cam *virtualCamera) ([]byte, bool) {
	isDevIO := bytes.Contains(body, []byte("ver10/deviceIO/wsdl"))
	enabled := cam.hasAudioOut()

	ns := "trt"
	if isDevIO {
		ns = "tmd"
	}

	switch operation {
	case "GetAudioOutputs":
		e := onvif.NewExtEnvelope()
		if !enabled {
			e.Appendf(`<%s:GetAudioOutputsResponse />`, ns)
			return e.Bytes(), true
		}
		if isDevIO {
			e.Append(`<tmd:GetAudioOutputsResponse>
	<tmd:Token>audio_output_0</tmd:Token>
</tmd:GetAudioOutputsResponse>`)
		} else {
			e.Append(`<trt:GetAudioOutputsResponse>
	<trt:AudioOutputs token="audio_output_0"/>
</trt:GetAudioOutputsResponse>`)
		}
		return e.Bytes(), true

	case "GetAudioOutputConfigurations", "GetCompatibleAudioOutputConfigurations":
		e := onvif.NewExtEnvelope()
		if !enabled {
			e.Appendf(`<trt:%sResponse />`, operation)
			return e.Bytes(), true
		}
		e.Appendf(`<trt:%sResponse>
	<trt:Configurations token="aoc">
		<tt:Name>AudioOutputCfg</tt:Name>
		<tt:UseCount>1</tt:UseCount>
		<tt:OutputToken>audio_output_0</tt:OutputToken>
		<tt:SendPrimacy>www.onvif.org/ver20/HalfDuplex/Client</tt:SendPrimacy>
		<tt:OutputLevel>100</tt:OutputLevel>
	</trt:Configurations>
</trt:%sResponse>`, operation, operation)
		return e.Bytes(), true

	case "GetAudioOutputConfiguration":
		e := onvif.NewExtEnvelope()
		if !enabled {
			e.Appendf(`<%s:GetAudioOutputConfigurationResponse />`, ns)
			return e.Bytes(), true
		}
		if isDevIO {
			e.Append(`<tmd:GetAudioOutputConfigurationResponse>
	<tmd:AudioOutputConfiguration token="aoc">
		<tt:Name>AudioOutputCfg</tt:Name>
		<tt:UseCount>1</tt:UseCount>
		<tt:OutputToken>audio_output_0</tt:OutputToken>
		<tt:SendPrimacy>www.onvif.org/ver20/HalfDuplex/Client</tt:SendPrimacy>
		<tt:OutputLevel>100</tt:OutputLevel>
	</tmd:AudioOutputConfiguration>
</tmd:GetAudioOutputConfigurationResponse>`)
		} else {
			e.Append(`<trt:GetAudioOutputConfigurationResponse>
	<trt:Configuration token="aoc">
		<tt:Name>AudioOutputCfg</tt:Name>
		<tt:UseCount>1</tt:UseCount>
		<tt:OutputToken>audio_output_0</tt:OutputToken>
		<tt:SendPrimacy>www.onvif.org/ver20/HalfDuplex/Client</tt:SendPrimacy>
		<tt:OutputLevel>100</tt:OutputLevel>
	</trt:Configuration>
</trt:GetAudioOutputConfigurationResponse>`)
		}
		return e.Bytes(), true

	case "GetAudioOutputConfigurationOptions":
		e := onvif.NewExtEnvelope()
		if !enabled {
			e.Appendf(`<%s:GetAudioOutputConfigurationOptionsResponse />`, ns)
			return e.Bytes(), true
		}
		tag := "trt:Options"
		if isDevIO {
			tag = "tmd:AudioOutputConfigurationOptions"
		}
		e.Appendf(`<%s:GetAudioOutputConfigurationOptionsResponse>
	<%s>
		<tt:OutputTokensAvailable>audio_output_0</tt:OutputTokensAvailable>
		<tt:SendPrimacyOptions>www.onvif.org/ver20/HalfDuplex/Client</tt:SendPrimacyOptions>
		<tt:OutputLevelRange><tt:Min>0</tt:Min><tt:Max>100</tt:Max></tt:OutputLevelRange>
	</%s>
</%s:GetAudioOutputConfigurationOptionsResponse>`, ns, tag, tag, ns)
		return e.Bytes(), true

	case "GetAudioDecoderConfigurations", "GetCompatibleAudioDecoderConfigurations":
		e := onvif.NewExtEnvelope()
		if !enabled {
			e.Appendf(`<trt:%sResponse />`, operation)
			return e.Bytes(), true
		}
		e.Appendf(`<trt:%sResponse>
	<trt:Configurations token="adc">
		<tt:Name>AudioDecoderCfg</tt:Name>
		<tt:UseCount>1</tt:UseCount>
	</trt:Configurations>
</trt:%sResponse>`, operation, operation)
		return e.Bytes(), true

	case "GetAudioDecoderConfiguration":
		e := onvif.NewExtEnvelope()
		if !enabled {
			e.Append(`<trt:GetAudioDecoderConfigurationResponse />`)
			return e.Bytes(), true
		}
		e.Append(`<trt:GetAudioDecoderConfigurationResponse>
	<trt:Configuration token="adc">
		<tt:Name>AudioDecoderCfg</tt:Name>
		<tt:UseCount>1</tt:UseCount>
	</trt:Configuration>
</trt:GetAudioDecoderConfigurationResponse>`)
		return e.Bytes(), true

	case "GetAudioDecoderConfigurationOptions":
		e := onvif.NewExtEnvelope()
		if !enabled {
			e.Append(`<trt:GetAudioDecoderConfigurationOptionsResponse />`)
			return e.Bytes(), true
		}
		e.Append(`<trt:GetAudioDecoderConfigurationOptionsResponse>
	<trt:Options>
		<tt:G711DecOptions>
			<tt:Bitrate><tt:Items>64</tt:Items></tt:Bitrate>
			<tt:SampleRateRange><tt:Items>8</tt:Items></tt:SampleRateRange>
		</tt:G711DecOptions>
	</trt:Options>
</trt:GetAudioDecoderConfigurationOptionsResponse>`)
		return e.Bytes(), true

	case "AddAudioOutputConfiguration", "AddAudioDecoderConfiguration",
		"RemoveAudioOutputConfiguration", "RemoveAudioDecoderConfiguration",
		"SetAudioOutputConfiguration", "SetAudioDecoderConfiguration":
		e := onvif.NewExtEnvelope()
		e.Appendf(`<%s:%sResponse />`, ns, operation)
		return e.Bytes(), true
	}

	return nil, false
}
