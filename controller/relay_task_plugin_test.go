package controller

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	pluginruntime "github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relay"
	taskjs "github.com/QuantumNous/new-api/relay/channel/task/jsplugin"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	kittypes "github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type taskSubmissionTestBilling struct {
	events     *[]string
	settleErr  error
	reserveErr error
	onSettle   func()
	refunds    int
}

func (b *taskSubmissionTestBilling) Settle(int) error {
	*b.events = append(*b.events, "settle")
	if b.onSettle != nil {
		b.onSettle()
	}
	return b.settleErr
}

func (b *taskSubmissionTestBilling) Refund(*gin.Context) {
	*b.events = append(*b.events, "refund")
	b.refunds++
}

func (b *taskSubmissionTestBilling) NeedsRefund() bool        { return b.refunds == 0 }
func (b *taskSubmissionTestBilling) GetPreConsumedQuota() int { return 0 }
func (b *taskSubmissionTestBilling) Reserve(int) error {
	*b.events = append(*b.events, "reserve")
	return b.reserveErr
}

func (b *taskSubmissionTestBilling) ReserveBeforeSubmit(quota int) error { return b.Reserve(quota) }

func TestPresentTaskSubmissionUsesNativePresenterAfterPersistence(t *testing.T) {
	plugin, err := pluginruntime.CompilePlugin(`
export const meta = {apiVersion:1,key:"presenter-test",name:"Presenter",version:"1.0.0",author:{name:"Test"},models:["model"],fetchMode:"per_task",routes:[{method:"POST",path:"/vendor/jobs",type:"submit",decode:"decode",render:"created"}]};
export const native = {decode:function(ctx){return {kind:"submit",model:"model",requestBody:ctx.body.value};},created:function(ctx,task){return {data:{task_id:task.task_id},upstream:task.data};}};
export function buildSubmitRequest(){return {}} export function parseSubmitResponse(){return {taskId:"upstream"}} export function buildQueryRequest(){return {}} export function parseTaskResult(){return {status:"SUCCESS"}}
`, pluginruntime.Options{})
	require.NoError(t, err)
	priceData := types.PriceData{}
	priceData.AddOtherRatio("seconds", 5)
	task := &model.Task{TaskID: "task_public", SubmitTime: 123}
	task.SetData(map[string]any{"task_id": "upstream_private"})
	outcome := &taskSubmissionOutcome{
		Result:    &relay.TaskSubmitResult{},
		Task:      task,
		RelayInfo: &relaycommon.RelayInfo{PriceData: priceData},
	}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/vendor/jobs", strings.NewReader(`{"model":"model"}`))
	c.Set(pluginruntime.ContextKeyPinnedRoute, pluginruntime.PinnedRoute{Plugin: plugin, Route: plugin.Meta.Routes[0]})
	c.Set(pluginruntime.ContextKeyRouteRequest, pluginruntime.RouteRequestContext{Path: "/vendor/jobs", Method: http.MethodPost, Body: map[string]any{"kind": "json", "value": map[string]any{"model": "model"}}})

	presentTaskSubmission(c, outcome)

	assert.JSONEq(t, `{
		"data":{"task_id":"task_public"},
		"upstream":{"task_id":"upstream_private"}
	}`, recorder.Body.String())
	assert.JSONEq(t, `{"seconds":5}`, recorder.Header().Get("X-New-Api-Other-Ratios"))
}

// The submit presenter may answer with the vendor's status; a native route that
// already relayed the vendor's event stream gets nothing more.
func TestPresentTaskSubmissionHonorsReplyWrapperAndRelayedStreams(t *testing.T) {
	plugin, err := pluginruntime.CompilePlugin(`
export const meta = {apiVersion:1,key:"accepted-test",name:"Accepted",version:"1.0.0",author:{name:"Test"},models:["model"],fetchMode:"per_task",routes:[{method:"POST",path:"/vendor/jobs",type:"submit",decode:"decode",render:"created"}]};
export const native = {decode:function(ctx){return {kind:"submit",model:"model",requestBody:ctx.body.value};},created:function(ctx,task){return {__status:202,__body:{id:task.task_id}};}};
export function buildSubmitRequest(){return {}} export function parseSubmitResponse(){return {taskId:"upstream"}} export function buildQueryRequest(){return {}} export function parseTaskResult(){return {status:"SUCCESS"}}
`, pluginruntime.Options{})
	require.NoError(t, err)
	present := func(recorder *httptest.ResponseRecorder, written bool) {
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/vendor/jobs", strings.NewReader(`{"model":"model"}`))
		c.Set(pluginruntime.ContextKeyPinnedRoute, pluginruntime.PinnedRoute{Plugin: plugin, Route: plugin.Meta.Routes[0]})
		c.Set(pluginruntime.ContextKeyRouteRequest, pluginruntime.RouteRequestContext{Path: "/vendor/jobs", Method: http.MethodPost, Body: map[string]any{"kind": "json", "value": map[string]any{"model": "model"}}})
		if written {
			_, _ = c.Writer.WriteString("data: {}\n\n")
		}
		presentTaskSubmission(c, &taskSubmissionOutcome{Result: &relay.TaskSubmitResult{}, Task: &model.Task{TaskID: "task_public"}, RelayInfo: &relaycommon.RelayInfo{}})
	}

	accepted := httptest.NewRecorder()
	present(accepted, false)
	assert.Equal(t, http.StatusAccepted, accepted.Code)
	assert.JSONEq(t, `{"id":"task_public"}`, accepted.Body.String())

	streamed := httptest.NewRecorder()
	present(streamed, true)
	assert.Equal(t, "data: {}\n\n", streamed.Body.String())
}

func TestPresentTaskSubmissionFallbackUsesPersistedPublicID(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	outcome := &taskSubmissionOutcome{
		Result:    &relay.TaskSubmitResult{},
		Task:      &model.Task{TaskID: "task_persisted", SubmitTime: 456},
		RelayInfo: &relaycommon.RelayInfo{OriginModelName: "video-model"},
	}

	presentTaskSubmission(c, outcome)

	assert.JSONEq(t, `{
		"id":"task_persisted",
		"task_id":"task_persisted",
		"status":"queued",
		"model":"video-model",
		"created_at":456
	}`, recorder.Body.String())
}

func TestPresentTaskSubmissionUsesHostOpenAIVideoCreateReceipt(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Set(pluginruntime.ContextKeyPinnedEndpoint, pluginruntime.PinnedEndpoint{
		Protocol:  "openai_video",
		Operation: pluginruntime.HostProtocolOperation{Name: "create"},
	})
	task := &model.Task{
		TaskID:     "task_public",
		Status:     model.TaskStatusSubmitted,
		Progress:   "0%",
		CreatedAt:  456,
		Properties: model.Properties{OriginModelName: "video-model"},
	}
	outcome := &taskSubmissionOutcome{Result: &relay.TaskSubmitResult{}, Task: task, RelayInfo: &relaycommon.RelayInfo{}}

	presentTaskSubmission(c, outcome)

	assert.JSONEq(t, `{"id":"task_public","object":"video","model":"video-model","status":"queued","progress":0,"created_at":456}`, recorder.Body.String())
	assert.NotContains(t, recorder.Body.String(), "task_id")
}

func TestExecuteTaskSubmissionRefundsWhenInsertFails(t *testing.T) {
	events := make([]string, 0, 3)
	database := setupTaskSubmissionDatabase(t, false, &events)
	_ = database
	billing := &taskSubmissionTestBilling{events: &events}
	c := taskSubmissionTestContext()
	info := taskSubmissionRelayInfo(billing)

	outcome, taskErr := executeTaskSubmissionWith(c, info, func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *dto.TaskError) {
		return &relay.TaskSubmitResult{
			UpstreamTaskID: "upstream_private",
			Platform:       constant.TaskPlatform("plugin"),
		}, nil
	})

	assert.Nil(t, outcome)
	require.NotNil(t, taskErr)
	assert.Equal(t, "task_insert_failed", taskErr.Code)
	assert.Equal(t, []string{"reserve", "insert", "refund"}, events)
	assert.Equal(t, 1, billing.refunds)
	assert.False(t, c.Writer.Written())
}

func TestExecuteTaskSubmissionSettlementFailureStaysDurableAndWritesNothing(t *testing.T) {
	events := make([]string, 0, 3)
	database := setupTaskSubmissionDatabase(t, true, &events)
	billing := &taskSubmissionTestBilling{events: &events, settleErr: errors.New("settlement failed")}
	c := taskSubmissionTestContext()
	info := taskSubmissionRelayInfo(billing)

	outcome, taskErr := executeTaskSubmissionWith(c, info, func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *dto.TaskError) {
		return &relay.TaskSubmitResult{
			UpstreamTaskID: "upstream_private",
			Platform:       constant.TaskPlatform("plugin"),
		}, nil
	})

	assert.Nil(t, outcome)
	require.NotNil(t, taskErr)
	assert.Equal(t, "task_billing_settlement_failed", taskErr.Code)
	assert.Equal(t, []string{"reserve", "insert", "settle"}, events)
	assert.Zero(t, billing.refunds)
	var count int64
	require.NoError(t, database.Model(&model.Task{}).Where("task_id = ?", "task_public").Count(&count).Error)
	assert.Equal(t, int64(1), count)
	assert.False(t, c.Writer.Written())
}

func TestExecuteTaskSubmissionPersistsPinnedPluginProvenance(t *testing.T) {
	events := make([]string, 0, 3)
	database := setupTaskSubmissionDatabase(t, true, &events)
	previousLogConsumeEnabled := common.LogConsumeEnabled
	common.LogConsumeEnabled = false
	t.Cleanup(func() { common.LogConsumeEnabled = previousLogConsumeEnabled })

	c := taskSubmissionTestContext()
	c.Set(common.RequestIdKey, "request-public")
	c.Set(pluginruntime.ContextKeyPinnedPlugin, pluginruntime.PinnedPlugin{
		Generation: &pluginruntime.RoutingGeneration{Number: 42},
		Plugin: &pluginruntime.LoadedPlugin{Meta: pluginruntime.Meta{
			Key:        "document-parser",
			Name:       "Document Parser",
			Version:    "1.2.3",
			APIVersion: 1,
			Author: pluginruntime.AuthorMeta{
				Name: "Community Author",
				URL:  "https://plugins.example/author",
			},
		}},
	})
	billing := &taskSubmissionTestBilling{events: &events}
	info := taskSubmissionRelayInfo(billing)

	outcome, taskErr := executeTaskSubmissionWith(c, info, func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *dto.TaskError) {
		return &relay.TaskSubmitResult{
			UpstreamTaskID: "upstream-private",
			Platform:       constant.TaskPlatform("document-parser"),
		}, nil
	})

	require.Nil(t, taskErr)
	require.NotNil(t, outcome)
	require.NotNil(t, outcome.Task.PrivateData.Execution)
	require.NotNil(t, outcome.Task.PrivateData.Execution.TaskPlugin)
	assert.Equal(t, "request-public", outcome.Task.PrivateData.Execution.RequestID)
	assert.Equal(t, "/plugin/submit", outcome.Task.PrivateData.Execution.RequestPath)
	assert.Equal(t, "1.2.3", outcome.Task.PrivateData.Execution.TaskPlugin.Version)
	assert.Equal(t, uint64(42), outcome.Task.PrivateData.Execution.TaskPlugin.Generation)
	require.NotNil(t, outcome.Task.PrivateData.Execution.TaskPlugin.Author)
	assert.Equal(t, "Community Author", outcome.Task.PrivateData.Execution.TaskPlugin.Author.Name)
	assert.Equal(t, "https://plugins.example/author", outcome.Task.PrivateData.Execution.TaskPlugin.Author.URL)

	var stored model.Task
	require.NoError(t, database.Where("task_id = ?", "task_public").First(&stored).Error)
	require.NotNil(t, stored.PrivateData.Execution)
	require.NotNil(t, stored.PrivateData.Execution.TaskPlugin)
	assert.Equal(t, "document-parser", stored.PrivateData.Execution.TaskPlugin.Key)
	require.NotNil(t, stored.PrivateData.Execution.TaskPlugin.Author)
	assert.Equal(t, "Community Author", stored.PrivateData.Execution.TaskPlugin.Author.Name)
	assert.Equal(t, "upstream-private", stored.PrivateData.UpstreamTaskID)
}

// A submit route declaring retainResult: false persists the task row for
// billing but never writes the upstream snapshot for an immediate terminal
// result, while the in-memory task still carries it for the presenter. An
// asynchronous result on the same route is retained because polling and
// retrieval depend on it.
func TestExecuteTaskSubmissionHonorsRouteRetainResult(t *testing.T) {
	previousRegistry := pluginruntime.DefaultRegistry
	pluginruntime.DefaultRegistry = pluginruntime.NewRegistry()
	t.Cleanup(func() { pluginruntime.DefaultRegistry = previousRegistry })
	plugin, err := pluginruntime.DefaultRegistry.Register(`
export const meta={apiVersion:1,key:"sync-images",name:"Inline result",version:"1.0.0",author:{name:"Test"},models:["plugin-model"],fetchMode:"per_task",routes:[{method:"POST",path:"/sync/images",type:"submit",decode:"create",render:"created",retainResult:false}]};
export const native={create(ctx){return {kind:"submit",model:"plugin-model",requestBody:ctx.body.value};},created(ctx,task){return task.data;}};
export function buildSubmitRequest(){return {};}
export function parseSubmitResponse(){return {taskId:"task_public"};}
export function buildQueryRequest(){throw new Error("unexpected poll");}
export function parseTaskResult(){return {status:"UNKNOWN"};}
`, pluginruntime.Options{})
	require.NoError(t, err)
	retainFalse := false
	for _, tc := range []struct {
		name          string
		immediate     *relaycommon.TaskInfo
		wantDiscarded bool
	}{
		{"immediate success is discarded", &relaycommon.TaskInfo{Status: model.TaskStatusSuccess, Progress: "100%"}, true},
		{"immediate failure is discarded", &relaycommon.TaskInfo{Status: model.TaskStatusFailure, Reason: "rejected"}, true},
		{"asynchronous result is retained", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			events := make([]string, 0, 3)
			database, dialect := openTaskDialectDatabase(t, &model.Task{}, &model.User{}, &model.Channel{})
			previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
			common.SetDatabaseTypes(dialect, dialect)
			t.Cleanup(func() { common.SetDatabaseTypes(previousMain, previousLog) })
			require.NoError(t, database.Create(&model.User{Id: 1, Username: "inline-result", AffCode: "inline-result"}).Error)
			require.NoError(t, database.Create(&model.Channel{Id: 1, Name: "inline-result"}).Error)
			previousDB := model.DB
			model.DB = database
			t.Cleanup(func() { model.DB = previousDB })
			previousLogConsumeEnabled := common.LogConsumeEnabled
			common.LogConsumeEnabled = false
			t.Cleanup(func() { common.LogConsumeEnabled = previousLogConsumeEnabled })

			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/sync/images", strings.NewReader(`{}`))
			c.Set(pluginruntime.ContextKeyPinnedRoute, pluginruntime.PinnedRoute{
				Plugin: plugin,
				Route:  pluginruntime.Route{Method: http.MethodPost, Path: "/sync/images", Type: pluginruntime.RouteTypeSubmit, Render: "created", RetainResult: &retainFalse},
			})
			info := taskSubmissionRelayInfo(&taskSubmissionTestBilling{events: &events})
			upstream := []byte(`{"data":[{"url":"https://cdn.example/a.png"}]}`)

			outcome, taskErr := executeTaskSubmissionWith(c, info, func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *dto.TaskError) {
				return &relay.TaskSubmitResult{
					UpstreamTaskID: "task_public",
					Platform:       constant.TaskPlatform("sync-images"),
					TaskData:       upstream,
					Immediate:      tc.immediate,
				}, nil
			})
			require.Nil(t, taskErr)
			require.NotNil(t, outcome)
			assert.JSONEq(t, string(upstream), string(outcome.Task.Data), "presenter keeps the in-memory snapshot")
			assert.Equal(t, tc.wantDiscarded, outcome.Task.PrivateData.ResultDiscarded)
			assert.Equal(t, !tc.wantDiscarded, outcome.Task.ResultRetrievable())
			if tc.immediate != nil && tc.immediate.Status == model.TaskStatusSuccess {
				assert.Equal(t, service.TaskBillingStateSettled, outcome.Task.PrivateData.BillingState)
			}
			presentTaskSubmission(c, outcome)
			assert.JSONEq(t, string(upstream), recorder.Body.String())

			var stored model.Task
			require.NoError(t, database.Where("task_id = ?", "task_public").First(&stored).Error)
			assert.Equal(t, tc.wantDiscarded, stored.PrivateData.ResultDiscarded)
			var nullCount int64
			require.NoError(t, database.Model(&model.Task{}).Where("task_id = ? AND data IS NULL", "task_public").Count(&nullCount).Error)
			if tc.wantDiscarded {
				assert.Equal(t, int64(1), nullCount, "snapshot column must stay NULL")
				artifacts, err := projectTaskArtifacts(&stored)
				require.NoError(t, err)
				assert.Empty(t, artifacts)
			} else {
				assert.Equal(t, int64(0), nullCount)
				assert.JSONEq(t, string(upstream), string(stored.Data))
			}
			listed := model.TaskGetAllUserTask(1, 0, 10, model.SyncTaskQueryParams{})
			require.Len(t, listed, 1)
			assert.Empty(t, listed[0].Data, "task lists never select the snapshot column")
		})
	}
}

func TestExecuteTaskSubmissionRefundsCancellationBeforeDurableBarrier(t *testing.T) {
	events := make([]string, 0, 2)
	setupTaskSubmissionDatabase(t, true, &events)
	billing := &taskSubmissionTestBilling{events: &events}
	c := taskSubmissionTestContext()
	requestContext, cancel := context.WithCancel(c.Request.Context())
	c.Request = c.Request.WithContext(requestContext)
	info := taskSubmissionRelayInfo(billing)

	outcome, taskErr := executeTaskSubmissionWith(c, info, func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *dto.TaskError) {
		cancel()
		return &relay.TaskSubmitResult{
			UpstreamTaskID: "upstream_private",
			Platform:       constant.TaskPlatform("plugin"),
		}, nil
	})

	assert.Nil(t, outcome)
	require.NotNil(t, taskErr)
	assert.Equal(t, "request_cancelled", taskErr.Code)
	assert.Equal(t, []string{"refund"}, events)
	assert.Equal(t, 1, billing.refunds)
	assert.False(t, c.Writer.Written())
}

func TestExecuteTaskSubmissionDisconnectBeforeUpstreamAcceptanceSkipsSubmitAndRefunds(t *testing.T) {
	events := make([]string, 0, 1)
	setupTaskSubmissionDatabase(t, true, &events)
	billing := &taskSubmissionTestBilling{events: &events}
	c := taskSubmissionTestContext()
	requestContext, cancel := context.WithCancel(c.Request.Context())
	cancel()
	c.Request = c.Request.WithContext(requestContext)
	info := taskSubmissionRelayInfo(billing)
	submitted := false

	outcome, taskErr := executeTaskSubmissionWith(c, info, func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *dto.TaskError) {
		submitted = true
		return nil, nil
	})

	assert.Nil(t, outcome)
	require.NotNil(t, taskErr)
	assert.Equal(t, "request_cancelled", taskErr.Code)
	assert.False(t, submitted)
	assert.Equal(t, []string{"refund"}, events)
	assert.Equal(t, 1, billing.refunds)
	assert.False(t, c.Writer.Written())
}

func TestExecuteTaskSubmissionCallerCancellationDuringSubmitRefundsBeforeDurableBarrier(t *testing.T) {
	events := make([]string, 0, 1)
	setupTaskSubmissionDatabase(t, true, &events)
	billing := &taskSubmissionTestBilling{events: &events}
	c := taskSubmissionTestContext()
	requestContext, cancel := context.WithCancel(c.Request.Context())
	c.Request = c.Request.WithContext(requestContext)
	info := taskSubmissionRelayInfo(billing)
	submitStarted := make(chan struct{})
	done := make(chan struct{})
	var outcome *taskSubmissionOutcome
	var taskErr *dto.TaskError

	go func() {
		defer close(done)
		outcome, taskErr = executeTaskSubmissionWith(c, info, func(c *gin.Context, _ *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *dto.TaskError) {
			close(submitStarted)
			<-c.Request.Context().Done()
			return nil, service.TaskErrorWrapperLocal(c.Request.Context().Err(), "do_request_failed", http.StatusInternalServerError)
		})
	}()
	select {
	case <-submitStarted:
	case <-time.After(2 * time.Second):
		require.FailNow(t, "submission did not start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		require.FailNow(t, "submission did not stop after disconnect")
	}

	assert.Nil(t, outcome)
	require.NotNil(t, taskErr)
	assert.Equal(t, "request_cancelled", taskErr.Code)
	assert.Equal(t, []string{"refund"}, events)
	assert.Equal(t, 1, billing.refunds)
	assert.False(t, c.Writer.Written())
}

func TestExecuteTaskSubmissionDisconnectAfterDurableInsertDoesNotRefund(t *testing.T) {
	events := make([]string, 0, 3)
	database := setupTaskSubmissionDatabase(t, true, &events)
	previousLogConsumeEnabled := common.LogConsumeEnabled
	common.LogConsumeEnabled = false
	t.Cleanup(func() { common.LogConsumeEnabled = previousLogConsumeEnabled })
	c := taskSubmissionTestContext()
	requestContext, cancel := context.WithCancel(c.Request.Context())
	c.Request = c.Request.WithContext(requestContext)
	billing := &taskSubmissionTestBilling{
		events:   &events,
		onSettle: cancel,
	}
	info := taskSubmissionRelayInfo(billing)

	outcome, taskErr := executeTaskSubmissionWith(c, info, func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *dto.TaskError) {
		return &relay.TaskSubmitResult{
			UpstreamTaskID: "upstream_private",
			Platform:       constant.TaskPlatform("plugin"),
		}, nil
	})

	require.Nil(t, taskErr)
	require.NotNil(t, outcome)
	assert.Equal(t, "task_public", outcome.Task.TaskID)
	assert.Equal(t, []string{"reserve", "insert", "settle"}, events)
	assert.Zero(t, billing.refunds)
	var count int64
	require.NoError(t, database.Model(&model.Task{}).Where("task_id = ?", "task_public").Count(&count).Error)
	assert.Equal(t, int64(1), count)
	assert.False(t, c.Writer.Written())
}

// setupTaskSubmissionDatabase opens the dialect selected by
// TEST_TASK_DB_DIALECT (SQLite in memory by default) and records every task
// INSERT in events so tests can assert the reserve → insert → settle order.
// Without migrate the task table does not exist and inserts fail.
func setupTaskSubmissionDatabase(t *testing.T, migrate bool, events *[]string) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	var models []any
	if migrate {
		models = append(models, &model.Task{})
	}
	database, _ := openTaskDialectDatabase(t, models...)
	require.NoError(t, database.Callback().Create().Before("gorm:create").Register("test:task-submit-order", func(*gorm.DB) {
		*events = append(*events, "insert")
	}))
	model.DB = database
	t.Cleanup(func() { model.DB = previousDB })
	return database
}

func taskSubmissionTestContext() *gin.Context {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/plugin/submit", strings.NewReader(`{}`))
	return c
}

func taskSubmissionRelayInfo(billing relaycommon.BillingSettler) *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		UserId:          1,
		UsingGroup:      "default",
		OriginModelName: "plugin-model",
		Billing:         billing,
		TaskRelayInfo: &relaycommon.TaskRelayInfo{
			PublicTaskID:  "task_public",
			LockedChannel: &model.Channel{Id: 1, Type: constant.ChannelTypeTaskPlugin, Name: "plugin"},
		},
		ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 1, ChannelType: constant.ChannelTypeTaskPlugin},
	}
}

// Uses the real submit adaptor, expression evaluator, BillingSession, task row
// and consume log. Set TEST_TASK_DB_DIALECT plus TEST_MYSQL_DSN or
// TEST_POSTGRES_DSN to exercise the same contract on an external test database.
// Unique table prefixes keep the fixture isolated from all existing tables.
// openTaskDialectDatabase opens the engine selected by TEST_TASK_DB_DIALECT
// (default SQLite in memory; MySQL and PostgreSQL through TEST_MYSQL_DSN and
// TEST_POSTGRES_DSN) with a unique table prefix, migrates the given models and
// drops them on cleanup. It logs the engine version so database verification
// runs leave a record.
func openTaskDialectDatabase(t *testing.T, models ...any) (*gorm.DB, common.DatabaseType) {
	t.Helper()
	dialect := common.DatabaseType(os.Getenv("TEST_TASK_DB_DIALECT"))
	var driver gorm.Dialector
	switch dialect {
	case "", common.DatabaseTypeSQLite:
		dialect = common.DatabaseTypeSQLite
		driver = sqlite.Open(":memory:")
	case common.DatabaseTypeMySQL:
		require.NotEmpty(t, os.Getenv("TEST_MYSQL_DSN"))
		driver = mysql.Open(os.Getenv("TEST_MYSQL_DSN"))
	case common.DatabaseTypePostgreSQL:
		require.NotEmpty(t, os.Getenv("TEST_POSTGRES_DSN"))
		driver = postgres.New(postgres.Config{DSN: os.Getenv("TEST_POSTGRES_DSN"), PreferSimpleProtocol: true})
	default:
		t.Fatalf("unsupported test dialect %q", dialect)
	}
	db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: fmt.Sprintf("tsubmit_%d_", time.Now().UnixNano())}})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(models...))
	t.Cleanup(func() { require.NoError(t, db.Migrator().DropTable(models...)) })
	var version string
	if dialect == common.DatabaseTypeSQLite {
		require.NoError(t, db.Raw("SELECT sqlite_version()").Scan(&version).Error)
	} else {
		require.NoError(t, db.Raw("SELECT version()").Scan(&version).Error)
	}
	t.Logf("database: %s %s", dialect, version)
	return db, dialect
}

func TestImmediateTaskSettlementDatabase(t *testing.T) {
	db, dialect := openTaskDialectDatabase(t, &model.User{}, &model.Channel{}, &model.Task{}, &model.Log{})
	oldDB, oldLogDB := model.DB, model.LOG_DB
	oldMain, oldLog := common.MainDatabaseType(), common.LogDatabaseType()
	oldRedis, oldMemory, oldBatch, oldConsume, oldExport := common.RedisEnabled, common.MemoryCacheEnabled, common.BatchUpdateEnabled, common.LogConsumeEnabled, common.DataExportEnabled
	model.DB, model.LOG_DB = db, db
	common.SetDatabaseTypes(dialect, dialect)
	common.RedisEnabled, common.MemoryCacheEnabled, common.BatchUpdateEnabled, common.LogConsumeEnabled, common.DataExportEnabled = false, false, false, true, false
	t.Cleanup(func() {
		model.DB, model.LOG_DB = oldDB, oldLogDB
		common.SetDatabaseTypes(oldMain, oldLog)
		common.RedisEnabled, common.MemoryCacheEnabled, common.BatchUpdateEnabled, common.LogConsumeEnabled, common.DataExportEnabled = oldRedis, oldMemory, oldBatch, oldConsume, oldExport
	})

	const expression = `u("units") == 7 ? tier("missing", u("missing") * 1.0) : u("units") == 8 ? tier("invalid", -1.0) : u("units") > 3 ? tier("bulk", u("units") * 0.01) : tier("small", u("units") * 0.01)`
	withTieredBillingConfig(t, map[string]string{"document-model": "tiered_expr"}, map[string]string{"document-model": expression})
	const source = `
export const meta={apiVersion:1,key:"generic-settlement",name:"Generic settlement",version:"1.0.0",author:{name:"Test"},models:["document-model"],fetchMode:"per_task",usageSchema:{units:{type:"number",unit:"count"}}};
export function buildSubmitRequest(ctx){return {url:ctx.baseUrl+"/compile",body:ctx.requestBody};}
export function parseSubmitResponse(ctx,resp){return {taskId:"vendor-job",taskData:resp.body,immediate:{status:resp.body.status,reason:"provider rejected job",tokenUsage:{prompt_tokens:100,completion_tokens:200,total_tokens:300}}};}
export function extractUsage(){return {units:4};}
export function extractUsageOnComplete(ctx,result,body){return body.usage;}
export function parseTaskResult(){throw new Error("completed submissions must not poll");}
export function buildQueryRequest(){throw new Error("completed submissions must not poll");}
`
	plugin, err := pluginruntime.CompilePlugin(source, pluginruntime.Options{})
	require.NoError(t, err)
	for index, tc := range []struct {
		name, status string
		actual       any
		count        float64
	}{
		{"partial", "SUCCESS", 2, 2}, {"zero", "SUCCESS", 0, 0}, {"larger", "SUCCESS", 6, 6},
		{"invalid usage", "SUCCESS", -1, 4}, {"expression failure", "SUCCESS", 7, 4}, {"negative result", "SUCCESS", 8, 4}, {"missing usage", "SUCCESS", nil, 4}, {"failed", "FAILURE", 9, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				body := map[string]any{"status": tc.status}
				if tc.actual != nil {
					body["usage"] = map[string]any{"units": tc.actual}
				}
				encoded, err := common.Marshal(body)
				if err != nil {
					panic(err)
				}
				_, _ = w.Write(encoded)
			}))
			defer server.Close()
			initial := int(20 * common.QuotaPerUnit)
			user := model.User{Username: fmt.Sprintf("task_user_%d", index), AffCode: fmt.Sprintf("task_aff_%d", index), Quota: initial}
			require.NoError(t, db.Create(&user).Error)
			ch := model.Channel{Name: "test provider", Type: constant.ChannelTypeTaskPlugin}
			require.NoError(t, db.Create(&ch).Error)
			c := taskSubmissionTestContext()
			c.Set("group", "default")
			c.Set("username", user.Username)
			c.Set("task_request", map[string]any{"model": "document-model"})
			c.Set(pluginruntime.ContextKeyPinnedPlugin, pluginruntime.PinnedPlugin{Plugin: plugin})
			common.SetContextKey(c, constant.ContextKeyOriginalModel, "document-model")
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, server.URL)
			common.SetContextKey(c, constant.ContextKeyChannelId, ch.Id)
			common.SetContextKey(c, constant.ContextKeyChannelType, ch.Type)
			info := taskSubmissionRelayInfo(nil)
			info.UserId = user.Id
			info.OriginModelName = "document-model"
			info.UserGroup = "default"
			info.UsingGroup = "default"
			info.IsPlayground = true
			info.UserSetting.BillingPreference = "wallet_only"
			info.PublicTaskID = model.GenerateTaskID()
			info.StartTime = time.Now().Add(-37 * time.Second)
			info.LockedChannel = &ch
			outcome, taskErr := executeTaskSubmission(c, info)
			require.Nil(t, taskErr)
			require.NotNil(t, outcome)
			want := common.QuotaRound(tc.count * 0.01 * common.QuotaPerUnit)
			assert.Equal(t, want, outcome.Result.Quota)
			assert.Equal(t, want, info.PriceData.Quota)
			var stored model.Task
			require.NoError(t, db.Where("task_id = ?", info.PublicTaskID).First(&stored).Error)
			assert.Equal(t, want, stored.Quota)
			assert.Equal(t, model.TaskStatus(tc.status), stored.Status)
			assert.Positive(t, stored.FinishTime)
			assert.Equal(t, info.StartTime.Unix(), stored.SubmitTime)
			assert.Equal(t, info.StartTime.Unix(), stored.StartTime)
			assert.GreaterOrEqual(t, stored.FinishTime-stored.SubmitTime, int64(37))
			assert.Equal(t, float64(4), info.TieredBillingSnapshot.EstimatedQuotaBeforeGroup/(0.01*common.QuotaPerUnit))
			if tc.status == "SUCCESS" {
				assert.Equal(t, tc.count, stored.PrivateData.BillingContext.TieredSnapshot.UsageFacts["units"])
			}
			var updated model.User
			require.NoError(t, db.First(&updated, user.Id).Error)
			assert.Equal(t, initial-want, updated.Quota)
			assert.Equal(t, want, updated.UsedQuota)
			var logs []model.Log
			require.NoError(t, db.Where("user_id = ?", user.Id).Find(&logs).Error)
			require.Len(t, logs, 1)
			assert.Equal(t, want, logs[0].Quota)
			var other map[string]any
			require.NoError(t, common.UnmarshalJsonStr(logs[0].Other, &other))
			if tc.status == "SUCCESS" {
				assert.Equal(t, tc.count, other["usage_facts"].(map[string]any)["units"])
				assert.Equal(t, 100, logs[0].PromptTokens)
				assert.Equal(t, 200, logs[0].CompletionTokens)
				assert.Equal(t, 300, stored.PrivateData.TotalTokens)
			} else {
				assert.Zero(t, stored.PrivateData.TotalTokens)
				assert.Zero(t, logs[0].CompletionTokens)
			}
			if tc.name == "partial" {
				require.NoError(t, service.SettleTaskBillingOnComplete(c, taskjs.New(plugin), &stored, outcome.Result.Immediate))
				var logCount int64
				require.NoError(t, db.Model(&model.Log{}).Where("user_id = ?", user.Id).Count(&logCount).Error)
				assert.EqualValues(t, 1, logCount, "immediate usage was already recorded on submission")
			}
			assert.False(t, c.Writer.Written(), "presentation must follow persistence and settlement")
			require.NoError(t, info.Billing.Settle(want))
			info.Billing.Refund(c)
			require.NoError(t, db.First(&updated, user.Id).Error)
			assert.Equal(t, initial-want, updated.Quota, "terminal settlement is idempotent")
		})
	}
}

func TestVideoTaskTokenUsage(t *testing.T) {
	const genericSource = `
export const meta={apiVersion:1,key:"token-test",name:"Token test",version:"1.0.0",author:{name:"Test"},models:["video-test"],fetchMode:"per_task"};
export function buildSubmitRequest(ctx){return {url:ctx.baseUrl+"/submit",body:{}};}
export function parseSubmitResponse(ctx,resp){return {taskId:"vendor-job",immediate:{status:"SUCCESS",tokenUsage:resp.body}};}
export function buildQueryRequest(ctx){return {url:ctx.baseUrl+"/query"};}
export function parseTaskResult(ctx,body){return {status:"SUCCESS",tokenUsage:body};}
export function parseBatchResult(ctx,body){return [{taskId:"vendor-job",status:"SUCCESS",tokenUsage:body}];}
`
	for _, tc := range []struct {
		name, plugin, mode, body  string
		submit                    bool
		prompt, completion, total int
	}{
		{name: "doubao_final", plugin: "doubao", body: `{"status":"succeeded","usage":{"prompt_tokens":100,"completion_tokens":200,"total_tokens":300}}`, prompt: 100, completion: 200, total: 300},
		{name: "doubao_submit", plugin: "doubao", submit: true, body: `{"status":"succeeded","usage":{"completion_tokens":200,"total_tokens":200}}`, completion: 200, total: 200},
		{name: "total_only", body: `{"total_tokens":300}`, total: 300},
		{name: "missing_total", body: `{"prompt_tokens":100,"completion_tokens":200}`, prompt: 100, completion: 200, total: 300},
		{name: "immediate", mode: "immediate", body: `{"completion_tokens":200}`, completion: 200, total: 200},
		{name: "batch", mode: "batch", body: `{"completion_tokens":200}`, completion: 200, total: 200},
		{name: "missing_usage", plugin: "doubao", body: `{"status":"succeeded"}`},
		{name: "missing_submit_usage", plugin: "doubao", submit: true, body: `{"status":"succeeded"}`},
		{name: "credits_are_not_tokens", plugin: "kling", body: `{"data":{"task_status":"succeed","task_id":"vendor-job","final_unit_deduction":"12.3"}}`},
		{name: "malformed", body: `{"completion_tokens":"invalid"}`},
		{name: "negative", body: `{"completion_tokens":-1}`},
		{name: "fractional", body: `{"completion_tokens":1.5}`},
		{name: "oversized", body: `{"completion_tokens":2147483648}`},
		{name: "sum_overflow", body: `{"prompt_tokens":2147483647,"completion_tokens":1}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := setupAsyncImageWorkerTestDB(t)
			require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.QuotaData{}))
			oldBatch, oldConsume, oldExport, oldMemory := common.BatchUpdateEnabled, common.LogConsumeEnabled, common.DataExportEnabled, common.MemoryCacheEnabled
			common.BatchUpdateEnabled, common.LogConsumeEnabled, common.DataExportEnabled, common.MemoryCacheEnabled = false, true, true, false
			model.CacheQuotaDataLock.Lock()
			oldCache := model.CacheQuotaData
			model.CacheQuotaData = make(map[string]*model.QuotaData)
			model.CacheQuotaDataLock.Unlock()
			t.Cleanup(func() {
				common.BatchUpdateEnabled, common.LogConsumeEnabled, common.DataExportEnabled, common.MemoryCacheEnabled = oldBatch, oldConsume, oldExport, oldMemory
				model.CacheQuotaDataLock.Lock()
				model.CacheQuotaData = oldCache
				model.CacheQuotaDataLock.Unlock()
			})
			user := model.User{Id: 61, Username: "video_token_test", Quota: 999000}
			ch := model.Channel{Id: 63, Name: "video provider"}
			if tc.submit {
				user.UsedQuota, user.RequestCount, ch.UsedQuota = 1000, 1, 1000
			}
			require.NoError(t, db.Create(&user).Error)
			require.NoError(t, db.Create(&ch).Error)
			task := &model.Task{TaskID: model.GenerateTaskID(), UserId: user.Id, ChannelId: ch.Id, Quota: 1000, Status: model.TaskStatusSuccess, Group: "default", Properties: model.Properties{OriginModelName: "video-test"}, PrivateData: model.TaskPrivateData{UpstreamTaskID: "vendor-job", UsageAccountingMode: model.TaskUsageAccountingFinal, PreConsumedQuota: 1000, BillingContext: &model.TaskBillingContext{PerCallBilling: true}}}
			if tc.submit {
				task.PrivateData.UsageAccountingMode = model.TaskUsageAccountingSubmit
				other := model.NewLogOther()
				other.SetPublic("task_id", task.TaskID)
				other.SetPublic("request_path", "/v1/videos")
				other.SetAdmin("submit_diagnostic", "preserved")
				other.SetRoot("submit_node", "preserved")
				require.NoError(t, model.RecordTaskBillingLog(model.RecordTaskBillingLogParams{UserId: user.Id, ChannelId: ch.Id, ModelName: "video-test", LogType: model.LogTypeConsume, Quota: 1000, Content: "video submitted", Other: other}))
			}
			require.NoError(t, db.Create(task).Error)
			source := genericSource
			if tc.plugin != "" {
				body, err := os.ReadFile("../plugins/tasks/" + tc.plugin + "/plugin.js")
				require.NoError(t, err)
				source = string(body)
			}
			plugin, err := pluginruntime.CompilePlugin(source, pluginruntime.Options{})
			require.NoError(t, err)
			adaptor := taskjs.New(plugin)
			info := taskSubmissionRelayInfo(nil)
			info.OriginModelName, info.UpstreamModelName = "video-test", "video-test"
			adaptor.Init(info)
			resp := &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tc.body))}
			var result *relaycommon.TaskInfo
			switch tc.mode {
			case "immediate":
				parsed, taskErr := adaptor.ParseResponse(taskSubmissionTestContext(), resp, info)
				require.Nil(t, taskErr)
				result = parsed.Immediate
			case "batch":
				parsed, err := adaptor.ParseBatchResult([]*model.Task{task}, resp, []byte(tc.body))
				require.NoError(t, err)
				require.Contains(t, parsed, "vendor-job")
				result = &parsed["vendor-job"].TaskInfo
			default:
				result, err = adaptor.ParseTaskResult(task, resp, []byte(tc.body))
				require.NoError(t, err)
			}
			require.NotNil(t, result)
			assert.Equal(t, "SUCCESS", result.Status)
			if tc.plugin == "kling" {
				assert.Positive(t, result.TotalTokens)
				assert.Nil(t, result.TokenUsage)
			}
			require.NoError(t, service.SettleTaskBillingOnComplete(context.Background(), adaptor, task, result))
			var stored model.Task
			require.NoError(t, db.First(&stored, task.ID).Error)
			assert.Equal(t, service.TaskBillingStateSettled, stored.PrivateData.BillingState)
			assert.Equal(t, 1000, stored.Quota, "token reporting must preserve per-call pricing")
			view := relay.TaskModel2DtoWithOptions(&stored, false, false)
			assert.False(t, view.InternalAsync)
			assert.Equal(t, tc.prompt, view.PromptTokens)
			assert.Equal(t, tc.completion, view.CompletionTokens)
			assert.Equal(t, tc.total, view.TotalTokens)
			if tc.total > 0 {
				require.NotNil(t, view.UsageDetails)
				assert.Equal(t, tc.total, view.UsageDetails.TotalTokens)
			}
			require.NoError(t, service.SettleTaskBillingOnComplete(context.Background(), adaptor, &stored, result))
			require.NoError(t, db.First(&user, user.Id).Error)
			assert.Equal(t, 999000, user.Quota)
			assert.Equal(t, 1000, user.UsedQuota)
			assert.Equal(t, 1, user.RequestCount)
			var logs []model.Log
			require.NoError(t, model.LOG_DB.Where("user_id = ?", user.Id).Order("id").Find(&logs).Error)
			require.Len(t, logs, 1)
			last := logs[len(logs)-1]
			assert.Equal(t, tc.prompt, last.PromptTokens)
			assert.Equal(t, tc.completion, last.CompletionTokens)
			if tc.total > 0 {
				var other map[string]any
				require.NoError(t, common.UnmarshalJsonStr(last.Other, &other))
				assert.Equal(t, float64(tc.total), other["total_tokens"])
				if tc.submit {
					assert.Equal(t, 1000, last.Quota)
					assert.Equal(t, "video submitted", last.Content)
					assert.NotContains(t, other, "usage_only")
					assert.Equal(t, "/v1/videos", other["request_path"])
					assert.Equal(t, "preserved", other["admin_info"].(map[string]any)["submit_diagnostic"])
					assert.Equal(t, "preserved", other["root_info"].(map[string]any)["submit_node"])
					assert.True(t, stored.PrivateData.TokenUsageLogged)
				}
			}
			model.SaveQuotaDataCache()
			var totals struct{ Count, Quota, TokenUsed int }
			require.NoError(t, db.Model(&model.QuotaData{}).Where("user_id = ?", user.Id).Select("SUM(count) AS count, SUM(quota) AS quota, SUM(token_used) AS token_used").Scan(&totals).Error)
			assert.Equal(t, 1, totals.Count)
			assert.Equal(t, 1000, totals.Quota)
			assert.Equal(t, tc.prompt+tc.completion, totals.TokenUsed)
		})
	}
}

func TestTaskUsageMergeRecovery(t *testing.T) {
	db := setupAsyncImageWorkerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.QuotaData{}))
	versionQuery := "SELECT version()"
	if common.UsingMainDatabase(common.DatabaseTypeSQLite) {
		versionQuery = "SELECT sqlite_version()"
	}
	var version string
	require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
	t.Logf("main database: %s %s", common.MainDatabaseType(), version)
	if dsn := os.Getenv("TASK_USAGE_CLICKHOUSE_DSN"); dsn != "" {
		logDB, _ := newAuditTestDatabase(t, "clickhouse", dsn)
		// Exercise the existing consume-log schema without unrelated audit
		// migrations or JSON feature settings on the validation server.
		require.NoError(t, logDB.Exec(releasedClickHouseLogSchema).Error)
		previousLog, previousType := model.LOG_DB, common.LogDatabaseType()
		model.LOG_DB = logDB
		common.SetDatabaseTypes(common.MainDatabaseType(), common.DatabaseTypeClickHouse)
		require.NoError(t, model.LOG_DB.Raw("SELECT version()").Scan(&version).Error)
		t.Logf("log database: ClickHouse %s", version)
		t.Cleanup(func() {
			model.LOG_DB = previousLog
			common.SetDatabaseTypes(common.MainDatabaseType(), previousType)
		})
	}
	oldConsume, oldExport, oldMemory := common.LogConsumeEnabled, common.DataExportEnabled, common.MemoryCacheEnabled
	common.LogConsumeEnabled, common.DataExportEnabled = true, true
	common.MemoryCacheEnabled = false
	t.Cleanup(func() {
		common.LogConsumeEnabled, common.DataExportEnabled, common.MemoryCacheEnabled = oldConsume, oldExport, oldMemory
	})
	model.CacheQuotaDataLock.Lock()
	oldCache := model.CacheQuotaData
	model.CacheQuotaData = make(map[string]*model.QuotaData)
	model.CacheQuotaDataLock.Unlock()
	t.Cleanup(func() {
		model.CacheQuotaDataLock.Lock()
		model.CacheQuotaData = oldCache
		model.CacheQuotaDataLock.Unlock()
	})
	user := model.User{Id: 61, Username: "usage_merge_owner", Quota: 9000, UsedQuota: 1000, RequestCount: 1}
	require.NoError(t, db.Create(&user).Error)
	token := model.Token{Id: 62, UserId: user.Id, Key: "usage-merge-token", RemainQuota: 9000, UsedQuota: 1000}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{}`)) }))
	t.Cleanup(upstream.Close)
	channel := model.Channel{Id: 63, Name: "usage-merge-provider", BaseURL: &upstream.URL, UsedQuota: 1000}
	require.NoError(t, db.Create(&token).Error)
	require.NoError(t, db.Create(&channel).Error)
	if !common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		// The shared fixture clears owner 61; also isolate this test's
		// second-owner decoy when reusing a dedicated external log database.
		require.NoError(t, model.LOG_DB.Where("user_id = ? AND model_name = ?", user.Id+1, "video-test").Delete(&model.Log{}).Error)
	}
	task := model.Task{TaskID: "task_merge_exact", UserId: user.Id, ChannelId: channel.Id, TokenId: token.Id, Quota: 1000, Status: model.TaskStatusInProgress,
		Properties: model.Properties{OriginModelName: "video-test"},
		PrivateData: model.TaskPrivateData{UsageAccountingMode: model.TaskUsageAccountingSubmit, BillingState: service.TaskBillingStatePending,
			PreConsumedQuota: 1000, ActualQuota: 1000, BillingContext: &model.TaskBillingContext{PerCallBilling: true}}}
	require.NoError(t, db.Create(&task).Error)
	plugin, err := pluginruntime.CompilePlugin(`
export const meta={apiVersion:1,key:"usage-recovery",name:"Usage recovery",version:"1.0.0",author:{name:"Test"},models:["video-test"],fetchMode:"batch"};
export function buildSubmitRequest(ctx){return {url:ctx.baseUrl+"/submit",body:{}};}
export function parseSubmitResponse(){return {taskId:"task_merge_exact"};}
export function parseTaskResult(){return {status:"SUCCESS"};}
export function buildBatchQueryRequest(ctx){return {url:ctx.baseUrl+"/query"};}
export function parseBatchResult(){return [{taskId:"task_merge_exact",status:"SUCCESS",tokenUsage:{prompt_tokens:100,completion_tokens:200,total_tokens:300}}];}
`, pluginruntime.Options{})
	require.NoError(t, err)
	// Fail the settlement snapshot, but allow the terminal status CAS. Usage
	// must already be durable even if the process exits at this boundary.
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register("test:initial_usage_snapshot_failure", func(tx *gorm.DB) {
		if _, snapshot := tx.Statement.Dest.(map[string]any); snapshot && tx.Statement.Table == "tasks" {
			tx.AddError(errors.New("forced initial snapshot failure"))
		}
	}))
	require.NoError(t, service.UpdateBatchTasks(context.Background(), taskjs.New(plugin), map[int][]string{channel.Id: {task.TaskID}}, map[string]*model.Task{task.TaskID: &task}))
	require.NoError(t, db.Callback().Update().Remove("test:initial_usage_snapshot_failure"))
	var completed model.Task
	require.NoError(t, db.First(&completed, task.ID).Error)
	task = completed
	require.EqualValues(t, model.TaskStatusSuccess, task.Status)
	require.Equal(t, service.TaskBillingStatePending, task.PrivateData.BillingState)
	require.NotNil(t, task.PrivateData.PendingUsageLog)
	assert.Equal(t, 300, task.PrivateData.TotalTokens)
	staleTask := task
	// Neither a similarly named task, another owner nor a difference charge
	// may substitute for the original submission log.
	for _, row := range []model.Log{
		{UserId: user.Id, Other: `{"task_id":"taskXmergeXexact"}`},
		{UserId: user.Id + 1, Other: `{"task_id":"task_merge_exact"}`},
		{UserId: user.Id, Other: `{"task_id":"task_merge_exact","actual_quota":1200}`},
	} {
		row.Type, row.ModelName, row.Quota, row.CreatedAt, row.RequestId = model.LogTypeConsume, "video-test", 200, 1700000000, common.NewRequestId()
		require.NoError(t, model.LOG_DB.Create(&row).Error)
	}
	err = service.ConfirmTaskBillingSettled(context.Background(), &task, 1000, "finished")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	assert.Equal(t, service.TaskBillingStateSettled, task.PrivateData.BillingState)
	require.NotNil(t, task.PrivateData.PendingUsageLog)
	assert.True(t, model.HasUnfinishedSyncTasks(), "terminal usage delivery must keep the scheduler active")
	assert.False(t, task.PrivateData.TokenUsageLogged)
	var count int64
	require.NoError(t, model.LOG_DB.Model(&model.Log{}).Count(&count).Error)
	assert.EqualValues(t, 3, count, "missing original must not create a zero consume log")
	original := model.Log{UserId: user.Id, Username: user.Username, Type: model.LogTypeConsume, ModelName: "video-test", Quota: 1000, PromptTokens: 25, CompletionTokens: 75,
		CreatedAt: 1700000010, RequestId: "original-request", UpstreamRequestId: "vendor-request", Ip: "192.0.2.1", Content: "submitted",
		Other: `{"task_id":"task_merge_exact","request_path":"/v1/videos","admin_info":{"large_id":9007199254740993},"root_info":{"trace":"keep"}}`}
	require.NoError(t, model.LOG_DB.Create(&original).Error)
	model.LogQuotaData(model.QuotaDataLogParams{UserID: user.Id, Username: user.Username, ModelName: original.ModelName, Quota: 1000, TokenUsed: 100, CreatedAt: original.CreatedAt})
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("test:usage_cache_failure", func(tx *gorm.DB) {
		if tx.Statement.Table == "quota_data" {
			tx.AddError(errors.New("forced statistics flush failure"))
		}
	}))
	model.SaveQuotaDataCache()
	assert.Len(t, model.CacheQuotaData, 1, "failed flush must retain increments")
	require.NoError(t, db.Callback().Create().Remove("test:usage_cache_failure"))
	model.SaveQuotaDataCache()
	assert.Empty(t, model.CacheQuotaData)
	if !common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		require.NoError(t, model.LOG_DB.Callback().Update().Before("gorm:update").Register("test:usage_log_failure", func(tx *gorm.DB) {
			if tx.Statement.Table == "logs" {
				tx.AddError(errors.New("forced log merge failure"))
			}
		}))
		err = service.ConfirmTaskBillingSettled(context.Background(), &task, 1000, "finished")
		require.ErrorContains(t, err, "forced log merge failure")
		require.NoError(t, model.LOG_DB.Callback().Update().Remove("test:usage_log_failure"))
		assert.Equal(t, service.TaskBillingStateSettled, task.PrivateData.BillingState)
		require.NotNil(t, task.PrivateData.PendingUsageLog)
	}
	// A main-database failure after the separate log write must be retryable
	// without adding another log or repeating accounting.
	failTable := "quota_data"
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register("test:usage_merge_failure", func(tx *gorm.DB) {
		if tx.Statement.Table == failTable {
			tx.AddError(errors.New("forced " + failTable + " failure"))
		}
	}))
	err = service.ConfirmTaskBillingSettled(context.Background(), &task, 1000, "finished")
	require.ErrorContains(t, err, "forced quota_data failure")
	failTable = "tasks"
	err = service.ConfirmTaskBillingSettled(context.Background(), &task, 1000, "finished")
	require.ErrorContains(t, err, "forced tasks failure")
	require.NoError(t, db.Callback().Update().Remove("test:usage_merge_failure"))
	var beforeRetry struct{ Count, Quota, TokenUsed int }
	require.NoError(t, db.Model(&model.QuotaData{}).Where("user_id = ?", user.Id).Select("SUM(count) AS count, SUM(quota) AS quota, SUM(token_used) AS token_used").Scan(&beforeRetry).Error)
	assert.Equal(t, 1, beforeRetry.Count)
	assert.Equal(t, 1000, beforeRetry.Quota)
	assert.Equal(t, 100, beforeRetry.TokenUsed, "checkpoint failure must roll back the statistics delta")
	// Simulate a fresh process: no in-memory task or statistics delta survives.
	model.CacheQuotaDataLock.Lock()
	model.CacheQuotaData = make(map[string]*model.QuotaData)
	model.CacheQuotaDataLock.Unlock()
	previousAdaptor := service.GetTaskAdaptorFunc
	previousLimit := constant.TaskQueryLimit
	service.GetTaskAdaptorFunc = nil
	constant.TaskQueryLimit = 100
	t.Cleanup(func() {
		service.GetTaskAdaptorFunc = previousAdaptor
		constant.TaskQueryLimit = previousLimit
	})
	startRecovery := make(chan struct{})
	recoveryResults := make(chan error, 2)
	go func() {
		<-startRecovery
		service.RunTaskPollingOnce(context.Background(), nil)
		recoveryResults <- nil
	}()
	go func() {
		<-startRecovery
		duplicate := task
		recoveryResults <- model.MergeTaskUsageLog(context.Background(), &duplicate)
	}()
	close(startRecovery)
	for range 2 {
		err := <-recoveryResults
		if common.UsingMainDatabase(common.DatabaseTypeSQLite) && err != nil {
			require.Contains(t, err.Error(), "locked", "SQLite contention must remain retryable")
		} else {
			require.NoError(t, err)
		}
	}
	service.RunTaskPollingOnce(context.Background(), nil)
	var recovered model.Task
	require.NoError(t, db.First(&recovered, task.ID).Error)
	task = recovered
	assert.Nil(t, task.PrivateData.PendingUsageLog)
	assert.False(t, model.HasUnfinishedSyncTasks())
	for range 2 {
		require.NoError(t, service.ConfirmTaskBillingSettled(context.Background(), &task, 1000, "finished"))
	}
	require.NoError(t, service.ConfirmTaskBillingSettled(context.Background(), &staleTask, 1000, "stale completion"))
	var stored model.Log
	require.NoError(t, model.LOG_DB.Where("request_id = ?", original.RequestId).Take(&stored).Error)
	assert.Equal(t, original.Quota, stored.Quota)
	assert.Equal(t, original.CreatedAt, stored.CreatedAt)
	assert.Equal(t, original.RequestId, stored.RequestId)
	assert.Equal(t, original.UpstreamRequestId, stored.UpstreamRequestId)
	assert.Equal(t, original.Ip, stored.Ip)
	assert.Equal(t, original.Content, stored.Content)
	assert.Equal(t, 100, stored.PromptTokens)
	assert.Equal(t, 200, stored.CompletionTokens)
	assert.Contains(t, stored.Other, "9007199254740993")
	assert.Contains(t, stored.Other, `"trace":"keep"`)
	assert.NotContains(t, stored.Other, "usage_only")
	require.NoError(t, model.LOG_DB.Model(&model.Log{}).Count(&count).Error)
	assert.EqualValues(t, 4, count)
	require.NoError(t, db.First(&user, user.Id).Error)
	assert.Equal(t, 9000, user.Quota)
	assert.Equal(t, 1000, user.UsedQuota)
	assert.Equal(t, 1, user.RequestCount)
	require.NoError(t, db.First(&token, token.Id).Error)
	assert.Equal(t, 9000, token.RemainQuota)
	assert.Equal(t, 1000, token.UsedQuota)
	require.NoError(t, db.First(&channel, channel.Id).Error)
	assert.EqualValues(t, 1000, channel.UsedQuota)
	assert.True(t, task.PrivateData.TokenUsageLogged)
	model.SaveQuotaDataCache()
	var totals struct{ Count, Quota, TokenUsed int }
	require.NoError(t, db.Model(&model.QuotaData{}).Where("user_id = ?", user.Id).Select("SUM(count) AS count, SUM(quota) AS quota, SUM(token_used) AS token_used").Scan(&totals).Error)
	assert.Equal(t, 1, totals.Count)
	assert.Equal(t, 1000, totals.Quota)
	assert.Equal(t, 300, totals.TokenUsed, "retry after log success must not duplicate dashboard tokens")
}

func TestAcceptedSubmitStreamNeverRetries(t *testing.T) {
	c := taskSubmissionTestContext()
	assert.Equal(t, service.PolicyDecision{Action: "stop", Reason: "task_accepted", Source: "system"}, decideTaskRetry(c, &dto.TaskError{StatusCode: 502, LocalError: true, NoRetry: true}, 3))
}

// Local task rejections carry a message but no cause; the response and the
// decision record must still be produced.
func TestRespondTaskSubmissionErrorWithoutCause(t *testing.T) {
	previousErrorLog := constant.ErrorLogEnabled
	constant.ErrorLogEnabled = false
	t.Cleanup(func() { constant.ErrorLogEnabled = previousErrorLog })
	c := taskSubmissionTestContext()
	taskErr := &dto.TaskError{Code: "get_channel_failed", Message: "no channel", StatusCode: http.StatusServiceUnavailable, LocalError: true}
	require.NotPanics(t, func() { respondTaskSubmissionError(c, taskErr) })
	assert.Equal(t, http.StatusServiceUnavailable, c.Writer.Status())
	events := service.RequestPolicy(c).Events()
	require.Len(t, events, 1)
	assert.Equal(t, service.PolicyDecision{Action: "stop", Reason: "request_failed", Source: "system"}, events[0].Decision)
	assert.Equal(t, http.StatusServiceUnavailable, events[0].Status)
	assert.Equal(t, service.PolicyDecision{Action: "stop", Reason: "local_rejection", Source: "system"}, decideTaskRetry(c, &dto.TaskError{StatusCode: http.StatusForbidden, LocalError: true, Message: "billing"}, 2), "local errors stop once the status rules do not force a retry")
}

func TestCompletedSubmissionSettlesAfterFinalReserveFailure(t *testing.T) {
	events := []string{}
	db := setupTaskSubmissionDatabase(t, true, &events)
	billing := &taskSubmissionTestBilling{events: &events, reserveErr: errors.New("adjusted reserve unavailable")}
	c := taskSubmissionTestContext()
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	c.Request = c.Request.WithContext(ctx)
	info := taskSubmissionRelayInfo(billing)
	outcome, taskErr := executeTaskSubmissionWith(c, info, func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *dto.TaskError) {
		cancel()
		return &relay.TaskSubmitResult{Platform: "plugin", Quota: 600, TaskData: []byte(`{"data":[{"url":"https://example.com/image.png"}]}`), Immediate: &relaycommon.TaskInfo{Status: model.TaskStatusSuccess}}, nil
	})
	require.Nil(t, taskErr)
	require.NotNil(t, outcome)
	assert.Equal(t, []string{"reserve", "insert", "settle"}, events)
	assert.Zero(t, billing.refunds)
	var stored model.Task
	require.NoError(t, db.Where("task_id = ?", outcome.Task.TaskID).First(&stored).Error)
	assert.Equal(t, model.TaskStatus(model.TaskStatusSuccess), stored.Status)
	assert.Equal(t, 600, stored.Quota)
}

func TestCompletedInlineImageSurvivesAccountingStorageFailure(t *testing.T) {
	for _, canInsert := range []bool{true, false} {
		t.Run(fmt.Sprintf("task_storage=%t", canInsert), func(t *testing.T) {
			events := []string{}
			db := setupTaskSubmissionDatabase(t, canInsert, &events)
			billing := &taskSubmissionTestBilling{events: &events, settleErr: errors.New("settlement unavailable")}
			c := taskSubmissionTestContext()
			c.Set(pluginruntime.ContextKeyPinnedEndpoint, pluginruntime.PinnedEndpoint{Protocol: pluginruntime.ProtocolOpenAIImage})
			body := []byte(`{"data":[{"url":"https://example.com/image.png"}]}`)
			outcome, taskErr := executeTaskSubmissionWith(c, taskSubmissionRelayInfo(billing), func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *dto.TaskError) {
				return &relay.TaskSubmitResult{Platform: "plugin", Quota: 600, TaskData: body, Immediate: &relaycommon.TaskInfo{Status: model.TaskStatusSuccess}}, nil
			})
			require.Nil(t, taskErr)
			require.NotNil(t, outcome)
			assert.JSONEq(t, string(body), string(outcome.Task.Data))
			assert.Equal(t, []string{"reserve", "insert", "settle"}, events)
			assert.Zero(t, billing.refunds)
			if canInsert {
				var stored model.Task
				require.NoError(t, db.Where("task_id = ?", outcome.Task.TaskID).First(&stored).Error)
				assert.Equal(t, service.TaskBillingStatePending, stored.PrivateData.BillingState)
				assert.Equal(t, 600, stored.PrivateData.ActualQuota)
				assert.NotEmpty(t, stored.PrivateData.BillingError)
				assert.Empty(t, stored.Data)
			}
		})
	}
}

func TestExecuteTaskSubmissionRefundsUnfinishedTaskWhenFinalReserveFails(t *testing.T) {
	for _, tc := range []struct {
		name       string
		reserveErr error
		status     int
		code       types.ErrorCode
	}{
		{"wallet quota", types.NewErrorWithStatusCode(errors.New("insufficient funds"), kittypes.ErrorCodeInsufficientUserQuota, http.StatusPaymentRequired), http.StatusPaymentRequired, kittypes.ErrorCodeInsufficientUserQuota},
		{"token quota", types.NewErrorWithStatusCode(errors.New("token quota is not enough"), kittypes.ErrorCodePreConsumeTokenQuotaFailed, http.StatusPaymentRequired), http.StatusPaymentRequired, kittypes.ErrorCodePreConsumeTokenQuotaFailed},
		{"reservation storage failure", errors.New("reservation storage unavailable"), http.StatusInternalServerError, types.ErrorCodeUpdateDataError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			events := []string{}
			setupTaskSubmissionDatabase(t, true, &events)
			billing := &taskSubmissionTestBilling{events: &events, reserveErr: tc.reserveErr}
			c := taskSubmissionTestContext()
			info := taskSubmissionRelayInfo(billing)
			outcome, taskErr := executeTaskSubmissionWith(c, info, func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *dto.TaskError) {
				return &relay.TaskSubmitResult{Platform: "plugin", Quota: 600}, nil
			})
			require.Nil(t, outcome)
			require.NotNil(t, taskErr)
			assert.Equal(t, tc.status, taskErr.StatusCode)
			assert.Equal(t, string(tc.code), taskErr.Code)
			assert.True(t, taskErr.LocalError)
			assert.Equal(t, []string{"reserve", "refund"}, events)
			assert.Equal(t, 1, billing.refunds)
			assert.False(t, c.Writer.Written())
		})
	}
}

type videoRetryTestFixture struct {
	db            *gorm.DB
	user          model.User
	channels      [2]model.Channel
	submitCalls   [2]atomic.Int32
	pollStatus    [2]string
	pollReason    [2]string
	autoSwitch    bool
	pollHTTP      [2]int
	submitStatus  [2]string
	malformed     [2]bool
	received      [2]map[string]any
	submitStarted chan struct{}
	releaseSubmit chan struct{}
	largeBody     []byte
}

func newVideoRetryTestFixture(t *testing.T, autoSwitch ...bool) *videoRetryTestFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	db, dialect := openTaskDialectDatabase(t, &model.User{}, &model.Channel{}, &model.Ability{}, &model.Task{}, &model.Log{}, &model.ChannelAutoSwitchState{}, &model.ChannelAutoSwitchAttempt{}, &model.TaskRetryBodyChunk{})
	f := &videoRetryTestFixture{db: db, pollStatus: [2]string{"FAILURE", "SUCCESS"}}
	f.autoSwitch = len(autoSwitch) > 0 && autoSwitch[0]
	oldDB, oldLogDB := model.DB, model.LOG_DB
	oldMain, oldLog := common.MainDatabaseType(), common.LogDatabaseType()
	oldRedis, oldMemory, oldBatch, oldConsume, oldExport := common.RedisEnabled, common.MemoryCacheEnabled, common.BatchUpdateEnabled, common.LogConsumeEnabled, common.DataExportEnabled
	oldRetry, oldRegistry, oldAdaptor := common.RetryTimes, pluginruntime.DefaultRegistry, service.GetTaskAdaptorFunc
	model.DB, model.LOG_DB = db, db
	common.SetDatabaseTypes(dialect, dialect)
	t.Setenv("LOG_SQL_DSN", "")
	previousMaster := common.IsMasterNode
	common.IsMasterNode = false
	require.NoError(t, model.InitLogDB())
	common.IsMasterNode = previousMaster
	common.RedisEnabled, common.MemoryCacheEnabled, common.BatchUpdateEnabled, common.LogConsumeEnabled, common.DataExportEnabled = false, false, false, true, false
	common.RetryTimes = 3
	pluginruntime.DefaultRegistry = pluginruntime.NewRegistry()
	service.GetTaskAdaptorFunc = func(platform constant.TaskPlatform) service.TaskPollingAdaptor { return relay.GetTaskAdaptor(platform) }
	t.Cleanup(func() {
		model.DB, model.LOG_DB = oldDB, oldLogDB
		common.SetDatabaseTypes(oldMain, oldLog)
		common.IsMasterNode = false
		require.NoError(t, model.InitLogDB())
		common.IsMasterNode = previousMaster
		model.LOG_DB = oldLogDB
		common.RedisEnabled, common.MemoryCacheEnabled, common.BatchUpdateEnabled, common.LogConsumeEnabled, common.DataExportEnabled = oldRedis, oldMemory, oldBatch, oldConsume, oldExport
		common.RetryTimes, pluginruntime.DefaultRegistry, service.GetTaskAdaptorFunc = oldRetry, oldRegistry, oldAdaptor
	})
	withTieredBillingConfig(t, map[string]string{"retry-video": "tiered_expr"}, map[string]string{"retry-video": `tier("video", u("seconds") * 0.01)`})
	f.user = model.User{Username: "video-retry-user", AffCode: "video-retry-aff", Group: "default", Status: common.UserStatusEnabled, Quota: 1_000_000}
	require.NoError(t, db.Create(&f.user).Error)
	for i := range 2 {
		key := "retry-provider-" + strconv.Itoa(i)
		source := fmt.Sprintf(`
export const meta={apiVersion:1,key:%q,name:"Retry video provider",version:"1.0.0",author:{name:"Test"},models:["retry-video",%q],fetchMode:"per_task",protocols:["openai_video"],usageSchema:{seconds:{type:"number",unit:"second",description:{en:"Video generation unit price",zh:"视频生成单价"}}}};
export const protocols={openai_video:{decodeRequest:function(ctx){let body=ctx.body.value;if(ctx.body.kind==="multipart"){body={model:ctx.model,prompt:ctx.body.fields.prompt[0],seconds:Number(ctx.body.fields.seconds[0]),reference:{__fileRef:ctx.body.files[0].ref,encoding:"base64"}};}return {kind:"submit",model:ctx.model,action:"text_to_video",requestBody:body};},render:function(ctx,task){return {id:task.task_id,status:task.status};}}};
export function buildSubmitRequest(ctx){return {url:ctx.baseUrl+"/submit",body:{...ctx.requestBody,model:ctx.upstreamModel||ctx.model}};}
export function parseSubmitResponse(ctx,resp){let result={taskId:resp.body.id,taskData:resp.body};if(resp.body.immediate){result.immediate={status:resp.body.immediate,reason:"replacement rejected"};}return result;}
export function extractUsage(ctx){return {seconds:Number(ctx.requestBody.seconds)};}
export function buildQueryRequest(ctx){return {url:ctx.baseUrl+"/query/"+ctx.taskId,method:"GET"};}
export function parseTaskResult(ctx,body){return {status:body.status,reason:body.reason||"provider rejected video",url:body.url};}
export function extractUsageOnComplete(ctx,result,body){return {seconds:body.seconds};}
export function listArtifacts(){return [];}
export function buildContentRequest(){return {};}
`, key, "upstream-video-"+strconv.Itoa(i))
		_, err := pluginruntime.DefaultRegistry.Register(source, pluginruntime.Options{})
		require.NoError(t, err)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method == http.MethodPost {
				f.submitCalls[i].Add(1)
				if !assert.NoError(t, common.DecodeJson(r.Body, &f.received[i])) {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if i == 1 && f.submitStarted != nil {
					close(f.submitStarted)
					<-f.releaseSubmit
				}
				if f.malformed[i] {
					_, _ = w.Write([]byte(`{"accepted":true}`))
					return
				}
				_, _ = fmt.Fprintf(w, `{"id":"upstream-%d","immediate":%q,"seconds":3}`, i, f.submitStatus[i])
				return
			}
			if f.pollHTTP[i] > 0 {
				w.WriteHeader(f.pollHTTP[i])
			}
			_, _ = fmt.Fprintf(w, `{"status":%q,"reason":%q,"url":"https://cdn.example/video.mp4","seconds":3}`, f.pollStatus[i], f.pollReason[i])
		}))
		t.Cleanup(server.Close)
		channel := model.Channel{Type: constant.ChannelTypeTaskPlugin, Name: key, Key: "test-key", BaseURL: &server.URL, Status: common.ChannelStatusEnabled, Models: "retry-video", Group: "default", ModelMapping: common.GetPointer(fmt.Sprintf(`{"retry-video":"upstream-video-%d"}`, i))}
		channel.SetSetting(kitdto.ChannelSettings{TaskPluginKey: key})
		if f.autoSwitch {
			channel.Id = []int{163, 174}[i]
			channel.Priority = common.GetPointer(int64(1 - i))
			channel.SetOtherSettings(kitdto.ChannelOtherSettings{AutoSwitchEnabled: true})
		}
		require.NoError(t, db.Create(&channel).Error)
		require.NoError(t, db.Create(&model.Ability{Group: "default", Model: "retry-video", ChannelId: channel.Id, Enabled: true, Priority: channel.Priority}).Error)
		f.channels[i] = channel
	}
	return f
}

func (f *videoRetryTestFixture) submit(t *testing.T, multipartBody bool, executionID ...string) *model.Task {
	t.Helper()
	body := []byte(`{"model":"retry-video","prompt":"a lighthouse","seconds":4}`)
	if len(f.largeBody) > 0 && !multipartBody {
		var err error
		body, err = common.Marshal(map[string]any{"model": "retry-video", "prompt": string(f.largeBody), "seconds": 4})
		require.NoError(t, err)
	}
	contentType := "application/json"
	if multipartBody {
		var buffer bytes.Buffer
		writer := multipart.NewWriter(&buffer)
		require.NoError(t, writer.WriteField("model", "retry-video"))
		require.NoError(t, writer.WriteField("prompt", "a lighthouse"))
		require.NoError(t, writer.WriteField("seconds", "4"))
		file, err := writer.CreateFormFile("input_reference", "reference.png")
		require.NoError(t, err)
		fileBytes := f.largeBody
		if len(fileBytes) == 0 {
			fileBytes = []byte{0, 1, 2, 3, 255}
		}
		_, err = file.Write(fileBytes)
		require.NoError(t, err)
		require.NoError(t, writer.Close())
		body, contentType = buffer.Bytes(), writer.FormDataContentType()
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos?client=retry-test", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", contentType)
	if len(executionID) > 0 {
		c.Set("transfer_execution_id", executionID[0])
	}
	c.Set("username", f.user.Username)
	common.SetContextKey(c, constant.ContextKeyUserId, f.user.Id)
	common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(c, constant.ContextKeyUsingGroup, "default")
	common.SetContextKey(c, constant.ContextKeyTokenGroup, "default")
	common.SetContextKey(c, constant.ContextKeyUserQuota, f.user.Quota)
	common.SetContextKey(c, constant.ContextKeyRequestStartTime, time.Now())
	middleware.PinTaskPluginEndpoint()(c)
	middleware.PrepareTaskPluginEndpoint()(c)
	require.False(t, c.IsAborted())
	selected := &f.channels[0]
	if f.autoSwitch {
		var selectErr *service.ChannelSelectError
		selected, _, selectErr = service.SelectChannelForRequest(c, "retry-video", &service.RetryParam{Ctx: c, TokenGroup: "default", ModelName: "retry-video"})
		require.Nil(t, selectErr)
		require.NotNil(t, selected)
	}
	require.Nil(t, middleware.SetupContextForSelectedChannel(c, selected, "retry-video"))
	info := &relaycommon.RelayInfo{UserId: f.user.Id, UserGroup: "default", UsingGroup: "default", TokenGroup: "default", UserQuota: f.user.Quota, OriginModelName: "retry-video", IsPlayground: true, TaskRelayInfo: &relaycommon.TaskRelayInfo{PublicTaskID: model.GenerateTaskID(), Action: c.GetString("task_action")}}
	info.UserSetting.BillingPreference = "wallet_only"
	outcome, taskErr := executeTaskSubmission(c, info)
	require.Nil(t, taskErr)
	require.NotNil(t, outcome)
	common.CleanupBodyStorage(c)
	stored := f.load(t, outcome.Task.TaskID)
	if c.GetString("transfer_execution_id") == "" || stored.PrivateData.MediaRetry != nil {
		require.NotNil(t, stored.PrivateData.VideoRetry)
		if stored.PrivateData.VideoRetry.BodyRef != nil {
			snapshot, err := stored.PrivateData.VideoRetry.BodyRef.Read(context.Background())
			require.NoError(t, err)
			assert.Equal(t, body, snapshot, "persist the original body before any provider mapping")
			assert.Empty(t, stored.PrivateData.VideoRetry.Body)
		} else {
			assert.Equal(t, body, stored.PrivateData.VideoRetry.Body, "persist the original body before any provider mapping")
		}
		assert.True(t, stored.PrivateData.VideoRetry.Ready)
	} else {
		assert.Nil(t, stored.PrivateData.VideoRetry, "guarded tasks never retain a replacement POST")
		assert.Equal(t, executionID[0], stored.PrivateData.TransferExecutionID)
	}
	assert.Equal(t, common.QuotaRound(4*0.01*common.QuotaPerUnit), stored.Quota)
	return stored
}

func (f *videoRetryTestFixture) load(t *testing.T, taskID string) *model.Task {
	t.Helper()
	var task model.Task
	require.NoError(t, f.db.Where("task_id = ?", taskID).First(&task).Error)
	return &task
}

func (f *videoRetryTestFixture) poll(t *testing.T, task *model.Task) *model.Task {
	t.Helper()
	upstreamID := task.GetUpstreamTaskID()
	require.NoError(t, service.UpdateVideoTasks(context.Background(), task.Platform, map[int][]string{task.ChannelId: {upstreamID}}, map[string]*model.Task{upstreamID: task}))
	return f.load(t, task.TaskID)
}

func TestVideoTaskRetryAcrossChannelsAndFinalSettlement(t *testing.T) {
	for _, multipartBody := range []bool{false, true} {
		t.Run(fmt.Sprintf("multipart=%t", multipartBody), func(t *testing.T) {
			f := newVideoRetryTestFixture(t)
			task := f.submit(t, multipartBody)
			publicID, rowID, reserved := task.TaskID, task.ID, task.Quota
			stale := f.load(t, publicID)
			task = f.poll(t, task)
			assert.Equal(t, publicID, task.TaskID)
			assert.Equal(t, rowID, task.ID)
			assert.Equal(t, f.channels[1].Id, task.ChannelId)
			assert.Equal(t, "upstream-1", task.GetUpstreamTaskID())
			assert.Equal(t, constant.TaskPlatform("retry-provider-1"), task.Platform)
			assert.Equal(t, "upstream-video-1", task.Properties.UpstreamModelName)
			assert.Equal(t, "retry-video", task.Properties.OriginModelName)
			assert.Equal(t, model.TaskStatus(model.TaskStatusSubmitted), task.Status)
			assert.Equal(t, []string{strconv.Itoa(f.channels[0].Id), strconv.Itoa(f.channels[1].Id)}, task.PrivateData.ChannelRetryPath)
			assert.Equal(t, reserved, task.Quota)
			var user model.User
			require.NoError(t, f.db.First(&user, f.user.Id).Error)
			assert.Equal(t, f.user.Quota-reserved, user.Quota, "replacement reuses the original reservation")
			assert.Zero(t, user.UsedQuota)
			assert.Equal(t, "upstream-video-0", f.received[0]["model"])
			assert.Equal(t, "upstream-video-1", f.received[1]["model"])
			assert.Equal(t, f.received[0]["prompt"], f.received[1]["prompt"])
			if multipartBody {
				assert.Equal(t, "AAECA/8=", f.received[1]["reference"], "file references must be rebuilt from saved upload bytes")
			}
			stale.Status = model.TaskStatusFailure
			won, err := stale.UpdateWithStatus(model.TaskStatusNotStart)
			require.NoError(t, err)
			assert.False(t, won, "a stale poll cannot finalize the previous upstream attempt")
			task = f.poll(t, task)
			assert.Equal(t, model.TaskStatus(model.TaskStatusSuccess), task.Status)
			assert.Equal(t, service.TaskBillingStateSettled, task.PrivateData.BillingState)
			assert.Empty(t, task.PrivateData.VideoRetry.Body)
			wantQuota := common.QuotaRound(3 * 0.01 * common.QuotaPerUnit)
			assert.Equal(t, wantQuota, task.Quota)
			require.NoError(t, f.db.First(&user, f.user.Id).Error)
			assert.Equal(t, f.user.Quota-wantQuota, user.Quota)
			assert.Equal(t, wantQuota, user.UsedQuota)
			var logs []model.Log
			require.NoError(t, f.db.Where("user_id = ? AND type = ?", f.user.Id, model.LogTypeConsume).Find(&logs).Error)
			require.Len(t, logs, 1)
			assert.Equal(t, f.channels[1].Id, logs[0].ChannelId)
			assert.Equal(t, wantQuota, logs[0].Quota)
			assert.Equal(t, int32(1), f.submitCalls[0].Load())
			assert.Equal(t, int32(1), f.submitCalls[1].Load())
		})
	}
}

func TestChannelAutoSwitchVideoLifecycle(t *testing.T) {
	f := newVideoRetryTestFixture(t, true)
	f.pollReason[0] = "service unavailable"
	// A task's failures and accepted jobs never change the next request's
	// initial priority. Each task independently falls back after confirmed failure.
	for range 3 {
		task := f.submit(t, false)
		require.Equal(t, 163, task.ChannelId)
		assert.Nil(t, task.PrivateData.AutoSwitch)
		task = f.poll(t, task)
		require.Equal(t, 174, task.ChannelId)
		task = f.poll(t, task)
		require.Equal(t, model.TaskStatus(model.TaskStatusSuccess), task.Status)
	}
	assert.EqualValues(t, 3, f.submitCalls[0].Load())
	assert.EqualValues(t, 3, f.submitCalls[1].Load())
	states, err := model.ListChannelAutoSwitchStates(163)
	require.NoError(t, err)
	assert.Empty(t, states)
	for i, ch := range f.channels {
		var stored model.Channel
		require.NoError(t, f.db.First(&stored, ch.Id).Error)
		assert.Equal(t, int64(1-i), *stored.Priority)
		assert.Equal(t, common.ChannelStatusEnabled, stored.Status)
	}
	var user model.User
	require.NoError(t, f.db.First(&user, f.user.Id).Error)
	wantCharge := common.QuotaRound(3 * 3 * 0.01 * common.QuotaPerUnit)
	assert.Equal(t, f.user.Quota-wantCharge, user.Quota)
	assert.Equal(t, wantCharge, user.UsedQuota)
}

func TestChannelAutoSwitchAdmissionAndFailureClasses(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		onlyOne      bool
	}{
		{"single opted channel", "service unavailable", true},
		{"content rejection", "content_policy_violation", false},
		{"ambiguous generation rejection", "video generation failed", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newVideoRetryTestFixture(t, true)
			f.pollReason[0] = tc.reason
			if tc.onlyOne {
				require.NoError(t, f.db.Model(&model.Channel{}).Where("id = ?", 174).Update("settings", "{}").Error)
			}
			for range 3 {
				task := f.submit(t, false)
				require.Equal(t, 163, task.ChannelId)
				if tc.onlyOne {
					assert.Nil(t, task.PrivateData.AutoSwitch)
				}
				task.PrivateData.VideoRetry.AcceptedAt = time.Now().Unix() - service.VideoTaskRetryWindowSeconds - 1
				if task.PrivateData.MediaRetry != nil {
					task.PrivateData.MediaRetry.DeadlineMS = time.Now().Add(-time.Second).UnixMilli()
				}
				won, err := task.UpdateWithStatus(task.Status)
				require.NoError(t, err)
				require.True(t, won)
				f.poll(t, task)
			}
			states, err := model.ListChannelAutoSwitchStates(163)
			require.NoError(t, err)
			assert.Empty(t, states, "media failures are isolated to each task")
		})
	}
}

func TestChannelAutoSwitchRoutingConstraints(t *testing.T) {
	for _, cached := range []bool{false, true} {
		t.Run(fmt.Sprintf("memory_cache=%t", cached), func(t *testing.T) {
			f := newVideoRetryTestFixture(t, true)
			now := time.Now()
			for range 3 {
				ticket, err := model.BeginChannelAutoSwitchAttempt(163, "default", "retry-video", "/v1/videos", now)
				require.NoError(t, err)
				require.NotNil(t, ticket)
				require.NoError(t, model.RecordChannelAutoSwitchResult(*ticket, model.ChannelAutoSwitchFailure, "upstream_unavailable", now))
			}
			common.MemoryCacheEnabled = cached
			if cached {
				model.InitChannelCache()
			}
			for _, tc := range []struct {
				name                       string
				pin, strict, excludeBackup bool
				path                       string
				want                       int
			}{
				{name: "new request ignores old cooling", path: "/v1/videos", want: 163},
				{name: "explicit pin", pin: true, path: "/v1/videos", want: 163},
				{name: "strict session", strict: true, path: "/v1/videos", want: 163},
				{name: "request excludes backup", excludeBackup: true, path: "/v1/videos", want: 163},
				{name: "other protocol isolated", path: "/v1/images/generations", want: 163},
			} {
				t.Run(tc.name, func(t *testing.T) {
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, tc.path, nil)
					if tc.pin {
						service.GetChannelConstraints(c).AddPin(dto.ChannelPin{ChannelId: 163, Source: dto.PinSourceToken, Rank: dto.PinRankToken})
					}
					if tc.strict {
						service.RequestPolicy(c).SessionMode = "strict"
					}
					if tc.excludeBackup {
						service.GetChannelConstraints(c).AddFilter(dto.ChannelFilter{Kind: dto.FilterChannelIdentity, ExcludedChannelIDs: []int{174}})
					}
					ch, _, selectErr := service.SelectChannelForRequest(c, "retry-video", &service.RetryParam{Ctx: c, TokenGroup: "default", ModelName: "retry-video"})
					defer service.ReleaseAutoSwitchAttempt(c)
					if tc.want == 0 {
						assert.Nil(t, ch)
						require.NotNil(t, selectErr)
						return
					}
					require.Nil(t, selectErr)
					require.NotNil(t, ch)
					assert.Equal(t, tc.want, ch.Id)
					if tc.pin || tc.strict {
						assert.Nil(t, service.AutoSwitchAttempt(c))
					}
				})
			}
			// Disabling a channel administratively still overrides its flag.
			require.NoError(t, f.db.Model(&model.Channel{}).Where("id = ?", 163).Update("status", common.ChannelStatusManuallyDisabled).Error)
			require.NoError(t, f.db.Model(&model.Ability{}).Where("channel_id = ?", 163).Update("enabled", false).Error)
			if cached {
				model.InitChannelCache()
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", nil)
			ch, _, selectErr := service.SelectChannelForRequest(c, "retry-video", &service.RetryParam{Ctx: c, TokenGroup: "default", ModelName: "retry-video"})
			require.Nil(t, selectErr)
			require.NotNil(t, ch)
			assert.Equal(t, 174, ch.Id)
			assert.Nil(t, service.AutoSwitchAttempt(c), "media tasks do not acquire global health leases")
			service.ReleaseAutoSwitchAttempt(c)
			// Turning the peer's switch off explicitly returns the remaining
			// channel to ordinary routing, even after it has health history.
			require.NoError(t, f.db.Model(&model.Channel{}).Where("id = ?", 163).Update("settings", "{}").Error)
			if cached {
				model.InitChannelCache()
			}
			c, _ = gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", nil)
			ch, _, selectErr = service.SelectChannelForRequest(c, "retry-video", &service.RetryParam{Ctx: c, TokenGroup: "default", ModelName: "retry-video"})
			require.Nil(t, selectErr)
			require.NotNil(t, ch)
			assert.Equal(t, 174, ch.Id)
			assert.Nil(t, service.AutoSwitchAttempt(c))
		})
	}
}

func TestChannelAutoSwitchTimedOutProbe(t *testing.T) {
	f := newVideoRetryTestFixture(t, true)
	now := time.Now().Add(-10 * time.Minute)
	for range 3 {
		ticket, err := model.BeginChannelAutoSwitchAttempt(163, "default", "retry-video", "/v1/videos", now)
		require.NoError(t, err)
		require.NotNil(t, ticket)
		require.NoError(t, model.RecordChannelAutoSwitchResult(*ticket, model.ChannelAutoSwitchFailure, "upstream_unavailable", now))
	}
	task := f.submit(t, false)
	// Preserve recovery coverage for tasks accepted by the former global policy.
	legacyTicket, legacyErr := model.BeginChannelAutoSwitchAttempt(163, "default", "retry-video", "/v1/videos", time.Now())
	require.NoError(t, legacyErr)
	require.NotNil(t, legacyTicket)
	task.PrivateData.AutoSwitch = legacyTicket
	require.True(t, task.PrivateData.AutoSwitch.Probe)
	task.SubmitTime = time.Now().Add(-2 * time.Minute).Unix()
	won, err := task.UpdateWithStatus(task.Status)
	require.NoError(t, err)
	require.True(t, won)
	previousTimeout := constant.TaskTimeoutMinutes
	constant.TaskTimeoutMinutes = 1
	t.Cleanup(func() { constant.TaskTimeoutMinutes = previousTimeout })
	service.RunTaskPollingOnce(context.Background(), nil)
	stored := f.load(t, task.TaskID)
	assert.NotEqual(t, model.TaskStatus(model.TaskStatusFailure), stored.Status, "the channel window must outlive a shorter global task timeout")
	states, err := model.ListChannelAutoSwitchStates(163)
	require.NoError(t, err)
	require.Len(t, states, 1)
	assert.Equal(t, model.ChannelAutoSwitchProbing, states[0].Status)
	// Move the persisted policy past both its retry window and execution
	// allowance. Aging SubmitTime alone must not expire a current attempt.
	require.NotNil(t, stored.PrivateData.MediaRetry)
	stored.SubmitTime = time.Now().Add(-12 * time.Minute).Unix()
	stored.PrivateData.MediaRetry.StartedAtMS = stored.SubmitTime * 1000
	stored.PrivateData.MediaRetry.DeadlineMS = time.Unix(stored.SubmitTime, 0).Add(10 * time.Minute).UnixMilli()
	won, err = stored.UpdateWithStatus(stored.Status)
	require.NoError(t, err)
	require.True(t, won)
	service.RunTaskPollingOnce(context.Background(), nil)
	service.RunTaskPollingOnce(context.Background(), nil)
	stored = f.load(t, task.TaskID)
	assert.Equal(t, model.TaskStatus(model.TaskStatusFailure), stored.Status)
	states, err = model.ListChannelAutoSwitchStates(163)
	require.NoError(t, err)
	require.Len(t, states, 1)
	assert.Equal(t, model.ChannelAutoSwitchCooling, states[0].Status)
	assert.Empty(t, states[0].ProbeAttemptID, "the terminal timeout must complete its probe")
	assert.Equal(t, "upstream_unavailable", states[0].LastReason)
	var user model.User
	require.NoError(t, f.db.First(&user, f.user.Id).Error)
	assert.Equal(t, f.user.Quota, user.Quota)
	assert.Equal(t, int32(1), f.submitCalls[0].Load(), "timeout never resubmits an accepted job")
	assert.Zero(t, f.submitCalls[1].Load())
}

func TestChannelAutoSwitchStatusIncludesMatchedModel(t *testing.T) {
	f := newVideoRetryTestFixture(t, true)
	for _, ch := range f.channels {
		require.NoError(t, f.db.Model(&model.Channel{}).Where("id = ?", ch.Id).Update("models", "gpt-4o-gizmo-*").Error)
		require.NoError(t, f.db.Model(&model.Ability{}).Where("channel_id = ?", ch.Id).Update("model", "gpt-4o-gizmo-*").Error)
	}
	for range 3 {
		ticket, err := model.BeginChannelAutoSwitchAttempt(163, "default", "gpt-4o-gizmo-example", "/v1/chat/completions", time.Now())
		require.NoError(t, err)
		require.NotNil(t, ticket)
		require.NoError(t, model.RecordChannelAutoSwitchResult(*ticket, model.ChannelAutoSwitchFailure, "upstream_unavailable", time.Now()))
	}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Params = gin.Params{{Key: "id", Value: "163"}}
	GetChannelAutoSwitch(c)
	var response struct {
		Success bool
		Data    struct {
			Scopes []struct{ Model, Status string }
		}
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success)
	require.Len(t, response.Data.Scopes, 2)
	assert.Equal(t, "gpt-4o-gizmo-example", response.Data.Scopes[1].Model)
	assert.Equal(t, "cooling", response.Data.Scopes[1].Status)
}

func TestChannelAutoSwitchMalformedAcceptedProbe(t *testing.T) {
	f := newVideoRetryTestFixture(t, true)
	now := time.Now().Add(-10 * time.Minute)
	for range 3 {
		ticket, err := model.BeginChannelAutoSwitchAttempt(163, "default", "retry-video", "/v1/videos", now)
		require.NoError(t, err)
		require.NotNil(t, ticket)
		require.NoError(t, model.RecordChannelAutoSwitchResult(*ticket, model.ChannelAutoSwitchFailure, "upstream_unavailable", now))
	}
	f.malformed[0] = true
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(`{"model":"retry-video","prompt":"a lighthouse","seconds":4}`))
	c.Request.Header.Set("Content-Type", "application/json")
	common.SetContextKey(c, constant.ContextKeyUserId, f.user.Id)
	common.SetContextKey(c, constant.ContextKeyUsingGroup, "default")
	common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(c, constant.ContextKeyTokenGroup, "default")
	middleware.PinTaskPluginEndpoint()(c)
	middleware.PrepareTaskPluginEndpoint()(c)
	require.False(t, c.IsAborted())
	c.Set("auto_switch_task_dispatched", true)
	ch, _, selectErr := service.SelectChannelForRequest(c, "retry-video", &service.RetryParam{Ctx: c, TokenGroup: "default", ModelName: "retry-video"})
	require.Nil(t, selectErr)
	require.Equal(t, 163, ch.Id)
	assert.Nil(t, service.AutoSwitchAttempt(c))
	require.Nil(t, middleware.SetupContextForSelectedChannel(c, ch, "retry-video"))
	info := &relaycommon.RelayInfo{UserId: f.user.Id, UserGroup: "default", UsingGroup: "default", TokenGroup: "default", UserQuota: f.user.Quota, OriginModelName: "retry-video", IsPlayground: true, TaskRelayInfo: &relaycommon.TaskRelayInfo{PublicTaskID: model.GenerateTaskID(), Action: c.GetString("task_action")}}
	info.UserSetting.BillingPreference = "wallet_only"
	outcome, taskErr := executeTaskSubmission(c, info)
	common.CleanupBodyStorage(c)
	require.NotNil(t, taskErr)
	assert.Nil(t, outcome)
	assert.Equal(t, int32(1), f.submitCalls[0].Load())
	assert.Zero(t, f.submitCalls[1].Load(), "unknown acceptance must not trigger another POST")
	states, err := model.ListChannelAutoSwitchStates(163)
	require.NoError(t, err)
	require.Len(t, states, 1)
	assert.Equal(t, model.ChannelAutoSwitchCooling, states[0].Status, "old health observations are not consumed by new tasks")
	f.malformed[0] = false
	f.pollStatus[0] = "SUCCESS"
	fresh := f.submit(t, false)
	assert.Equal(t, 163, fresh.ChannelId, "another request starts at the configured highest priority")
	f.poll(t, fresh)
}

func TestVideoTaskRetryFailureBoundaries(t *testing.T) {
	for _, name := range []string{"late failure", "retry budget exhausted", "no unused channel", "all channels fail", "malformed replacement receipt", "saturated retry charge", "poll transport failure", "unknown interrupted submit"} {
		t.Run(name, func(t *testing.T) {
			f := newVideoRetryTestFixture(t)
			task := f.submit(t, false)
			wantSecondSubmit := int32(0)
			wantFailure := true
			switch name {
			case "late failure":
				task.PrivateData.VideoRetry.AcceptedAt = time.Now().Unix() - 71
			case "retry budget exhausted":
				common.RetryTimes = 0
			case "no unused channel":
				require.NoError(t, f.db.Model(&model.Ability{}).Where("channel_id = ?", f.channels[1].Id).Update("enabled", false).Error)
			case "all channels fail":
				f.pollStatus[1] = "FAILURE"
				wantSecondSubmit = 1
			case "malformed replacement receipt":
				f.malformed[1] = true
				wantSecondSubmit = 1
			case "saturated retry charge":
				f.user.Quota = common.MaxWalletQuota
				require.NoError(t, f.db.Model(&model.User{}).Where("id = ?", f.user.Id).Update("quota", f.user.Quota-task.Quota).Error)
				withTieredBillingConfig(t, map[string]string{"retry-video": "tiered_expr"}, map[string]string{"retry-video": `tier("video", u("seconds") * 1000000000)`})
			case "poll transport failure":
				f.pollHTTP[0] = http.StatusBadGateway
				wantFailure = false
			case "unknown interrupted submit":
				task.PrivateData.VideoRetry.Submitting = true
				task.PrivateData.VideoRetry.SubmitStartedAt = time.Now().Unix() - service.VideoTaskRetrySubmitTimeoutSeconds - 1
			}
			won, err := task.UpdateWithStatus(task.Status)
			require.NoError(t, err)
			require.True(t, won)
			task = f.poll(t, task)
			if name == "all channels fail" {
				task = f.poll(t, task)
			}
			var user model.User
			require.NoError(t, f.db.First(&user, f.user.Id).Error)
			if wantFailure {
				assert.Equal(t, model.TaskStatus(model.TaskStatusFailure), task.Status)
				assert.Equal(t, service.TaskBillingStateRefunded, task.PrivateData.BillingState)
				assert.Empty(t, task.PrivateData.VideoRetry.Body)
				assert.Equal(t, f.user.Quota, user.Quota)
				require.NoError(t, service.RefundTaskQuota(context.Background(), task, "duplicate final notification"))
				require.NoError(t, f.db.First(&user, f.user.Id).Error)
				assert.Equal(t, f.user.Quota, user.Quota)
				var count int64
				require.NoError(t, f.db.Model(&model.Log{}).Where("user_id = ? AND type = ?", f.user.Id, model.LogTypePreConsumeRollback).Count(&count).Error)
				assert.Equal(t, int64(1), count, "only the final failure refunds")
			} else {
				assert.Equal(t, model.TaskStatus(model.TaskStatusNotStart), task.Status)
				assert.Equal(t, f.user.Quota-task.Quota, user.Quota)
			}
			assert.Zero(t, user.UsedQuota)
			assert.Equal(t, int32(1), f.submitCalls[0].Load())
			assert.Equal(t, wantSecondSubmit, f.submitCalls[1].Load())
		})
	}
}

func TestVideoTaskRetryImmediateReplacementSettlesOnce(t *testing.T) {
	for _, status := range []string{model.TaskStatusSuccess, model.TaskStatusFailure} {
		t.Run(status, func(t *testing.T) {
			f := newVideoRetryTestFixture(t)
			task := f.submit(t, false)
			reserved, publicID := task.Quota, task.TaskID
			f.submitStatus[1] = status
			task = f.poll(t, task)
			assert.Equal(t, publicID, task.TaskID)
			assert.Equal(t, model.TaskStatus(status), task.Status)
			assert.Empty(t, task.PrivateData.VideoRetry.Body)
			assert.Equal(t, int32(1), f.submitCalls[0].Load())
			assert.Equal(t, int32(1), f.submitCalls[1].Load())
			wantQuota, wantLogType := 0, model.LogTypePreConsumeRollback
			if status == model.TaskStatusSuccess {
				wantQuota, wantLogType = common.QuotaRound(3*0.01*common.QuotaPerUnit), model.LogTypeConsume
				assert.Equal(t, service.TaskBillingStateSettled, task.PrivateData.BillingState)
				assert.Contains(t, task.GetResultURL(), publicID, "an immediate success without an upstream URL uses the public task proxy")
			} else {
				assert.Equal(t, service.TaskBillingStateRefunded, task.PrivateData.BillingState)
				assert.Equal(t, "replacement rejected", task.FailReason)
			}
			assert.Equal(t, wantQuota, task.Quota)
			var user model.User
			require.NoError(t, f.db.First(&user, f.user.Id).Error)
			assert.Equal(t, f.user.Quota-wantQuota, user.Quota)
			assert.Equal(t, wantQuota, user.UsedQuota)
			var logs []model.Log
			require.NoError(t, f.db.Where("user_id = ? AND type = ?", f.user.Id, wantLogType).Find(&logs).Error)
			require.Len(t, logs, 1)
			if status == model.TaskStatusFailure {
				assert.Equal(t, reserved, logs[0].Quota, "the final rollback records the entire original reservation")
			} else {
				assert.Equal(t, wantQuota, logs[0].Quota)
			}
		})
	}
}

func TestVideoTaskRetryClaimsOneReplacementUnderCompetingPolls(t *testing.T) {
	for _, executionID := range []string{"", "bridge-video-retry-0001"} {
		t.Run(fmt.Sprintf("guarded=%t", executionID != ""), func(t *testing.T) { testVideoTaskRetryClaimsOneReplacementUnderCompetingPolls(t, executionID) })
	}
}

func testVideoTaskRetryClaimsOneReplacementUnderCompetingPolls(t *testing.T, executionID string) {
	f := newVideoRetryTestFixture(t, true)
	f.largeBody = bytes.Repeat([]byte("large reference request "), (9<<20)/24+1)
	task := f.submit(t, false, executionID)
	stale := f.load(t, task.TaskID)
	f.submitStarted, f.releaseSubmit = make(chan struct{}), make(chan struct{})
	defer close(f.releaseSubmit)
	type retryOutcome struct {
		handled bool
		err     error
	}
	completed := make(chan retryOutcome, 1)
	go func() {
		handled, err := retryVideoTask(context.Background(), task, &relaycommon.TaskInfo{Status: model.TaskStatusFailure, Reason: "generation rejected"})
		completed <- retryOutcome{handled: handled, err: err}
	}()
	select {
	case <-f.submitStarted:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "replacement submission did not start")
	}
	handled, err := retryVideoTask(context.Background(), stale, &relaycommon.TaskInfo{Status: model.TaskStatusFailure, Reason: "same generation rejected"})
	require.NoError(t, err)
	assert.True(t, handled)
	assert.Equal(t, int32(1), f.submitCalls[1].Load())
	// Release the one accepted POST without closing twice in deferred cleanup.
	f.releaseSubmit <- struct{}{}
	select {
	case outcome := <-completed:
		require.NoError(t, outcome.err)
		assert.True(t, outcome.handled)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "replacement submission did not finish")
	}
	stored := f.load(t, task.TaskID)
	assert.Equal(t, "upstream-1", stored.GetUpstreamTaskID())
	assert.Equal(t, int32(1), f.submitCalls[1].Load())
}

func TestVideoTaskRetryLargeBody(t *testing.T) {
	for _, executionID := range []string{"", "bridge-video-retry-0001"} {
		t.Run(fmt.Sprintf("guarded=%t", executionID != ""), func(t *testing.T) { testVideoTaskRetryLargeBody(t, executionID) })
	}
}

func testVideoTaskRetryLargeBody(t *testing.T, executionID string) {
	for _, scenario := range []string{"json", "multipart", "missing chunk", "corrupt chunk", "expired window", "unknown submit"} {
		t.Run(scenario, func(t *testing.T) {
			f := newVideoRetryTestFixture(t, true)
			f.largeBody = bytes.Repeat([]byte("reference"), (9<<20)/9+1)
			task := f.submit(t, scenario == "multipart", executionID)
			require.NotNil(t, task.PrivateData.VideoRetry.BodyRef)
			ref := task.PrivateData.VideoRetry.BodyRef
			deadline := task.PrivateData.MediaRetry.DeadlineMS
			stale := f.load(t, task.TaskID)
			switch scenario {
			case "missing chunk":
				require.NoError(t, f.db.Where("snapshot_id = ? AND part_index = ?", ref.ID, 1).Delete(&model.TaskRetryBodyChunk{}).Error)
			case "corrupt chunk":
				require.NoError(t, f.db.Model(&model.TaskRetryBodyChunk{}).Where("snapshot_id = ? AND part_index = ?", ref.ID, 0).Update("payload", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("z"), 32<<10))).Error)
			case "expired window":
				task.PrivateData.MediaRetry.DeadlineMS = time.Now().Add(-time.Second).UnixMilli()
			case "unknown submit":
				task.PrivateData.VideoRetry.Submitting = true
				task.PrivateData.VideoRetry.SubmitStartedAt = time.Now().Unix() - service.VideoTaskRetrySubmitTimeoutSeconds - 1
			}
			if scenario == "expired window" || scenario == "unknown submit" {
				won, err := task.UpdateWithStatus(task.Status)
				require.NoError(t, err)
				require.True(t, won)
			}
			task = f.poll(t, f.load(t, task.TaskID))
			if scenario == "json" || scenario == "multipart" {
				assert.EqualValues(t, 1, f.submitCalls[1].Load())
				assert.Equal(t, deadline, task.PrivateData.MediaRetry.DeadlineMS)
				assert.Equal(t, ref.ID, task.PrivateData.VideoRetry.BodyRef.ID)
				if scenario == "multipart" {
					decoded, err := base64.StdEncoding.DecodeString(f.received[1]["reference"].(string))
					require.NoError(t, err)
					assert.Equal(t, f.largeBody, decoded)
				} else {
					assert.Equal(t, string(f.largeBody), f.received[1]["prompt"])
				}
				stale.Status = model.TaskStatusFailure
				won, err := stale.UpdateWithStatus(model.TaskStatusNotStart)
				require.NoError(t, err)
				assert.False(t, won)
				_, err = ref.Read(context.Background())
				require.NoError(t, err, "stale worker must not delete the active snapshot")
				task = f.poll(t, f.load(t, task.TaskID))
				assert.Equal(t, model.TaskStatus(model.TaskStatusSuccess), task.Status)
				assert.Equal(t, service.TaskBillingStateSettled, task.PrivateData.BillingState)
			} else {
				assert.Zero(t, f.submitCalls[1].Load(), "missing/uncertain/expired data must never cause another POST")
				assert.Equal(t, model.TaskStatus(model.TaskStatusFailure), task.Status)
				assert.Equal(t, service.TaskBillingStateRefunded, task.PrivateData.BillingState)
			}
			assert.Nil(t, task.PrivateData.VideoRetry.BodyRef)
			var chunks int64
			require.NoError(t, f.db.Model(&model.TaskRetryBodyChunk{}).Where("snapshot_id = ?", ref.ID).Count(&chunks).Error)
			assert.Zero(t, chunks, "terminal CAS releases snapshot")
			var user model.User
			require.NoError(t, f.db.First(&user, f.user.Id).Error)
			assert.Equal(t, f.user.Quota-task.Quota, user.Quota)
		})
	}
}

func TestVideoTaskRetryBodyStorage(t *testing.T) {
	db, dialect := openTaskDialectDatabase(t, &model.Task{})
	previous := model.DB
	previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
	model.DB = db
	common.SetDatabaseTypes(dialect, previousLog)
	t.Cleanup(func() { model.DB = previous; common.SetDatabaseTypes(previousMain, previousLog) })
	legacy := model.Task{TaskID: model.GenerateTaskID(), Status: model.TaskStatusSubmitted, PrivateData: model.TaskPrivateData{VideoRetry: &model.VideoTaskRetryState{Body: []byte("legacy body"), Ready: true}}}
	require.NoError(t, db.Create(&legacy).Error)
	for range 2 {
		require.NoError(t, db.AutoMigrate(&model.TaskRetryBodyChunk{}))
	}
	t.Cleanup(func() { require.NoError(t, db.Migrator().DropTable(&model.TaskRetryBodyChunk{})) })
	var restored model.Task
	require.NoError(t, db.First(&restored, legacy.ID).Error)
	assert.Equal(t, []byte("legacy body"), restored.PrivateData.VideoRetry.Body)
	assert.Nil(t, restored.PrivateData.VideoRetry.BodyRef)
	// More than two batches prove an error rolls back earlier INSERTs too.
	storage, err := common.CreateBodyStorage(bytes.Repeat([]byte("original"), (96<<15)/8+1))
	require.NoError(t, err)
	defer storage.Close()
	created := 0
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("retry_chunk_failure", func(tx *gorm.DB) {
		if tx.Statement.Schema.Name == "TaskRetryBodyChunk" {
			created++
			if created == 3 {
				tx.AddError(errors.New("injected snapshot failure"))
			}
		}
	}))
	_, err = model.SaveTaskRetryBody(context.Background(), storage)
	require.ErrorContains(t, err, "injected snapshot failure")
	created = 0
	c := taskSubmissionTestContext()
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewReader(bytes.Repeat([]byte("x"), (8<<20)+1)))
	defer common.CleanupBodyStorage(c)
	service.BindMediaRetry(c, &model.MediaRetryState{Version: 1, WindowMinutes: 10, MaxAttempts: 3})
	posts := 0
	_, taskErr := executeTaskSubmissionWith(c, &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}, ChannelMeta: &relaycommon.ChannelMeta{}}, func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *dto.TaskError) {
		posts++
		return nil, nil
	})
	require.NotNil(t, taskErr)
	assert.True(t, taskErr.LocalError)
	assert.Equal(t, "retry_snapshot_failed", taskErr.Code)
	assert.Zero(t, posts, "snapshot persistence must succeed before any upstream dispatch")
	require.NoError(t, db.Callback().Create().Remove("retry_chunk_failure"))
	var chunks int64
	require.NoError(t, db.Model(&model.TaskRetryBodyChunk{}).Count(&chunks).Error)
	assert.Zero(t, chunks, "failed snapshot insert rolls back every chunk")
	ref, err := model.SaveTaskRetryBody(context.Background(), storage)
	require.NoError(t, err)
	legacy.PrivateData.VideoRetry.Body, legacy.PrivateData.VideoRetry.BodyRef = nil, ref
	require.NoError(t, db.Save(&legacy).Error)
	legacy.Status = model.TaskStatusFailure
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register("retry_terminal_failure", func(tx *gorm.DB) { tx.AddError(errors.New("injected terminal failure")) }))
	won, err := legacy.UpdateWithStatus(model.TaskStatusSubmitted)
	require.ErrorContains(t, err, "injected terminal failure")
	assert.False(t, won)
	require.NoError(t, db.Callback().Update().Remove("retry_terminal_failure"))
	_, err = ref.Read(context.Background())
	require.NoError(t, err, "failed terminal write rolls back chunk deletion")
	won, err = legacy.UpdateWithStatus(model.TaskStatusSubmitted)
	require.NoError(t, err)
	require.True(t, won)
	_, err = ref.Read(context.Background())
	require.Error(t, err)
	orphan, err := model.SaveTaskRetryBody(context.Background(), storage)
	require.NoError(t, err)
	require.NoError(t, model.PruneTaskRetryBodies(context.Background(), time.Now().Unix()))
	_, err = orphan.Read(context.Background())
	require.NoError(t, err, "unexpired snapshot survives cleanup")
	require.NoError(t, model.PruneTaskRetryBodies(context.Background(), time.Now().Add(25*time.Hour).Unix()))
	_, err = orphan.Read(context.Background())
	require.Error(t, err, "abandoned snapshot expires")
}

func TestVideoTaskRetryCaptureExcludesBoundAndNonVideoRequests(t *testing.T) {
	oldRetry := common.RetryTimes
	common.RetryTimes = 3
	t.Cleanup(func() { common.RetryTimes = oldRetry })
	for _, path := range []string{"/v1/videos", "/v1/video/generations"} {
		t.Run(path, func(t *testing.T) {
			c := taskSubmissionTestContext()
			c.Request.URL.Path = path
			defer common.CleanupBodyStorage(c)
			retry, err := captureVideoTaskRetry(c, &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}})
			require.NoError(t, err)
			assert.NotNil(t, retry)
		})
	}
	for _, tc := range []struct {
		name string
		edit func(*gin.Context, *relaycommon.RelayInfo)
	}{
		{"locked channel", func(_ *gin.Context, info *relaycommon.RelayInfo) { info.LockedChannel = &model.Channel{Id: 7} }},
		{"origin task", func(_ *gin.Context, info *relaycommon.RelayInfo) { info.OriginTaskID = "original-video" }},
		{"token channel pin", func(c *gin.Context, _ *relaycommon.RelayInfo) {
			service.GetChannelConstraints(c).AddPin(dto.ChannelPin{ChannelId: 7, Source: dto.PinSourceToken})
		}},
		{"remix", func(c *gin.Context, _ *relaycommon.RelayInfo) { c.Request.URL.Path = "/v1/videos/video_original/remix" }},
		{"image", func(c *gin.Context, _ *relaycommon.RelayInfo) { c.Request.URL.Path = "/v1/images/generations" }},
		{"responses", func(c *gin.Context, _ *relaycommon.RelayInfo) {
			c.Set(pluginruntime.ContextKeyPinnedEndpoint, pluginruntime.PinnedEndpoint{Protocol: "openai_responses"})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := taskSubmissionTestContext()
			c.Request.URL.Path = "/v1/videos"
			info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
			tc.edit(c, info)
			retry, err := captureVideoTaskRetry(c, info)
			require.NoError(t, err)
			assert.Nil(t, retry)
		})
	}
}

func TestVideoTaskRetryEligibilityWindowAndBudget(t *testing.T) {
	previousRetry := common.RetryTimes
	common.RetryTimes = 3
	t.Cleanup(func() { common.RetryTimes = previousRetry })
	const accepted int64 = 1_700_000_000
	for _, tc := range []struct {
		name     string
		age      int64
		attempts int
		status   model.TaskStatus
		want     bool
	}{
		{"first accepted second", 0, 1, model.TaskStatusSubmitted, true},
		{"65 seconds eligible", 65, 1, model.TaskStatusInProgress, true},
		{"70 seconds inclusive", 70, 1, model.TaskStatusSubmitted, true},
		{"71 seconds expired", 71, 1, model.TaskStatusSubmitted, false},
		{"future timestamp", -1, 1, model.TaskStatusSubmitted, false},
		{"one remaining attempt", 2, 3, model.TaskStatusInProgress, true},
		{"initial attempts consume budget", 2, 4, model.TaskStatusSubmitted, false},
		{"already failed", 2, 1, model.TaskStatusFailure, false},
		{"already succeeded", 2, 1, model.TaskStatusSuccess, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task := &model.Task{Status: tc.status, PrivateData: model.TaskPrivateData{ChannelRetryPath: make([]string, tc.attempts), VideoRetry: &model.VideoTaskRetryState{Body: []byte(`{}`), AcceptedAt: accepted, Ready: true}}}
			assert.Equal(t, tc.want, canRetryVideoTask(task, &relaycommon.TaskInfo{Status: model.TaskStatusFailure}, accepted+tc.age))
			assert.False(t, canRetryVideoTask(task, &relaycommon.TaskInfo{Status: model.TaskStatusUnknown}, accepted+tc.age), "an uncertain poll cannot create another upstream job")
		})
	}
}

func TestVideoTaskRetryCaptureBoundedRequest(t *testing.T) {
	f := newVideoRetryTestFixture(t)
	previousRetry := common.RetryTimes
	common.RetryTimes = 3
	t.Cleanup(func() { common.RetryTimes = previousRetry })
	for _, size := range []int{8 << 20, (8 << 20) + 1} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			c := taskSubmissionTestContext()
			body := bytes.Repeat([]byte("x"), size)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewReader(body))
			defer common.CleanupBodyStorage(c)
			retry, err := captureVideoTaskRetry(c, &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}})
			require.NoError(t, err)
			require.NotNil(t, retry)
			if size > 8<<20 {
				require.NotNil(t, retry.BodyRef)
				stored, err := retry.BodyRef.Read(context.Background())
				require.NoError(t, err)
				assert.Equal(t, body, stored)
				require.NoError(t, model.DeleteTaskRetryBody(context.Background(), retry.BodyRef))
			} else {
				assert.Equal(t, body, retry.Body)
			}
			common.RetryTimes = 0
			retry, err = captureVideoTaskRetry(c, &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}})
			require.NoError(t, err)
			assert.Nil(t, retry)
			common.RetryTimes = 3
		})
	}
	var count int64
	require.NoError(t, f.db.Model(&model.TaskRetryBodyChunk{}).Count(&count).Error)
	assert.Zero(t, count)
	t.Run("gateway body limit still applies", func(t *testing.T) {
		previous := constant.MaxRequestBodyMB
		constant.MaxRequestBodyMB = 1
		t.Cleanup(func() { constant.MaxRequestBodyMB = previous })
		c := taskSubmissionTestContext()
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewReader(bytes.Repeat([]byte("x"), (1<<20)+1)))
		defer common.CleanupBodyStorage(c)
		info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}, ChannelMeta: &relaycommon.ChannelMeta{}}
		posts := 0
		_, taskErr := executeTaskSubmissionWith(c, info, func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *dto.TaskError) {
			posts++
			return nil, nil
		})
		require.NotNil(t, taskErr)
		assert.Equal(t, http.StatusRequestEntityTooLarge, taskErr.StatusCode)
		assert.Zero(t, posts)
	})
}

func TestVideoTaskRetryQuotaDatabase(t *testing.T) {
	db, dialect := openTaskDialectDatabase(t, &model.User{}, &model.Token{}, &model.Task{}, &model.UserSubscription{})
	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
	previousRedis, previousClient := common.RedisEnabled, common.RDB
	previousMaster := common.IsMasterNode
	t.Setenv("LOG_SQL_DSN", "")
	model.DB, model.LOG_DB = db, db
	common.SetDatabaseTypes(dialect, dialect)
	common.RedisEnabled = false
	common.IsMasterNode = false
	require.NoError(t, model.InitLogDB())
	common.IsMasterNode = previousMaster
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.SetDatabaseTypes(previousMain, previousLog)
		common.RedisEnabled, common.RDB = previousRedis, previousClient
		common.IsMasterNode = false
		require.NoError(t, model.InitLogDB())
		common.IsMasterNode = previousMaster
		model.LOG_DB = previousLogDB
		common.SetDatabaseTypes(previousMain, previousLog)
	})
	for index, tc := range []struct {
		name           string
		target         int
		walletShort    bool
		tokenShort     bool
		unlimited      bool
		subscription   bool
		subShort       bool
		stale          bool
		expiredToken   bool
		disabledRefund bool
		expiredSub     bool
		redisWallet    bool
		redisToken     bool
		persistFailure bool
		freeSource     bool
		imageFinal     bool
		wantError      string
	}{
		{name: "wallet difference", target: 150},
		{name: "unchanged reservation", target: 100},
		{name: "zero price", target: 0},
		{name: "free task cannot choose wallet implicitly", target: 150, freeSource: true, wantError: "no paid funding source"},
		{name: "wallet insufficient", target: 150, walletShort: true, wantError: "wallet quota insufficient"},
		{name: "token insufficient", target: 150, tokenShort: true, wantError: "token quota insufficient"},
		{name: "unlimited token", target: 150, unlimited: true},
		{name: "original subscription", target: 150, subscription: true},
		{name: "subscription insufficient", target: 150, subscription: true, subShort: true, wantError: "subscription quota insufficient"},
		{name: "stale claim", target: 150, stale: true, wantError: "claim is no longer current"},
		{name: "expired token", target: 150, expiredToken: true, wantError: "token is no longer usable"},
		{name: "refund disabled user and token", target: 0, disabledRefund: true},
		{name: "refund expired subscription", target: 0, subscription: true, expiredSub: true},
		{name: "unflushed wallet usage", target: 150, redisWallet: true, wantError: "wallet quota insufficient"},
		{name: "unflushed token usage compensates wallet", target: 150, redisToken: true, wantError: "token quota insufficient"},
		{name: "persistence failure rolls back all balances", target: 150, persistFailure: true, wantError: "injected task persistence failure"},
		{name: "stale image completion cannot charge", imageFinal: true, target: 150, stale: true, wantError: "claim is no longer current"},
		{name: "stale image completion cannot refund", imageFinal: true, target: 50, stale: true, wantError: "claim is no longer current"},
		{name: "image final difference", imageFinal: true, target: 150},
		{name: "image final cheaper", imageFinal: true, target: 50},
		{name: "image final usage exceeds wallet reservation", imageFinal: true, target: 150, walletShort: true},
		{name: "image final usage exceeds token reservation", imageFinal: true, target: 150, tokenShort: true},
		{name: "image final subscription difference", imageFinal: true, target: 150, subscription: true},
		{name: "image final usage with zero initial estimate", imageFinal: true, target: 150, freeSource: true},
		{name: "image final usage with unflushed wallet usage", imageFinal: true, target: 150, redisWallet: true},
		{name: "image final usage with unflushed token usage", imageFinal: true, target: 150, redisToken: true},
		{name: "image final failure rolls back balances", imageFinal: true, target: 150, persistFailure: true, wantError: "injected task persistence failure"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := model.User{Username: fmt.Sprintf("vretryquota_%d", index), AffCode: fmt.Sprintf("vretryquota_%d", index), Status: common.UserStatusEnabled, Quota: 200, AuthVersion: 1}
			if tc.walletShort {
				user.Quota = 20
			}
			if tc.disabledRefund {
				user.Status = common.UserStatusDisabled
			}
			require.NoError(t, db.Create(&user).Error)
			token := model.Token{UserId: user.Id, Name: "video retry quota test", Key: fmt.Sprintf("video-retry-quota-test-token-%d", index), Status: common.TokenStatusEnabled, ExpiredTime: -1, RemainQuota: 200, UsedQuota: 100}
			if tc.tokenShort {
				token.RemainQuota = 20
			}
			if tc.unlimited {
				token.UnlimitedQuota, token.RemainQuota = true, 0
			}
			if tc.expiredToken {
				token.ExpiredTime = time.Now().Add(-time.Minute).Unix()
			}
			if tc.disabledRefund {
				token.Status = common.TokenStatusDisabled
			}
			require.NoError(t, db.Create(&token).Error)
			task := model.Task{TaskID: fmt.Sprintf("video-retry-quota-%d", index), UserId: user.Id, TokenId: token.Id, Quota: 100, Status: model.TaskStatusInProgress,
				PrivateData: model.TaskPrivateData{BillingSource: service.BillingSourceWallet, TokenId: token.Id, UsageAccountingMode: model.TaskUsageAccountingFinal,
					VideoRetry: &model.VideoTaskRetryState{Ready: true, Submitting: true, Revision: 2}}}
			if tc.freeSource {
				task.Quota, task.PrivateData.BillingSource = 0, ""
			}
			initialQuota := task.Quota
			if tc.imageFinal {
				task.PrivateData.VideoRetry = nil
				task.PrivateData.PreConsumedQuota = initialQuota
				task.PrivateData.InternalAsync = true
				task.PrivateData.ImageRetry = &model.AsyncImageRetryState{}
				task.PrivateData.WorkerAttempts = 2
			}
			subscription := model.UserSubscription{UserId: user.Id, AmountTotal: 300, AmountUsed: 100, Status: "active", EndTime: time.Now().Add(time.Hour).Unix()}
			if tc.subscription {
				if tc.subShort {
					subscription.AmountTotal = 120
				}
				if tc.expiredSub {
					subscription.Status, subscription.EndTime = "expired", time.Now().Add(-time.Minute).Unix()
				}
				require.NoError(t, db.Create(&subscription).Error)
				task.PrivateData.BillingSource, task.PrivateData.SubscriptionId = service.BillingSourceSubscription, subscription.Id
			}
			require.NoError(t, db.Create(&task).Error)
			if tc.stale {
				if tc.imageFinal {
					task.PrivateData.WorkerAttempts--
				} else {
					task.PrivateData.VideoRetry.Revision--
				}
			}
			useRedis := tc.redisWallet || tc.redisToken || tc.persistFailure
			if useRedis {
				server := miniredis.RunT(t)
				client := redis.NewClient(&redis.Options{Addr: server.Addr()})
				common.RedisEnabled, common.RDB = true, client
				t.Cleanup(func() { common.RedisEnabled = false; require.NoError(t, client.Close()) })
				_, err := model.GetUserCache(user.Id)
				require.NoError(t, err)
				_, err = model.GetTokenByKey(token.Key, true)
				require.NoError(t, err)
				if tc.redisWallet {
					require.NoError(t, client.HIncrBy(context.Background(), fmt.Sprintf("user:%d", user.Id), "Quota", -180).Err())
				}
				if tc.redisToken {
					require.NoError(t, client.HIncrBy(context.Background(), "token:"+common.GenerateHMAC(token.Key), "RemainQuota", -180).Err())
				}
			}
			if tc.persistFailure {
				require.NoError(t, db.Callback().Update().Before("gorm:update").Register("video_retry_quota_failure", func(tx *gorm.DB) {
					if tx.Statement.Schema != nil && tx.Statement.Schema.Name == "Task" {
						tx.AddError(errors.New("injected task persistence failure"))
					}
				}))
				t.Cleanup(func() { require.NoError(t, db.Callback().Update().Remove("video_retry_quota_failure")) })
			}
			var err error
			if tc.imageFinal {
				err = service.AdjustTaskQuotaForFinalSettlement(context.Background(), &task, tc.target, "image retry completion")
			} else {
				err = model.SetVideoTaskRetryQuota(context.Background(), &task, tc.target)
			}
			wantQuota := tc.target
			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
				wantQuota = initialQuota
			} else {
				require.NoError(t, err)
			}
			delta := wantQuota - initialQuota
			var savedTask model.Task
			var savedUser model.User
			var savedToken model.Token
			require.NoError(t, db.First(&savedTask, task.ID).Error)
			require.NoError(t, db.First(&savedUser, user.Id).Error)
			require.NoError(t, db.First(&savedToken, token.Id).Error)
			assert.Equal(t, wantQuota, savedTask.Quota)
			assert.Equal(t, wantQuota, task.Quota)
			if tc.imageFinal {
				assert.Equal(t, initialQuota, savedTask.PrivateData.PreConsumedQuota, "completion keeps the reservation audit amount")
				assert.Equal(t, initialQuota, task.PrivateData.PreConsumedQuota)
			}
			assert.Equal(t, token.RemainQuota-delta, savedToken.RemainQuota)
			assert.Equal(t, token.UsedQuota+delta, savedToken.UsedQuota)
			assert.Zero(t, savedUser.UsedQuota, "retry reservation is not a second consumption")
			assert.Zero(t, savedUser.RequestCount)
			walletDelta := delta
			if tc.subscription {
				walletDelta = 0
				var savedSubscription model.UserSubscription
				require.NoError(t, db.First(&savedSubscription, subscription.Id).Error)
				assert.Equal(t, int64(100+delta), savedSubscription.AmountUsed)
			}
			assert.Equal(t, user.Quota-walletDelta, savedUser.Quota)
			if useRedis {
				cachedUser, err := model.GetUserCache(user.Id)
				require.NoError(t, err)
				cachedToken, err := model.GetTokenByKey(token.Key, false)
				require.NoError(t, err)
				wantUserCache, wantTokenCache := user.Quota-walletDelta, token.RemainQuota-delta
				if tc.redisWallet {
					wantUserCache -= 180
				}
				if tc.redisToken {
					wantTokenCache -= 180
				}
				assert.Equal(t, wantUserCache, cachedUser.Quota)
				assert.Equal(t, wantTokenCache, cachedToken.RemainQuota)
				assert.Equal(t, token.UsedQuota+delta, cachedToken.UsedQuota)
			}
		})
	}
}

func TestMediaRetryPolicyAndValidation(t *testing.T) {
	for _, tc := range []struct {
		settings string
		valid    bool
	}{
		{`{}`, true}, {`{"auto_switch_retry_window_minutes":1,"auto_switch_max_attempts":1}`, true},
		{`{"auto_switch_retry_window_minutes":120,"auto_switch_max_attempts":10}`, true},
		{`{"auto_switch_max_attempts":0}`, false}, {`{"auto_switch_max_attempts":11}`, false},
		{`{"auto_switch_max_attempts":1.5}`, false}, {`{"auto_switch_retry_window_minutes":121}`, false},
		{`{"auto_switch_retry_window_minutes":-1}`, false}, {`{"auto_switch_retry_window_minutes":""}`, false},
		{`{"auto_switch_max_attempts":null}`, false}, {`{"auto_switch_retry_window_minutes":null}`, false},
	} {
		t.Run(tc.settings, func(t *testing.T) {
			err := validateChannel(&model.Channel{Type: 1, OtherSettings: tc.settings}, false)
			if tc.valid {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
	now := time.Unix(1700000000, 0)
	state := &model.MediaRetryState{Version: 1, WindowMinutes: 10, MaxAttempts: 3}
	require.True(t, state.BeginAttempt(now))
	assert.Equal(t, 2, (service.RetryBudget{Media: state}).Remaining(0, 1, now), "channel budget overrides global zero")
	state.RecordFailure(7, "content_policy", "first wording")
	state.RecordFailure(7, "invalid_request", "different category")
	assert.Empty(t, state.Excluded)
	state.RecordFailure(7, "content_policy", "different moderation wording")
	assert.Equal(t, []int{7}, state.Excluded)
	data, err := common.Marshal(state)
	require.NoError(t, err)
	var resumed model.MediaRetryState
	require.NoError(t, common.Unmarshal(data, &resumed))
	require.True(t, resumed.BeginAttempt(now.Add(time.Minute)))
	assert.Equal(t, state.DeadlineMS, resumed.DeadlineMS)
	assert.Equal(t, []int{7}, resumed.Excluded)
	assert.Equal(t, 0, resumed.Remaining(now.Add(10*time.Minute)))
	require.True(t, resumed.BeginAttempt(now.Add(2*time.Minute)))
	assert.False(t, resumed.BeginAttempt(now.Add(3*time.Minute)))
	assert.Equal(t, "quota", resumed.RecordFailure(8, "", `{"error":{"code":"insufficient_quota","message":"moderation service"}}`), "structured code takes precedence over message")
	for _, path := range []string{"/v1/images/generations", "/v1/chat/completions"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, path, nil)
		common.SetContextKey(c, constant.ContextKeyChannelOtherSetting, kitdto.ChannelOtherSettings{AutoSwitchEnabled: true})
		service.InitializeMediaRetry(c, &relaycommon.RelayInfo{})
		if path == "/v1/images/generations" {
			require.NotNil(t, service.MediaRetry(c))
			assert.Equal(t, 3, service.MediaRetry(c).MaxAttempts)
		} else {
			assert.Nil(t, service.MediaRetry(c))
		}
	}
}

func TestMediaRetryVideoLifecycle(t *testing.T) {
	for _, executionID := range []string{"", "bridge-video-retry-0001"} {
		t.Run(fmt.Sprintf("guarded=%t", executionID != ""), func(t *testing.T) { testMediaRetryVideoLifecycle(t, executionID) })
	}
}

func testMediaRetryVideoLifecycle(t *testing.T, executionID string) {
	require.NoError(t, i18n.Init())
	t.Run("accepted success survives expired window", func(t *testing.T) {
		f := newVideoRetryTestFixture(t, true)
		task := f.submit(t, false, executionID)
		f.pollStatus[0] = model.TaskStatusSuccess
		task.PrivateData.MediaRetry.DeadlineMS = time.Now().Add(-time.Second).UnixMilli()
		won, err := task.UpdateWithStatus(task.Status)
		require.NoError(t, err)
		require.True(t, won)
		task = f.poll(t, f.load(t, task.TaskID))
		assert.Equal(t, model.TaskStatus(model.TaskStatusSuccess), task.Status)
		assert.Equal(t, service.TaskBillingStateSettled, task.PrivateData.BillingState)
		assert.EqualValues(t, 1, f.submitCalls[0].Load())
		assert.Zero(t, f.submitCalls[1].Load())
	})
	t.Run("immediate replacement failure preserves polling claim", func(t *testing.T) {
		f := newVideoRetryTestFixture(t, true)
		task := f.submit(t, false, executionID)
		from := task.Status
		task.Status = model.TaskStatusInProgress
		won, err := task.UpdateWithStatus(from)
		require.NoError(t, err)
		require.True(t, won)
		f.submitStatus = [2]string{model.TaskStatusFailure, model.TaskStatusFailure}
		task = f.poll(t, f.load(t, task.TaskID))
		assert.Equal(t, model.TaskStatus(model.TaskStatusFailure), task.Status)
		assert.Equal(t, service.TaskBillingStateRefunded, task.PrivateData.BillingState)
		assert.Equal(t, 3, task.PrivateData.MediaRetry.Attempts)
		assert.Len(t, task.PrivateData.MediaRetry.History, 3)
	})
	for _, tc := range []struct {
		name                       string
		limit, want                int
		single, moderation, expire bool
	}{
		{"single channel", 3, 3, true, false, false},
		{"two rounds", 4, 4, false, false, false},
		{"hard maximum and cooling fallback", 10, 10, false, false, false},
		{"one attempt", 1, 1, false, false, false},
		{"safety rejection stops before another channel", 10, 1, false, true, false},
		{"whole task deadline", 10, 1, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newVideoRetryTestFixture(t, true)
			common.RetryTimes = 0
			settings := kitdto.ChannelOtherSettings{AutoSwitchEnabled: true, AutoSwitchMaxAttempts: &tc.limit}
			f.channels[0].SetOtherSettings(settings)
			require.NoError(t, f.db.Model(&f.channels[0]).Update("settings", f.channels[0].OtherSettings).Error)
			if tc.single {
				require.NoError(t, f.db.Model(&model.Channel{}).Where("id = ?", f.channels[1].Id).Update("status", common.ChannelStatusManuallyDisabled).Error)
				require.NoError(t, f.db.Model(&model.Ability{}).Where("channel_id = ?", f.channels[1].Id).Update("enabled", false).Error)
			}
			f.pollStatus = [2]string{"FAILURE", "FAILURE"}
			f.pollReason = [2]string{"service_unavailable", "service_unavailable"}
			if tc.moderation {
				f.pollReason = [2]string{"content_policy rejected", "content_policy rejected"}
			}
			task := f.submit(t, false, executionID)
			require.NotNil(t, task.PrivateData.MediaRetry)
			assert.Equal(t, tc.limit, task.PrivateData.MediaRetry.MaxAttempts)
			deadline := task.PrivateData.MediaRetry.DeadlineMS
			if tc.expire {
				task.PrivateData.MediaRetry.DeadlineMS = time.Now().Add(-time.Second).UnixMilli()
				won, err := task.UpdateWithStatus(task.Status)
				require.NoError(t, err)
				require.True(t, won)
			}
			// Editing the channel cannot reset or shrink an accepted task's snapshot.
			f.channels[0].SetOtherSettings(kitdto.ChannelOtherSettings{AutoSwitchEnabled: true, AutoSwitchMaxAttempts: common.GetPointer(1)})
			require.NoError(t, f.db.Model(&f.channels[0]).Update("settings", f.channels[0].OtherSettings).Error)
			for range 11 {
				task = f.poll(t, f.load(t, task.TaskID))
				if task.Status == model.TaskStatusFailure {
					break
				}
			}
			assert.Equal(t, model.TaskStatus(model.TaskStatusFailure), task.Status)
			assert.EqualValues(t, tc.want, f.submitCalls[0].Load()+f.submitCalls[1].Load())
			assert.Equal(t, tc.want, task.PrivateData.MediaRetry.Attempts)
			if !tc.expire {
				assert.Equal(t, deadline, task.PrivateData.MediaRetry.DeadlineMS)
			}
			if tc.single {
				assert.Zero(t, f.submitCalls[1].Load())
			}
			if tc.moderation {
				assert.Zero(t, f.submitCalls[1].Load())
				assert.Equal(t, "safety_related_error", task.PrivateData.MediaRetry.StopReason)
			}
			var user model.User
			require.NoError(t, f.db.First(&user, f.user.Id).Error)
			assert.Equal(t, f.user.Quota, user.Quota, "exhausted task refunded exactly once")
		})
	}
}
