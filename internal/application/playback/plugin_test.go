package playback

import (
	"context"
	"testing"

	"zweb-server/internal/domain/channel"
	"zweb-server/internal/domain/device"
	"zweb-server/internal/domain/port"
)

type fakePluginPlaybacker struct {
	recs       []port.RecordedSegment
	src        *PluginPlaybackSource
	lastPush   *PluginPush
	lastInst   string
	lastUID    string
	lastChKey  string
	lastStream string
	startCalls int
	stopCalls  int
}

func (f *fakePluginPlaybacker) QueryRecords(_ context.Context, instanceID string, _ int64, deviceUID, channelKey, stream string, _, _ int64) ([]port.RecordedSegment, error) {
	f.lastInst, f.lastUID, f.lastChKey, f.lastStream = instanceID, deviceUID, channelKey, stream
	return f.recs, nil
}

func (f *fakePluginPlaybacker) Start(_ context.Context, instanceID string, _ int64, deviceUID, channelKey, stream string, _, _ int64, push *PluginPush) (*PluginPlaybackSource, error) {
	f.lastInst, f.lastUID, f.lastChKey, f.lastStream = instanceID, deviceUID, channelKey, stream
	f.lastPush = push
	f.startCalls++
	if f.src != nil {
		return f.src, nil
	}
	return &PluginPlaybackSource{Transport: "rtp_push"}, nil
}

func (f *fakePluginPlaybacker) Stop(_ context.Context, instanceID string, _ int64, deviceUID, channelKey, stream string) error {
	f.lastInst, f.lastUID, f.lastChKey, f.lastStream = instanceID, deviceUID, channelKey, stream
	f.stopCalls++
	return nil
}

func newPluginTestService(t *testing.T) (*Service, *fakeZMS, *fakePluginPlaybacker) {
	t.Helper()
	svc, zms, _ := newTestService(t)
	pb := &fakePluginPlaybacker{}
	svc.SetPluginPlaybacker(pb)
	return svc, zms, pb
}

func pluginTestTarget() (*channel.Channel, *device.Device, *device.Binding) {
	dev := &device.Device{ID: 7, InternalCode: "DEV7"}
	ch := &channel.Channel{ID: 9, DeviceID: 7, InternalCode: "CH9", ExternalKey: "1"}
	b := &device.Binding{DeviceID: 7, Protocol: device.ProtocolPlugin, ExternalID: "uid-1", PluginInstanceID: "inst-1"}
	return ch, dev, b
}

func TestPluginQueryRecordsNormalize(t *testing.T) {
	svc, _, pb := newPluginTestService(t)
	pb.recs = []port.RecordedSegment{
		{StartMs: 5000, EndMs: 9000},
		{StartMs: 6000, EndMs: 6000}, // 非法片段应被过滤
	}
	ch, dev, b := pluginTestTarget()
	segs, err := svc.ListRecords(context.Background(), ch, dev, b, 1000, 10000)
	if err != nil {
		t.Fatalf("ListRecords: %v", err)
	}
	if len(segs) != 1 || segs[0].DurationMs != 4000 {
		t.Fatalf("unexpected segments: %+v", segs)
	}
	if pb.lastUID != "uid-1" || pb.lastChKey != "1" || pb.lastInst != "inst-1" || pb.lastStream != "main" {
		t.Fatalf("unexpected identifiers: %+v", pb)
	}
}

func TestPluginPlaybackPushAndStop(t *testing.T) {
	svc, zms, pb := newPluginTestService(t)
	ch, dev, b := pluginTestTarget()
	stream := "DEV7_CH9_playback"
	zms.statsFor = stream

	st, err := svc.StartPlayback(context.Background(), ch, dev, b, 6000, 8000)
	if err != nil {
		t.Fatalf("StartPlayback: %v", err)
	}
	if st.URLs["rtsp"] != "rtsp://127.0.0.1:554/live/"+stream {
		t.Fatalf("unexpected urls: %+v", st.URLs)
	}
	if pb.startCalls != 1 || pb.lastPush == nil || pb.lastPush.RTPPort != 0 || pb.lastPush.SDPIP == "" {
		t.Fatalf("plugin push not invoked: %+v", pb)
	}

	if err := svc.StopPlayback(context.Background(), ch, dev, b); err != nil {
		t.Fatalf("StopPlayback: %v", err)
	}
	if pb.stopCalls != 1 {
		t.Fatalf("plugin stop not called: %d", pb.stopCalls)
	}
	if len(svc.sessions) != 0 {
		t.Fatalf("session not cleaned: %+v", svc.sessions)
	}
}

func TestPluginPlaybackRTSPFallback(t *testing.T) {
	svc, zms, pb := newPluginTestService(t)
	ch, dev, b := pluginTestTarget()
	pb.src = &PluginPlaybackSource{Transport: "rtsp_url", RTSPURL: "rtsp://10.0.0.9/Streaming/tracks/101"}

	st, err := svc.StartPlayback(context.Background(), ch, dev, b, 6000, 8000)
	if err != nil {
		t.Fatalf("StartPlayback: %v", err)
	}
	if len(zms.added) != 1 || zms.added[0] != "DEV7_CH9_playback" {
		t.Fatalf("unexpected proxy add: %+v", zms.added)
	}
	if st.SessionID != "DEV7_CH9_playback" {
		t.Fatalf("unexpected session id: %q", st.SessionID)
	}
	if err := svc.StopPlayback(context.Background(), ch, dev, b); err != nil {
		t.Fatalf("StopPlayback: %v", err)
	}
	if len(zms.deleted) != 1 || zms.deleted[0] != "key-DEV7_CH9_playback" {
		t.Fatalf("unexpected proxy delete: %+v", zms.deleted)
	}
	if pb.stopCalls != 1 {
		t.Fatalf("plugin stop not called: %d", pb.stopCalls)
	}
}
