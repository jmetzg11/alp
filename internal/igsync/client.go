package igsync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"alp.jmetzg11/internal/models"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
)

// Client is the web app's side of the runs: their rows, checked against what
// Temporal says.
type Client struct {
	Temporal client.Client
	Runs     models.SyncRunModelInterface
}

// The syncs the sync page can start.
const (
	SyncOwn     = "own"
	SyncCollabs = "collabs"
	SyncViews   = "views"
	SyncStats   = "stats"
)

var ErrUnknownSync = errors.New("igsync: unknown sync")

// Start runs one sync now, outside the schedules. days is the lookback, or for
// daily stats how many days back from yesterday.
func (c *Client) Start(ctx context.Context, accountID int64, sync string, days int) error {
	var wf, input any
	switch sync {
	case SyncOwn:
		wf, input = Sync, SyncInput{AccountID: accountID, LookbackDays: days, Custom: true}
	case SyncCollabs:
		wf, input = Sync, SyncInput{AccountID: accountID, Collabs: true, LookbackDays: days, Custom: true}
	case SyncViews:
		wf, input = PartnerViews, PartnerViewsInput{AccountID: accountID, LookbackDays: days, Custom: true}
	case SyncStats:
		wf, input = DailyStats, DailyStatsInput{AccountID: accountID, Days: days, Custom: true}
	default:
		return ErrUnknownSync
	}

	opts := client.StartWorkflowOptions{
		ID:        fmt.Sprintf("custom-%s-%d", sync, time.Now().UnixMilli()),
		TaskQueue: TaskQueue,
	}
	_, err := c.Temporal.ExecuteWorkflow(ctx, opts, wf, input)
	return err
}

// RecentRuns is the runs for the sync page. A running row whose workflow has
// ended is marked crashed first, and waits has the runs waiting on a retry.
// When Temporal can't be reached the rows just show as running.
func (c *Client) RecentRuns(ctx context.Context) ([]models.SyncRun, map[int64]RunState, error) {
	runs, err := c.Runs.Recent(ctx)
	if err != nil {
		return nil, nil, err
	}

	temporalCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	waits := map[int64]RunState{}
	crashed := false
	for _, run := range runs {
		if run.FinishedAt != nil {
			continue
		}

		state, err := c.state(temporalCtx, run.WorkflowID)
		if err != nil {
			slog.Warn("temporal", "workflow_id", run.WorkflowID, "err", err)
			continue
		}

		if state.Closed != "" {
			err = c.Runs.Crashed(ctx, run.ID, state.Closed)
			if err != nil {
				return nil, nil, err
			}
			crashed = true
		} else if !state.RetryAt.IsZero() {
			waits[run.ID] = state
		}
	}

	if crashed {
		runs, err = c.Runs.Recent(ctx)
	}
	return runs, waits, err
}

// RunState is Temporal's side of a run whose row isn't finished.
type RunState struct {
	Closed  string    // why the workflow ended without finishing the row; empty while it runs
	RetryAt time.Time // when a failed activity tries again; zero if none is waiting
	Reason  string    // the error it's retrying
}

var closedReasons = map[enums.WorkflowExecutionStatus]string{
	enums.WORKFLOW_EXECUTION_STATUS_COMPLETED:  "workflow completed",
	enums.WORKFLOW_EXECUTION_STATUS_FAILED:     "workflow failed",
	enums.WORKFLOW_EXECUTION_STATUS_CANCELED:   "workflow canceled",
	enums.WORKFLOW_EXECUTION_STATUS_TERMINATED: "workflow terminated",
	enums.WORKFLOW_EXECUTION_STATUS_TIMED_OUT:  "workflow timed out",
}

// state looks up the latest run of the workflow, so a run that continued as
// new is still found.
func (c *Client) state(ctx context.Context, workflowID string) (RunState, error) {
	resp, err := c.Temporal.DescribeWorkflowExecution(ctx, workflowID, "")
	var notFound *serviceerror.NotFound
	if errors.As(err, &notFound) {
		return RunState{Closed: "workflow not found in Temporal"}, nil
	}
	if err != nil {
		return RunState{}, err
	}

	var state RunState
	state.Closed = closedReasons[resp.GetWorkflowExecutionInfo().GetStatus()]
	for _, a := range resp.GetPendingActivities() {
		next := a.GetNextAttemptScheduleTime()
		if a.GetAttempt() > 1 && next != nil && next.AsTime().After(time.Now()) {
			state.RetryAt = next.AsTime()
			state.Reason = a.GetLastFailure().GetMessage()
		}
	}
	return state, nil
}
