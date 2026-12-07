package onvif

import (
	"bytes"
	"crypto/sha1"
	"fmt"
	"html"
	"net"
	"strconv"
	"strings"

	"github.com/AlexxIT/go2rtc/internal/api"
	"github.com/AlexxIT/go2rtc/pkg/onvif"
)

var wsDiscoveryAddr = &net.UDPAddr{
	IP:   net.IPv4(239, 255, 255, 250),
	Port: 3702,
}

func startDiscovery() {
	port := api.Port
	if port <= 0 {
		return
	}

	ifaces := lanMulticastInterfaces()
	if len(ifaces) == 0 {
		go serveDiscoveryOnInterface(nil, port)
		return
	}

	for _, iface := range ifaces {
		ifi := iface
		go serveDiscoveryOnInterface(&ifi, port)
	}
}

func isVirtualInterface(name string) bool {
	lower := strings.ToLower(name)
	for _, prefix := range []string{"docker", "br-", "veth", "hassio", "virbr", "cni", "flannel", "kube", "podman", "cilium", "tailscale", "wg"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func lanMulticastInterfaces() []net.Interface {
	all, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var res []net.Interface
	for _, ifi := range all {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagMulticast == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		if isVirtualInterface(ifi.Name) {
			continue
		}
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil {
				res = append(res, ifi)
				break
			}
		}
	}
	return res
}

func serveDiscoveryOnInterface(ifi *net.Interface, apiPort int) {
	conn, err := net.ListenMulticastUDP("udp4", ifi, wsDiscoveryAddr)
	if err != nil {
		log.Debug().Err(err).Msg("[onvif] ws-discovery listen failed")
		return
	}
	defer conn.Close()

	ifName := "default"
	if ifi != nil {
		ifName = ifi.Name
	}
	log.Info().Str("iface", ifName).Int("port", apiPort).Msg("[onvif] ws-discovery listening on 239.255.255.250:3702")

	buf := make([]byte, 8192)
	for {
		n, remoteAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		msg := buf[:n]
		if !isWSProbe(msg) {
			continue
		}

		localIP := localIPForPeer(remoteAddr.IP, ifi)
		if localIP == "" {
			continue
		}

		relatesTo := onvif.FindTagValue(msg, "MessageID")
		for _, target := range getDiscoveryTargets(localIP, ifi, apiPort) {
			resp := buildProbeMatchWithMeta(relatesTo, target.UUID, localIP, target.Port, target.Name, target.Model)
			if _, err = conn.WriteToUDP(resp, remoteAddr); err != nil {
				log.Debug().Err(err).Str("remote", remoteAddr.String()).Str("camera", target.Name).Msg("[onvif] ws-discovery reply failed")
				continue
			}
			log.Debug().Str("remote", remoteAddr.String()).Str("xaddr", localIP).Int("port", target.Port).Str("camera", target.Name).Msg("[onvif] ws-discovery probe match sent")
		}
	}
}

func isWSProbe(b []byte) bool {
	if !bytes.Contains(b, []byte("Probe")) {
		return false
	}
	if bytes.Contains(b, []byte("ProbeMatches")) {
		return false
	}
	return true
}

func localIPForPeer(peerIP net.IP, ifi *net.Interface) string {
	if peerIP != nil {
		if c, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: peerIP, Port: 3702}); err == nil {
			addr := c.LocalAddr().(*net.UDPAddr)
			_ = c.Close()
			if ip4 := addr.IP.To4(); ip4 != nil && !ip4.IsLoopback() {
				return ip4.String()
			}
		}
	}
	if ifi != nil {
		if addrs, err := ifi.Addrs(); err == nil {
			for _, a := range addrs {
				if ipnet, ok := a.(*net.IPNet); ok {
					if ip4 := ipnet.IP.To4(); ip4 != nil && !ip4.IsLoopback() {
						return ip4.String()
					}
				}
			}
		}
	}
	_, _, ip, _ := primaryLANInterface()
	return ip
}

func primaryLANInterface() (name, mac, ip string, prefix int) {
	ifaces := lanMulticastInterfaces()
	for _, ifi := range ifaces {
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok {
				if ip4 := ipnet.IP.To4(); ip4 != nil && !ip4.IsLoopback() {
					ones, _ := ipnet.Mask.Size()
					return ifi.Name, ifi.HardwareAddr.String(), ip4.String(), ones
				}
			}
		}
	}
	return "eth0", "00:00:00:00:00:00", "127.0.0.1", 24
}

func deviceUUID(localIP string, ifi *net.Interface) string {
	seed := "go2rtc-onvif-" + localIP
	if ifi != nil && len(ifi.HardwareAddr) > 0 {
		seed = "go2rtc-onvif-" + ifi.HardwareAddr.String()
	}
	sum := sha1.Sum([]byte(seed))
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

func buildProbeMatch(relatesTo, devUUID, localIP string, apiPort int) []byte {
	return buildProbeMatchWithMeta(relatesTo, devUUID, localIP, apiPort, "go2rtc", "go2rtc")
}

func buildProbeMatchWithMeta(relatesTo, devUUID, localIP string, port int, name, model string) []byte {
	xaddr := "http://" + net.JoinHostPort(localIP, strconv.Itoa(port)) + "/onvif/device_service"
	relatesTag := ""
	if relatesTo != "" {
		relatesTag = "\n\t\t<a:RelatesTo>" + html.EscapeString(relatesTo) + "</a:RelatesTo>"
	}
	scopeName := html.EscapeString(scopeSegment(name))
	scopeModel := html.EscapeString(scopeSegment(model))
	msg := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:a="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" xmlns:dn="http://www.onvif.org/ver10/network/wsdl" xmlns:tds="http://www.onvif.org/ver10/device/wsdl">
	<s:Header>
		<a:MessageID>urn:uuid:%s</a:MessageID>%s
		<a:To s:mustUnderstand="true">http://schemas.xmlsoap.org/ws/2004/08/addressing/role/anonymous</a:To>
		<a:Action s:mustUnderstand="true">http://schemas.xmlsoap.org/ws/2005/04/discovery/ProbeMatches</a:Action>
	</s:Header>
	<s:Body>
		<d:ProbeMatches>
			<d:ProbeMatch>
				<a:EndpointReference>
					<a:Address>urn:uuid:%s</a:Address>
				</a:EndpointReference>
				<d:Types>dn:NetworkVideoTransmitter tds:Device</d:Types>
				<d:Scopes>onvif://www.onvif.org/type/video_encoder onvif://www.onvif.org/type/audio_encoder onvif://www.onvif.org/type/ptz onvif://www.onvif.org/Profile/Streaming onvif://www.onvif.org/Profile/S onvif://www.onvif.org/name/%s onvif://www.onvif.org/hardware/%s</d:Scopes>
				<d:XAddrs>%s</d:XAddrs>
				<d:MetadataVersion>1</d:MetadataVersion>
			</d:ProbeMatch>
		</d:ProbeMatches>
	</s:Body>
</s:Envelope>`, onvif.UUID(), relatesTag, devUUID, scopeName, scopeModel, xaddr)
	return []byte(msg)
}
