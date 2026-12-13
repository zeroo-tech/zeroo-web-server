package onvif

import "testing"

func TestMapTopicType(t *testing.T) {
	cases := []struct{ topic, want string }{
		{"tns1:RuleEngine/CellMotionDetector/Motion", "motion"},
		{"tns1:VideoSource/MotionAlarm", "motion"},
		{"tns1:RuleEngine/LineDetector/Crossed", "line_crossing"},
		{"tns1:RuleEngine/FieldDetector/ObjectsInside", "intrusion"},
		{"tns1:RuleEngine/MyRuleDetector/PeopleDetect", ""},
		{"tns1:VideoSource/GlobalSceneChange/Tamper", "tamper"},
		{"tns1:VideoSource/VideoLoss", "video_loss"},
		{"tns1:AudioAnalytics/Audio/DetectedSound", "audio_abnormal"},
		{"tns1:Monitoring/ProcessorUsage", ""},
		{"tns1:Device/HardwareFailure/StorageFailure", ""},
	}
	for _, c := range cases {
		if got := mapTopicType(c.topic); got != c.want {
			t.Errorf("mapTopicType(%q) = %q, want %q", c.topic, got, c.want)
		}
	}
}

func TestIsActiveState(t *testing.T) {
	cases := []struct {
		data map[string]string
		want bool
	}{
		{map[string]string{"IsMotion": "true"}, true},
		{map[string]string{"IsMotion": "false"}, false},
		{map[string]string{"State": "true"}, true},
		{map[string]string{"State": "false"}, false},
		{map[string]string{"LogicalState": "active"}, true},
		{map[string]string{"Failed": "true"}, true},
		{map[string]string{"Value": "20"}, false},
		{nil, false},
	}
	for _, c := range cases {
		if got := isActiveState(c.data); got != c.want {
			t.Errorf("isActiveState(%v) = %v, want %v", c.data, got, c.want)
		}
	}
}

func TestBuildCapabilities(t *testing.T) {
	noPTZ := buildCapabilities(false)
	if len(noPTZ) != 2 || noPTZ[0].Operation != "play" || noPTZ[1].Operation != "event" {
		t.Errorf("unexpected caps without PTZ: %+v", noPTZ)
	}
	withPTZ := buildCapabilities(true)
	if len(withPTZ) != 4 {
		t.Errorf("expected 4 caps with PTZ, got %d", len(withPTZ))
	}
	for _, c := range withPTZ {
		if !c.Usable() {
			t.Errorf("capability %s should be usable", c.Operation)
		}
	}
}

func TestGroupProfilesBySource(t *testing.T) {
	groups := groupProfilesBySource([]*Profile{
		{Token: "Profile_1", VideoSourceToken: "VideoSource_1", Name: "mainStream"},
		{Token: "Profile_2", VideoSourceToken: "VideoSource_1", Name: "subStream"},
		{Token: "Profile_3", VideoSourceToken: "VideoSource_2", Name: "mainStream"},
		{Token: ""}, // 无 token 的 profile 被忽略
	})
	if len(groups) != 2 {
		t.Fatalf("expected 2 groups, got %d", len(groups))
	}
	if groups[0].key != "VideoSource_1" || len(groups[0].profiles) != 2 {
		t.Errorf("unexpected group0: %+v", groups[0])
	}
	if groups[1].key != "VideoSource_2" || len(groups[1].profiles) != 1 {
		t.Errorf("unexpected group1: %+v", groups[1])
	}

	// 设备未上报 videoSourceToken：按组先后生成 source_N
	groups = groupProfilesBySource([]*Profile{{Token: "P1"}, {Token: "P2"}})
	if len(groups) != 2 || groups[0].key != "source_1" || groups[1].key != "source_2" {
		t.Errorf("unexpected fallback keys: %+v", groups)
	}
}

func TestAssignStreamRoles(t *testing.T) {
	cases := []struct {
		names []string
		want  []string
	}{
		{[]string{"mainStream", "subStream"}, []string{"main", "sub"}},
		{[]string{"subStream", "mainStream"}, []string{"sub", "main"}},
		{[]string{"thirdStream", "mainStream", "subStream"}, []string{"third", "main", "sub"}},
		{[]string{"Profile_1", "Profile_2", "Profile_3"}, []string{"main", "sub", "third"}},
		{[]string{"mainStream", "Profile_2"}, []string{"main", "sub"}},
		{[]string{"a", "b", "c", "d"}, []string{"main", "sub", "third", ""}},
	}
	for _, c := range cases {
		ps := make([]*Profile, len(c.names))
		for i, n := range c.names {
			ps[i] = &Profile{Name: n}
		}
		got := assignStreamRoles(ps)
		for i := range c.want {
			if got[i] != c.want[i] {
				t.Errorf("assignStreamRoles(%v) = %v, want %v", c.names, got, c.want)
				break
			}
		}
	}
}

func TestDeviceChannelName(t *testing.T) {
	if got := deviceChannelName("大厅球机", 2); got != "大厅球机_channel_2" {
		t.Errorf("deviceChannelName = %q", got)
	}
	if got := deviceChannelName("  ", 1); got != "device_channel_1" {
		t.Errorf("deviceChannelName empty = %q", got)
	}
}
