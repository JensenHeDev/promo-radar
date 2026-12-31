package ics

import (
	"strings"
	"testing"
	"time"

	"promo-radar/internal/model"
)

func TestEndOfMonthInCalendarZone(t *testing.T) {
	now := time.Date(2026, 1, 31, 2, 0, 0, 0, time.UTC) // Shanghai 10:00, today's reminder already passed.
	for day, want := range map[int]string{29: "20260329", 30: "20260330", 31: "20260331"} {
		out := GenerateICS([]model.RecurringBenefit{{ID: "date", Status: "active", Cycle: "monthly", ReminderDayOfMonth: &day}}, now)
		for _, part := range []string{"DTSTART;TZID=Asia/Shanghai:" + want + "T095500", "BYMONTHDAY=" + want[6:], "DTSTAMP:20260131T020000Z"} {
			if !strings.Contains(out, part) {
				t.Errorf("missing %s", part)
			}
		}
	}
}

func TestLocalizedCalendar(t *testing.T) {
	now := time.Date(2026, 2, 28, 20, 0, 0, 0, time.UTC)
	rows := []model.RecurringBenefit{{ID: "sample", Title: "周末,活动", Status: "active", Cycle: "daily", Notes: "说明"}}
	zh := GenerateICS(rows, now)
	en := GenerateLocalized(rows, now, "en")
	if zh != GenerateLocalized(rows, now, "unknown") || strings.Contains(zh, "Claim ") {
		t.Fatal("default language changed")
	}
	for _, line := range strings.Split(zh, "\r\n") {
		if strings.HasPrefix(line, "SUMMARY:") || strings.HasPrefix(line, "DESCRIPTION:") || strings.HasPrefix(line, "X-WR-CALNAME:") {
			continue
		}
		if !strings.Contains(en, line+"\r\n") {
			t.Fatalf("calendar identity or timing changed: %q", line)
		}
	}
	if !strings.Contains(en, "SUMMARY:Claim 周末\\,活动") || !strings.Contains(en, "Notes: 说明") {
		t.Fatal("missing English labels or escaped original data")
	}
}

func TestICSExportStructure(t *testing.T) {
	out := GenerateICS([]model.RecurringBenefit{
		{ID: "sample", Title: "模拟月度活动", Status: "active", Cycle: "monthly"},
	}, time.Now())
	if !strings.Contains(out, "BEGIN:VCALENDAR") || !strings.Contains(out, "RRULE:FREQ=MONTHLY") {
		t.Fatalf("invalid ics output:\n%s", out)
	}
}
