package cli

import (
	"errors"
	"fmt"
	"testing"

	"github.com/nex-ovia/nx-station/internal/config"
)

func TestCode(t *testing.T) {
	plain := errors.New("boom")
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"nil", nil, ExitOK},
		{"plain error", plain, ExitError},
		{"CodeError", CodeError{Code: ExitDeps, Err: plain}, ExitDeps},
		{"wrapped CodeError", fmt.Errorf("ctx: %w", CodeError{Code: ExitPlatform, Err: plain}), ExitPlatform},
		{"wrapped ErrNewerSchema", fmt.Errorf("load: %w", config.ErrNewerSchema), ExitDeps},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Code(tt.err); got != tt.want {
				t.Fatalf("Code(%v) = %d, want %d", tt.err, got, tt.want)
			}
		})
	}
}
