package cli

import (
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Twigpine/zero/internal/usage"
)

func formatUsageActivityStyled(activity usage.Activity, unicode bool, getenv func(string) string, stdout io.Writer) string {
	var b strings.Builder
	fmt.Fprintf(&b, "activity (local days, UTC%s)\n", activity.UTCOffset)
	if activity.Prompts+activity.Steps+activity.Tools.Results == 0 {
		b.WriteString("  no activity in the selected range")
		return b.String()
	}
	fmt.Fprintf(&b, "  sessions %d, prompts %d, steps %d, tokens %s\n", activity.Sessions, activity.Prompts, activity.Steps, groupThousands(activity.TotalTokens))
	success := "n/a"
	if activity.Tools.SuccessPerMille != nil {
		success = fmt.Sprintf("%d.%d%%", *activity.Tools.SuccessPerMille/10, *activity.Tools.SuccessPerMille%10)
	}
	fmt.Fprintf(&b, "  tool results %d: ok %d, error %d, unknown %d, success %s\n", activity.Tools.Results, activity.Tools.OK, activity.Tools.Error, activity.Tools.Unknown, success)
	if activity.Tools.Results > 0 {
		ev := activity.ToolEvidence
		fmt.Fprintf(&b, "    evidence: sandbox %d, sandbox likely %d, nonzero exit %d,\n",
			ev.SandboxPolicy, ev.SandboxLikely, ev.NonzeroExit)
		fmt.Fprintf(&b, "      cancelled %d, tool error %d, unclassified %d\n",
			ev.Cancelled, ev.ToolError, ev.Unclassified)
	}
	appendUsageTrendLines(&b, activity, unicode, getenv, stdout)
	switch activity.LongestStreak.Days {
	case 0:
		fmt.Fprintf(&b, "  active days %d, longest streak 0 days\n", activity.ActiveDays)
	case 1:
		fmt.Fprintf(&b, "  active days %d, longest streak 1 day (%s)\n", activity.ActiveDays, activity.LongestStreak.From)
	default:
		fmt.Fprintf(&b, "  active days %d, longest streak %d days (%s to %s)\n", activity.ActiveDays, activity.LongestStreak.Days, activity.LongestStreak.From, activity.LongestStreak.To)
	}
	if activity.UndatedEvents+activity.UnreadablePayloads > 0 {
		fmt.Fprintf(&b, "  undated events %d, unreadable payloads %d\n", activity.UndatedEvents, activity.UnreadablePayloads)
	}
	b.WriteString("\n")
	b.WriteString(formatHeatmap(activity, unicode))
	return trimUsageActivityWidth(b.String())
}

func formatUsageActivity(activity usage.Activity, unicode bool) string {
	return formatUsageActivityStyled(activity, unicode, nil, nil)
}

// usageStdoutIsTerminal is the shim used by the color layer so tests can inject
// a fake terminal without depending on a real TTY (D2.9-18/19).
// Production keeps the real stdoutIsTerminal check.
var usageStdoutIsTerminal = stdoutIsTerminal

func usageActivityColorEnabled(getenv func(string) string, stdout io.Writer) bool {
	if getenv == nil || stdout == nil || !usageStdoutIsTerminal(stdout) {
		return false
	}
	if strings.TrimSpace(getenv("NO_COLOR")) != "" {
		return false
	}
	term := strings.TrimSpace(getenv("TERM"))
	return term != "" && strings.ToLower(term) != "dumb"
}

func appendUsageTrendLines(b *strings.Builder, activity usage.Activity, unicode bool, getenv func(string) string, stdout io.Writer) {
	trend := activity.Trend
	if trend == nil {
		return
	}
	daysSpan := 1
	if from, err1 := parseCivilDate(trend.From); err1 == nil {
		if to, err2 := parseCivilDate(trend.To); err2 == nil {
			daysSpan = int(to.Sub(from).Hours()/24) + 1
			if daysSpan < 1 {
				daysSpan = 1
			}
		}
	}
	fmt.Fprintf(b, "    trend vs previous %d days (pp, current -> previous):\n", daysSpan)
	color := usageActivityColorEnabled(getenv, stdout)
	labels := []struct {
		key  string
		name string
	}{
		{"sandbox_policy", "sandbox policy"},
		{"sandbox_likely", "sandbox likely"},
		{"nonzero_exit", "nonzero exit"},
		{"cancelled", "cancelled"},
		{"tool_error", "tool error"},
		{"unclassified", "unclassified"},
	}
	maxCount := 0
	for _, label := range labels {
		cell := trend.Categories[label.key]
		if cell.Current > maxCount {
			maxCount = cell.Current
		}
	}
	for _, label := range labels {
		cell, ok := trend.Categories[label.key]
		if !ok {
			continue
		}
		bar := usageActivityBar(cell.Current, maxCount, unicode, 16)
		pct := cell.CurrentPerMille / 10
		pctFrac := cell.CurrentPerMille % 10
		sym, word := usageTrendSymbolWord(cell, trend.Confidence, unicode)
		deltaPP := formatTrendDeltaPP(cell.DeltaPerMille)
		styledSymWord := sym + " " + word
		if color {
			styledSymWord = usageTrendColor(styledSymWord, label.key, cell, trend.Confidence)
		}
		fmt.Fprintf(b, "      %-19s %s  %d.%d%% %s %s pp\n", label.name, bar, pct, pctFrac, styledSymWord, deltaPP)
	}
}

func usageActivityBar(n, max int, unicode bool, width int) string {
	if width <= 0 {
		width = 16
	}
	glyphs := []string{":", "+", "*", "#"}
	if unicode {
		glyphs = []string{"\u2591", "\u2592", "\u2593", "\u2588"}
	}
	if n <= 0 || max <= 0 {
		return strings.Repeat(" ", width)
	}
	// Single intensity for the whole bar (docs/desenho/2.9.md): (4n+max-1)/max.
	level := (4*n + max - 1) / max
	if level > 4 {
		level = 4
	}
	if level <= 0 {
		return strings.Repeat(" ", width)
	}
	return strings.Repeat(glyphs[level-1], width)
}

func usageTrendSymbolWord(cell usage.ActivityTrendCell, confidence string, unicode bool) (string, string) {
	if confidence == "low" {
		return trendGlyph(unicode, "?", "?"), "uncertain"
	}
	if cell.Delta > 0 {
		return trendGlyph(unicode, "\u25b2", "^"), "more"
	}
	if cell.Delta < 0 {
		return trendGlyph(unicode, "\u25bc", "v"), "less"
	}
	return trendGlyph(unicode, "=", "="), "stable"
}

func trendGlyph(unicode bool, uni, ascii string) string {
	if unicode {
		return uni
	}
	return ascii
}

func formatTrendDeltaPP(deltaPerMille int) string {
	sign := ""
	d := deltaPerMille
	if d < 0 {
		sign = "-"
		d = -d
	}
	return fmt.Sprintf("%s%d.%d", sign, d/10, d%10)
}

func usageTrendColor(symWord, category string, cell usage.ActivityTrendCell, confidence string) string {
	const (
		red   = "\x1b[31m"
		green = "\x1b[32m"
		amber = "\x1b[33m"
		dim   = "\x1b[2m"
		reset = "\x1b[0m"
	)
	if confidence == "low" || cell.Delta == 0 && confidence == "low" {
		return dim + symWord + reset
	}
	if cell.Delta > 0 {
		if category == "sandbox_policy" || category == "sandbox_likely" {
			return amber + symWord + reset
		}
		return red + symWord + reset
	}
	if cell.Delta < 0 {
		return green + symWord + reset
	}
	return dim + symWord + reset
}

func trimUsageActivityWidth(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if utf8.RuneCountInString(line) > 80 {
			runes := []rune(line)
			lines[i] = string(runes[:80])
		}
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n")
}

func parseCivilDate(value string) (time.Time, error) {
	return time.Parse("2006-01-02", strings.TrimSpace(value))
}
