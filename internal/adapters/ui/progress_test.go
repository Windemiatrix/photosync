package ui

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

var stages = map[string]string{"ru": "[2/6] Выгрузка в «yandex»", "en": "[2/6] Upload to “yandex”"}

const (
	totalItems = 3000
	totalBytes = 120_000_000_000
	doneItems  = 1140
	doneBytes  = 45_600_000_000
)

var (
	startRU = spaced("[2/6] Выгрузка в «yandex»: 0_% · 0 из 3_000_шт · 0_Б из 120,0_ГБ")
	fullRU  = spaced("[2/6] Выгрузка в «yandex»: 38_% · осталось ~1_ч_5_мин · 1_140 из 3_000_шт · 45,6_ГБ из 120,0_ГБ · 19,0_МБ/с")
	fullEN  = spaced("[2/6] Upload to “yandex”: 38% · ~1_h_5_min left · 1,140 of 3,000_items · 45.6_GB of 120.0_GB · 19.0_MB/s")
)

func lastDraw(out string) string {
	i := strings.LastIndex(out, erase)
	if i < 0 {
		return "no line in " + out
	}
	return out[i+len(erase):]
}

func checkControls(t *testing.T, out string) {
	t.Helper()
	if !utf8.ValidString(out) {
		t.Errorf("output %q is not UTF-8", out)
	}
	if n, k := strings.Count(out, ansiESC), strings.Count(out, ansiESC+"[K"); n != k {
		t.Errorf("output %q has %d ESC, %d of them in ESC [K", out, n, k)
	}
}

func uploadAt40(lang string, width int, live bool) (*UI, *bytes.Buffer, func(time.Duration)) {
	var out bytes.Buffer
	o, f := options(lang, strings.NewReader(""), &out)
	o.Width, o.Live = width, live
	u := New(o)
	u.ProgressStart(stages[lang], totalItems, totalBytes)
	f.Advance(40 * time.Minute)
	u.ProgressAdd(doneItems, doneBytes)
	return u, &out, f.Advance
}

func TestProgressLive(t *testing.T) {
	t.Parallel()
	t.Run("start and line", func(t *testing.T) {
		t.Parallel()
		_, out, _ := uploadAt40("ru", 200, true)
		if want := erase + startRU + erase + fullRU; out.String() != want {
			t.Errorf("output %q, want %q", out.String(), want)
		}
	})
	t.Run("width", func(t *testing.T) {
		t.Parallel()
		noSpeedRU, _ := strings.CutSuffix(fullRU, spaced(" · 19,0_МБ/с"))
		w80RU := spaced("[2/6] Выгрузка в «yandex»: 38_% · осталось ~1_ч_5_мин · 1_140 из 3_000_шт")
		tests := []struct {
			lang  string
			width int
			want  string
		}{
			{"ru", 200, fullRU},
			{"en", 200, fullEN},
			{"ru", utf8.RuneCountInString(fullRU) + 1, fullRU},
			{"ru", utf8.RuneCountInString(fullRU), noSpeedRU},
			{"ru", 80, w80RU},
			{"en", 80, spaced("[2/6] Upload to “yandex”: 38% · ~1_h_5_min left · 1,140 of 3,000_items")},
			{"ru", 0, w80RU},
			{"ru", -5, w80RU},
			{"ru", 40, spaced("[2/6] Выгрузка в «yandex»: 38_%")},
			{"ru", 20, "[2/6] Выгрузка в «y"},
			{"ru", 1, ""},
		}
		for _, tt := range tests {
			_, out, _ := uploadAt40(tt.lang, tt.width, true)
			if got := lastDraw(out.String()); got != tt.want {
				t.Errorf("%s Width %d: line %q, want %q", tt.lang, tt.width, got, tt.want)
			}
			checkControls(t, out.String())
		}
	})
	t.Run("every 500 ms", func(t *testing.T) {
		t.Parallel()
		var out bytes.Buffer
		o, f := options("ru", strings.NewReader(""), &out)
		u := New(o)
		u.ProgressStart("s", 10, 0)
		f.Advance(499 * time.Millisecond)
		u.ProgressAdd(1, 0)
		if n := strings.Count(out.String(), erase); n != 1 {
			t.Errorf("%d lines after 499 ms, want 1: %q", n, out.String())
		}
		f.Advance(time.Millisecond)
		u.ProgressAdd(1, 0)
		if n := strings.Count(out.String(), erase); n != 2 {
			t.Errorf("%d lines after 500 ms, want 2: %q", n, out.String())
		}
		if got, want := lastDraw(out.String()), spaced("s: 20_% · 2 из 10_шт"); got != want {
			t.Errorf("line %q, want %q", got, want)
		}
	})
	t.Run("done", func(t *testing.T) {
		t.Parallel()
		summaries := map[string]string{
			"ru": "[2/6] Выгрузка в «yandex»: 3_000_шт, 120,0_ГБ, 1_ч_45_мин",
			"en": "[2/6] Upload to “yandex”: 3,000_items, 120.0_GB, 1_h_45_min",
		}
		for lang, summary := range summaries {
			u, out, advance := uploadAt40(lang, 200, true)
			advance(65 * time.Minute)
			u.ProgressAdd(totalItems-doneItems, totalBytes-doneBytes)
			u.ProgressDone()
			if want := erase + "✓ " + spaced(summary) + "\n"; !strings.HasSuffix(out.String(), want) {
				t.Errorf("%s: output %q, want it to end with %q", lang, out.String(), want)
			}
			checkControls(t, out.String())
		}
	})
	t.Run("forms", func(t *testing.T) {
		t.Parallel()
		var out bytes.Buffer
		o, f := options("en", strings.NewReader(""), &out)
		u := New(o)
		u.ProgressStart("s", 3000, 0)
		f.Advance(time.Second)
		u.ProgressAdd(1, 0)
		if got, want := lastDraw(out.String()), spaced("s: 0% · 1 of 3,000_items"); got != want {
			t.Errorf("line %q, want %q", got, want)
		}
		u.ProgressDone()
		if want := erase + "✓ " + spaced("s: 1_item, 1_s") + "\n"; !strings.HasSuffix(out.String(), want) {
			t.Errorf("output %q, want it to end with %q", out.String(), want)
		}
	})
}

func checkPlain(t *testing.T, out, want string) {
	t.Helper()
	if want = spaced(want); out != want {
		t.Errorf("output %q, want %q", out, want)
	}
	if strings.Contains(out, ansiESC) || strings.Contains(out, "\r") {
		t.Errorf("output %q has ESC or CR without Live", out)
	}
}

func TestProgressPlain(t *testing.T) {
	t.Parallel()
	t.Run("ru", func(t *testing.T) {
		t.Parallel()
		u, out, advance := uploadAt40("ru", 20, false)
		advance(65*time.Minute + 16*time.Second)
		u.ProgressAdd(totalItems-doneItems, totalBytes-doneBytes)
		u.ProgressDone()
		checkPlain(t, out.String(), "2026-10-18 12:00:00 [2/6] Выгрузка в «yandex»: 0_% · 0 из 3_000_шт · 0_Б из 120,0_ГБ\n"+
			"2026-10-18 12:40:00 [2/6] Выгрузка в «yandex»: 38_% · осталось ~1_ч_5_мин · 1_140 из 3_000_шт · 45,6_ГБ из 120,0_ГБ · 19,0_МБ/с\n"+
			"2026-10-18 13:45:16 [2/6] Выгрузка в «yandex»: 100_% · 3_000 из 3_000_шт · 120,0_ГБ из 120,0_ГБ · 19,0_МБ/с\n"+
			"2026-10-18 13:45:16 [2/6] Выгрузка в «yandex»: 3_000_шт, 120,0_ГБ, 1_ч_45_мин\n")
	})
	t.Run("en", func(t *testing.T) {
		t.Parallel()
		_, out, _ := uploadAt40("en", 20, false)
		checkPlain(t, out.String(), "2026-10-18 12:00:00 [2/6] Upload to “yandex”: 0% · 0 of 3,000_items · 0_B of 120.0_GB\n"+
			"2026-10-18 12:40:00 [2/6] Upload to “yandex”: 38% · ~1_h_5_min left · 1,140 of 3,000_items · 45.6_GB of 120.0_GB · 19.0_MB/s\n")
	})

	const (
		start = "2026-10-18 12:00:00 s: 0_% · 0 из 100_шт\n"
		at31  = "2026-10-18 12:00:31 s: 5_% · 5 из 100_шт\n"
	)
	plain := func() (*UI, *bytes.Buffer, func(time.Duration)) {
		var out bytes.Buffer
		o, f := options("ru", strings.NewReader(""), &out)
		o.Live, o.Width = false, 80
		u := New(o)
		u.ProgressStart("s", 100, 0)
		return u, &out, f.Advance
	}
	t.Run("5 % before 30 s", func(t *testing.T) {
		t.Parallel()
		u, out, advance := plain()
		advance(10 * time.Second)
		u.ProgressAdd(5, 0)
		checkPlain(t, out.String(), start)
		advance(21 * time.Second)
		u.ProgressAdd(0, 0)
		checkPlain(t, out.String(), start+at31)
	})
	t.Run("30 s without 5 %", func(t *testing.T) {
		t.Parallel()
		u, out, advance := plain()
		advance(31 * time.Second)
		u.ProgressAdd(4, 0)
		checkPlain(t, out.String(), start)
	})
	t.Run("5 % at 30 s", func(t *testing.T) {
		t.Parallel()
		u, out, advance := plain()
		advance(29 * time.Second)
		u.ProgressAdd(5, 0)
		checkPlain(t, out.String(), start)
		advance(time.Second)
		u.ProgressAdd(0, 0)
		checkPlain(t, out.String(), start+"2026-10-18 12:00:30 s: 5_% · 5 из 100_шт\n")
	})
	t.Run("30 s and 5 %", func(t *testing.T) {
		t.Parallel()
		u, out, advance := plain()
		advance(31 * time.Second)
		u.ProgressAdd(5, 0)
		checkPlain(t, out.String(), start+at31)
	})
}

func TestProgressEdges(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name               string
		items, bytes       int64
		after              time.Duration
		addItems, addBytes int64
		want               string
	}{
		{"no bytes", 3, 0, 80 * time.Second, 2, 0, "s: 66_% · осталось ~40_с · 2 из 3_шт"},
		{"no totals", 0, 0, 80 * time.Second, 3, 0, "s: 3 из 0_шт"},
		{"over the totals", 10, 1000, time.Minute, 12, 1530, "s: 100_% · 12 из 10_шт · 1,5_КБ из 1,0_КБ · 25_Б/с"},
		{"first 59 s", 10, 1000, 59 * time.Second, 5, 500, "s: 50_% · 5 из 10_шт · 500_Б из 1,0_КБ"},
		{"rest in minutes", 10, 2000, 3382 * time.Second, 5, 1000, "s: 50_% · осталось ~56_мин · 5 из 10_шт · 1,0_КБ из 2,0_КБ · 0_Б/с"},
		{"percent rounded down", 1000, 0, time.Second, 999, 0, "s: 99_% · 999 из 1_000_шт"},
		{"nothing done after 61 s", 10, 1000, 61 * time.Second, 0, 0, "s: 0_% · 0 из 10_шт · 0_Б из 1,0_КБ"},
		{"rest out of range", 10, 120_000_000_000, 61 * time.Second, 0, 1, "s: 0_% · 0 из 10_шт · 1_Б из 120,0_ГБ · 0_Б/с"},
	}
	for _, tt := range tests {
		var out bytes.Buffer
		o, f := options("ru", strings.NewReader(""), &out)
		u := New(o)
		u.ProgressStart("s", tt.items, tt.bytes)
		f.Advance(tt.after)
		u.ProgressAdd(tt.addItems, tt.addBytes)
		if got, want := lastDraw(out.String()), spaced(tt.want); got != want {
			t.Errorf("%s: line %q, want %q", tt.name, got, want)
		}
	}

	var sum bytes.Buffer
	so, sf := options("ru", strings.NewReader(""), &sum)
	su := New(so)
	su.ProgressStart("s", 3, 0)
	sf.Advance(time.Minute)
	su.ProgressAdd(3, 0)
	su.ProgressDone()
	if want := erase + "✓ " + spaced("s: 3_шт, 1_мин") + "\n"; !strings.HasSuffix(sum.String(), want) {
		t.Errorf("output %q, want the summary without bytes %q", sum.String(), want)
	}

	var out bytes.Buffer
	o, f := options("ru", strings.NewReader(""), &out)
	u := New(o)
	u.ProgressAdd(1, 1)
	u.ProgressDone()
	if out.Len() != 0 {
		t.Errorf("output %q before ProgressStart, want none", out.String())
	}

	u.ProgressStart("a", 1, 0)
	u.ProgressStart("b", 1, 0)
	if want := erase + spaced("a: 0_% · 0 из 1_шт") + erase + spaced("b: 0_% · 0 из 1_шт"); out.String() != want {
		t.Errorf("output %q after a second ProgressStart, want %q", out.String(), want)
	}

	u.ProgressDone()
	before := out.String()
	f.Advance(time.Second)
	u.ProgressAdd(1, 0)
	u.ProgressDone()
	if out.String() != before {
		t.Errorf("output %q after ProgressDone, want %q", out.String(), before)
	}
}

func TestConcurrent(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	o, f := options("ru", strings.NewReader(""), &out)
	o.Width = 80
	u := New(o)
	u.ProgressStart("s", 800, 800_000)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 50 {
				f.Advance(100 * time.Millisecond)
				u.ProgressAdd(1, 1000)
				u.Print("m")
			}
		})
	}
	wg.Wait()
	u.ProgressDone()
	if !utf8.ValidString(out.String()) {
		t.Errorf("output %q is not UTF-8", out.String())
	}
	if n := strings.Count(out.String(), "m\n"); n != 400 {
		t.Errorf("%d messages in the output, want 400", n)
	}
}
