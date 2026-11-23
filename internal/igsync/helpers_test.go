package igsync

import (
	"errors"
	"fmt"
	"testing"

	"alp.jmetzg11/internal/meta"
	"alp.jmetzg11/internal/models"
	"go.temporal.io/sdk/temporal"
)

func TestAddPage(t *testing.T) {
	var run models.SyncRun
	addPage(&run, PageResult{Posts: 10, NewPosts: 2})
	addPage(&run, PageResult{Posts: 5, NewPosts: 1, UsagePct: ptr(40)})
	addPage(&run, PageResult{Posts: 3, UsagePct: ptr(25)})

	if run.Pages != 3 || run.PostsSeen != 18 || run.PostsNew != 3 || !intEqual(run.PeakUsagePct, ptr(40)) {
		t.Errorf("got %+v, want 3 pages, 18 seen, 3 new, peak 40", run)
	}
}

func TestShortDate(t *testing.T) {
	if got := shortDate("2026-10-03"); got != "Oct 3" {
		t.Errorf("got %q, want Oct 3", got)
	}
	if got := shortDate("not a date"); got != "not a date" {
		t.Errorf("got %q, want it unchanged", got)
	}
}

func TestBlocksEveryCall(t *testing.T) {
	tests := []struct {
		err  error
		want bool
	}{
		{meta.ErrInvalidToken, true},
		{fmt.Errorf("%w: slow down (code 4)", meta.ErrRateLimited), true},
		{errBoom, false},
		{nil, false},
	}

	for _, tt := range tests {
		if got := blocksEveryCall(tt.err); got != tt.want {
			t.Errorf("blocksEveryCall(%v) = %v, want %v", tt.err, got, tt.want)
		}
	}
}

func TestActivityError(t *testing.T) {
	tests := []struct {
		name          string
		err           error
		wantRetry     bool
		wantNextRetry bool // waits rateLimitWait instead of the usual backoff
	}{
		{"rate limited waits an hour", fmt.Errorf("%w: (code 17)", meta.ErrRateLimited), true, true},
		{"token gone stops", meta.ErrInvalidToken, false, false},
		{"account deleted stops", models.ErrNoRecord, false, false},
		{"anything else retries", errBoom, true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := activityError(tt.err)
			if !errors.Is(err, tt.err) {
				t.Errorf("%v lost the cause %v", err, tt.err)
			}

			var appErr *temporal.ApplicationError
			if !errors.As(err, &appErr) {
				if !tt.wantRetry || tt.wantNextRetry {
					t.Fatalf("got a plain %v, want an ApplicationError", err)
				}
				return
			}
			if appErr.NonRetryable() == tt.wantRetry {
				t.Errorf("NonRetryable = %v, want %v", appErr.NonRetryable(), !tt.wantRetry)
			}
			if tt.wantNextRetry && appErr.NextRetryDelay() != rateLimitWait {
				t.Errorf("NextRetryDelay = %v, want %v", appErr.NextRetryDelay(), rateLimitWait)
			}
		})
	}
}

func TestErrorMessage(t *testing.T) {
	wrapped := fmt.Errorf("activity error (type: FetchOwnPage): %w", temporal.NewApplicationError("meta: invalid access token", ""))
	if got := errorMessage(wrapped); got != "meta: invalid access token" {
		t.Errorf("got %q, want the activity's own message", got)
	}
	if got := errorMessage(errBoom); got != errBoom.Error() {
		t.Errorf("got %q, want %q", got, errBoom)
	}
}
