package ui

import (
	"strings"
	"time"
)

const clearLine = "\r\x1b[K"

type progress struct {
	stage              string
	active             bool
	allItems, allBytes int64
	items, bytes       int64
	start, drawn       time.Time
	printedPct         int64
}

func (p progress) measure() (done, total int64) {
	if p.allBytes > 0 {
		return p.bytes, p.allBytes
	}
	return p.items, p.allItems
}

func (p progress) percent() int64 {
	done, total := p.measure()
	if total <= 0 {
		return -1
	}
	return min(100, done*100/total)
}

// ProgressStart replaces the stage that is shown, if any. stage is shown as
// is, as msg of Print. The totals are known before the stage starts: with both
// 0 there is no percent, and without Live only the first line and the summary
// are shown.
func (u *UI) ProgressStart(stage string, totalItems, totalBytes int64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.p = progress{stage: stage, active: true, allItems: totalItems, allBytes: totalBytes, start: u.o.Clock.Now()}
	u.draw(u.p.start)
}

// ProgressAdd before ProgressStart or after ProgressDone does nothing.
func (u *UI) ProgressAdd(items, bytes int64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if !u.p.active {
		return
	}
	u.p.items += items
	u.p.bytes += bytes
	now := u.o.Clock.Now()
	since := now.Sub(u.p.drawn)
	if (u.o.Live && since >= 500*time.Millisecond) ||
		(!u.o.Live && since >= 30*time.Second && u.p.percent()/5 > u.p.printedPct/5) {
		u.draw(now)
	}
}

// ProgressDone shows the summary of the stage once; before ProgressStart or
// after ProgressDone it does nothing.
func (u *UI) ProgressDone() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if !u.p.active {
		return
	}
	u.p.active = false
	c, now := u.o.Cat, u.o.Clock.Now()
	s := u.p.stage + ": " + c.N("ui.progress.done_items", u.p.items, c.Num(u.p.items))
	if u.p.allBytes > 0 {
		s += ", " + c.Size(u.p.bytes)
	}
	s += ", " + c.Duration(now.Sub(u.p.start))
	switch {
	case u.prompt != "":
		u.write("\n" + s + "\n" + u.prompt)
	case u.o.Live:
		u.write(clearLine + "✓ " + s + "\n")
	default:
		u.write(stamp(now) + s + "\n")
	}
}

func (u *UI) draw(now time.Time) {
	if u.prompt != "" {
		return
	}
	parts := u.parts(now)
	if u.o.Live {
		u.write(clearLine + u.fit(parts))
	} else {
		u.write(stamp(now) + u.join(parts) + "\n")
	}
	u.p.drawn, u.p.printedPct = now, u.p.percent()
}

// stamp leaves out Local: forbidigo bans time.Local, and the clock of cmd
// gives the local time.
func stamp(now time.Time) string {
	return now.Format("2006-01-02 15:04:05") + " "
}

// parts come by value to the user, so that a narrow terminal drops the least
// useful ones from the end.
func (u *UI) parts(now time.Time) []string {
	c, p := u.o.Cat, u.p
	var parts []string
	if pct := p.percent(); pct >= 0 {
		parts = append(parts, c.T("ui.progress.percent", c.Num(pct)))
	}
	done, total := p.measure()
	elapsed := now.Sub(p.start)
	estimate := elapsed >= time.Minute && done > 0
	// float64: bytes times nanoseconds overflows int64. A rest past the range
	// of Duration, a tiny share done, is no estimate yet.
	if f := float64(elapsed) * float64(total-done) / float64(done); estimate && done < total && f < 1<<63 {
		rest := time.Duration(f)
		if rest >= time.Minute {
			// Seconds of an estimate that changes on every redraw are false
			// precision.
			rest = rest.Round(time.Minute)
		}
		parts = append(parts, c.T("ui.progress.eta", c.Duration(rest)))
	}
	parts = append(parts, c.N("ui.progress.items", p.allItems, c.Num(p.items), c.Num(p.allItems)))
	if p.allBytes > 0 {
		parts = append(parts, c.T("ui.progress.bytes", c.Size(p.bytes), c.Size(p.allBytes)))
		if estimate {
			parts = append(parts, c.T("ui.progress.speed", c.Size(int64(float64(p.bytes)/elapsed.Seconds()))))
		}
	}
	return parts
}

func (u *UI) join(parts []string) string {
	return u.p.stage + ": " + strings.Join(parts, " · ")
}

// fit keeps the line one rune short of Width: a line as wide as the terminal
// wraps, and the carriage return then erases only its last row.
func (u *UI) fit(parts []string) string {
	width := u.o.Width
	if width <= 0 {
		width = 80
	}
	text := u.join(parts)
	for len(parts) > 1 && len([]rune(text)) >= width {
		parts = parts[:len(parts)-1]
		text = u.join(parts)
	}
	r := []rune(text)
	return string(r[:min(len(r), width-1)])
}
