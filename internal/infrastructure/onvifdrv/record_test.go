package onvifdrv

import (
	"testing"
	"time"

	onviflib "zweb-server/3rdpart/onvif-go"
)

func TestNormalizeRecordings(t *testing.T) {
	infos := []onviflib.RecordingInformation{
		{
			RecordingToken: "R1",
			Source:         onviflib.RecordingSource{SourceID: "vs_1"},
			Tracks: []onviflib.TrackInformation{
				{TrackType: "Audio", DataFrom: "2024-01-02T09:00:00Z", DataTo: "2024-01-02T12:00:00Z"},
				{TrackType: "Video", DataFrom: "2024-01-02T10:00:00Z", DataTo: "2024-01-02T11:00:00Z"},
			},
		},
		{
			// 无视频轨：回退 Earliest/Latest，源标识取 VideoSourceToken。
			RecordingToken:    "R2",
			Source:            onviflib.RecordingSource{VideoSourceToken: "vs_2"},
			EarliestRecording: "2024-01-02T08:00:00Z",
			LatestRecording:   "2024-01-02T09:00:00.500Z",
		},
		{RecordingToken: "R1", Source: onviflib.RecordingSource{SourceID: "dup"}}, // 重复 token 丢弃
		{RecordingToken: "bad", EarliestRecording: "nope", LatestRecording: "nope"},
	}
	out := normalizeRecordings(infos)
	if len(out) != 2 {
		t.Fatalf("want 2 recordings, got %+v", out)
	}
	wantStart := time.Date(2024, 1, 2, 10, 0, 0, 0, time.UTC).UnixMilli()
	wantEnd := time.Date(2024, 1, 2, 11, 0, 0, 0, time.UTC).UnixMilli()
	if out[0].Token != "R1" || out[0].StartMs != wantStart || out[0].EndMs != wantEnd {
		t.Fatalf("R1 mismatch: %+v", out[0])
	}
	if out[0].SourceID != "vs_1" {
		t.Fatalf("R1 source: %+v", out[0])
	}
	if out[1].Token != "R2" || out[1].SourceID != "vs_2" {
		t.Fatalf("R2 mismatch: %+v", out[1])
	}
	if out[1].EndMs-out[1].StartMs != int64(time.Hour/time.Millisecond)+500 {
		t.Fatalf("R2 range mismatch: %+v", out[1])
	}
}

func TestParseONVIFTime(t *testing.T) {
	for _, s := range []string{
		"2024-01-02T10:00:00Z",
		"2024-01-02T10:00:00.123Z",
		"2024-01-02T10:00:00+08:00",
		"2024-01-02T10:00:00",
	} {
		if _, ok := parseONVIFTime(s); !ok {
			t.Fatalf("should parse %q", s)
		}
	}
	if _, ok := parseONVIFTime("garbage"); ok {
		t.Fatal("should not parse garbage")
	}
}
