package igsync

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"alp.jmetzg11/internal/models"
	"alp.jmetzg11/internal/models/mocks"
	"go.temporal.io/api/enums/v1"
	failurepb "go.temporal.io/api/failure/v1"
	"go.temporal.io/api/serviceerror"
	workflowpb "go.temporal.io/api/workflow/v1"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type started struct {
	opts  client.StartWorkflowOptions
	wf    any
	input any
}

// fakeTemporal has just the two calls Client makes. The embedded interface is
// nil, so anything else panics.
type fakeTemporal struct {
	client.Client
	started  []started
	describe map[string]*workflowservice.DescribeWorkflowExecutionResponse
	errs     map[string]error // DescribeWorkflowExecution errors, by workflow ID
}

func (f *fakeTemporal) ExecuteWorkflow(ctx context.Context, opts client.StartWorkflowOptions, wf any, args ...any) (client.WorkflowRun, error) {
	f.started = append(f.started, started{opts, wf, args[0]})
	return nil, nil
}

func (f *fakeTemporal) DescribeWorkflowExecution(ctx context.Context, workflowID, runID string) (*workflowservice.DescribeWorkflowExecutionResponse, error) {
	if err := f.errs[workflowID]; err != nil {
		return nil, err
	}
	return f.describe[workflowID], nil
}

func sameFunc(a, b any) bool {
	return reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer()
}

func TestClientStart(t *testing.T) {
	tests := []struct {
		sync      string
		wantWF    any
		wantInput any
	}{
		{SyncOwn, Sync, SyncInput{AccountID: 1, LookbackDays: 14, Custom: true}},
		{SyncCollabs, Sync, SyncInput{AccountID: 1, Collabs: true, LookbackDays: 14, Custom: true}},
		{SyncViews, PartnerViews, PartnerViewsInput{AccountID: 1, LookbackDays: 14, Custom: true}},
		{SyncStats, DailyStats, DailyStatsInput{AccountID: 1, Days: 14, Custom: true}},
	}

	for _, tt := range tests {
		t.Run(tt.sync, func(t *testing.T) {
			temporal := &fakeTemporal{}
			c := &Client{Temporal: temporal, Runs: &mocks.SyncRunModel{}}

			if err := c.Start(t.Context(), 1, tt.sync, 14); err != nil {
				t.Fatal(err)
			}
			if len(temporal.started) != 1 {
				t.Fatalf("started %d workflows, want 1", len(temporal.started))
			}
			got := temporal.started[0]
			if !sameFunc(got.wf, tt.wantWF) || !reflect.DeepEqual(got.input, tt.wantInput) {
				t.Errorf("started %+v, want %+v", got.input, tt.wantInput)
			}
			if got.opts.TaskQueue != TaskQueue || !strings.HasPrefix(got.opts.ID, "custom-"+tt.sync+"-") {
				t.Errorf("options = %+v", got.opts)
			}
		})
	}
}

func TestClientStartUnknown(t *testing.T) {
	temporal := &fakeTemporal{}
	c := &Client{Temporal: temporal, Runs: &mocks.SyncRunModel{}}

	if err := c.Start(t.Context(), 1, "everything", 7); !errors.Is(err, ErrUnknownSync) {
		t.Errorf("got %v, want ErrUnknownSync", err)
	}
	if len(temporal.started) != 0 {
		t.Error("an unknown sync started a workflow")
	}
}

func describe(status enums.WorkflowExecutionStatus, pending ...*workflowpb.PendingActivityInfo) *workflowservice.DescribeWorkflowExecutionResponse {
	return &workflowservice.DescribeWorkflowExecutionResponse{
		WorkflowExecutionInfo: &workflowpb.WorkflowExecutionInfo{Status: status},
		PendingActivities:     pending,
	}
}

func TestRecentRuns(t *testing.T) {
	finished := time.Now().Add(-time.Hour)
	retryAt := time.Now().Add(30 * time.Minute)

	runs := &mocks.SyncRunModel{Runs: []models.SyncRun{
		{ID: 1, WorkflowID: "wf-done-ok", FinishedAt: &finished},
		{ID: 2, WorkflowID: "wf-waiting"},
		{ID: 3, WorkflowID: "wf-busy"},
		{ID: 4, WorkflowID: "wf-terminated"},
		{ID: 5, WorkflowID: "wf-gone"},
		{ID: 6, WorkflowID: "wf-unreachable"},
	}}
	temporal := &fakeTemporal{
		describe: map[string]*workflowservice.DescribeWorkflowExecutionResponse{
			"wf-waiting": describe(enums.WORKFLOW_EXECUTION_STATUS_RUNNING, &workflowpb.PendingActivityInfo{
				Attempt:                 3,
				NextAttemptScheduleTime: timestamppb.New(retryAt),
				LastFailure:             &failurepb.Failure{Message: "meta: rate limited"},
			}),
			// The first attempt hasn't failed yet, so nothing is waiting
			"wf-busy":       describe(enums.WORKFLOW_EXECUTION_STATUS_RUNNING, &workflowpb.PendingActivityInfo{Attempt: 1}),
			"wf-terminated": describe(enums.WORKFLOW_EXECUTION_STATUS_TERMINATED),
		},
		errs: map[string]error{
			"wf-gone":        serviceerror.NewNotFound("workflow not found"),
			"wf-unreachable": errors.New("context deadline exceeded"),
		},
	}
	c := &Client{Temporal: temporal, Runs: runs}

	got, waits, err := c.RecentRuns(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	wantErrors := map[int64]string{
		1: "",
		2: "",
		3: "",
		4: "workflow terminated",
		5: "workflow not found in Temporal",
		6: "", // Temporal down: still shows as running
	}
	for _, r := range got {
		if r.Error != wantErrors[r.ID] {
			t.Errorf("run %d error = %q, want %q", r.ID, r.Error, wantErrors[r.ID])
		}
		if wantFinished := r.ID == 1 || wantErrors[r.ID] != ""; (r.FinishedAt != nil) != wantFinished {
			t.Errorf("run %d finished = %v, want %v", r.ID, r.FinishedAt != nil, wantFinished)
		}
	}

	if len(waits) != 1 {
		t.Fatalf("waits = %+v, want just run 2", waits)
	}
	if w := waits[2]; !w.RetryAt.Equal(retryAt) || w.Reason != "meta: rate limited" {
		t.Errorf("run 2 wait = %+v", w)
	}
}

func TestRecentRunsDBError(t *testing.T) {
	c := &Client{Temporal: &fakeTemporal{}, Runs: &mocks.SyncRunModel{Err: errBoom}}
	if _, _, err := c.RecentRuns(t.Context()); !errors.Is(err, errBoom) {
		t.Errorf("got %v, want the db error", err)
	}
}
