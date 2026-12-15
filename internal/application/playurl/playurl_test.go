package playurl

import (
	"strings"
	"testing"
)

func TestCloudPlaybackURLs(t *testing.T) {
	n := Node{IP: "10.0.0.8", HTTPPort: 8080, RTSPPort: 9554}
	rtsp, flv := CloudPlaybackURLs(n, "zcs", "KEY", 1500, 3500)
	if want := "rtsp://10.0.0.8:9554/zcs/KEY?start=1500"; rtsp != want {
		t.Errorf("rtsp = %q, want %q", rtsp, want)
	}
	// FLV start/end 用秒：1500ms→1s，结束 5000ms→5s
	if want := "http://10.0.0.8:8080/zcs/KEY.flv?start=1&end=5"; flv != want {
		t.Errorf("flv = %q, want %q", flv, want)
	}
	if strings.Contains(rtsp+flv, "token=") {
		t.Errorf("云端回放地址不应带签名: %s %s", rtsp, flv)
	}
}

func TestNodeDefaultRTSPPort(t *testing.T) {
	n := Node{IP: "10.0.0.8", HTTPPort: 8080}
	if got := n.rtspBase(); got != "rtsp://10.0.0.8:8554" {
		t.Errorf("rtspBase = %q", got)
	}
	urls := LiveURLs(n, "live", "S")
	if urls["rtsp"] != "rtsp://10.0.0.8:8554/live/S" {
		t.Errorf("rtsp live = %q", urls["rtsp"])
	}
	if urls["ws"] != "ws://10.0.0.8:8080/live/S.flv" {
		t.Errorf("ws live = %q", urls["ws"])
	}
}

func TestCloudPlayBase(t *testing.T) {
	got := CloudPlayBase(Node{IP: "10.0.0.8", HTTPPort: 8080}, "KEY")
	if want := "http://10.0.0.8:8080/playback/KEY"; got != want {
		t.Errorf("CloudPlayBase = %q, want %q", got, want)
	}
}
