package controller

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func canvasFixture(t *testing.T) *gin.Engine {
	t.Helper()
	setupSecurityEnrollmentTest(t)
	oldMail, oldAuto, oldSecure := common.EmailVerificationEnabled, constant.GenerateDefaultToken, common.SessionCookieSecure
	common.EmailVerificationEnabled, constant.GenerateDefaultToken, common.SessionCookieSecure = true, false, true
	t.Cleanup(func() {
		common.EmailVerificationEnabled, constant.GenerateDefaultToken, common.SessionCookieSecure = oldMail, oldAuto, oldSecure
	})
	r := gin.New()
	r.POST("/register", CanvasRegister)
	r.POST("/claim", CanvasClaim)
	r.POST("/exchange", middleware.SessionCookieOriginGuard(), CanvasExchange)
	return r
}

func TestCanvasRegistrationBrowser(t *testing.T) {
	r := canvasFixture(t)
	const address = "canvas@example.com"
	common.RegisterVerificationCodeWithKey(address, "105843", common.EmailVerificationPurpose)
	t.Cleanup(func() { common.DeleteKey(address, common.EmailVerificationPurpose) })
	register := func(code string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "https://example.com/register", strings.NewReader(`{"email":"canvas@example.com","username":"canvas-new","verification_code":"`+code+`","password":"example-only-123"}`))
		req.Header.Set("X-Canvas-Port", "51026")
		r.ServeHTTP(w, req)
		return w
	}
	require.NotContains(t, register("incorrect").Body.String(), "ticket")
	result := register("105843")
	var registration struct {
		Success bool
		Data    struct{ Ticket string }
	}
	require.NoError(t, common.Unmarshal(result.Body.Bytes(), &registration))
	require.True(t, registration.Success, result.Body.String())
	ticket := registration.Data.Ticket
	require.Len(t, ticket, 64)
	require.Empty(t, result.Result().Cookies())
	assert.NotContains(t, register("105843").Body.String(), "ticket")
	claim := func(origin string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "https://example.com/claim", strings.NewReader("ticket="+ticket))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", origin)
		r.ServeHTTP(w, req)
		return w
	}
	assert.Equal(t, 403, claim("https://other.invalid").Code)
	handoff := claim("http://127.0.0.1:51026")
	require.Equal(t, 303, handoff.Code)
	target, err := url.Parse(handoff.Header().Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, "/sign-in", target.Path)
	assert.NotContains(t, target.String(), ticket)
	cookies := handoff.Result().Cookies()
	require.Len(t, cookies, 1)
	cookie := cookies[0]
	assert.True(t, cookie.Secure && cookie.HttpOnly && cookie.SameSite == http.SameSiteStrictMode)
	assert.NotContains(t, target.String(), cookie.Value)
	exchange := func(origin string, proof *http.Cookie, existing bool) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "https://example.com/exchange", strings.NewReader(`{"canvas":"`+target.Query().Get("canvas")+`"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		if proof != nil {
			req.AddCookie(proof)
		}
		if existing {
			req.AddCookie(&http.Cookie{Name: service.RefreshCookieName, Value: "other"})
		}
		r.ServeHTTP(w, req)
		return w
	}
	const site = "https://example.com"
	assert.Equal(t, 403, exchange("https://other.invalid", cookie, false).Code)
	assert.Equal(t, 409, exchange(site, cookie, true).Code)
	assert.NotContains(t, exchange(site, nil, false).Body.String(), "access_token")
	assert.NotContains(t, exchange(site, claim("http://127.0.0.1:51027").Result().Cookies()[0], false).Body.String(), "access_token")
	ok := exchange(site, cookie, false)
	require.Contains(t, ok.Body.String(), "access_token")
	assert.Contains(t, ok.Body.String(), "canvas-new")
	assert.NotContains(t, ok.Body.String(), "example-only")
	assert.NotContains(t, exchange(site, cookie, false).Body.String(), "access_token")
	var sessions int64
	require.NoError(t, model.DB.Model(&model.UserSession{}).Where("login_method = ?", "canvas_registration").Count(&sessions).Error)
	assert.EqualValues(t, 1, sessions)
}

func TestRegistrationBurstCountsCommittedWebAndCanvasAccounts(t *testing.T) {
	r := canvasFixture(t)
	r.POST("/web", Register)
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	prev, enabled, writer := common.RDB, common.RedisEnabled, gin.DefaultErrorWriter
	var warnings bytes.Buffer
	common.RDB, common.RedisEnabled, gin.DefaultErrorWriter = client, true, &warnings
	t.Cleanup(func() {
		common.RDB, common.RedisEnabled, gin.DefaultErrorWriter = prev, enabled, writer
		_ = client.Close()
	})
	register := func(path, name, code string) bool {
		body, err := common.Marshal(map[string]string{
			"username": name, "email": name + "@example.org", "verification_code": code, "password": "fixture-only-pass",
		})
		require.NoError(t, err)
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", path, bytes.NewReader(body))
		req.Header.Set("X-Canvas-Port", "51026")
		r.ServeHTTP(w, req)
		var response struct{ Success bool }
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &response))
		return response.Success
	}
	for _, name := range []string{"test-a", "test-b", "test-c"} {
		email := name + "@example.org"
		common.RegisterVerificationCodeWithKey(email, "123456", common.EmailVerificationPurpose)
		t.Cleanup(func() { common.DeleteKey(email, common.EmailVerificationPurpose) })
	}
	require.False(t, register("/web", "test-a", "wrong"))
	require.True(t, register("/web", "test-a", "123456"))
	require.False(t, register("/web", "test-a", "123456"))
	require.True(t, register("/register", "test-b", "123456"))
	assert.NotContains(t, warnings.String(), "[signup_burst]")
	require.True(t, register("/web", "test-c", "123456"))
	assert.Equal(t, 1, strings.Count(warnings.String(), "[signup_burst]"))
	assert.Contains(t, warnings.String(), "same_source")
	alerts, err := service.RegistrationAlerts()
	require.NoError(t, err)
	require.Len(t, alerts, 1)
	filter := model.AuditLogFilter{Category: model.AuditCategorySystem, Action: service.RegistrationAlertAction}
	rows, total, err := model.GetAuditLogs(filter, 0, 10, common.RoleAdminUser)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, rows, 1)
	assert.Empty(t, rows[0].Ip)
	assert.Empty(t, rows[0].UserAgent)
	assert.Equal(t, "system", rows[0].Username)
	assert.Equal(t, "registration.burst", rows[0].Action)
	content, err := common.Marshal(rows[0].Other)
	require.NoError(t, err)
	assert.NotContains(t, string(content), "@example.org")
	assert.NotContains(t, string(content), "123456")
	filter.SelfView = true
	_, total, err = model.GetAuditLogs(filter, 0, 10, common.RoleRootUser)
	require.NoError(t, err)
	assert.Zero(t, total)
	assert.Equal(t, 3, alerts[0].SameSource)
	assert.Equal(t, 3, alerts[0].Threshold)
	for _, sensitive := range []string{"@example.org", "192.0.2.1", "123456", "fixture-only-pass"} {
		assert.NotContains(t, warnings.String(), sensitive)
	}
}

func TestRegistrationRiskSettings(t *testing.T) {
	setupSecurityEnrollmentTest(t)
	old := common.OptionMap
	common.OptionMap = map[string]string{}
	t.Cleanup(func() { common.OptionMap = old })
	r := gin.New()
	r.GET("/rules", GetRegistrationRisk)
	r.PUT("/rules", SaveRegistrationRisk)
	r.PUT("/legacy", UpdateOption)
	r.GET("/protected", middleware.RootAuth(), GetRegistrationRisk)
	r.PUT("/protected", middleware.RootAuth(), SaveRegistrationRisk)
	request := func(method, url string, payload any) *httptest.ResponseRecorder {
		raw, err := common.Marshal(payload)
		require.NoError(t, err)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, url, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}
	start := service.RegistrationRiskRules()
	next := start
	next.SameSource = 6
	next.Cooldown = 15
	body := gin.H{"previous": start, "rules": next}
	for _, method := range []string{"GET", "PUT"} {
		w := request(method, "/protected", body)
		assert.NotContains(t, w.Body.String(), "same_source")
		assert.NotContains(t, w.Body.String(), `"success":true`)
	}
	w := request("PUT", "/legacy", gin.H{"key": service.RegistrationRiskKey, "value": "{}"})
	assert.Contains(t, w.Body.String(), `"success":false`)
	invalid := next
	invalid.MultipleSources = 1
	assert.Equal(t, 400, request("PUT", "/rules", gin.H{"previous": start, "rules": invalid}).Code)
	assert.Equal(t, start, service.RegistrationRiskRules())
	w = request("PUT", "/rules", body)
	require.Contains(t, w.Body.String(), `"success":true`)
	var persisted model.Option
	require.NoError(t, model.DB.Where(&model.Option{Key: service.RegistrationRiskKey}).First(&persisted).Error)
	var stored service.RegistrationRules
	require.NoError(t, common.UnmarshalJsonStr(persisted.Value, &stored))
	assert.Equal(t, next, stored)
	assert.Equal(t, 409, request("PUT", "/rules", body).Code)
	var response struct {
		Data struct{ Rules service.RegistrationRules }
	}
	require.NoError(t, common.Unmarshal(request("GET", "/rules", nil).Body.Bytes(), &response))
	assert.Equal(t, next, response.Data.Rules)
}

func TestCanvasRegistrationRedis(t *testing.T) {
	server := miniredis.RunT(t)
	prev, enabled := common.RDB, common.RedisEnabled
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	common.RDB, common.RedisEnabled = client, true
	t.Cleanup(func() { common.RDB, common.RedisEnabled = prev, enabled; _ = client.Close() })
	proof := func() string {
		ticket := service.IssueCanvasGrant(t.Context(), 13, 5, "origin")
		require.NotEmpty(t, ticket)
		return service.CanvasDigest("origin:" + ticket)
	}
	expired := proof()
	server.FastForward(time.Minute)
	_, ok := service.TakeCanvasGrant(t.Context(), expired)
	assert.False(t, ok)
	valid := proof()
	results := make(chan bool, 2)
	for range 2 {
		go func() {
			g, ok := service.TakeCanvasGrant(t.Context(), valid)
			results <- ok && g.UserID == 13 && g.AuthVersion == 5
		}()
	}
	assert.NotEqual(t, <-results, <-results)
}

func TestCanvasRegistrationRespectsAuthenticationPolicy(t *testing.T) {
	r := canvasFixture(t)
	var user model.User
	require.NoError(t, model.DB.Where("username = ?", "enrollment-user").First(&user).Error)
	exchange := func(version int64) string {
		const origin = "http://127.0.0.1:51026"
		ticket := service.IssueCanvasGrant(t.Context(), user.Id, version, origin)
		require.NotEmpty(t, ticket)
		proof := service.CanvasDigest(origin + ":" + ticket)
		req := httptest.NewRequest("POST", "https://example.com/exchange", strings.NewReader(`{"canvas":"`+service.CanvasDigest(proof)+`"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "https://example.com")
		req.AddCookie(&http.Cookie{Name: canvasCookieName(), Value: proof})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Body.String()
	}
	assert.NotContains(t, exchange(user.AuthVersion+1), "access_token")
	require.NoError(t, model.DB.Create(&model.TwoFA{UserId: user.Id, Secret: "JBSWY3DPEHPK3PXP", IsEnabled: true}).Error)
	challenge := exchange(user.AuthVersion)
	assert.Contains(t, challenge, "require_verification")
	assert.NotContains(t, challenge, "access_token")
	require.NoError(t, model.DB.Model(&user).Update("status", common.UserStatusDisabled).Error)
	disabled := exchange(user.AuthVersion)
	assert.NotContains(t, disabled, "access_token")
	assert.NotContains(t, disabled, "require_verification")
}

func TestCanvasRegistrationUnavailable(t *testing.T) {
	oldMail, oldLogin, oldTurnstile := common.EmailVerificationEnabled, common.PasswordLoginEnabled, common.TurnstileCheckEnabled
	t.Cleanup(func() {
		common.EmailVerificationEnabled, common.PasswordLoginEnabled, common.TurnstileCheckEnabled = oldMail, oldLogin, oldTurnstile
	})
	common.EmailVerificationEnabled, common.PasswordLoginEnabled, common.TurnstileCheckEnabled = true, true, false
	require.True(t, canvasRegistrationAvailable())
	common.TurnstileCheckEnabled = true
	assert.False(t, canvasRegistrationAvailable())
	common.TurnstileCheckEnabled, common.EmailVerificationEnabled = false, false
	assert.False(t, canvasRegistrationAvailable())
	common.EmailVerificationEnabled, common.PasswordLoginEnabled = true, false
	assert.False(t, canvasRegistrationAvailable())
}
