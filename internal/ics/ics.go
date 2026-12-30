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
		"\n", "\\n",
	)
	return r.Replace(text)
}

func nextOccurrenceDate(b model.RecurringBenefit, now time.Time) time.Time {
	loc := now.Location()
	if b.Cycle == "monthly" {
		day := 1
		if b.ReminderDayOfMonth != nil {
			day = *b.ReminderDayOfMonth
		}
		if day < 1 {
			day = 1
		}
		if day > 28 {
			day = 28
		}
		candidate := time.Date(now.Year(), now.Month(), day, 9, 55, 0, 0, loc)
		if candidate.Before(now) {
			if now.Month() == time.December {
				candidate = time.Date(now.Year()+1, time.January, day, 9, 55, 0, 0, loc)
			} else {
				candidate = time.Date(now.Year(), now.Month()+1, day, 9, 55, 0, 0, loc)
			}
		}
		return candidate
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
	dtstamp := now.Format("20060102T150405")
	lines := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//PromoRadar//Monthly Benefit Hub//CN",
		"CALSCALE:GREGORIAN",
		"METHOD:PUBLISH",
		"X-WR-CALNAME:立减金月度领取提醒",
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
			day := 1
			if b.ReminderDayOfMonth != nil {
				day = *b.ReminderDayOfMonth
			}
			if day < 1 {
				day = 1
			}
			if day > 28 {
				day = 28
			}
			rrule = fmt.Sprintf("FREQ=MONTHLY;BYMONTHDAY=%d", day)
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
		summary := fmt.Sprintf("【领立减金】%s (%s · 约%s元)", b.Title, b.BankOrPlatform, valStr)
		thresh := b.ThresholdDesc
		if thresh == "" {
			thresh = "无"
		}
		cpath := b.ClaimPath
		if cpath == "" {
			cpath = "见台账"
		}
		descParts := []string{
			fmt.Sprintf("银行/平台: %s (%s · %s)", b.BankOrPlatform, b.Region, b.RequiredTier),
			"刷新周期: " + b.RefreshDay,
			"门槛说明: " + thresh,
			"领取路径: " + cpath,
		}
		if b.Notes != "" {
			descParts = append(descParts, "备注: "+b.Notes)
		}
		desc := icsEscape(strings.Join(descParts, "\n"))

		lines = append(lines,
			"BEGIN:VEVENT",
			fmt.Sprintf("UID:%s@promo-radar.local", b.ID),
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
