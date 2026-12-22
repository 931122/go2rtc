package onvif

import (
	"crypto/sha1"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/AlexxIT/go2rtc/internal/api"
	"github.com/AlexxIT/go2rtc/internal/app"
	"github.com/AlexxIT/go2rtc/pkg/onvif"
)

type virtualCameraConfig struct {
	Name         string            `yaml:"name"`
	Listen       string            `yaml:"listen"`
	Manufacturer string            `yaml:"manufacturer"`
	Model        string            `yaml:"model"`
	Serial       string            `yaml:"serial"`
	MAC          string            `yaml:"mac"`
	Streams      []string          `yaml:"streams"`
	Backchannel  bool              `yaml:"backchannel"`
	PTZ          *webhookPTZConfig `yaml:"ptz"`
}

type virtualCamera struct {
	Name         string
	Listen       string
	Port         int
	Manufacturer string
	Model        string
	Serial       string
	MAC          string
	Streams      []string
	Backchannel  bool
	streamSet    map[string]bool
	ptzHandler   PTZHandler
}

type discoveryTarget struct {
	UUID  string
	Port  int
	Name  string
	Model string
}

var (
	virtualCamMu      sync.RWMutex
	virtualCameras    []*virtualCamera
	advertiseMainPort bool
)

func initVirtualCameras() {
	var cfg struct {
		ONVIF struct {
			AdvertiseMain bool                  `yaml:"advertise_main"`
			Cameras       []virtualCameraConfig `yaml:"cameras"`
		} `yaml:"onvif"`
	}
	app.LoadConfig(&cfg)

	cams := buildVirtualCameras(cfg.ONVIF.Cameras)

	virtualCamMu.Lock()
	virtualCameras = cams
	advertiseMainPort = cfg.ONVIF.AdvertiseMain
	virtualCamMu.Unlock()

	for _, cam := range cams {
		if cam.ptzHandler != nil {
			RegisterPTZHandler(cam.ptzHandler)
		}
		c := cam
		go c.serveHTTP()
	}
}

func buildVirtualCameras(cfgs []virtualCameraConfig) []*virtualCamera {
	var out []*virtualCamera
	for idx, c := range cfgs {
		listen := strings.TrimSpace(c.Listen)
		if listen == "" {
			continue
		}
		_, portStr, err := net.SplitHostPort(listen)
		if err != nil {
			continue
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || port <= 0 {
			continue
		}

		name := strings.TrimSpace(c.Name)
		if name == "" {
			name = fmt.Sprintf("camera_%d", idx+1)
		}
		manuf := strings.TrimSpace(c.Manufacturer)
		if manuf == "" {
			manuf = "go2rtc"
		}
		model := strings.TrimSpace(c.Model)
		if model == "" {
			model = name
		}
		serial := strings.TrimSpace(c.Serial)
		if serial == "" {
			serial = name
		}
		mac := normalizeVirtualMAC(c.MAC, name, port)

		var streams []string
		streamSet := make(map[string]bool, len(c.Streams))
		for _, s := range c.Streams {
			s = strings.TrimSpace(s)
			if s == "" || streamSet[s] {
				continue
			}
			streamSet[s] = true
			streams = append(streams, s)
		}
		if len(streams) == 0 {
			continue
		}

		cam := &virtualCamera{
			Name:         name,
			Listen:       listen,
			Port:         port,
			Manufacturer: manuf,
			Model:        model,
			Serial:       serial,
			MAC:          mac,
			Streams:      streams,
			Backchannel:  c.Backchannel,
			streamSet:    streamSet,
		}
		if c.PTZ != nil {
			if h := newWebhookPTZHandler(name, streams, c.PTZ); h != nil {
				cam.ptzHandler = h
			}
		}
		out = append(out, cam)
	}
	return out
}

func normalizeVirtualMAC(rawMAC, name string, port int) string {
	rawMAC = strings.TrimSpace(rawMAC)
	if hw, err := net.ParseMAC(rawMAC); err == nil && len(hw) == 6 {
		return strings.ToUpper(hw.String())
	}
	sum := sha1.Sum([]byte(fmt.Sprintf("go2rtc-onvif-mac:%s:%d", name, port)))
	// Locally administered unicast MAC address (bit 1 = 1, bit 0 = 0 -> 0x02).
	b0 := (sum[0] & 0xfe) | 0x02
	return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", b0, sum[1], sum[2], sum[3], sum[4], sum[5])
}

func (c *virtualCamera) deviceUUID(localIP string) string {
	seed := fmt.Sprintf("go2rtc-onvif-cam:%s:%s:%d:%s", c.Name, c.MAC, c.Port, localIP)
	sum := sha1.Sum([]byte(seed))
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

func (c *virtualCamera) allowsStream(name string) bool {
	if c == nil {
		return true
	}
	return c.streamSet[name]
}

func (c *virtualCamera) allowedStreamMap() map[string]bool {
	if c == nil {
		return nil
	}
	cp := make(map[string]bool, len(c.streamSet))
	for k, v := range c.streamSet {
		cp[k] = v
	}
	return cp
}

func (c *virtualCamera) hasAudioOut() bool {
	return c != nil && c.Backchannel
}

func (c *virtualCamera) streamConfigFor(name string) onvif.StreamConfig {
	cfg := streamConfigFor(name)
	cfg.HasAudioOut = c.hasAudioOut()
	return cfg
}

func (c *virtualCamera) streamConfigs() []onvif.StreamConfig {
	if c == nil {
		return allStreamConfigs()
	}
	cfgs := streamConfigsForNames(c.Streams)
	if c.Backchannel {
		for i := range cfgs {
			cfgs[i].HasAudioOut = true
		}
	}
	return cfgs
}

func (c *virtualCamera) ptzStreamNames() []string {
	if c == nil {
		return ptzStreamNames()
	}
	var res []string
	for _, name := range c.Streams {
		if hasPTZ(name) {
			res = append(res, name)
		}
	}
	return res
}

func scopeSegment(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "go2rtc"
	}
	return url.PathEscape(strings.ReplaceAll(s, " ", "_"))
}

func (c *virtualCamera) httpHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/onvif/", func(w http.ResponseWriter, r *http.Request) {
		handleExtONVIF(w, r, c)
	})
	mux.HandleFunc("/api/frame.jpeg", func(w http.ResponseWriter, r *http.Request) {
		if src := r.URL.Query().Get("src"); src != "" && !c.allowsStream(src) {
			http.Error(w, "stream not allowed on this virtual camera", http.StatusNotFound)
			return
		}
		if api.Handler != nil {
			api.Handler.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
	return mux
}

func (c *virtualCamera) serveHTTP() {
	ln, err := net.Listen("tcp", c.Listen)
	if err != nil {
		log.Error().Err(err).Str("camera", c.Name).Str("listen", c.Listen).Msg("[onvif] virtual camera listen failed")
		return
	}
	log.Info().
		Str("camera", c.Name).
		Str("listen", c.Listen).
		Str("mac", c.MAC).
		Strs("streams", c.Streams).
		Msg("[onvif] virtual camera listening")

	srv := &http.Server{Handler: c.httpHandler()}
	if err := srv.Serve(ln); err != nil {
		log.Error().Err(err).Str("camera", c.Name).Msg("[onvif] virtual camera server stopped")
	}
}

func getDiscoveryTargets(localIP string, ifi *net.Interface, mainPort int) []discoveryTarget {
	virtualCamMu.RLock()
	cams := append([]*virtualCamera(nil), virtualCameras...)
	advMain := advertiseMainPort
	virtualCamMu.RUnlock()

	var targets []discoveryTarget
	if len(cams) == 0 || advMain {
		if mainPort > 0 {
			targets = append(targets, discoveryTarget{
				UUID:  deviceUUID(localIP, ifi),
				Port:  mainPort,
				Name:  "go2rtc",
				Model: "go2rtc",
			})
		}
	}
	for _, cam := range cams {
		targets = append(targets, discoveryTarget{
			UUID:  cam.deviceUUID(localIP),
			Port:  cam.Port,
			Name:  cam.Name,
			Model: cam.Model,
		})
	}
	return targets
}
