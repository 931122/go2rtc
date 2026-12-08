package xiaomi

import (
	"testing"

	"github.com/AlexxIT/go2rtc/internal/streams"
	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/stretchr/testify/require"
)

func TestParseXiaomiSourceAndOps(t *testing.T) {
	tgt, ok := parseXiaomiSource("xiaomi://1000001:cn@192.0.2.10?did=100000001&model=chuangmi.camera.021a04&subtype=2")
	require.True(t, ok)
	require.Equal(t, "100000001", tgt.did)
	require.Equal(t, [5]int{1, 2, 3, 4, 5}, tgt.ops)

	tgt, ok = parseXiaomiSource("xiaomi://1000001:cn@192.0.2.20?did=200000002&model=xiaomi.camera.pc02&subtype=2")
	require.True(t, ok)
	require.Equal(t, "200000002", tgt.did)
	require.Equal(t, [5]int{1, 2, 3, 4, -1001}, tgt.ops)

	tgt, ok = parseXiaomiSource("xiaomi://1000001:cn@192.0.2.20?did=200000002&model=xiaomi.camera.pc02&ptz_ops=10,20,30,40,50")
	require.True(t, ok)
	require.Equal(t, [5]int{10, 20, 30, 40, 50}, tgt.ops)
}

func TestResolveXiaomiPTZTargetFollowsLoopback(t *testing.T) {
	noop := func(string) (core.Producer, error) { return nil, nil }
	streams.HandleFunc("xiaomi", noop)
	streams.HandleFunc("rtsp", noop)
	streams.HandleFunc("ffmpeg", noop)

	_, err := streams.New("test_raw", "xiaomi://1000001:cn@192.0.2.10?did=100000001&model=chuangmi.camera.021a04&subtype=2")
	require.NoError(t, err)
	_, err = streams.New("test_hd", "rtsp://127.0.0.1:8554/test_raw")
	require.NoError(t, err)
	_, err = streams.New("test_ff", "ffmpeg:test_raw#video=h264")
	require.NoError(t, err)
	_, err = streams.New("test_plain", "rtsp://192.0.2.10:554/main")
	require.NoError(t, err)

	tgt, ok := resolveXiaomiPTZTarget("test_raw")
	require.True(t, ok)
	require.Equal(t, "100000001", tgt.did)

	tgt, ok = resolveXiaomiPTZTarget("test_hd")
	require.True(t, ok)
	require.Equal(t, "100000001", tgt.did)

	tgt, ok = resolveXiaomiPTZTarget("test_ff")
	require.True(t, ok)
	require.Equal(t, "100000001", tgt.did)

	_, ok = resolveXiaomiPTZTarget("test_plain")
	require.False(t, ok)

	m := reLocalRTSPRef.FindStringSubmatch("exec:ffmpeg -i rtsp://127.0.0.1:8554/test_raw?video=h265 -f rtsp {output}")
	require.Len(t, m, 2)
	require.Equal(t, "test_raw", m[1])
}
