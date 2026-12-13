package record

import (
	"sort"
	"strconv"
	"strings"
	"time"

	domainrecord "zweb-server/internal/domain/record"
)

// DayMinute 一天内的分钟偏移区间 [Start, End)，范围 0..1440。End==1440 表示到当日 00:00。
// 支持跨零点语义：Start > End 视作 [Start,1440) ∪ [0,End)。
type DayMinute struct {
	Start int
	End   int
}

// scheduleRule 归一化后的单条时段规则。
type scheduleRule struct {
	days  map[int]bool // 生效周几，0=周日..6=周六；空集表示每天
	start int
	end   int
}

// scheduleSet 一个计划的全部生效规则（已展开周几）。
type scheduleSet struct {
	rules []scheduleRule
}

// parseDaysOfWeek 解析 CSV 周几（0=周日..6=周六）。空串=每天（返回 nil 表意"每天"）。
// 非法值忽略；去重。
func parseDaysOfWeek(csv string) map[int]bool {
	csv = strings.TrimSpace(csv)
	if csv == "" {
		return nil // nil = 每天
	}
	m := make(map[int]bool)
	for _, p := range strings.Split(csv, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			continue
		}
		if n == 7 { // 容错：7 视作周日
			n = 0
		}
		if n >= 0 && n <= 6 {
			m[n] = true
		}
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

// daysCSV 把周几集合格式化为规范 CSV（升序，0..6）。空集返回 ""（意即每天）。
func daysCSV(days map[int]bool) string {
	if len(days) == 0 {
		return ""
	}
	keys := make([]int, 0, len(days))
	for d := range days {
		keys = append(keys, d)
	}
	sort.Ints(keys)
	parts := make([]string, 0, len(keys))
	for _, d := range keys {
		parts = append(parts, strconv.Itoa(d))
	}
	return strings.Join(parts, ",")
}

// buildScheduleSet 由领域时段（未归一化）构造 scheduleSet，过滤 disabled、非法区间。
func buildScheduleSet(schedules []*domainrecord.Schedule) *scheduleSet {
	set := &scheduleSet{}
	for _, s := range schedules {
		if s == nil || !s.Enabled {
			continue
		}
		st, en := s.StartMin, s.EndMin
		if st < 0 {
			st = 0
		}
		if en > 1440 {
			en = 1440
		}
		if st >= 1440 || en <= 0 || st == en {
			continue
		}
		set.rules = append(set.rules, scheduleRule{days: parseDaysOfWeek(s.DaysOfWeek), start: st, end: en})
	}
	return set
}

// shouldRecord 判断某时刻是否落在任一生效时段内（并集语义）。连续模式或空规则时由调用方决定。
// t 必须已是"目标时区的本地时间"（调用方用 plan.TimeZone 转换后传入）。
func (s *scheduleSet) shouldRecord(t time.Time) bool {
	day := int(t.Weekday()) // 0=周日
	cur := t.Hour()*60 + t.Minute()
	for _, r := range s.rules {
		if r.days != nil && !r.days[day] {
			continue
		}
		if inDayMinute(cur, r.start, r.end) {
			return true
		}
	}
	return false
}

// inDayMinute 判断分钟 cur 是否落在 [start,end)。start>end 表示跨零点：命中 [start,1440)∪[0,end)。
func inDayMinute(cur, start, end int) bool {
	if start <= end {
		return cur >= start && cur < end
	}
	return cur >= start || cur < end
}

// normalizeDayMinutes 把一组 DayMinute 合并为并在同一天内的规范不重叠区间（并集）。
// 用于保存/下发前做区间合并归一化。跨零点区间被拆成 [start,1440) 与 [0,end) 两段分别参与合并；
// 若合并后首尾相接（0 与 1440）会再合回跨零点区间。
func normalizeDayMinutes(in []DayMinute) []DayMinute {
	// 拆分跨零点 / 裁剪边界。
	var flat []DayMinute
	for _, iv := range in {
		st, en := clampMinute(iv.Start), clampMinute(iv.End)
		if st == en {
			continue
		}
		if st < en {
			flat = append(flat, DayMinute{st, en})
		} else { // 跨零点
			flat = append(flat, DayMinute{st, 1440})
			flat = append(flat, DayMinute{0, en})
		}
	}
	if len(flat) == 0 {
		return nil
	}
	sort.Slice(flat, func(i, j int) bool {
		if flat[i].Start != flat[j].Start {
			return flat[i].Start < flat[j].Start
		}
		return flat[i].End < flat[j].End
	})
	merged := []DayMinute{flat[0]}
	for _, iv := range flat[1:] {
		last := &merged[len(merged)-1]
		if iv.Start <= last.End { // 重叠或相接
			if iv.End > last.End {
				last.End = iv.End
			}
			continue
		}
		merged = append(merged, iv)
	}
	// 首段从 0 起、末段到 1440，合成跨零点区间。
	if len(merged) >= 2 {
		first, last := merged[0], merged[len(merged)-1]
		if first.Start == 0 && last.End == 1440 {
			merged = append([]DayMinute{{last.Start, first.End}}, merged[1:len(merged)-1]...)
		}
	}
	return merged
}

func clampMinute(v int) int {
	if v < 0 {
		return 0
	}
	if v > 1440 {
		return 1440
	}
	return v
}

// normalizeSchedules 对一份计划下全部时段做"按周几分桶 + 区间并集"归一化，返回可落库的规范时段列表。
// 相同周几集合的规则合并；区间按天归一化后展开回启停分钟（跨零点拆为两条）。
func normalizeSchedules(planID int64, schedules []*domainrecord.Schedule) []*domainrecord.Schedule {
	// 按周几集合分桶（nolint: 保持规范 CSV 作为 key）。
	buckets := make(map[string][]DayMinute)
	order := make([]string, 0)
	for _, s := range schedules {
		if s == nil || !s.Enabled {
			continue
		}
		key := daysCSV(parseDaysOfWeek(s.DaysOfWeek))
		if _, ok := buckets[key]; !ok {
			order = append(order, key)
		}
		buckets[key] = append(buckets[key], DayMinute{Start: s.StartMin, End: s.EndMin})
	}
	var out []*domainrecord.Schedule
	for _, key := range order {
		for _, iv := range normalizeDayMinutes(buckets[key]) {
			out = append(out, &domainrecord.Schedule{
				PlanID: planID, DaysOfWeek: key, StartMin: iv.Start, EndMin: iv.End, Enabled: true,
			})
		}
	}
	return out
}

// scheduleShouldRecordAt 便捷函数：按计划模式、时段、时区判断某时刻该设备是否应录。
// mode=continuous 恒 true；mode=scheduled 时按时段并集判定（无有效规则视为不录）。
func scheduleShouldRecordAt(plan *domainrecord.Plan, schedules []*domainrecord.Schedule, now time.Time) bool {
	if plan == nil {
		return false
	}
	if plan.Mode == domainrecord.ModeContinuous {
		return true
	}
	loc, err := time.LoadLocation(plan.TimeZone)
	if err != nil {
		loc = time.Local
	}
	return buildScheduleSet(schedules).shouldRecord(now.In(loc))
}
