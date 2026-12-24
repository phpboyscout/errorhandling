package errorhandling_test

import (
	stderrors "errors"
	"fmt"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/phpboyscout/go/errors"

	"gitlab.com/phpboyscout/go/errorhandling"
)

func TestASuccessfulOutcomeJoinedToAFailure(t *testing.T) {
	t.Parallel()

	const failed = 3

	done := errorhandling.WithOutcome(errors.NewSentinel("test.done", "done"),
		errorhandling.Outcome{Level: slog.LevelInfo, Message: "all done"})
	stopped := errorhandling.WithOutcome(errors.NewSentinel("test.stopped", "stopped"),
		errorhandling.Outcome{Code: 9, Level: slog.LevelInfo, Message: "stopped early"})
	plain := errors.New("disk full")
	coded := errorhandling.WithExitCode(plain, failed)

	for name, tc := range map[string]struct {
		err     error
		code    int
		level   slog.Level
		message string
	}{
		"failure first":           {errors.Join(coded, done), failed, slog.LevelError, "disk full\ndone"},
		"failure last":            {errors.Join(done, coded), failed, slog.LevelError, "done\ndisk full"},
		"no code attached":        {errors.Join(done, plain), 1, slog.LevelError, "done\ndisk full"},
		"two verbs":               {fmt.Errorf("%w: %w", done, coded), failed, slog.LevelError, "done: disk full"},
		"below a wrap":            {errors.WithHint(errors.Join(done, coded), "h"), failed, slog.LevelError, "done\ndisk full"},
		"in a nested join":        {errors.Join(done, errors.Join(stopped, coded)), failed, slog.LevelError, "done\nstopped\ndisk full"},
		"below a member's wrap":   {errors.Join(errors.WithHint(errors.Join(done, plain), "h"), stopped), 1, slog.LevelError, "done\ndisk full\nstopped"},
		"two outcomes":            {errors.Join(done, stopped), 0, slog.LevelInfo, "all done"},
		"two outcomes, reversed":  {errors.Join(stopped, done), 9, slog.LevelInfo, "stopped early"},
		"alone in a join":         {stderrors.Join(done, nil), 0, slog.LevelInfo, "all done"},
		"an outcome on the join":  {errorhandling.WithOutcome(errors.Join(done, coded), errorhandling.Outcome{Level: slog.LevelInfo, Message: "fine"}), 0, slog.LevelInfo, "fine"},
		"a join below an outcome": {errors.Join(errorhandling.WithOutcome(errors.Join(plain, plain), errorhandling.Outcome{Level: slog.LevelInfo, Message: "fine"}), done), 0, slog.LevelInfo, "fine"},
		"a failing outcome":       {fmt.Errorf("%w: %w", stopped, plain), 9, slog.LevelInfo, "stopped early"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			buf := errorhandling.NewCaptureLogger()
			h := errorhandling.New(buf.Logger(), nil)

			assert.Equal(t, tc.code, h.Fatal(t.Context(), tc.err))

			entries := buf.Entries()
			require.Len(t, entries, 1)
			assert.Equal(t, tc.level, entries[0].Level)
			assert.Equal(t, tc.message, entries[0].Message)
		})
	}
}
