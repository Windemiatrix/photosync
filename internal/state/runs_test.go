package state

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Windemiatrix/photosync/internal/domain"
)

func runs(t *testing.T, d *DB) []Run {
	t.Helper()
	rs, err := d.Runs(t.Context())
	if err != nil {
		t.Fatalf("Runs() error: %v", err)
	}
	return rs
}

func run(id, command string, started time.Time) Run {
	return Run{ID: id, Command: command, StartedAt: started}
}

func startRun(t *testing.T, d *DB, r Run) {
	t.Helper()
	if err := d.StartRun(t.Context(), r); err != nil {
		t.Fatalf("StartRun() error: %v", err)
	}
}

func finishRun(t *testing.T, d *DB, r Run) {
	t.Helper()
	if err := d.FinishRun(t.Context(), r); err != nil {
		t.Fatalf("FinishRun() error: %v", err)
	}
}

func TestRuns(t *testing.T) {
	t.Parallel()
	const marker = "not-a-secret-5e1c"
	zone := time.FixedZone("plus3", 3*60*60)
	hashA, hashB := strings.Repeat("a", 64), strings.Repeat("b", 64)
	year10000 := time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	newA := func() Run {
		a := run("2026-11-13T100005Z", "plan", time.Date(2026, 11, 13, 13, 0, 5, 123456789, zone))
		a.ConfigHash = hashA
		return a
	}
	newB := func() Run {
		b := run("2026-11-13T100006Z", "sync", time.Date(2026, 11, 13, 10, 0, 6, 0, time.UTC))
		b.ConfigHash = hashB
		return b
	}
	finishedB := func() Run {
		b := newB()
		b.FinishedAt = time.Date(2026, 11, 13, 14, 0, 7, 5, zone)
		b.ExitCode, b.PlanDigest, b.SummaryJSON = 2, "digest-b", `{"ops":7}`
		return b
	}
	done := func(r Run) Run {
		r.FinishedAt = time.Date(2026, 11, 13, 13, 0, 9, 987654321, zone)
		r.ExitCode = 3
		r.PlanDigest = "digest-0001"
		r.SummaryJSON = `{"ops":0}`
		return r
	}
	utc := func(r Run) Run {
		r.StartedAt, r.FinishedAt = r.StartedAt.UTC(), r.FinishedAt.UTC()
		return r
	}
	noMarker := func(t *testing.T, err error) {
		t.Helper()
		if strings.Contains(err.Error(), marker) {
			t.Errorf("error %q holds a value of a run", err)
		}
	}

	t.Run("round trip", func(t *testing.T) {
		t.Parallel()
		d := openState(t, t.TempDir())
		a, b := newA(), finishedB()
		startRun(t, d, a)
		startRun(t, d, b)
		check(t, "Runs()", runs(t, d), []Run{utc(a), utc(b)})

		fin := done(a)
		fin.Command, fin.ConfigHash, fin.StartedAt = "sync", hashB, a.StartedAt.Add(time.Hour)
		finishRun(t, d, fin)
		aDone := utc(done(a))
		check(t, "Runs() after FinishRun", runs(t, d), []Run{aDone, utc(b)})

		again := done(a)
		again.ExitCode, again.PlanDigest, again.SummaryJSON = 0, "digest-0002", ""
		finishRun(t, d, again)
		aDone = utc(again)
		check(t, "Runs() after a second FinishRun", runs(t, d), []Run{aDone, utc(b)})
	})

	t.Run("taken ID", func(t *testing.T) {
		t.Parallel()
		d := openState(t, t.TempDir())
		a := newA()
		startRun(t, d, a)
		dup := Run{ID: a.ID, Command: "sync", ConfigHash: marker}
		err := d.StartRun(t.Context(), dup)
		if !errors.Is(err, domain.ErrExists) {
			t.Fatalf("StartRun() error = %v, want %v", err, domain.ErrExists)
		}
		noMarker(t, err)
		check(t, "Runs()", runs(t, d), []Run{utc(a)})
	})

	t.Run("unknown ID", func(t *testing.T) {
		t.Parallel()
		d := openState(t, t.TempDir())
		a := newA()
		startRun(t, d, a)
		finishRun(t, d, done(a))
		unknown := Run{ID: "2026-11-13T100006Z", FinishedAt: a.StartedAt, PlanDigest: marker, SummaryJSON: marker}
		err := d.FinishRun(t.Context(), unknown)
		if !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("FinishRun() error = %v, want %v", err, domain.ErrNotFound)
		}
		noMarker(t, err)
		check(t, "Runs()", runs(t, d), []Run{utc(done(a))})
	})

	t.Run("order", func(t *testing.T) {
		t.Parallel()
		d := openState(t, t.TempDir())
		r1 := run("2026-11-13T100005Z-2", "plan", time.Date(2026, 11, 13, 10, 0, 5, 0, time.UTC))
		r2 := run("2026-11-13T100005Z-10", "plan", time.Date(2026, 11, 13, 10, 0, 5, 500000000, time.UTC))
		startRun(t, d, r1)
		startRun(t, d, r2)
		check(t, "Runs()", runs(t, d), []Run{r1, r2})
	})

	t.Run("a time outside the years", func(t *testing.T) {
		t.Parallel()
		d := openState(t, t.TempDir())
		a := newA()
		startRun(t, d, a)
		finishRun(t, d, done(a))
		c := run("2026-11-13T100007Z", marker, year10000)
		dd := run("2026-11-13T100008Z", "plan", time.Time{})
		dd.FinishedAt = year10000
		bad := done(a)
		bad.FinishedAt, bad.SummaryJSON = year10000, marker
		for name, err := range map[string]error{
			"StartedAt":  d.StartRun(t.Context(), c),
			"FinishedAt": d.StartRun(t.Context(), dd),
			"FinishRun":  d.FinishRun(t.Context(), bad),
		} {
			if !errors.Is(err, errTime) {
				t.Errorf("%s: error = %v, want %v", name, err, errTime)
				continue
			}
			noMarker(t, err)
		}
		check(t, "Runs()", runs(t, d), []Run{utc(done(a))})
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()
		d := openState(t, t.TempDir())
		check(t, "Runs()", runs(t, d), []Run(nil))
	})

	t.Run("zero times", func(t *testing.T) {
		t.Parallel()
		d := openState(t, t.TempDir())
		r := run("2026-11-13T100005Z", "plan", time.Time{})
		startRun(t, d, r)
		check(t, "Runs()", runs(t, d), []Run{r})
	})
}
