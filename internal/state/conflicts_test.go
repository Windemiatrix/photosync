package state

import (
	"strings"
	"testing"

	"github.com/Windemiatrix/photosync/internal/domain"
)

func conflictsErr(t *testing.T, d *DB, cs []domain.Conflict) error {
	t.Helper()
	return d.Update(t.Context(), func(tx *Tx) error {
		return tx.PutConflicts(t.Context(), cs)
	})
}

func conflicts(t *testing.T, d *DB, cs []domain.Conflict) {
	t.Helper()
	if err := conflictsErr(t, d, cs); err != nil {
		t.Fatalf("Update() error: %v", err)
	}
}

func conflict(id domain.AssetID, remote string, status domain.ConflictStatus, choice domain.ConflictPolicy) domain.Conflict {
	return domain.Conflict{AssetID: id, Remote: remote, Status: status, Resolution: choice}
}

func TestPutConflicts(t *testing.T) {
	t.Parallel()
	const marker = "not-a-secret-5e1c"
	opened, skipped, resolved := domain.ConflictStatusOpen, domain.ConflictStatusSkipped, domain.ConflictStatusResolved
	for _, tc := range []struct {
		name    string
		before  []domain.Conflict
		call    []domain.Conflict
		want    []domain.Conflict
		wantErr bool
	}{
		{
			name: "add",
			call: []domain.Conflict{conflict(2, "other", opened, ""), conflict(1, "disk", skipped, "")},
			want: []domain.Conflict{conflict(1, "disk", skipped, ""), conflict(2, "other", opened, "")},
		},
		{
			name:   "replace",
			before: []domain.Conflict{conflict(1, "disk", opened, "")},
			call:   []domain.Conflict{conflict(1, "disk", opened, domain.ConflictRemoteWins)},
			want:   []domain.Conflict{conflict(1, "disk", opened, domain.ConflictRemoteWins)},
		},
		{
			name:   "resolved leaves",
			before: []domain.Conflict{conflict(1, "disk", opened, ""), conflict(1, "other", skipped, "")},
			call:   []domain.Conflict{conflict(1, "disk", resolved, domain.ConflictICloudWins)},
			want:   []domain.Conflict{conflict(1, "other", skipped, "")},
		},
		{
			name:   "resolved then open",
			before: []domain.Conflict{conflict(1, "disk", opened, "")},
			call:   []domain.Conflict{conflict(1, "disk", resolved, domain.ConflictICloudWins), conflict(2, "other", opened, "")},
			want:   []domain.Conflict{conflict(2, "other", opened, "")},
		},
		{
			name:   "resolved of none",
			before: []domain.Conflict{conflict(1, "disk", opened, "")},
			call:   []domain.Conflict{conflict(2, "disk", resolved, "")},
			want:   []domain.Conflict{conflict(1, "disk", opened, "")},
		},
		{
			name: "later wins",
			call: []domain.Conflict{conflict(1, "disk", opened, ""), conflict(1, "disk", skipped, "")},
			want: []domain.Conflict{conflict(1, "disk", skipped, "")},
		},
		{
			name: "order",
			call: []domain.Conflict{conflict(2, "disk", opened, ""), conflict(1, "other", opened, ""), conflict(1, "disk", opened, "")},
			want: []domain.Conflict{conflict(1, "disk", opened, ""), conflict(1, "other", opened, ""), conflict(2, "disk", opened, "")},
		},
		{
			name:    "a missing asset",
			before:  []domain.Conflict{conflict(1, "disk", opened, "")},
			call:    []domain.Conflict{conflict(99, marker, opened, marker)},
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := openState(t, t.TempDir())
			add(t, d, asset(1, "guid-a-0001", "asset-0001"), asset(2, "guid-a-0002", "asset-0002"))
			conflicts(t, d, tc.before)

			err := conflictsErr(t, d, tc.call)
			want := tc.want
			switch {
			case tc.wantErr && err == nil:
				t.Error("PutConflicts() error = nil, want an error")
			case tc.wantErr:
				if strings.Contains(err.Error(), marker) {
					t.Errorf("PutConflicts() error = %v, want no value of a row in it", err)
				}
				want = tc.before
			case err != nil:
				t.Errorf("PutConflicts() error: %v", err)
			}
			check(t, "Load().Conflicts", load(t, d).Conflicts, want)
		})
	}
}
