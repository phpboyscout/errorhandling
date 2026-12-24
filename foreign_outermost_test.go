package errorhandling_test

import (
	stderrors "errors"
	"fmt"
	"io/fs"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/phpboyscout/go/errors"

	"gitlab.com/phpboyscout/go/errorhandling"
)

func TestAForeignOutermostErrorKeepsWhatItWraps(t *testing.T) {
	t.Parallel()

	inner := errors.WithAttrs(errors.WithDetail(errors.WithHint(
		errors.NewSentinel("test.token", "token missing"), "set TOKEN"), "read the environment"),
		slog.String("host", "example.org"))

	for name, err := range map[string]error{
		"fmt.Errorf":    fmt.Errorf("loading: %w", inner),
		"two verbs":     fmt.Errorf("loading: %w: %w", stderrors.New("no config"), inner),
		"errors.Join":   stderrors.Join(stderrors.New("first"), inner),
		"fs.PathError":  &fs.PathError{Op: "open", Path: "/x", Err: inner},
		"two of them":   fmt.Errorf("a: %w", fmt.Errorf("b: %w", inner)),
		"our outermost": errorhandling.WithExitCode(inner, 1),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			buf := errorhandling.NewCaptureLogger()
			errorhandling.New(buf.Logger(), nil).Error(t.Context(), err)

			group, ok := buf.ErrGroup()
			require.True(t, ok, "err must be a group")
			assert.Equal(t, map[string]any{
				"msg":    err.Error(),
				"kind":   "test.token",
				"hint":   []string{"set TOKEN"},
				"detail": []string{"read the environment"},
				"host":   "example.org",
			}, group)
		})
	}
}

func TestAForeignErrorAroundASingleFieldIsAGroup(t *testing.T) {
	t.Parallel()

	for field, tc := range map[string]struct {
		inner error
		want  any
	}{
		"kind":   {errors.NewSentinel("test.token", "token missing"), "test.token"},
		"hint":   {errors.WithHint(stderrors.New("token missing"), "set TOKEN"), []string{"set TOKEN"}},
		"detail": {errors.WithDetail(stderrors.New("token missing"), "read the environment"), []string{"read the environment"}},
		"host":   {errors.WithAttrs(stderrors.New("token missing"), slog.String("host", "example.org")), "example.org"},
	} {
		t.Run(field, func(t *testing.T) {
			t.Parallel()

			buf := errorhandling.NewCaptureLogger()
			errorhandling.New(buf.Logger(), nil).Error(t.Context(), fmt.Errorf("loading: %w", tc.inner))

			group, ok := buf.ErrGroup()
			require.True(t, ok, "err must be a group")
			assert.Equal(t, map[string]any{"msg": "loading: token missing", field: tc.want}, group)
		})
	}
}

func TestAPlainErrorStaysPlain(t *testing.T) {
	t.Parallel()

	for _, err := range []error{
		stderrors.New("plain"),
		fmt.Errorf("wrapped: %w", stderrors.New("plain")),
	} {
		buf := errorhandling.NewCaptureLogger()
		errorhandling.New(buf.Logger(), nil).Error(t.Context(), err)

		entries := buf.Entries()
		require.Len(t, entries, 1)
		assert.Contains(t, entries[0].Keyvals, any(err), "handed to slog as the error itself")
	}
}

type ownLogValue struct{ error }

func (ownLogValue) LogValue() slog.Value { return slog.StringValue("as its author wrote it") }

func (o ownLogValue) Unwrap() error { return o.error }

func TestAForeignErrorWithItsOwnLogValueKeepsIt(t *testing.T) {
	t.Parallel()

	buf := errorhandling.NewCaptureLogger()
	errorhandling.New(buf.Logger(), nil).Error(t.Context(), ownLogValue{errors.WithHint(errors.New("x"), "h")})

	entries := buf.Entries()
	require.Len(t, entries, 1)
	assert.Contains(t, entries[0].Keyvals, any("as its author wrote it"))
}
