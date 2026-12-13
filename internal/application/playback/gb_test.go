package playback

import (
	"context"
	"errors"
	"testing"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	"zweb-server/internal/domain/port"
	"zweb-server/internal/gbsip"
)

func TestNormalizeGBRecords(t *testing.T) {
	items := []gbsip.RecordItem{
		{StartTime: "2024-01-02T10:00:00", EndTime: "2024-01-02T11:00:00", FileSize: "1048576"},
		{StartTime: "2024-01-02 09:00:00", EndTime: "2024-01-02 09:30:00", FileSize: "2048"},
		{StartTime: "bad", EndTime: "2024-01-02T09:30:00"},
		{StartTime: "2024-01-02T12:00:00", EndTime: "2024-01-02T12:00:00"}, // 空片段丢弃
	}
	segs := normalizeGBRecords(items)
	if len(segs) != 2 {
		t.Fatalf("want 2 segments, got %d: %+v", len(segs), segs)
	}
	if segs[0].StartMs >= segs[1].StartMs {
		t.Fatalf("segments not sorted: %+v", segs)
	}
	if segs[1].SizeBytes != 1048576 {
		t.Fatalf("size parse: %+v", segs[1])
	}
	if segs[0].DurationMs != 30*60*1000 {
		t.Fatalf("duration: %+v", segs[0])
	}
}

func TestParseGBTimeFormats(t *testing.T) {
	for _, s := range []string{
		"2024-01-02T10:00:00",
		"2024-01-02 10:00:00",
		"2024-01-02T10:00:00+08:00",
	} {
		if _, ok := parseGBTime(s); !ok {
			t.Fatalf("should parse %q", s)
		}
	}
	if _, ok := parseGBTime("24-01-02"); ok {
		t.Fatal("should not parse invalid time")
	}
}

func TestDriverUnsupported(t *testing.T) {
	svc := NewService(nil, nil)
	_, err := svc.ListRecords(context.Background(), &channel.Channel{ID: 1}, &device.Device{ID: 1},
		&device.Binding{Protocol: device.ProtocolONVIF}, 0, 1)
	if !errors.Is(err, port.ErrPlaybackUnsupported) {
		t.Fatalf("want ErrPlaybackUnsupported, got %v", err)
	}
	if err := svc.StopPlayback(context.Background(), &channel.Channel{ID: 1}, &device.Device{ID: 1},
		&device.Binding{Protocol: device.ProtocolONVIF}); err != nil {
		t.Fatalf("stop should be nil for unsupported protocol, got %v", err)
	}
}
