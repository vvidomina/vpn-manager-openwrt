package logs

import (
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// defaultTZPath is the OpenWrt runtime timezone file. /etc/TZ (a symlink
	// to /tmp/TZ) contains the effective POSIX TZ string, for example MSK-3 or
	// CET-1CEST,M3.5.0,M10.5.0/3. libc, logrotate and the system clock use it.
	defaultTZPath = "/etc/TZ"
	maxTZBytes    = 512
)

// posixZone is the effective router timezone parsed from the POSIX TZ string
// in /etc/TZ. It is a conversion helper for logrotate status timestamps, not a
// timezone database or a system service.
type posixZone struct {
	stdName   string
	dstName   string
	stdOffset int // seconds east of UTC
	dstOffset int // seconds east of UTC
	hasDST    bool
	start     posixRule
	end       posixRule
}

type posixRuleKind int

const (
	ruleMonthWeekDay posixRuleKind = iota
	ruleJulianNoLeap
	ruleJulianWithLeap
)

type posixRule struct {
	kind      posixRuleKind
	month     int // 0-11
	week      int // 1-5, 5 means last
	day       int // 0-6, Sunday = 0
	dayOfYear int
	atSeconds int // local wall-clock time of day; may be negative
}

// loadRouterZone reads the router's effective POSIX timezone from path.
// Missing, unreadable, oversized or malformed data returns nil so the caller
// keeps the previous time.Local behavior.
func loadRouterZone(path string) *posixZone {
	if path == "" {
		path = defaultTZPath
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	return readRouterZone(f)
}

// readRouterZone reads the timezone file with an actual bounded read. It reads
// at most maxTZBytes+1 bytes so an oversized file is rejected without loading
// it into memory.
func readRouterZone(r io.Reader) *posixZone {
	data, err := io.ReadAll(io.LimitReader(r, maxTZBytes+1))
	if err != nil || len(data) > maxTZBytes {
		return nil
	}
	zone, err := parsePosixTZ(strings.TrimSpace(string(data)))
	if err != nil {
		return nil
	}
	return zone
}

type tzParser struct {
	s string
	i int
}

func parsePosixTZ(s string) (*posixZone, error) {
	if s == "" {
		return nil, errors.New("empty timezone")
	}
	if s[0] == ':' {
		s = s[1:]
	}
	p := &tzParser{s: s}
	stdName, err := p.name()
	if err != nil {
		return nil, err
	}
	stdOff, err := p.offset(24)
	if err != nil {
		return nil, err
	}
	z := &posixZone{stdName: stdName, stdOffset: -stdOff}
	if p.eof() {
		return z, nil
	}
	dstName, err := p.name()
	if err != nil {
		return nil, err
	}
	z.dstName = dstName
	if !p.eof() && (p.peek() == '+' || p.peek() == '-' || isDigit(p.peek())) {
		dstOff, err := p.offset(24)
		if err != nil {
			return nil, err
		}
		z.dstOffset = -dstOff
	} else {
		z.dstOffset = z.stdOffset + 3600
	}
	if p.eof() || p.peek() != ',' {
		return nil, errors.New("missing DST rules")
	}
	p.i++
	start, err := p.rule()
	if err != nil {
		return nil, err
	}
	if p.eof() || p.peek() != ',' {
		return nil, errors.New("missing DST end rule")
	}
	p.i++
	end, err := p.rule()
	if err != nil {
		return nil, err
	}
	if !p.eof() {
		return nil, errors.New("unexpected timezone tail")
	}
	z.hasDST = true
	z.start = start
	z.end = end
	return z, nil
}

func (p *tzParser) eof() bool { return p.i >= len(p.s) }

func (p *tzParser) peek() byte {
	if p.eof() {
		return 0
	}
	return p.s[p.i]
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isAlpha(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

func (p *tzParser) name() (string, error) {
	if p.eof() {
		return "", errors.New("missing timezone name")
	}
	if p.peek() == '<' {
		end := strings.IndexByte(p.s[p.i+1:], '>')
		if end < 0 {
			return "", errors.New("unterminated timezone name")
		}
		name := p.s[p.i+1 : p.i+1+end]
		if name == "" {
			return "", errors.New("empty timezone name")
		}
		for i := 0; i < len(name); i++ {
			c := name[i]
			if !isAlpha(c) && !isDigit(c) && c != '+' && c != '-' {
				return "", errors.New("invalid timezone name")
			}
		}
		p.i += end + 2
		return name, nil
	}
	start := p.i
	for !p.eof() && isAlpha(p.s[p.i]) {
		p.i++
	}
	if p.i == start {
		return "", errors.New("missing timezone name")
	}
	return p.s[start:p.i], nil
}

// offset parses a POSIX offset or clock value. POSIX offsets are positive west
// of UTC: MSK-3 has offset -3 hours locally (UTC+3), EST5 has offset +5 hours
// locally (UTC-5). The caller negates the value to get seconds east of UTC.
func (p *tzParser) offset(maxHours int) (int, error) {
	sign := 1
	if !p.eof() {
		switch p.peek() {
		case '+':
			p.i++
		case '-':
			sign = -1
			p.i++
		}
	}
	hours, err := p.number()
	if err != nil {
		return 0, err
	}
	if hours > maxHours {
		return 0, errors.New("timezone hour out of range")
	}
	minutes := 0
	seconds := 0
	if !p.eof() && p.peek() == ':' {
		p.i++
		minutes, err = p.number()
		if err != nil || minutes > 59 {
			return 0, errors.New("timezone minute out of range")
		}
		if !p.eof() && p.peek() == ':' {
			p.i++
			seconds, err = p.number()
			if err != nil || seconds > 59 {
				return 0, errors.New("timezone second out of range")
			}
		}
	}
	if hours == 24 && (minutes != 0 || seconds != 0) {
		return 0, errors.New("timezone hour out of range")
	}
	return sign * (hours*3600 + minutes*60 + seconds), nil
}

func (p *tzParser) number() (int, error) {
	start := p.i
	for !p.eof() && isDigit(p.s[p.i]) {
		p.i++
	}
	if p.i == start {
		return 0, errors.New("missing number")
	}
	n, err := strconv.Atoi(p.s[start:p.i])
	if err != nil {
		return 0, errors.New("invalid number")
	}
	return n, nil
}

func (p *tzParser) numberRange(min, max int) (int, error) {
	n, err := p.number()
	if err != nil {
		return 0, err
	}
	if n < min || n > max {
		return 0, errors.New("number out of range")
	}
	return n, nil
}

func (p *tzParser) expect(c byte) error {
	if p.eof() || p.peek() != c {
		return errors.New("unexpected timezone syntax")
	}
	p.i++
	return nil
}

func (p *tzParser) rule() (posixRule, error) {
	r := posixRule{atSeconds: 2 * 3600}
	if p.eof() {
		return r, errors.New("missing DST rule")
	}
	switch p.peek() {
	case 'M':
		p.i++
		month, err := p.numberRange(1, 12)
		if err != nil || p.expect('.') != nil {
			return r, errors.New("invalid M rule")
		}
		week, err := p.numberRange(1, 5)
		if err != nil || p.expect('.') != nil {
			return r, errors.New("invalid M rule")
		}
		day, err := p.numberRange(0, 6)
		if err != nil {
			return r, errors.New("invalid M rule")
		}
		r.kind = ruleMonthWeekDay
		r.month = month - 1
		r.week = week
		r.day = day
	case 'J':
		p.i++
		day, err := p.numberRange(1, 365)
		if err != nil {
			return r, err
		}
		r.kind = ruleJulianNoLeap
		r.dayOfYear = day
	default:
		day, err := p.numberRange(0, 365)
		if err != nil {
			return r, err
		}
		r.kind = ruleJulianWithLeap
		r.dayOfYear = day
	}
	if !p.eof() && p.peek() == '/' {
		p.i++
		at, err := p.offset(167)
		if err != nil {
			return r, err
		}
		r.atSeconds = at
	}
	return r, nil
}

func isLeapYear(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}

func daysInMonth(year, month int) int {
	return time.Date(year, time.Month(month+2), 0, 0, 0, 0, 0, time.UTC).Day()
}

// ruleWall returns the rule transition as a UTC pseudo-time holding local wall
// clock fields, before applying the offset in effect before the transition.
func (z *posixZone) ruleWall(r posixRule, year int) (time.Time, bool) {
	var day time.Time
	switch r.kind {
	case ruleMonthWeekDay:
		first := time.Date(year, time.Month(r.month+1), 1, 0, 0, 0, 0, time.UTC)
		dim := daysInMonth(year, r.month)
		if dim <= 0 {
			return time.Time{}, false
		}
		d := 1 + ((r.day - int(first.Weekday()) + 7) % 7) + (r.week-1)*7
		if d > dim {
			d -= 7
		}
		if d < 1 || d > dim {
			return time.Time{}, false
		}
		day = time.Date(year, time.Month(r.month+1), d, 0, 0, 0, 0, time.UTC)
	case ruleJulianNoLeap:
		day = time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, r.dayOfYear-1)
		if isLeapYear(year) && r.dayOfYear >= 60 {
			day = day.AddDate(0, 0, 1)
		}
	case ruleJulianWithLeap:
		day = time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, r.dayOfYear)
		if day.Year() != year {
			return time.Time{}, false
		}
	default:
		return time.Time{}, false
	}
	return day.Add(time.Duration(r.atSeconds) * time.Second), true
}

func (z *posixZone) isDST(instant time.Time) bool {
	if !z.hasDST {
		return false
	}
	// DST rules are expressed in the local year. The standard offset is used
	// only to choose the year near a UTC year boundary.
	year := instant.In(time.FixedZone(z.stdName, z.stdOffset)).Year()
	startWall, ok := z.ruleWall(z.start, year)
	if !ok {
		return false
	}
	endWall, ok := z.ruleWall(z.end, year)
	if !ok {
		return false
	}
	start := startWall.Add(-time.Duration(z.stdOffset) * time.Second)
	end := endWall.Add(-time.Duration(z.dstOffset) * time.Second)
	if start.Before(end) {
		return !instant.Before(start) && instant.Before(end)
	}
	// Southern hemisphere: DST spans the year boundary.
	return !instant.Before(start) || instant.Before(end)
}

// wallToTime converts local wall-clock fields parsed into a UTC pseudo-time
// to the actual instant and displays it in the same local wall-clock fields.
func (z *posixZone) wallToTime(wall time.Time) time.Time {
	if !z.hasDST {
		return time.Unix(wall.Unix()-int64(z.stdOffset), 0).In(time.FixedZone(z.stdName, z.stdOffset))
	}
	dstInstant := time.Unix(wall.Unix()-int64(z.dstOffset), 0).UTC()
	if z.isDST(dstInstant) {
		return dstInstant.In(time.FixedZone(z.dstName, z.dstOffset))
	}
	stdInstant := time.Unix(wall.Unix()-int64(z.stdOffset), 0).UTC()
	return stdInstant.In(time.FixedZone(z.stdName, z.stdOffset))
}

// statusTimestamp converts one logrotate.status wall-clock value using the
// router timezone. If zone is nil (the timezone file was missing or invalid),
// it keeps the previous time.Local behavior.
func statusTimestamp(value string, zone *posixZone) (time.Time, bool) {
	const layout = "2006-1-2-15:4:5"
	if zone == nil {
		t, err := time.ParseInLocation(layout, value, time.Local)
		if err != nil {
			return time.Time{}, false
		}
		return t, true
	}
	parsed, err := time.ParseInLocation(layout, value, time.UTC)
	if err != nil {
		return time.Time{}, false
	}
	wall := time.Date(parsed.Year(), parsed.Month(), parsed.Day(),
		parsed.Hour(), parsed.Minute(), parsed.Second(), 0, time.UTC)
	return zone.wallToTime(wall), true
}
