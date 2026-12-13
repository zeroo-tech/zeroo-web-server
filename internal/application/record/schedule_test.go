package record

import (
	"testing"
	"time"

	domainrecord "zweb-server/internal/domain/record"
)

func TestNormalizeDayMinutes_Merge(t *testing.T) {
	cases := []struct {
		name string
		in   []DayMinute
		want []DayMinute
	}{
		{"adjacent merges", []DayMinute{{0, 60}, {60, 120}}, []DayMinute{{0, 120}}},
		{"overlap merges", []DayMinute{{0, 90}, {30, 120}}, []DayMinute{{0, 120}}},
		{"disjoint stays", []DayMinute{{0, 60}, {120, 180}}, []DayMinute{{0, 60}, {120, 180}}},
		{"unsorted input sorts", []DayMinute{{120, 180}, {0, 60}}, []DayMinute{{0, 60}, {120, 180}}},
		{"cross-midnight split+merge back", []DayMinute{{1380, 120}}, []DayMinute{{1380, 120}}},
		{"wrap plus 0..30 merges", []DayMinute{{1380, 1440}, {0, 30}}, []DayMinute{{1380, 30}}},
	}
	for _, c := range cases {
		got := normalizeDayMinutes(c.in)
		if !equalIntervals(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func equalIntervals(a, b []DayMinute) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestShouldRecord_UnionAndDays(t *testing.T) {
	scheds := []*domainrecord.Schedule{
		{DaysOfWeek: "1,2,3,4,5", StartMin: 540, EndMin: 720, Enabled: true}, // 工作日 09:00-12:00
		{DaysOfWeek: "", StartMin: 0, EndMin: 60, Enabled: true},             // 每天 00:00-01:00
	}
	set := buildScheduleSet(scheds)

	mk := func(wd time.Weekday, h, m int) time.Time {
		// 2026-12-07 是周一。
		base := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
		d := int(wd) - int(time.Monday)
		return base.AddDate(0, 0, d).Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
	}

	if !set.shouldRecord(mk(time.Monday, 10, 0)) {
		t.Error("周一 10:00 应在录")
	}
	if set.shouldRecord(mk(time.Saturday, 10, 0)) {
		t.Error("周六 10:00 不应录（仅工作日规则）")
	}
	if !set.shouldRecord(mk(time.Saturday, 0, 30)) {
		t.Error("周六 00:30 应在录（每天规则并集）")
	}
	if set.shouldRecord(mk(time.Monday, 13, 0)) {
		t.Error("周一 13:00 不应录")
	}
}

func TestShouldRecord_CrossMidnight(t *testing.T) {
	set := buildScheduleSet([]*domainrecord.Schedule{
		{DaysOfWeek: "", StartMin: 1380, EndMin: 120, Enabled: true}, // 23:00-02:00
	})
	mk := func(h, m int) time.Time { return time.Date(2026, 12, 7, h, m, 0, 0, time.UTC) }
	if !set.shouldRecord(mk(23, 30)) {
		t.Error("23:30 应在录")
	}
	if !set.shouldRecord(mk(1, 0)) {
		t.Error("01:00 应在录（跨零点）")
	}
	if set.shouldRecord(mk(2, 30)) {
		t.Error("02:30 不应录")
	}
	if set.shouldRecord(mk(22, 0)) {
		t.Error("22:00 不应录")
	}
}

func TestScheduleShouldRecordAt_Mode(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	cont := &domainrecord.Plan{Mode: domainrecord.ModeContinuous, TimeZone: "UTC"}
	if !scheduleShouldRecordAt(cont, nil, now) {
		t.Error("连续模式恒应录")
	}
	sched := &domainrecord.Plan{Mode: domainrecord.ModeScheduled, TimeZone: "UTC"}
	if scheduleShouldRecordAt(sched, nil, now) {
		t.Error("时段模式无规则不录")
	}
	ok := []*domainrecord.Schedule{{DaysOfWeek: "", StartMin: 540, EndMin: 720, Enabled: true}}
	if !scheduleShouldRecordAt(sched, ok, now) {
		t.Error("时段模式命中应录")
	}
}

func TestNormalizeSchedules(t *testing.T) {
	in := []*domainrecord.Schedule{
		{PlanID: 1, DaysOfWeek: "1,2", StartMin: 0, EndMin: 60, Enabled: true},
		{PlanID: 1, DaysOfWeek: "2,1", StartMin: 30, EndMin: 90, Enabled: true},  // 同集合、重叠
		{PlanID: 1, DaysOfWeek: "3", StartMin: 100, EndMin: 200, Enabled: false}, // 关掉的不出
	}
	out := normalizeSchedules(1, in)
	if len(out) != 1 {
		t.Fatalf("应合并为 1 条，得 %d: %v", len(out), out)
	}
	if out[0].DaysOfWeek != "1,2" || out[0].StartMin != 0 || out[0].EndMin != 90 {
		t.Errorf("归一化结果错: %+v", out[0])
	}
}
