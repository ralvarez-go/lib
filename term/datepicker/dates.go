// Package datepicker parses the date inputs a CLI accepts: absolute dates in common
// formats, and relative expressions resolved against a base date ("-1m", "+2w",
// "start of month", "last monday"). It is deliberately date-only (no clock
// time) — the CLIs that use it query day-granular ranges.
//
// This is not the conversion grammar: go.ralva.dev/lib/conv parses and formats the
// absolute ISO dates that cross a wire or a SQL column. A picker accepts "next
// tuesday"; an API must not.
package datepicker

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// daysPerWeek is the number of days in a week.
const daysPerWeek = 7

// Unit is a calendar unit a relative expression offsets or bounds by, as
// accepted in expressions like "-1m", "2w", "30d", "1q", "1y".
type Unit string

const (
	// Layout is the canonical wire/display format.
	Layout = "2006-01-02"

	// DaysPerWeek is the number of days in an ISO week.
	DaysPerWeek = 7
)

const (
	// Day, Week, Month, Quarter, and Year are the units relative expressions
	// accept.
	Day     Unit = "d"
	Week    Unit = "w"
	Month   Unit = "m"
	Quarter Unit = "q"
	Year    Unit = "y"
)

var (
	// ErrInvalidDate reports a string that isn't a recognized date.
	ErrInvalidDate = errors.New("invalid date")

	// ErrEmptyDate reports an empty date string.
	ErrEmptyDate = errors.New("empty date")

	// absoluteFormats are tried in order by Parse.
	absoluteFormats = []string{
		"2006-01-02",
		"2006/01/02",
		"02/01/2006",
		"02-01-2006",
		"20060102",
		"2006-01", // first of the month
		"2 Jan 2006",
		"Jan 2 2006",
		"January 2 2006",
	}

	// offsetPattern matches a signed offset expression, e.g. "-1m", "+2w", "30d".
	offsetPattern = regexp.MustCompile(`^(?P<sign>[+-]?)(?P<amount>\d+)\s*(?P<unit>[dwqmy])$`)

	// weekdays maps a name to time.Weekday.
	weekdays = map[string]time.Weekday{
		"sunday":    time.Sunday,
		"monday":    time.Monday,
		"tuesday":   time.Tuesday,
		"wednesday": time.Wednesday,
		"thursday":  time.Thursday,
		"friday":    time.Friday,
		"saturday":  time.Saturday,
	}
)

// Parse parses an absolute date in any accepted format, at local midnight. A
// bare "2006-01" resolves to the first of that month.
func Parse(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range absoluteFormats {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return midnight(t), nil
		}
	}

	return time.Time{}, fmt.Errorf(
		"%w %q (try 2026-09-28, 28/09/2026, or a relative like -1m)", ErrInvalidDate, s)
}

// ParseAny parses s against base: a keyword ("today", "yesterday",
// "tomorrow"), a unit boundary ("start of month", "end of week", "this
// month", "last year"), a weekday ("monday", "last friday", "next tuesday"),
// an offset ("-1m", "+2w", "30d"), or any absolute format Parse accepts. A
// bare offset is taken as past ("1m" == "-1m"); prefix "+" for future.
func ParseAny(s string, base time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, ErrEmptyDate
	}

	now := midnight(base)
	low := strings.ToLower(s)

	switch low {
	case "today", "now":
		return now, nil
	case "yesterday":
		return now.AddDate(0, 0, -1), nil
	case "tomorrow":
		return now.AddDate(0, 0, 1), nil
	}

	if t, ok := parseBoundary(low, now); ok {
		return t, nil
	}
	if t, ok := parseWeekday(low, now); ok {
		return t, nil
	}
	if match := offsetPattern.FindStringSubmatch(low); match != nil {
		sign := match[offsetPattern.SubexpIndex("sign")]
		amount, _ := strconv.Atoi(match[offsetPattern.SubexpIndex("amount")])
		if sign != "+" { // bare or "-" means past
			amount = -amount
		}

		return addUnit(now, amount, Unit(match[offsetPattern.SubexpIndex("unit")])), nil
	}

	return Parse(s)
}

// parseBoundary resolves "start of <unit>" / "end of <unit>" and "this|last
// <unit>", where <unit> is a day/week/month/quarter/year word.
func parseBoundary(s string, now time.Time) (time.Time, bool) {
	if unit, ok := cutUnit(s, "start of "); ok {
		return startOf(now, unit), true
	}
	if unit, ok := cutUnit(s, "end of "); ok {
		return endOf(startOf(now, unit), unit), true
	}
	if unit, ok := cutUnit(s, "this "); ok {
		return startOf(now, unit), true
	}
	if unit, ok := cutUnit(s, "last "); ok {
		return addUnit(startOf(now, unit), -1, unit), true
	}

	return time.Time{}, false
}

// cutUnit strips prefix and normalizes the trailing unit word; ok is false when
// the remainder isn't a unit, so e.g. "last friday" falls through to the
// weekday parser.
func cutUnit(s, prefix string) (Unit, bool) {
	rest, found := strings.CutPrefix(s, prefix)
	if !found {
		return "", false
	}

	return ParseUnit(rest)
}

// ParseUnit maps a singular or plural unit word (or its shorthand code) to its
// Unit.
func ParseUnit(word string) (Unit, bool) {
	switch strings.ToLower(strings.TrimSpace(word)) {
	case "day", "days", "d":
		return Day, true
	case "week", "weeks", "w":
		return Week, true
	case "month", "months", "m":
		return Month, true
	case "quarter", "quarters", "q":
		return Quarter, true
	case "year", "years", "y":
		return Year, true
	default:
		return "", false
	}
}

// parseWeekday resolves "monday" (most recent on or before), "last monday", or
// "next monday".
func parseWeekday(s string, now time.Time) (time.Time, bool) {
	qualifier := ""
	rest := s
	if after, ok := strings.CutPrefix(s, "last "); ok {
		qualifier, rest = "last", after
	} else if after, ok := strings.CutPrefix(s, "next "); ok {
		qualifier, rest = "next", after
	}

	weekday, ok := weekdays[rest]
	if !ok {
		return time.Time{}, false
	}

	delta := int(weekday) - int(now.Weekday())
	switch qualifier {
	case "next":
		if delta <= 0 {
			delta += 7
		}
	case "last":
		if delta >= 0 {
			delta -= 7
		}
	default:
		if delta > 0 {
			delta -= 7
		}
	}

	return now.AddDate(0, 0, delta), true
}

// startOf returns the first day of now's day/week/month/quarter/year.
func startOf(now time.Time, unit Unit) time.Time {
	switch unit {
	case Day:
		return now
	case Week:
		weekday := int(now.Weekday())
		if weekday == 0 {
			weekday = 7 // ISO: Sunday is 7
		}

		return now.AddDate(0, 0, -(weekday - 1))
	case Month:
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	case Quarter:
		month := time.Month((int(now.Month())-1)/3*3 + 1)

		return time.Date(now.Year(), month, 1, 0, 0, 0, 0, time.Local)
	case Year:
		return time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, time.Local)
	default:
		return now
	}
}

// endOf returns the last day of the unit that starts at start.
func endOf(start time.Time, unit Unit) time.Time {
	return addUnit(start, 1, unit).AddDate(0, 0, -1)
}

// addUnit shifts t by n units.
func addUnit(t time.Time, n int, unit Unit) time.Time {
	switch unit {
	case Week:
		return t.AddDate(0, 0, daysPerWeek*n)
	case Month:
		return t.AddDate(0, n, 0)
	case Quarter:
		return t.AddDate(0, 3*n, 0)
	case Year:
		return t.AddDate(n, 0, 0)
	default: // day
		return t.AddDate(0, 0, n)
	}
}

// midnight truncates t to local midnight.
func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

// Format renders t in the canonical Layout.
func Format(t time.Time) string { return t.Format(Layout) }

// Today returns the current date at local midnight.
func Today() time.Time { return midnight(time.Now()) }

// MondayOf returns the Monday of t's ISO week, preserving t's clock and
// location. Sunday is treated as ISO weekday 7, so it rolls back to the Monday
// that started that same week.
func MondayOf(t time.Time) time.Time {
	weekday := int(t.Weekday()) // 0=Sun, 1=Mon, ..., 6=Sat
	if weekday == 0 {
		weekday = DaysPerWeek // Sunday → ISO weekday 7
	}

	return t.AddDate(0, 0, -(weekday - 1))
}

// CurrentMonday returns the Monday of the current ISO week.
func CurrentMonday() time.Time {
	return MondayOf(time.Now())
}

// DatesInRange returns all YYYY-MM-DD strings from start to end, inclusive.
func DatesInRange(start, end time.Time) []string {
	var out []string
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format(Layout))
	}

	return out
}

// WeekRange fills any blank bound of a start/end pair with the current Mon–Sun
// week, leaving explicit values untouched.
func WeekRange(from, to string) (start, end string) {
	start, end = from, to
	if start != "" && end != "" {
		return start, end
	}
	monday := CurrentMonday()
	sunday := monday.AddDate(0, 0, DaysPerWeek-1)
	if start == "" {
		start = monday.Format(Layout)
	}
	if end == "" {
		end = sunday.Format(Layout)
	}

	return start, end
}

// WeekStart parses a week selector as YYYY-MM-DD, defaulting to the current
// week's Monday when blank.
func WeekStart(s string) (time.Time, error) {
	if s == "" {
		return CurrentMonday(), nil
	}
	t, err := time.ParseInLocation(Layout, s, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid week %q: use YYYY-MM-DD", s)
	}

	return t, nil
}

// ValidateSelectors enforces that at most one of all/date/range was given.
// dateSet/rangeSet report whether the caller actually set those flags (needed
// when a flag has a non-empty default).
func ValidateSelectors(all, dateSet, rangeSet bool) error {
	switch {
	case all && dateSet:
		return errors.New("--all and --date are mutually exclusive")
	case all && rangeSet:
		return errors.New("--all and --from/--to are mutually exclusive")
	case dateSet && rangeSet:
		return errors.New("--date and --from/--to are mutually exclusive")
	}

	return nil
}
