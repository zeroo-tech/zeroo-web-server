package record

import (
	"testing"

	domainrecord "zweb-server/internal/domain/record"
)

func TestParseSlotLocator(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"slot:42", 42},
		{"slot: 7 ", 7},
		{"  slot:123  ", 123},
		{"slot:0", 0},
		{"slot:-3", 0},
		{"slot:abc", 0},
		{"slot:", 0},
		{"", 0},
		{"/abs/path/mp4/1.mp4", 0},
		{"/abs/dir/fmp4", 0},
	}
	for _, c := range cases {
		if got := parseSlotLocator(c.in); got != c.want {
			t.Errorf("parseSlotLocator(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestSplitChannelKey(t *testing.T) {
	dev, ch := splitChannelKey("D0001_0001")
	if dev != "D0001" || ch != "0001" {
		t.Fatalf("splitChannelKey = (%q,%q), want (D0001,0001)", dev, ch)
	}
}

func TestPlanSettle(t *testing.T) {
	const start = int64(1_700_000_000_000)
	rows := []*domainrecord.CloudRecord{
		// 槽 5 的同起始段在 ZCS 已封口 → 回填 end/时长/大小并置正常。
		{ID: 1, Locator: "slot:5", StartMs: start, EndMs: start + 60_000, DurationMs: 60_000, SizeBytes: 100, Status: domainrecord.CloudStatusRecording},
		// 槽 6 查不到同起始段（槽位被复用/数据已删）→ 保留原值、置残片。
		{ID: 2, Locator: "slot:6", StartMs: start, EndMs: start + 30_000, DurationMs: 30_000, SizeBytes: 50, Status: domainrecord.CloudStatusRecording},
		// 槽 5 出现在 ZCS 但起始时间不同 = 槽位复用后另一段 → 原段视为已不存在 → 残片。
		{ID: 3, Locator: "slot:7", StartMs: start, EndMs: start + 10_000, DurationMs: 10_000, SizeBytes: 10, Status: domainrecord.CloudStatusRecording},
	}
	segs := []StorageSegment{
		{Locator: "slot:5", StartMs: start, EndMs: start + 600_000, SizeBytes: 999},
		{Locator: "slot:7", StartMs: start + 7_200_000, EndMs: start + 7_800_000, SizeBytes: 222},
	}
	got := planSettle(rows, segs)
	if len(got) != 3 {
		t.Fatalf("planSettle 返回 %d 条，want 3", len(got))
	}
	// id=1：同起始 → 正常 + 回填
	if u := got[0]; u.id != 1 || u.status != domainrecord.CloudStatusNormal ||
		u.endMs != start+600_000 || u.durationMs != 600_000 || u.sizeBytes != 999 {
		t.Fatalf("id=1 收敛错误: %+v", u)
	}
	// id=2：查不到 → 残片 + 保留原值
	if u := got[1]; u.id != 2 || u.status != domainrecord.CloudStatusFragment ||
		u.endMs != start+30_000 || u.durationMs != 30_000 || u.sizeBytes != 50 {
		t.Fatalf("id=2 收敛错误: %+v", u)
	}
	// id=3：槽位复用（起始不同）→ 残片 + 保留原值
	if u := got[2]; u.id != 3 || u.status != domainrecord.CloudStatusFragment ||
		u.endMs != start+10_000 || u.sizeBytes != 10 {
		t.Fatalf("id=3 收敛错误: %+v", u)
	}
}

func TestClipWindowInSegment(t *testing.T) {
	const segStart = int64(1_700_000_000_000)
	const segEnd = segStart + 15*60*1000 // 15 分钟片段
	seg := &CloudSegment{StartMs: segStart, EndMs: segEnd}
	cases := []struct {
		name          string
		seg           *CloudSegment
		atMs          int64
		wantStart     int64
		wantEnd       int64
		wantTruncated bool
	}{
		{"片段中部：完整 20s 窗口", seg, segStart + 8*60*1000, segStart + 8*60*1000 - clipPreRollMs, segStart + 8*60*1000 + clipPostRollMs, false},
		{"临近片段头：窗口起点收裁", seg, segStart + 5*1000, segStart, segStart + 15*1000, true},
		{"临近片段尾：窗口终点收裁", seg, segEnd - 5*1000, segEnd - 15*1000, segEnd, true},
		{"片段很短：窗口两端都收裁且非空", &CloudSegment{StartMs: segStart, EndMs: segStart + 1500}, segStart + 500, segStart, segStart + 1500, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			start, end, truncated := clipWindowInSegment(c.seg, c.atMs)
			if start != c.wantStart || end != c.wantEnd || truncated != c.wantTruncated {
				t.Fatalf("clipWindowInSegment(at=%d) = (%d,%d,%v), want (%d,%d,%v)",
					c.atMs, start, end, truncated, c.wantStart, c.wantEnd, c.wantTruncated)
			}
			if end <= start {
				t.Fatalf("窗口必须非空：(%d,%d)", start, end)
			}
		})
	}
}
