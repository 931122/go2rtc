package onvif

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/AlexxIT/go2rtc/internal/api"
	"github.com/AlexxIT/go2rtc/internal/app"
	"github.com/AlexxIT/go2rtc/internal/rtsp"
	"github.com/AlexxIT/go2rtc/internal/streams"
	"github.com/AlexxIT/go2rtc/pkg/onvif"
)

func initExt() {
	// Optional per-camera virtual ONVIF servers (independent ports/MACs/UUIDs/events)
	initVirtualCameras()

	// ONVIF server WS-Discovery responder (UDP 239.255.255.250:3702)
	go startDiscovery()

	// Warm up stream resolutions in background so NVR discovery/verify gets instant real dimensions
	time.AfterFunc(2*time.Second, func() {
		allStreamConfigs()
	})
}

func handleExtONVIF(w http.ResponseWriter, r *http.Request, cam *virtualCamera) bool {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return true
	}

	operation := onvif.GetRequestAction(b)
	if operation == "" {
		http.Error(w, "malformed request body", http.StatusBadRequest)
		return true
	}

	log.Debug().Str("remote", r.RemoteAddr).Str("path", r.URL.Path).Str("op", operation).Msg("[onvif] request")
	log.Trace().Msgf("[onvif] server request %s %s:\n%s", r.Method, r.RequestURI, b)

	if auth != nil {
		switch operation {
		case onvif.DeviceGetSystemDateAndTime:
		case onvif.DeviceGetServices:
		case onvif.DeviceGetCapabilities:
		case onvif.ServiceGetServiceCapabilities:
		case onvif.DeviceGetHostname:
		default:
			if !auth.Validate(b) {
				log.Debug().Str("addr", r.RemoteAddr).Msg("[onvif] auth failed")
				w.WriteHeader(http.StatusUnauthorized)
				w.Header().Set("Content-Type", "application/soap+xml; charset=utf-8")
				_, _ = w.Write(onvif.NotAuthorizedResponse())
				return true
			}
		}
	}

	switch operation {
	case onvif.ServiceGetServiceCapabilities:
		if isEventsCapabilitiesRequest(r, b) {
			b = onvif.GetEventsServiceCapabilitiesResponse()
		} else if isPTZCapabilitiesRequest(r, b) {
			b = onvif.GetPTZServiceCapabilitiesResponse()
		} else if isDeviceIOCapabilitiesRequest(b) {
			b = onvif.GetDeviceIOServiceCapabilitiesResponse(cam.hasAudioOut())
		} else if isDeviceCapabilitiesRequest(r, b) {
			b = onvif.GetDeviceServiceCapabilitiesResponse()
		} else {
			b = onvif.ExtStaticResponse(operation)
		}

	case onvif.DeviceGetNetworkInterfaces:
		name, mac, ip, prefix := primaryLANInterface()
		if cam != nil && cam.MAC != "" {
			mac = cam.MAC
		}
		b = onvif.GetNetworkInterfacesResponse(name, mac, ip, prefix)

	case onvif.DeviceGetNetworkProtocols:
		rtspPort, _ := strconv.Atoi(rtsp.Port)
		httpPort := api.Port
		if cam != nil && cam.Port > 0 {
			httpPort = cam.Port
		}
		b = onvif.GetNetworkProtocolsResponse(httpPort, rtspPort)

	case onvif.DeviceGetScopes:
		if cam != nil {
			b = onvif.GetScopesResponse(scopeSegment(cam.Name), scopeSegment(cam.Model))
		} else {
			b = onvif.ExtStaticResponse(operation)
		}

	case onvif.DeviceGetSystemDateAndTime, // important for Hass
		onvif.DeviceSetSystemDateAndTime, // return just OK
		onvif.DeviceGetDiscoveryMode,
		onvif.DeviceGetDNS,
		onvif.DeviceGetHostname,
		onvif.DeviceGetNetworkDefaultGateway,
		onvif.DeviceGetNTP,
		onvif.MediaGetAudioEncoderConfigurations,
		onvif.MediaGetAudioSources,
		onvif.MediaGetAudioSourceConfigurations:
		b = onvif.ExtStaticResponse(operation)

	case onvif.MediaGetVideoEncoderConfiguration:
		token := onvif.FindTagValue(b, "ConfigurationToken")
		name := strings.TrimPrefix(token, "vec_")
		b = onvif.GetVideoEncoderConfigurationResponseWithConfig(streamConfigFor(name))

	case onvif.MediaGetVideoEncoderConfigurations:
		b = onvif.GetVideoEncoderConfigurationsResponseWithConfig(cam.streamConfigs())

	case onvif.MediaGetVideoEncoderConfigurationOptions:
		token := onvif.FindTagValue(b, "ProfileToken")
		if token == "" {
			token = strings.TrimPrefix(onvif.FindTagValue(b, "ConfigurationToken"), "vec_")
		}
		if token != "" && cam.allowsStream(token) && streams.Get(token) != nil {
			b = onvif.GetVideoEncoderConfigurationOptionsResponse([]onvif.StreamConfig{streamConfigFor(token)})
		} else {
			b = onvif.GetVideoEncoderConfigurationOptionsResponse(cam.streamConfigs())
		}

	case onvif.DeviceGetCapabilities:
		// important for Hass: Media section
		b = onvif.ExtGetCapabilitiesResponseWithAudioOut(r.Host, cam.hasAudioOut())

	case onvif.DeviceGetServices:
		b = onvif.ExtGetServicesResponseWithAudioOut(r.Host, cam.hasAudioOut())

	case onvif.DeviceGetDeviceInformation:
		// important for Hass: SerialNumber (unique server ID)
		if cam != nil {
			b = onvif.ExtGetDeviceInformationResponse(cam.Manufacturer, cam.Model, app.Version, cam.Serial)
		} else {
			b = onvif.ExtGetDeviceInformationResponse("go2rtc", "go2rtc", app.Version, r.Host)
		}

	case onvif.DeviceSystemReboot:
		b = onvif.ExtStaticResponse(operation)

		time.AfterFunc(time.Second, func() {
			os.Exit(0)
		})

	case onvif.MediaGetVideoSources:
		b = onvif.GetVideoSourcesResponseWithConfig(cam.streamConfigs())

	case onvif.MediaGetProfiles:
		// important for Hass: H264 codec, width, height
		b = onvif.GetProfilesResponseWithConfig(cam.streamConfigs())

	case onvif.MediaGetProfile:
		token := onvif.FindTagValue(b, "ProfileToken")
		b = onvif.GetProfileResponseWithConfig(cam.streamConfigFor(token))

	case onvif.MediaGetVideoSourceConfigurations:
		// important for Happytime Onvif Client
		b = onvif.GetVideoSourceConfigurationsResponseWithConfig(cam.streamConfigs())

	case onvif.MediaGetVideoSourceConfiguration:
		token := onvif.FindTagValue(b, "ConfigurationToken")
		b = onvif.GetVideoSourceConfigurationResponseWithConfig(streamConfigFor(token))

	case onvif.MediaGetStreamUri:
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host // in case of Host without port
		}

		// The profile token is the stream name, escape it so names with
		// characters like % or / are looked up correctly
		token := onvif.FindTagValue(b, "ProfileToken")
		uri := "rtsp://" + host + ":" + rtsp.Port + "/" + url.PathEscape(token)
		b = onvif.GetStreamUriResponse(uri)

	case onvif.MediaGetSnapshotUri:
		token := onvif.FindTagValue(b, "ProfileToken")
		uri := "http://" + r.Host + "/api/frame.jpeg?src=" + url.QueryEscape(token)
		b = onvif.GetSnapshotUriResponse(uri)

	default:
		if resp, ok := handleEvents(r, operation, b, cam); ok {
			b = resp
		} else if resp, ok := handleAudioOut(operation, b, cam); ok {
			b = resp
		} else if resp, ok := handlePTZ(operation, b, cam); ok {
			b = resp
		} else if cam == nil {
			// Fall back to upstream handler for any future upstream operations.
			r.Body = io.NopCloser(bytes.NewReader(b))
			return false
		} else {
			http.Error(w, "unsupported operation", http.StatusBadRequest)
			log.Warn().Msgf("[onvif] unsupported operation: %s", operation)
			log.Debug().Msgf("[onvif] unsupported request:\n%s", b)
			return true
		}
	}

	log.Trace().Msgf("[onvif] server response:\n%s", b)

	w.Header().Set("Content-Type", "application/soap+xml; charset=utf-8")
	if _, err = w.Write(b); err != nil {
		log.Error().Err(err).Caller().Send()
	}
	return true
}
