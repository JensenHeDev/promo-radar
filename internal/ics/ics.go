package ics

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"promo-radar/internal/model"
)

func icsEscape(text string) string {
	r := strings.NewReplacer(
		"\\", "\\\\",
		";", "\\;",
		",", "\\,",
		"\r\n", "\\n",
		"\r", "\\n",
		"\n", "\\n",
	)
	return r.Replace(text)
}

func nextOccurrenceDate(b model.RecurringBenefit, now time.Time) time.Time {
	loc := now.Location()
	if b.Cycle == "monthly" {
		// BYMONTHDAY skips months without the requested day. DTSTART must
		// follow the same rule, including across February and year end.
		day := 1
		if b.ReminderDayOfMonth != nil {
			day = max(1, min(31, *b.ReminderDayOfMonth))
		}
		for month := now.Month(); ; month++ {
			candidate := time.Date(now.Year(), month, day, 9, 55, 0, 0, loc)
			if candidate.Day() == day && !candidate.Before(now) {
				return candidate
			}
		}
	}
	if b.Cycle == "weekly" {
		wdMap := map[string]time.Weekday{
			"MO": time.Monday,
			"TU": time.Tuesday,
			"WE": time.Wednesday,
			"TH": time.Thursday,
			"FR": time.Friday,
			"SA": time.Saturday,
			"SU": time.Sunday,
		}
		targetKey := "FR"
		if b.ReminderWeekday != nil && *b.ReminderWeekday != "" {
			targetKey = strings.ToUpper(*b.ReminderWeekday)
		}
		targetWD, ok := wdMap[targetKey]
		if !ok {
			targetWD = time.Friday
		}
		daysAhead := (int(targetWD) - int(now.Weekday()) + 7) % 7
		base := now.AddDate(0, 0, daysAhead)
		candidate := time.Date(base.Year(), base.Month(), base.Day(), 9, 55, 0, 0, loc)
		if candidate.Before(now) {
			candidate = candidate.AddDate(0, 0, 7)
		}
		return candidate
	}
	candidate := time.Date(now.Year(), now.Month(), now.Day(), 9, 55, 0, 0, loc)
	if candidate.Before(now) {
		candidate = candidate.AddDate(0, 0, 1)
	}
	return candidate
}

// GenerateICS builds an iCalendar (.ics) feed for active recurring benefits.
func GenerateICS(benefits []model.RecurringBenefit, now time.Time) string {
	return GenerateLocalized(benefits, now, "")
}

// GenerateLocalized changes only generated labels. Titles, user fields, UIDs,
// recurrence rules and Shanghai wall times are shared across both languages.
func GenerateLocalized(benefits []model.RecurringBenefit, now time.Time, language string) string {
	name, summaryFormat := "立减金月度领取提醒", "【领立减金】%s (%s · 约%s元)"
	none, seeLedger := "无", "见台账"
	bank, schedule, threshold, path, notes := "银行/平台", "刷新周期", "门槛说明", "领取路径", "备注"
	if language == "en" {
		name, summaryFormat = "Promo Radar rewards", "Claim %s (%s · approx. CNY %s)"
		none, seeLedger = "None", "See ledger"
		bank, schedule, threshold, path, notes = "Bank/platform", "Schedule", "Requirements", "How to claim", "Notes"
	}
	dtstamp := now.UTC().Format("20060102T150405Z")
	now = now.In(time.FixedZone("Asia/Shanghai", 8*60*60))
	lines := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//PromoRadar//Monthly Benefit Hub//CN",
		"CALSCALE:GREGORIAN",
		"METHOD:PUBLISH",
		"X-WR-CALNAME:" + name,
		"X-WR-TIMEZONE:Asia/Shanghai",
	}

	for _, b := range benefits {
		if b.Status != "active" {
			continue
		}
		start := nextOccurrenceDate(b, now)
		end := start.Add(15 * time.Minute)
		var rrule string
		switch b.Cycle {
		case "monthly":
			rrule = fmt.Sprintf("FREQ=MONTHLY;BYMONTHDAY=%d", start.Day())
		case "weekly":
			byday := "FR"
			if b.ReminderWeekday != nil && *b.ReminderWeekday != "" {
				byday = strings.ToUpper(*b.ReminderWeekday)
			}
			rrule = "FREQ=WEEKLY;BYDAY=" + byday
		default:
			rrule = "FREQ=DAILY"
		}

		valStr := strconv.FormatFloat(b.EstimatedValue, 'g', -1, 64)
		summary := fmt.Sprintf(summaryFormat, b.Title, b.BankOrPlatform, valStr)
		thresh := b.ThresholdDesc
		if thresh == "" {
			thresh = none
		}
		cpath := b.ClaimPath
		if cpath == "" {
			cpath = seeLedger
		}
		descParts := []string{
			fmt.Sprintf("%s: %s (%s · %s)", bank, b.BankOrPlatform, b.Region, b.RequiredTier),
			schedule + ": " + b.RefreshDay,
			threshold + ": " + thresh,
			path + ": " + cpath,
		}
		if b.Notes != "" {
			descParts = append(descParts, notes+": "+b.Notes)
		}
		desc := icsEscape(strings.Join(descParts, "\n"))

		lines = append(lines,
			"BEGIN:VEVENT",
			fmt.Sprintf("UID:%s@promo-radar.local", icsEscape(b.ID)),
			"DTSTAMP:"+dtstamp,
			"DTSTART;TZID=Asia/Shanghai:"+start.Format("20060102T150405"),
			"DTEND;TZID=Asia/Shanghai:"+end.Format("20060102T150405"),
			"RRULE:"+rrule,
			"SUMMARY:"+icsEscape(summary),
			"DESCRIPTION:"+desc,
			"BEGIN:VALARM",
			"TRIGGER:-PT0M",
			"ACTION:DISPLAY",
			"DESCRIPTION:"+icsEscape(summary),
			"END:VALARM",
			"END:VEVENT",
		)
	}

	lines = append(lines, "END:VCALENDAR")
	return strings.Join(lines, "\r\n") + "\r\n"
}
