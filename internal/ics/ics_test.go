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

func TestICSExportStructure(t *testing.T) {
	out := GenerateICS([]model.RecurringBenefit{
		{ID: "sample", Title: "模拟月度活动", Status: "active", Cycle: "monthly"},
	}, time.Now())
	if !strings.Contains(out, "BEGIN:VCALENDAR") || !strings.Contains(out, "RRULE:FREQ=MONTHLY") {
		t.Fatalf("invalid ics output:\n%s", out)
	}
}
