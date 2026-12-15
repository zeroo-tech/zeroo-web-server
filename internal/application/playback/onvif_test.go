package playback

import (
	"context"
	"testing"
	"time"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	domainmedia "zweb-server/internal/domain/media"
	"zweb-server/internal/domain/port"
)

type fakeMediaRepo struct {
	domainmedia.Repository
	nodes []*domainmedia.Node
}

func (f fakeMediaRepo) ListNodes(role string) ([]*domainmedia.Node, error) {
	out := make([]*domainmedia.Node, 0, len(f.nodes))
	for _, n := range f.nodes {
		if role == domainmedia.NodeTypeMedia && !n.SupportsLive() {
			continue
		}
		out = append(out, n)
	}
	return out, nil
}

type fakeZMS struct {
	added     []string
	rangeFrom int64
	rangeTo   int64
	deleted   []string
	statsFor  string
}

func (f *fakeZMS) OpenRTP(context.Context, string, int, string, string, string, int) (int, error) {
	return 0, nil
}
func (f *fakeZMS) CloseRTP(context.Context, string, int, string, string, string) error { return nil }
func (f *fakeZMS) CloseStream(context.Context, string, int, string, string, string) error {
	return nil
}
func (f *fakeZMS) AddStreamProxy(_ context.Context, _ string, _ int, _ string, _ string, stream, _ string) (string, error) {
	f.added = append(f.added, stream)
	f.statsFor = stream
	return "key-" + stream, nil
}
func (f *fakeZMS) AddReplayProxy(_ context.Context, _ string, _ int, _ string, _ string, stream, _ string, fromMs, toMs int64) (string, error) {
	f.added = append(f.added, stream)
	f.rangeFrom, f.rangeTo = fromMs, toMs
	f.statsFor = stream
	return "key-" + stream, nil
}
func (f *fakeZMS) DelStreamProxy(_ context.Context, _ string, _ int, _ string, key string) error {
	f.deleted = append(f.deleted, key)
	return nil
}
func (f *fakeZMS) StreamStats(_ context.Context, _ string, _ int, _ string, _ string) (map[string]domainmedia.StreamStat, error) {
	return map[string]domainmedia.StreamStat{
		f.statsFor: {Stream: f.statsFor, BytesSpeed: 1000},
	}, nil
}

type fakeONVIFPlaybacker struct {
	recs     []port.DeviceRecording
	lastFrom int64
	lastTo   int64
	replayOf string
}

func (f *fakeONVIFPlaybacker) SearchRecordings(_ context.Context, _ int64, _ string, fromMs, toMs int64) ([]port.DeviceRecording, error) {
	f.lastFrom, f.lastTo = fromMs, toMs
	return f.recs, nil
}
func (f *fakeONVIFPlaybacker) ReplayURI(_ context.Context, _ int64, token string) (string, error) {
	f.replayOf = token
	return "rtsp://10.0.0.9/rec/" + token, nil
}

func newTestService(t *testing.T) (*Service, *fakeZMS, *fakeONVIFPlaybacker) {
	t.Helper()
	zms := &fakeZMS{}
	pb := &fakeONVIFPlaybacker{}
	repo := fakeMediaRepo{nodes: []*domainmedia.Node{{ID: 1, Type: domainmedia.NodeTypeMedia, IP: "127.0.0.1", HTTPPort: 8080, RTSPPort: 554, Online: true}}}
	svc := NewService(repo, zms)
	svc.SetONVIFPlaybacker(pb)
	return svc, zms, pb
}

func testChannel() (*channel.Channel, *device.Device, *device.Binding) {
	dev := &device.Device{ID: 7, InternalCode: "DEV7"}
	ch := &channel.Channel{ID: 9, DeviceID: 7, InternalCode: "CH9", ExternalKey: "vs_9"}
	b := &device.Binding{DeviceID: 7, Protocol: device.ProtocolONVIF}
	return ch, dev, b
}

func TestONVIFQueryRecordsClamp(t *testing.T) {
	svc, _, pb := newTestService(t)
	pb.recs = []port.DeviceRecording{
		{Token: "R1", SourceID: "vs_9", StartMs: 1000, EndMs: 5000},
		{Token: "R2", SourceID: "vs_9", StartMs: 9000, EndMs: 12000},
	}
	ch, dev, b := testChannel()
	segs, err := svc.ListRecords(context.Background(), ch, dev, b, 2000, 10000)
	if err != nil {
		t.Fatalf("ListRecords: %v", err)
	}
	if len(segs) != 2 {
		t.Fatalf("want 2 segments, got %+v", segs)
	}
	if segs[0].StartMs != 2000 || segs[0].EndMs != 5000 {
		t.Fatalf("first segment not clamped: %+v", segs[0])
	}
	if segs[1].StartMs != 9000 || segs[1].EndMs != 10000 {
		t.Fatalf("second segment not clamped: %+v", segs[1])
	}
}

func TestONVIFStartStopPlayback(t *testing.T) {
	svc, zms, pb := newTestService(t)
	pb.recs = []port.DeviceRecording{{Token: "R1", SourceID: "vs_9", StartMs: 5000, EndMs: 9000}}
	ch, dev, b := testChannel()

	st, err := svc.StartPlayback(context.Background(), ch, dev, b, 6000, 8000)
	if err != nil {
		t.Fatalf("StartPlayback: %v", err)
	}
	if len(zms.added) != 1 || zms.added[0] != "DEV7_CH9_playback" {
		t.Fatalf("unexpected proxy add: %+v", zms.added)
	}
	if zms.rangeFrom != 6000 || zms.rangeTo != 8000 {
		t.Fatalf("unexpected replay range: %d-%d", zms.rangeFrom, zms.rangeTo)
	}
	if pb.replayOf != "R1" {
		t.Fatalf("ReplayURI token: %q", pb.replayOf)
	}
	if st.URLs["rtsp"] != "rtsp://127.0.0.1:554/live/DEV7_CH9_playback" {
		t.Fatalf("unexpected urls: %+v", st.URLs)
	}

	if err := svc.StopPlayback(context.Background(), ch, dev, b); err != nil {
		t.Fatalf("StopPlayback: %v", err)
	}
	if len(zms.deleted) != 1 || zms.deleted[0] != "key-DEV7_CH9_playback" {
		t.Fatalf("unexpected proxy delete: %+v", zms.deleted)
	}
	if len(svc.sessions) != 0 {
		t.Fatalf("session not cleaned: %+v", svc.sessions)
	}
}

func TestONVIFPickRecording(t *testing.T) {
	recs := []port.DeviceRecording{
		{Token: "A", StartMs: 0, EndMs: 1000},
		{Token: "B", StartMs: 3000, EndMs: 4000},
	}
	if r := pickRecording(recs, 500); r == nil || r.Token != "A" {
		t.Fatalf("inside: %+v", r)
	}
	if r := pickRecording(recs, 2000); r == nil || r.Token != "B" {
		t.Fatalf("gap should pick next: %+v", r)
	}
	if r := pickRecording(recs, 5000); r == nil || r.Token != "B" {
		t.Fatalf("after last should fall back: %+v", r)
	}
	if r := pickRecording(nil, 1); r != nil {
		t.Fatalf("empty should be nil: %+v", r)
	}
}

func TestONVIFWaitStreamTimeout(t *testing.T) {
	svc, zms, _ := newTestService(t)
	zms.statsFor = "other"
	start := time.Now()
	err := svc.waitStream(context.Background(), domainmedia.Node{IP: "127.0.0.1", HTTPPort: 8080},
		"DEV7_CH9_playback", 300*time.Millisecond)
	if err == nil {
		t.Fatal("want timeout error")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("timeout too slow: %v", time.Since(start))
	}
}
