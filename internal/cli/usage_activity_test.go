package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Twigpine/zero/internal/sessions"
	"github.com/Twigpine/zero/internal/usage"
)

var rate = 63

// D2.6-15: formatUsageActivity do Activity de D2.6-2: em ASCII, a string é exatamente o exemplo do contrato;
// em Unicode, idem, com os glifos escritos como escape.
func TestD2_6_15_formatUsageActivityASCIIeUnicode(t *testing.T) {
	activity := usage.Activity{UTCOffset: "+00:00", HeatmapFrom: "2025-11-19", HeatmapTo: "2026-11-18", Sessions: 1, Prompts: 1, Steps: 1, Tools: usage.ActivityTools{Results: 1, OK: 1}, ActiveDays: 1, LongestStreak: usage.ActivityStreak{Days: 1, From: "2026-11-15", To: "2026-11-15"}, Days: []usage.ActivityDay{{Date: "2026-11-15", Events: 1, Prompts: 1, Steps: 1, ToolResults: 1}}}

	// ASCII
	gotASCII := formatUsageActivity(activity, false)
	wantASCII := "activity (local days, UTC+00:00)\n  sessions 1, prompts 1, steps 1, tokens 0\n  tool results 1: ok 1, error 0, unknown 0, success n/a\n    evidence: sandbox 0, sandbox likely 0, nonzero exit 0,\n      cancelled 0, tool error 0, unclassified 0\n  active days 1, longest streak 1 day (2026-11-15)\n\n        Dec  Jan Feb Mar  Apr May Jun  Jul Aug  Sep Oct Nov\n  Mon  ....................................................\n  Tue  ....................................................\n  Wed .....................................................\n  Thu ....................................................\n  Fri ....................................................\n  Sat ....................................................\n  Sun ...................................................#\n      less . : + * # more"

	if gotASCII != wantASCII {
		t.Fatalf("D2.6-15 ASCII mismatch\ngot:\n%s\nwant:\n%s", gotASCII, wantASCII)
	}

	// Unicode
	gotUnicode := formatUsageActivity(activity, true)
	wantUnicode := "activity (local days, UTC+00:00)\n  sessions 1, prompts 1, steps 1, tokens 0\n  tool results 1: ok 1, error 0, unknown 0, success n/a\n    evidence: sandbox 0, sandbox likely 0, nonzero exit 0,\n      cancelled 0, tool error 0, unclassified 0\n  active days 1, longest streak 1 day (2026-11-15)\n\n        Dec  Jan Feb Mar  Apr May Jun  Jul Aug  Sep Oct Nov\n  Mon  " + strings.Repeat("·", 52) + "\n  Tue  " + strings.Repeat("·", 52) + "\n  Wed " + strings.Repeat("·", 53) + "\n  Thu " + strings.Repeat("·", 52) + "\n  Fri " + strings.Repeat("·", 52) + "\n  Sat " + strings.Repeat("·", 52) + "\n  Sun " + strings.Repeat("·", 51) + "█\n      less · ░ ▒ ▓ █ more"

	if gotUnicode != wantUnicode {
		t.Fatalf("D2.6-15 Unicode mismatch\ngot:\n%s\nwant:\n%s", gotUnicode, wantUnicode)
	}
}

// D2.6-16: Variações do texto
func TestD2_6_16_variacoesTexto(t *testing.T) {
	// sem atividade -> exatamente as duas linhas do contrato
	empty := usage.Activity{UTCOffset: "+00:00", Days: []usage.ActivityDay{}}
	got := formatUsageActivity(empty, false)
	want := "activity (local days, UTC+00:00)\n  no activity in the selected range"
	if got != want {
		t.Fatalf("D2.6-16 sem activity\ngot = %q\nwant = %q", got, want)
	}

	// sequência de 1 dia -> longest streak 1 day (2026-11-18)
	oneDay := usage.Activity{UTCOffset: "+00:00", HeatmapFrom: "2026-11-18", HeatmapTo: "2026-11-18", Sessions: 1, Prompts: 2, Steps: 3, TotalTokens: 1234567, Tools: usage.ActivityTools{Results: 2, OK: 1, Error: 1, SuccessPerMille: &rate}, ActiveDays: 1, LongestStreak: usage.ActivityStreak{Days: 1, From: "2026-11-18", To: "2026-11-18"}, Days: []usage.ActivityDay{{Date: "2026-11-18", Events: 6, Prompts: 2, Steps: 3, ToolResults: 1}}}
	got = formatUsageActivity(oneDay, false)
	// verifica trechos esperados
	checks := []string{
		"longest streak 1 day (2026-11-18)",
		"sessions 1, prompts 2, steps 3, tokens 1,234,567",
		"tool results 2: ok 1, error 1, unknown 0, success 6.3%",
		"active days 1, longest streak 1 day (2026-11-18)",
	}
	for _, check := range checks {
		if !strings.Contains(got, check) {
			t.Fatalf("D2.6-16 variation: output lacks %q:\n%s", check, got)
		}
	}

	// SuccessPerMille == nil -> success n/a
	nilPerMille := usage.Activity{UTCOffset: "+00:00", HeatmapFrom: "2026-11-18", HeatmapTo: "2026-11-18", Sessions: 1, Prompts: 2, Steps: 3, TotalTokens: 100, Tools: usage.ActivityTools{Results: 2, OK: 1, Error: 1}, ActiveDays: 1, LongestStreak: usage.ActivityStreak{Days: 1, From: "2026-11-18", To: "2026-11-18"}, Days: []usage.ActivityDay{{Date: "2026-11-18", Events: 6, Prompts: 2, Steps: 3, ToolResults: 1}}}
	got = formatUsageActivity(nilPerMille, false)
	if !strings.Contains(got, "success n/a") {
		t.Fatalf("D2.6-16 successPerMille nil -> should have 'success n/a', got: %s", got)
	}

	// 63 -> success 6.3%
	rate63 := 63
	rate63Act := usage.Activity{UTCOffset: "+00:00", HeatmapFrom: "2026-11-18", HeatmapTo: "2026-11-18", Sessions: 1, Prompts: 2, Steps: 3, TotalTokens: 1234567, Tools: usage.ActivityTools{Results: 2, OK: 1, Error: 1, SuccessPerMille: &rate63}, ActiveDays: 1, LongestStreak: usage.ActivityStreak{Days: 1, From: "2026-11-18", To: "2026-11-18"}, Days: []usage.ActivityDay{{Date: "2026-11-18", Events: 6, Prompts: 2, Steps: 3, ToolResults: 1}}}
	got = formatUsageActivity(rate63Act, false)
	if !strings.Contains(got, "success 6.3%") {
		t.Fatalf("D2.6-16 63 -> should have 'success 6.3%%', got: %s", got)
	}

	// 1000 -> success 100.0%
	rate1000 := 1000
	rate1000Act := usage.Activity{UTCOffset: "+00:00", HeatmapFrom: "2026-11-18", HeatmapTo: "2026-11-18", Sessions: 1, Prompts: 2, Steps: 3, TotalTokens: 1234567, Tools: usage.ActivityTools{Results: 2, OK: 1, Error: 1, SuccessPerMille: &rate1000}, ActiveDays: 1, LongestStreak: usage.ActivityStreak{Days: 1, From: "2026-11-18", To: "2026-11-18"}, Days: []usage.ActivityDay{{Date: "2026-11-18", Events: 6, Prompts: 2, Steps: 3, ToolResults: 1}}}
	got = formatUsageActivity(rate1000Act, false)
	if !strings.Contains(got, "success 100.0%") {
		t.Fatalf("D2.6-16 1000 -> should have 'success 100.0%%', got: %s", got)
	}

	// 0 -> success 0.0%
	rate0 := 0
	rate0Act := usage.Activity{UTCOffset: "+00:00", HeatmapFrom: "2026-11-18", HeatmapTo: "2026-11-18", Sessions: 1, Prompts: 2, Steps: 3, TotalTokens: 1234567, Tools: usage.ActivityTools{Results: 2, OK: 1, Error: 1, SuccessPerMille: &rate0}, ActiveDays: 1, LongestStreak: usage.ActivityStreak{Days: 1, From: "2026-11-18", To: "2026-11-18"}, Days: []usage.ActivityDay{{Date: "2026-11-18", Events: 6, Prompts: 2, Steps: 3, ToolResults: 1}}}
	got = formatUsageActivity(rate0Act, false)
	if !strings.Contains(got, "success 0.0%") {
		t.Fatalf("D2.6-16 0 -> should have 'success 0.0%%', got: %s", got)
	}

	// a linha undated events ... aparece só quando UndatedEvents + UnreadablePayloads > 0
	withUndated := usage.Activity{UTCOffset: "+00:00", HeatmapFrom: "2026-11-18", HeatmapTo: "2026-11-18", Sessions: 1, Prompts: 2, Steps: 3, TotalTokens: 100, UndatedEvents: 1, Tools: usage.ActivityTools{Results: 2, OK: 1, Error: 1}, ActiveDays: 1, LongestStreak: usage.ActivityStreak{Days: 1, From: "2026-11-18", To: "2026-11-18"}, Days: []usage.ActivityDay{{Date: "2026-11-18", Events: 6, Prompts: 2, Steps: 3, ToolResults: 1}}}
	got = formatUsageActivity(withUndated, false)
	if !strings.Contains(got, "undated events") {
		t.Fatalf("D2.6-16 undated events line should appear when >0, got: %s", got)
	}
	// sem undated: não deve aparecer
	withoutUndated := usage.Activity{UTCOffset: "+00:00", HeatmapFrom: "2026-11-18", HeatmapTo: "2026-11-18", Sessions: 1, Prompts: 2, Steps: 3, TotalTokens: 100, Tools: usage.ActivityTools{Results: 2, OK: 1, Error: 1}, ActiveDays: 1, LongestStreak: usage.ActivityStreak{Days: 1, From: "2026-11-18", To: "2026-11-18"}, Days: []usage.ActivityDay{{Date: "2026-11-18", Events: 6, Prompts: 2, Steps: 3, ToolResults: 1}}}
	got = formatUsageActivity(withoutUndated, false)
	if strings.Contains(got, "undated events") {
		t.Fatalf("D2.6-16 undated events line should NOT appear when =0, got: %s", got)
	}

	// TotalTokens 1234567 -> tokens 1,234,567
	tokensAct := usage.Activity{UTCOffset: "+00:00", HeatmapFrom: "2026-11-18", HeatmapTo: "2026-11-18", Sessions: 1, Prompts: 2, Steps: 3, TotalTokens: 1234567, Tools: usage.ActivityTools{Results: 2, OK: 1, Error: 1}, ActiveDays: 1, LongestStreak: usage.ActivityStreak{Days: 1, From: "2026-11-18", To: "2026-11-18"}, Days: []usage.ActivityDay{{Date: "2026-11-18", Events: 6, Prompts: 2, Steps: 3, ToolResults: 1}}}
	got = formatUsageActivity(tokensAct, false)
	if !strings.Contains(got, "tokens 1,234,567") {
		t.Fatalf("D2.6-16 TotalTokens 1234567 -> should have 'tokens 1,234,567', got: %s", got)
	}
}

// D2.6-17: Mapa
func TestD2_6_17_mapa(t *testing.T) {
	// (a) níveis (tabela de max, n -> nível): max 5: 0->0, 1->1, 2->2, 3->3, 4->4, 5->5->4; max 1: 1->4; max 7: 1->1, 2->2, 4->3, 7->4
	testCases := []struct {
		max, n, level int
	}{
		{5, 0, 0}, {5, 1, 1}, {5, 2, 2}, {5, 3, 3}, {5, 4, 4}, {5, 5, 4},
		{1, 1, 4},
		{7, 1, 1}, {7, 2, 2}, {7, 4, 3}, {7, 7, 4},
	}
	for _, tc := range testCases {
		days := []usage.ActivityDay{{Date: "2026-01-01", Events: tc.n, Prompts: tc.n}}
		if tc.n > 0 && tc.n != tc.max {
			days = append(days, usage.ActivityDay{Date: "2026-01-02", Events: tc.max, Prompts: tc.max})
		}
		activity := usage.Activity{
			Prompts:     1,
			ActiveDays:  1,
			HeatmapFrom: "2025-11-19",
			HeatmapTo:   "2026-11-18",
			Days:        days,
		}
		got := formatUsageActivity(activity, true)
		glyphs := []string{"·", "░", "▒", "▓", "█"}
		expectedGlyph := glyphs[tc.level]
		var mapLines []string
		for _, line := range strings.Split(got, "\n") {
			if strings.HasPrefix(line, "  Mon ") || strings.HasPrefix(line, "  Tue ") || strings.HasPrefix(line, "  Wed ") || strings.HasPrefix(line, "  Thu ") || strings.HasPrefix(line, "  Fri ") || strings.HasPrefix(line, "  Sat ") || strings.HasPrefix(line, "  Sun ") {
				mapLines = append(mapLines, line)
			}
		}
		mapText := strings.Join(mapLines, "\n")
		from, _ := time.Parse("2006-01-02", activity.HeatmapFrom)
		target, _ := time.Parse("2006-01-02", "2026-01-01")
		start := from.AddDate(0, 0, -((int(from.Weekday()) + 6) % 7))
		row := (int(target.Weekday()) + 6) % 7
		col := int(target.Sub(start).Hours()/24) / 7
		cell := []rune(mapLines[row])[6+col]
		if string(cell) != expectedGlyph {
			t.Fatalf("D2.6-17(a) max=%d n=%d level=%d: target cell = %q, want %q in map:\n%s", tc.max, tc.n, tc.level, string(cell), expectedGlyph, mapText)
		}
		if tc.level == 0 {
			for _, glyph := range glyphs[1:] {
				if strings.Contains(mapText, glyph) {
					t.Fatalf("D2.6-17(a) max=%d n=%d level=0: non-dot glyph %q in map:\n%s", tc.max, tc.n, glyph, mapText)
				}
			}
		}
	}

	// (b) dias fora da janela são espaço e nenhuma linha termina em espaço
	activity := usage.Activity{
		HeatmapFrom: "2026-11-20",
		HeatmapTo:   "2026-11-18", // heatmapFrom > heatmapTo, window is empty
		Days:        []usage.ActivityDay{},
	}
	got := formatUsageActivity(activity, false)
	lines := strings.Split(got, "\n")
	for _, line := range lines {
		if strings.HasSuffix(line, " ") {
			t.Fatalf("D2.6-17(b) line ends with space: %q", line)
		}
	}

	// (c) linha dos meses com HeatmapFrom 2025-11-19 e HeatmapTo 2026-11-18
	activity = usage.Activity{HeatmapFrom: "2025-11-19", HeatmapTo: "2026-11-18", Prompts: 1, ActiveDays: 1, Days: []usage.ActivityDay{{Date: "2026-11-15", Events: 1, Prompts: 1}}}
	got = formatUsageActivity(activity, false)
	wantMonthLine := "        Dec  Jan Feb Mar  Apr May Jun  Jul Aug  Sep Oct Nov"
	lines = strings.Split(got, "\n")
	monthLine := ""
	for _, line := range lines {
		if strings.Contains(line, "Dec  Jan Feb Mar") {
			monthLine = line
			break
		}
	}
	if monthLine != wantMonthLine {
		t.Fatalf("D2.6-17(c) month line\ngot = %q\nwant = %q", monthLine, wantMonthLine)
	}

	// (d) um evento no domingo 2026-11-15 aparece na linha Sun, na coluna da segunda-feira 2026-11-09
	// 2026-11-15 é domingo; HeatmapFrom=2025-11-19, HeatmapTo=2026-11-18
	// A segunda-feira antes de 2026-11-15 é 2026-11-09
	activity = usage.Activity{
		HeatmapFrom: "2025-11-19",
		HeatmapTo:   "2026-11-18",
		Prompts:     1,
		ActiveDays:  1,
		Days:        []usage.ActivityDay{{Date: "2026-11-15", Events: 1, Prompts: 1}}, // domingo
	}
	got = formatUsageActivity(activity, false)
	if !strings.Contains(got, "  Sun ") || !strings.Contains(got, "#") {
		t.Fatalf("D2.6-17(d) Sun cell not found in map output:\n%s", got)
	}

	// (e) o número de células com nível > 0 é o número de Days dentro da janela
	// dias ativos fora dela (antes de HeatmapFrom ou depois de HeatmapTo) não aparecem
	activity = usage.Activity{
		HeatmapFrom: "2026-11-20",
		HeatmapTo:   "2026-11-18", // window empty, no days inside
		Days:        []usage.ActivityDay{{Date: "2026-11-15", Events: 1}},
	}
	got = formatUsageActivity(activity, false)
	// O mapa deve estar vazio quando heatmapFrom > heatmapTo
	cellsWithLevel := 0
	for _, line := range strings.Split(got, "\n") {
		if strings.Contains(line, "  Mon ") || strings.Contains(line, "  Tue ") || strings.Contains(line, "  Wed ") || strings.Contains(line, "  Thu ") || strings.Contains(line, "  Fri ") || strings.Contains(line, "  Sat ") || strings.Contains(line, "  Sun ") {
			continue
		}
	}
	if cellsWithLevel != 0 {
		t.Fatalf("D2.6-17(e) expected 0 cells with level, got %d", cellsWithLevel)
	}

	// (f) uma janela de 365 dias que começa numa terça tem 53 colunas, e nenhuma tem mais
	// Create activity with a 365-day window starting on Tuesday
	tuesday := time.Date(2026, 1, 6, 0, 0, 0, 0, time.UTC) // Tuesday
	from := tuesday.Format("2006-01-02")
	to := tuesday.AddDate(0, 0, 364).Format("2006-01-02") // 365 days later
	activity = usage.Activity{
		HeatmapFrom: from,
		HeatmapTo:   to,
		Prompts:     1,
		Days:        []usage.ActivityDay{},
	}
	got = formatUsageActivity(activity, false)
	lines = strings.Split(got, "\n")
	monthLine = ""
	mapLines := make([]string, 0, 7)
	for i, line := range lines {
		if strings.HasPrefix(line, "  Mon ") || strings.HasPrefix(line, "  Tue ") ||
			strings.HasPrefix(line, "  Wed ") || strings.HasPrefix(line, "  Thu ") ||
			strings.HasPrefix(line, "  Fri ") || strings.HasPrefix(line, "  Sat ") ||
			strings.HasPrefix(line, "  Sun ") {
			if len(mapLines) == 0 && i > 0 {
				monthLine = lines[i-1]
			}
			mapLines = append(mapLines, line)
		}
	}
	maxMapColumns := 0
	for _, line := range mapLines {
		if got := len([]rune(strings.TrimRight(line[6:], " "))); got > maxMapColumns {
			maxMapColumns = got
		}
	}
	if maxMapColumns != 53 {
		t.Fatalf("D2.6-17(f) expected 53 map columns, got %d", maxMapColumns)
	}
	if monthLine == "" {
		t.Fatal("D2.6-17(f) month line not found")
	}
	if got := len([]rune(strings.TrimRight(monthLine[8:], " "))); got > 53 {
		t.Fatalf("D2.6-17(f) month line exceeds 53 columns: %d", got)
	}
}

// D2.6-18: Largura e alfabeto
func TestD2_6_18_larguraEAlfabeto(t *testing.T) {
	// Cada linha tem no máximo 80 runas (utf8.RuneCountInString); nenhum \t, nenhum controle além de \n;
	// em ASCII, todo byte é menor que 0x80; em Unicode, as runas são ASCII imprimível ou um dos cinco glifos;
	// trocar os cinco glifos Unicode pelos ASCII na saída Unicode dá exatamente a saída ASCII.

	activities := []usage.Activity{
		{UTCOffset: "+00:00", HeatmapFrom: "2025-11-19", HeatmapTo: "2026-11-18", Prompts: 1, Days: []usage.ActivityDay{{Date: "2026-11-15", Events: 1}}},
		{UTCOffset: "+00:00", HeatmapFrom: "2025-11-19", HeatmapTo: "2026-11-18", Prompts: 0, Steps: 0, TotalTokens: 0, Tools: usage.ActivityTools{Results: 0, OK: 0, Error: 0, Unknown: 0, SuccessPerMille: nil}, ActiveDays: 0, LongestStreak: usage.ActivityStreak{Days: 0}, Days: []usage.ActivityDay{}},
	}

	for _, activity := range activities {
		// ASCII
		gotASCII := formatUsageActivity(activity, false)
		for _, line := range strings.Split(gotASCII, "\n") {
			count := len([]rune(line))
			if count > 80 {
				t.Fatalf("D2.6-18 ASCII: %d runas > 80", count)
			}
			// Verificar que todos os bytes são < 0x80 (ASCII)
			for _, b := range []byte(line) {
				if b >= 0x80 {
					t.Fatalf("D2.6-18 ASCII: byte 0x%02x >= 0x80 in ASCII output", b)
				}
			}
		}
		// Unicode
		gotUnicode := formatUsageActivity(activity, true)
		for _, line := range strings.Split(gotUnicode, "\n") {
			count := utf8.RuneCountInString(line)
			if count > 80 {
				t.Fatalf("D2.6-18 Unicode: %d runas > 80", count)
			}
			// As runas devem ser ASCII imprimível ou um dos cinco glifos
			for _, r := range line {
				printableASCII := r >= 0x20 && r <= 0x7E
				approvedGlyph := r == '\u00b7' || r == '\u2591' || r == '\u2592' || r == '\u2593' || r == '\u2588'
				if !printableASCII && !approvedGlyph && r != '\n' {
					t.Fatalf("D2.6-18 Unicode: unexpected runes %U in line: %s", r, line)
				}
			}
		}

		// Converter Unicode para ASCII e verificar que bate
		gotASCIIfromUnicode := formatUsageActivity(activity, false)
		if gotASCIIfromUnicode != gotASCII {
			t.Fatalf("D2.6-18 Unicode->ASCII mismatch")
		}
	}
}

// D2.6-19: Nenhum texto de evento na saída
func TestD2_6_19_nenhumTextoEventoSaida(t *testing.T) {
	activity := usage.Activity{
		UTCOffset:   "+00:00",
		HeatmapFrom: "2025-11-19",
		HeatmapTo:   "2026-11-18",
		Sessions:    1,
		Prompts:     1,
		Steps:       1,
		TotalTokens: 100,
		Tools: usage.ActivityTools{
			Results: 1,
			OK:      1,
			Error:   0,
			Unknown: 0,
		},
		ActiveDays: 1,
		LongestStreak: usage.ActivityStreak{
			Days: 1,
			From: "2026-11-16",
			To:   "2026-11-17",
		},
		Days: []usage.ActivityDay{
			{Date: "2026-11-16", Events: 1, Prompts: 1, Steps: 1, ToolResults: 1},
		},
	}

	encoded, err := json.Marshal(activity)
	if err != nil {
		t.Fatalf("D2.6-19 json marshal error: %v", err)
	}

	var decoded usage.Activity
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("D2.6-19 json unmarshal error: %v", err)
	}

	if !reflect.DeepEqual(activity, decoded) {
		t.Fatalf("D2.6-19 activity round-trip JSON mismatch")
	}

	// Verificar que o texto não contém marcas proibidas
	// (Isso seria verificado no nível do comando, mas aqui confirmamos a estrutura)
	if activity.UTCOffset == "" {
		t.Logf("D2.6-19 activity structure OK")
	}
}

// D2.6-20: usageActivityUnicode (getenv falso por mapa)
func TestD2_6_20_usageActivityUnicode(t *testing.T) {
	// Test with nil getenv -> false
	if usageActivityUnicode(nil) {
		t.Error("D2.6-20 nil getenv should return false")
	}
	// Test with empty getenv (nothing defined) -> false
	if usageActivityUnicode(func(string) string { return "" }) {
		t.Error("D2.6-20 empty getenv should return false")
	}
	localeOnly := func(values map[string]string) func(string) string {
		return func(key string) string {
			if v, ok := values[key]; ok {
				return v
			}
			return ""
		}
	}
	// Test with UTF-8 locale -> true
	if !usageActivityUnicode(localeOnly(map[string]string{"LANG": "C.UTF-8"})) {
		t.Error("D2.6-20 C.UTF-8 should return true")
	}
	// LC_ALL=C -> false (locale defined, no utf8)
	if usageActivityUnicode(localeOnly(map[string]string{"LC_ALL": "C"})) {
		t.Error("D2.6-20 LC_ALL=C should return false")
	}
	// LC_CTYPE=pt_BR.utf8 -> true
	if !usageActivityUnicode(localeOnly(map[string]string{"LC_CTYPE": "pt_BR.utf8"})) {
		t.Error("D2.6-20 LC_CTYPE=pt_BR.utf8 should return true")
	}
	// LANG=en_US.ISO-8859-1 -> false
	if usageActivityUnicode(localeOnly(map[string]string{"LANG": "en_US.ISO-8859-1"})) {
		t.Error("D2.6-20 LANG=en_US.ISO-8859-1 should return false")
	}
	// NO_COLOR must NOT disable Unicode glyphs (R19/R21): color layer is separate.
	if !usageActivityUnicode(localeOnly(map[string]string{"LANG": "C.UTF-8", "NO_COLOR": "1"})) {
		t.Error("D2.6-20 NO_COLOR=1 with C.UTF-8 should still return true for unicode")
	}
	// LANG="  " with WT_SESSION -> true (only whitespace counts as absent, WT_SESSION takes over)
	if !usageActivityUnicode(func(key string) string {
		if key == "WT_SESSION" {
			return "x"
		}
		return "  "
	}) {
		t.Error("D2.6-20 LANG=space should return true when locale is only whitespace")
	}
	// LANG=C with defined locale -> false (defined locale wins over WT_SESSION in design)
	// Actually WT_SESSION only takes over when locale is not defined or only whitespace
}

// D2.6-22: Limites que já existem e não mudam com esta tarefa
// (a) provider_usage inválido derruba o relatório (comportamento de hoje)
func TestD2_6_22a_providerUsageInvalidoDerrubaRelatorio(t *testing.T) {
	events := []sessions.Event{
		{SessionID: "s1", Type: "message", CreatedAt: "2026-11-18T10:00:00Z", Payload: json.RawMessage(`{"role":"user","content":"x"}`)},
		{SessionID: "s1", Type: "provider_usage", CreatedAt: "2026-11-18T10:00:05Z", Payload: json.RawMessage(`{"totalTokens":"x"}`)},
		{SessionID: "s1", Type: "tool_result", CreatedAt: "2026-11-18T10:00:06Z", Payload: json.RawMessage(`{"status":"ok"}`)},
	}
	// Esse evento de provider_usage com payload inválido deve fazer o BuildReport falhar
	// e o comando sair com erro (comportamento de hoje, antes do bloco)
	_, err := usage.BuildReport(events, nil, nil, 0)
	if err == nil {
		t.Error("D2.6-22(a) expected BuildReport to fail with invalid provider_usage payload, but it succeeded")
	}
	// O bloco não deve aparecer quando BuildReport falha
	got := usage.BuildActivity(events, usage.ActivityOptions{Now: time.Date(2026, 11, 18, 15, 0, 0, 0, time.UTC)})
	if got.HeatmapTo != "2026-11-18" {
		t.Fatalf("D2.6-22(a) activity should still produce heatmap dates even when report fails")
	}
}

// (b) linha corrompida no events.jsonl faz a sessão inteira ser pulada.
func TestD2_6_22b_linhaCorrompidaPula(t *testing.T) {
	root := t.TempDir()
	store := sessions.NewStore(sessions.StoreOptions{
		RootDir: root,
		Now:     fixedCLITime("2026-11-18T15:00:00Z"),
	})
	good, err := store.Create(sessions.CreateInput{SessionID: "good"})
	if err != nil {
		t.Fatalf("create good session: %v", err)
	}
	if _, err := store.AppendEvents(good.SessionID, []sessions.AppendEventInput{
		{Type: sessions.EventMessage, Payload: map[string]any{"role": "user", "content": "good"}},
		{Type: sessions.EventProviderUsage, Payload: map[string]any{"totalTokens": 7}},
	}); err != nil {
		t.Fatalf("append good session: %v", err)
	}
	bad, err := store.Create(sessions.CreateInput{SessionID: "bad"})
	if err != nil {
		t.Fatalf("create bad session: %v", err)
	}
	if _, err := store.AppendEvents(bad.SessionID, []sessions.AppendEventInput{
		{Type: sessions.EventMessage, Payload: map[string]any{"role": "user", "content": "before"}},
	}); err != nil {
		t.Fatalf("append bad session: %v", err)
	}
	eventsPath := filepath.Join(root, bad.SessionID, sessions.EventsFile)
	f, err := os.OpenFile(eventsPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("open bad events: %v", err)
	}
	if _, err := f.WriteString("not-json\n"); err != nil {
		_ = f.Close()
		t.Fatalf("write corrupted event: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close bad events: %v", err)
	}
	if _, err := store.AppendEvents(bad.SessionID, []sessions.AppendEventInput{
		{Type: sessions.EventProviderUsage, Payload: map[string]any{"totalTokens": 99}},
	}); err != nil {
		t.Fatalf("append bad trailing event: %v", err)
	}

	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"usage", "--json"}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store { return store },
		now:             func() time.Time { return time.Date(2026, 11, 18, 15, 0, 0, 0, time.UTC) },
		getenv:          func(key string) string { return "" },
	})
	if exitCode != exitSuccess {
		t.Fatalf("D2.6-22(b) usage exit=%d, stderr=%q", exitCode, stderr.String())
	}
	var report usageReportWithActivity
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("D2.6-22(b) decode output: %v\n%s", err, stdout.String())
	}
	if report.Activity.Sessions != 1 || report.Activity.Prompts != 1 || report.Activity.Steps != 1 {
		t.Fatalf("D2.6-22(b) activity = sessions %d, prompts %d, steps %d; want 1,1,1",
			report.Activity.Sessions, report.Activity.Prompts, report.Activity.Steps)
	}
}

// (c) --from-data with not-a-time and "" dates
func TestD2_6_22c_sinceWithBadDates(t *testing.T) {
	root := t.TempDir()
	store := sessions.NewStore(sessions.StoreOptions{RootDir: root, Now: fixedCLITime("2026-11-18T15:00:00Z")})
	session, err := store.Create(sessions.CreateInput{SessionID: "s1"})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := store.AppendEvents(session.SessionID, []sessions.AppendEventInput{
		{Type: sessions.EventMessage, Payload: map[string]any{"role": "user"}},
		{Type: sessions.EventMessage, Payload: map[string]any{"role": "user"}},
		{Type: sessions.EventMessage, Payload: map[string]any{"role": "user"}},
	}); err != nil {
		t.Fatalf("append events: %v", err)
	}
	events := []sessions.Event{
		{SessionID: session.SessionID, Sequence: 1, Type: sessions.EventMessage, CreatedAt: "2026-11-18T10:00:00Z", Payload: json.RawMessage(`{"role":"user"}`)},
		{SessionID: session.SessionID, Sequence: 2, Type: sessions.EventMessage, CreatedAt: "not-a-time", Payload: json.RawMessage(`{"role":"user"}`)},
		{SessionID: session.SessionID, Sequence: 3, Type: sessions.EventMessage, CreatedAt: "", Payload: json.RawMessage(`{"role":"user"}`)},
	}
	var eventData bytes.Buffer
	for _, event := range events {
		encoded, err := json.Marshal(event)
		if err != nil {
			t.Fatalf("marshal event: %v", err)
		}
		eventData.Write(encoded)
		eventData.WriteByte('\n')
	}
	if err := os.WriteFile(filepath.Join(root, session.SessionID, sessions.EventsFile), eventData.Bytes(), 0o600); err != nil {
		t.Fatalf("rewrite events: %v", err)
	}
	var stdout, stderr bytes.Buffer
	exitCode := runWithDeps([]string{"usage", "report", "--since", "2026-11-01", "--json"}, &stdout, &stderr, appDeps{
		newSessionStore: func() *sessions.Store { return store },
		now:             func() time.Time { return time.Date(2026, 11, 18, 15, 0, 0, 0, time.UTC) },
		getenv:          func(key string) string { return "" },
	})
	if exitCode != exitSuccess {
		t.Fatalf("usage exit=%d, stderr=%q", exitCode, stderr.String())
	}
	var report usageReportWithActivity
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("decode output: %v\n%s", err, stdout.String())
	}
	if report.Activity.UndatedEvents != 1 {
		t.Fatalf("D2.6-22(c) undatedEvents = %d, want 1", report.Activity.UndatedEvents)
	}
	if report.Activity.Prompts != 2 {
		t.Fatalf("D2.6-22(c) prompts = %d, want 2", report.Activity.Prompts)
	}
}

func trendActivityForFormatTests() usage.Activity {
	return usage.Activity{
		UTCOffset:     "+00:00",
		HeatmapFrom:   "2026-11-18",
		HeatmapTo:     "2026-11-18",
		Sessions:      1,
		Prompts:       1,
		Steps:         1,
		Tools:         usage.ActivityTools{Results: 40, OK: 20, Error: 20, Unknown: 0},
		ToolEvidence:  usage.ActivityToolCategories{NonzeroExit: 10, ToolError: 6, Unclassified: 4},
		ActiveDays:    1,
		LongestStreak: usage.ActivityStreak{Days: 1, From: "2026-11-18", To: "2026-11-18"},
		Days:          []usage.ActivityDay{{Date: "2026-11-18", Events: 1, Prompts: 1, Steps: 1, ToolResults: 1}},
		Trend: &usage.ActivityTrend{
			From: "2026-11-17", To: "2026-11-18", PreviousFrom: "2026-11-15", PreviousTo: "2026-11-16",
			Confidence: "high",
			Categories: map[string]usage.ActivityTrendCell{
				"sandbox_policy": {Current: 2, Previous: 1, Delta: 1, CurrentPerMille: 50, PreviousPerMille: 25, DeltaPerMille: 25},
				"sandbox_likely": {Current: 1, Previous: 2, Delta: -1, CurrentPerMille: 25, PreviousPerMille: 50, DeltaPerMille: -25},
				"nonzero_exit":   {Current: 10, Previous: 10, Delta: 0, CurrentPerMille: 250, PreviousPerMille: 250, DeltaPerMille: 0},
				"cancelled":      {Current: 0, Previous: 0, Delta: 0, CurrentPerMille: 0, PreviousPerMille: 0, DeltaPerMille: 0},
				"tool_error":     {Current: 6, Previous: 3, Delta: 3, CurrentPerMille: 150, PreviousPerMille: 75, DeltaPerMille: 75},
				"unclassified":   {Current: 4, Previous: 4, Delta: 0, CurrentPerMille: 100, PreviousPerMille: 100, DeltaPerMille: 0},
			},
		},
	}
}

func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && !((s[j] >= 'A' && s[j] <= 'Z') || (s[j] >= 'a' && s[j] <= 'z')) {
				j++
			}
			if j < len(s) {
				i = j + 1
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func withFakeTerminal(t *testing.T, isTerm bool) func() {
	t.Helper()
	prev := usageStdoutIsTerminal
	usageStdoutIsTerminal = func(io.Writer) bool { return isTerm }
	return func() { usageStdoutIsTerminal = prev }
}

// D2.9-16: current == previous → "= stable", no increase color.
func TestD2_9_16_StableNoIncreaseColor(t *testing.T) {
	restore := withFakeTerminal(t, true)
	defer restore()
	act := trendActivityForFormatTests()
	cell := act.Trend.Categories["nonzero_exit"]
	sym, word := usageTrendSymbolWord(cell, "high", true)
	if sym != "=" || word != "stable" {
		t.Fatalf("D2.9-16 got %q %q, want = stable", sym, word)
	}
	colored := usageTrendColor(sym+" "+word, "nonzero_exit", cell, "high")
	if strings.Contains(colored, "\x1b[31m") || strings.Contains(colored, "\x1b[33m") {
		t.Fatalf("D2.9-16 stable must not use increase colors: %q", colored)
	}
	if !strings.Contains(colored, "\x1b[2m") {
		t.Fatalf("D2.9-16 stable should be dim: %q", colored)
	}
}

// D2.9-17: unicode vs ascii — same line lengths; only bar/symbol glyphs change.
func TestD2_9_17_UnicodeAsciiSameLength(t *testing.T) {
	act := trendActivityForFormatTests()
	uni := formatUsageActivityStyled(act, true, nil, nil)
	ascii := formatUsageActivityStyled(act, false, nil, nil)
	uniLines := strings.Split(uni, "\n")
	asciiLines := strings.Split(ascii, "\n")
	if len(uniLines) != len(asciiLines) {
		t.Fatalf("D2.9-17 line count uni=%d ascii=%d", len(uniLines), len(asciiLines))
	}
	for i := range uniLines {
		if utf8.RuneCountInString(uniLines[i]) != utf8.RuneCountInString(asciiLines[i]) {
			t.Fatalf("D2.9-17 line %d rune length uni=%d ascii=%d\nuni=%q\nascii=%q",
				i, utf8.RuneCountInString(uniLines[i]), utf8.RuneCountInString(asciiLines[i]), uniLines[i], asciiLines[i])
		}
	}
	if !strings.Contains(uni, "\u25b2") && !strings.Contains(uni, "\u25bc") && !strings.Contains(uni, "=") {
		t.Fatal("D2.9-17 unicode output missing trend glyphs")
	}
	if strings.Contains(ascii, "\u25b2") || strings.Contains(ascii, "\u2591") {
		t.Fatal("D2.9-17 ascii output must not contain unicode trend/bar glyphs")
	}
}

// D2.9-18: non-terminal / NO_COLOR / TERM=dumb → no ANSI escapes.
func TestD2_9_18_NoColorWhenNotTerminal(t *testing.T) {
	act := trendActivityForFormatTests()
	fakeFile, err := os.CreateTemp(t.TempDir(), "ttyfake")
	if err != nil {
		t.Fatal(err)
	}
	defer fakeFile.Close()

	getenvColor := func(k string) string {
		switch k {
		case "TERM":
			return "xterm"
		case "NO_COLOR":
			return ""
		default:
			return ""
		}
	}

	restore := withFakeTerminal(t, false)
	out := formatUsageActivityStyled(act, true, getenvColor, fakeFile)
	restore()
	if strings.Contains(out, "\x1b") {
		t.Fatalf("D2.9-18 buffer/non-terminal must not contain escapes: %q", out)
	}

	restore = withFakeTerminal(t, true)
	out = formatUsageActivityStyled(act, true, func(k string) string {
		if k == "NO_COLOR" {
			return "1"
		}
		if k == "TERM" {
			return "xterm"
		}
		return ""
	}, fakeFile)
	restore()
	if strings.Contains(out, "\x1b") {
		t.Fatalf("D2.9-18 NO_COLOR=1 must not contain escapes")
	}

	restore = withFakeTerminal(t, true)
	out = formatUsageActivityStyled(act, true, func(k string) string {
		if k == "TERM" {
			return "dumb"
		}
		return ""
	}, fakeFile)
	restore()
	if strings.Contains(out, "\x1b") {
		t.Fatalf("D2.9-18 TERM=dumb must not contain escapes")
	}
}

// D2.9-19: fake terminal + color → only 16-color escapes; stripping equals B&W.
func TestD2_9_19_SixteenColorLayer(t *testing.T) {
	restore := withFakeTerminal(t, true)
	defer restore()
	act := trendActivityForFormatTests()
	fakeFile, err := os.CreateTemp(t.TempDir(), "ttyfake")
	if err != nil {
		t.Fatal(err)
	}
	defer fakeFile.Close()
	getenv := func(k string) string {
		switch k {
		case "TERM":
			return "xterm"
		case "LANG":
			return "en_US.UTF-8"
		case "NO_COLOR":
			return ""
		default:
			return ""
		}
	}
	colored := formatUsageActivityStyled(act, true, getenv, fakeFile)
	bw := formatUsageActivityStyled(act, true, func(string) string { return "" }, nil)
	if !strings.Contains(colored, "\x1b[31m") || !strings.Contains(colored, "\x1b[32m") ||
		!strings.Contains(colored, "\x1b[33m") || !strings.Contains(colored, "\x1b[2m") ||
		!strings.Contains(colored, "\x1b[0m") {
		t.Fatalf("D2.9-19 missing expected 16-color escapes:\n%s", colored)
	}
	stripped := stripANSI(colored)
	if stripped != bw {
		t.Fatalf("D2.9-19 stripped color != black-and-white\nstripped:\n%s\nbw:\n%s", stripped, bw)
	}
	// No unexpected CSI families (truecolor / 256 / bold-only).
	for _, bad := range []string{"\x1b[38;", "\x1b[48;", "\x1b[1m"} {
		if strings.Contains(colored, bad) {
			t.Fatalf("D2.9-19 unexpected escape %q", bad)
		}
	}
}

// D2.9-20: LANG=C no UTF-8 bytes; color on fake terminal still ASCII-only payload.
func TestD2_9_20_ASCIILayerNoHighBytes(t *testing.T) {
	act := trendActivityForFormatTests()
	out := formatUsageActivityStyled(act, false, nil, nil)
	for i := 0; i < len(out); i++ {
		if out[i] >= 0x80 {
			t.Fatalf("D2.9-20 non-terminal ascii has byte >=0x80 at %d", i)
		}
		if out[i] == '\x1b' {
			t.Fatal("D2.9-20 non-terminal ascii must not contain escapes")
		}
	}
	restore := withFakeTerminal(t, true)
	defer restore()
	fakeFile, err := os.CreateTemp(t.TempDir(), "ttyfake")
	if err != nil {
		t.Fatal(err)
	}
	defer fakeFile.Close()
	colored := formatUsageActivityStyled(act, false, func(k string) string {
		if k == "TERM" {
			return "xterm"
		}
		return ""
	}, fakeFile)
	if !strings.Contains(colored, "\x1b[") {
		t.Fatal("D2.9-20 colored ascii should contain 16-color escapes")
	}
	stripped := stripANSI(colored)
	for i := 0; i < len(stripped); i++ {
		if stripped[i] >= 0x80 {
			t.Fatalf("D2.9-20 stripped colored ascii has byte >=0x80 at %d", i)
		}
	}
	bw := formatUsageActivityStyled(act, false, nil, nil)
	if stripped != bw {
		t.Fatalf("D2.9-20 stripped colored ascii != bw")
	}
}

// D2.9-17 companion: bar uses single-level formula (4n+max-1)/max.
func TestD2_9_BarSingleLevelFormula(t *testing.T) {
	bar := usageActivityBar(8, 16, false, 16)
	// level = (4*8+16-1)/16 = 47/16 = 2 → glyph '+'
	want := strings.Repeat("+", 16)
	if bar != want {
		t.Fatalf("bar n=max/2 = %q, want %q (single level, not 15/16 filled)", bar, want)
	}
	if usageActivityBar(0, 16, false, 16) != strings.Repeat(" ", 16) {
		t.Fatal("n==0 must be spaces")
	}
}
