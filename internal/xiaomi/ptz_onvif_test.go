package xiaomi

import (
	"testing"

	"github.com/AlexxIT/go2rtc/internal/streams"
	"github.com/AlexxIT/go2rtc/pkg/core"
)

func TestParseXiaomiSourceAndOps(t *testing.T) {
	tgt, ok := parseXiaomiSource("xiaomi://1000001:cn@192.0.2.10?did=100000001&model=chuangmi.camera.021a04&subtype=2")
	if !ok || tgt.did != "100000001" || tgt.ops != [5]int{1, 2, 3, 4, 5} {
		t.Fatalf("unexpected target: %+v ok=%v", tgt, ok)
	}

	tgt, ok = parseXiaomiSource("xiaomi://1000001:cn@192.0.2.20?did=200000002&model=xiaomi.camera.pc02&subtype=2")
	if !ok || tgt.did != "200000002" || tgt.ops != [5]int{1, 2, 3, 4, -1001} {
		t.Fatalf("unexpected PC02 target: %+v ok=%v", tgt, ok)
	}

	tgt, ok = parseXiaomiSource("xiaomi://1000001:cn@192.0.2.20?did=200000002&model=xiaomi.camera.pc02&ptz_ops=10,20,30,40,50")
	if !ok || tgt.ops != [5]int{10, 20, 30, 40, 50} {
		t.Fatalf("unexpected override ops: %+v ok=%v", tgt, ok)
	}
}

func TestResolveXiaomiPTZTargetFollowsLoopback(t *testing.T) {
	noop := func(string) (core.Producer, error) { return nil, nil }
	streams.HandleFunc("xiaomi", noop)
	streams.HandleFunc("rtsp", noop)
	streams.HandleFunc("ffmpeg", noop)

	for name, src := range map[string]string{
		"test_raw":   "xiaomi://1000001:cn@192.0.2.10?did=100000001&model=chuangmi.camera.021a04&subtype=2",
		"test_hd":    "rtsp://127.0.0.1:8554/test_raw",
		"test_ff":    "ffmpeg:test_raw#video=h264",
		"test_plain": "rtsp://192.0.2.10:554/main",
	} {
		if _, err := streams.New(name, src); err != nil {
			t.Fatalf("streams.New(%s): %v", name, err)
		}
	}

	for _, name := range []string{"test_raw", "test_hd", "test_ff"} {
		tgt, ok := resolveXiaomiPTZTarget(name)
		if !ok || tgt.did != "100000001" {
			t.Fatalf("resolveXiaomiPTZTarget(%s) = %+v ok=%v", name, tgt, ok)
		}
	}
	if _, ok := resolveXiaomiPTZTarget("test_plain"); ok {
		t.Fatal("expected test_plain not to resolve xiaomi PTZ target")
	}

	m := reLocalRTSPRef.FindStringSubmatch("exec:ffmpeg -i rtsp://127.0.0.1:8554/test_raw?video=h265 -f rtsp {output}")
	if len(m) != 2 || m[1] != "test_raw" {
		t.Fatalf("unexpected reLocalRTSPRef match: %v", m)
	}
}
