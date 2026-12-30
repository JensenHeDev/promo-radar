package ics

import (
	"strings"
	"testing"
	"time"

	"promo-radar/internal/model"
)

func TestICSExportStructure(t *testing.T) {
	out := GenerateICS([]model.RecurringBenefit{
		{ID: "sample", Title: "模拟月度活动", Status: "active", Cycle: "monthly"},
	}, time.Now())
	if !strings.Contains(out, "BEGIN:VCALENDAR") || !strings.Contains(out, "RRULE:FREQ=MONTHLY") {
		t.Fatalf("invalid ics output:\n%s", out)
	}
}
