# go2rtc (Xiaomi Enhanced) Home Assistant Add-on

Customized `go2rtc` built automatically from `https://github.com/931122/go2rtc` with:

- **Xiaomi PC02 (`xiaomi.camera.pc02`)**: automatic `TUTK_CS2` local P2P negotiation, low-latency CS2 buffers, and `0x0112`/`0x0113` MISS PTZ control (`/api/xiaomi/ptz`).
- **Full ONVIF Server**: WS-Discovery (`239.255.255.250:3702`), auto-probed SPS stream resolutions, ONVIF PTZ bridge, and ONVIF PullPoint Events (`/onvif/event_service`) for Synology Surveillance Station and other NVRs.
- **Zero-Cloud-Polling LAN Motion**: direct local `miio` UDP `54321` AI human detection (`siid=8, piid=14`) plus `/api/xiaomi/events` webhook endpoint for Home Assistant automations.

## Configuration

Place your configuration in Home Assistant's `/config/go2rtc.yaml`.

To let Home Assistant Core reuse this add-on instead of running its built-in `go2rtc`, add to `/config/configuration.yaml`:

```yaml
go2rtc:
  url: http://127.0.0.1:1984
```
