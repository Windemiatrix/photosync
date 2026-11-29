package config_test

import (
	"slices"
	"testing"

	"github.com/Windemiatrix/photosync/internal/config"
)

func TestCodes(t *testing.T) {
	t.Parallel()
	codes := config.Codes()
	if len(codes) != 56 {
		t.Errorf("len(Codes()) = %d, want 56", len(codes))
	}
	if !slices.IsSorted(codes) {
		t.Errorf("Codes() = %v, want it sorted", codes)
	}
	for i := 1; i < len(codes); i++ {
		if codes[i] == codes[i-1] {
			t.Errorf("Codes() repeats %q", codes[i])
		}
	}
}
