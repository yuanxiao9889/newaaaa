package controller

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVideoSubmissionPreparationErrorLog(t *testing.T) {
	db := setupAsyncImageWorkerTestDB(t)
	require.NoError(t, db.Create(&model.User{Id: 61, Username: "video-log-test"}).Error)
	var version string
	sql := "SELECT version()"
	if db.Dialector.Name() == "sqlite" {
		sql = "SELECT sqlite_version()"
	}
	require.NoError(t, model.LOG_DB.Raw(sql).Scan(&version).Error)
	t.Logf("log database %s, separate=%v", version, model.LOG_DB != db)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", nil)
	c.Set("id", 61)
	c.Set("expected_task_plugin_key", "mai-happywan")
	c.Set("original_model", "happywan")
	c.Set(common.RequestIdKey, "submission-test")
	common.SetContextKey(c, constant.ContextKeyChannelId, 353)
	common.SetContextKey(c, constant.ContextKeyRequestStartTime, time.Now().Add(-12*time.Second))
	common.SetContextKey(c, constant.ContextKeyChannelKey, "private-channel-key")
	d := newTaskPluginSubmitDiagnostics(c)
	rejection := &dto.TaskError{StatusCode: 400, Code: "plugin_request_invalid", LocalError: true,
		Message: "Invalid parameter: 无法读取参考视频时长。未提交生成，未扣费。检测编号 test-id https://private.invalid/a?token=secret private-channel-key"}
	d.failed("submit", "task_error", rejection, false)
	d.failed("submit", "task_error", rejection, true)
	d.failed("insert", "database_error", rejection, false)
	rejection.LocalError = false
	d.failed("submit", "task_error", rejection, false)
	rejection.LocalError = true
	constant.ErrorLogEnabled = false
	d.failed("submit", "task_error", rejection, false)
	var logs []model.Log
	require.NoError(t, model.LOG_DB.Where("user_id = ?", 61).Find(&logs).Error)
	require.Len(t, logs, 1)
	entry := logs[0]
	assert.Equal(t, model.LogTypeError, entry.Type)
	assert.Equal(t, 353, entry.ChannelId)
	assert.Equal(t, "submission-test", entry.RequestId)
	assert.Equal(t, "happywan", entry.ModelName)
	assert.Zero(t, entry.Quota)
	assert.GreaterOrEqual(t, entry.UseTime, 12)
	assert.Contains(t, entry.Content, "未提交生成")
	assert.Contains(t, entry.Other, "prepare_video_submission")
	for _, hidden := range []string{"private.invalid", "secret", "private-channel-key"} {
		assert.NotContains(t, entry.Content+entry.Other, hidden)
	}
}

func TestTaskPluginSubmitDiagnosticsArePluginOnlyAndDoNotLogPayloads(t *testing.T) {
	previousDebug := common.DebugEnabled
	common.DebugEnabled = true
	t.Cleanup(func() { common.DebugEnabled = previousDebug })

	var output bytes.Buffer
	common.LogWriterMu.Lock()
	previousWriter := gin.DefaultErrorWriter
	gin.DefaultErrorWriter = &output
	common.LogWriterMu.Unlock()
	t.Cleanup(func() {
		common.LogWriterMu.Lock()
		gin.DefaultErrorWriter = previousWriter
		common.LogWriterMu.Unlock()
	})

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/tasks/debug-plugin", nil)
	c.Set(common.RequestIdKey, "plugin-submit-request")
	info := &relaycommon.RelayInfo{
		OriginModelName: "safe-model",
		TaskRelayInfo:   &relaycommon.TaskRelayInfo{Action: "https://private-action.invalid/?key=hidden"},
	}

	newTaskPluginSubmitDiagnostics(c).start(info)
	assert.Empty(t, output.String())

	c.Set("expected_task_plugin_key", "debug-plugin")
	diagnostics := newTaskPluginSubmitDiagnostics(c)
	diagnostics.start(info)
	diagnostics.attemptSucceeded(1, &relay.TaskSubmitResult{
		UpstreamTaskID: "private-upstream-canary",
		TaskData:       []byte("private-task-data-canary"),
		ClientResponse: map[string]any{"secret": "private-client-response-canary"},
		Platform:       constant.TaskPlatform("debug-plugin"),
		Quota:          12,
	})
	task := &model.Task{
		TaskID:   "public-task-id",
		Platform: constant.TaskPlatform("debug-plugin"),
		Status:   model.TaskStatus("https://private-status.invalid/?key=hidden"),
		PrivateData: model.TaskPrivateData{
			UpstreamTaskID: "private-task-record-canary",
			ResultURL:      "https://private-url.invalid/result",
		},
	}
	diagnostics.insertStart(task)
	diagnostics.durable(task)
	diagnostics.complete(task, 12)

	logOutput := output.String()
	require.Contains(t, logOutput, "plugin-submit-request")
	assert.Contains(t, logOutput, `plugin="debug-plugin"`)
	assert.Contains(t, logOutput, `public_task_id="public-task-id"`)
	assert.Contains(t, logOutput, "task_data_bytes=24")
	assert.Contains(t, logOutput, "action_present=true")
	assert.Contains(t, logOutput, `status="unknown"`)
	for _, secret := range []string{
		"private-upstream-canary",
		"private-task-data-canary",
		"private-client-response-canary",
		"private-task-record-canary",
		"private-url.invalid",
		"private-action.invalid",
		"private-status.invalid",
		"key=hidden",
	} {
		assert.NotContains(t, logOutput, secret)
	}
}
