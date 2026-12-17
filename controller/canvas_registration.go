package controller

import (
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
)

func canvasRegistrationAvailable() bool {
	legal := system_setting.GetLegalSettings()
	return common.RegisterEnabled && common.PasswordRegisterEnabled && common.PasswordLoginEnabled &&
		common.EmailVerificationEnabled && !common.TurnstileCheckEnabled &&
		legal.UserAgreement == "" && legal.PrivacyPolicy == ""
}

func CanvasVerification(c *gin.Context) {
	var req struct{ Email string }
	if !canvasRegistrationAvailable() || common.DecodeJson(c.Request.Body, &req) != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	sendRegistrationCode(c, req.Email)
}

const canvasLoopback = "http://127.0.0.1:"

func canvasOrigin(port string) string {
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n < 1024 || strconv.FormatUint(n, 10) != port {
		return ""
	}
	return canvasLoopback + port
}

func CanvasRegister(c *gin.Context) {
	origin := canvasOrigin(c.GetHeader("X-Canvas-Port"))
	if !canvasRegistrationAvailable() || origin == "" {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	registerAccount(c, origin)
}

func finishCanvasRegistration(c *gin.Context, user *model.User, origin string) {
	// Registration is already committed. If the ticket store is unavailable,
	// leave the account usable and let the client offer ordinary sign-in.
	var ticket string
	if user.Email != "" && canvasRegistrationAvailable() {
		ticket = service.IssueCanvasGrant(c.Request.Context(), user.Id, user.AuthVersion, origin)
	}
	common.ApiSuccess(c, gin.H{"ticket": ticket})
}

func canvasCookieName() string {
	if common.SessionCookieSecure {
		return "__Host-canvas-registration"
	}
	return "canvas-registration"
}

func setCanvasCookie(c *gin.Context, proof string, age int) {
	http.SetCookie(c.Writer, &http.Cookie{Name: canvasCookieName(), Value: proof, Path: "/", MaxAge: age,
		Secure: common.SessionCookieSecure, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

// Only the local page opened by the desktop can submit the ticket from the
// exact origin bound at registration. A shared link cannot sign a visitor in.
// Do not create a session on this cross-site POST: Strict cookies are absent.
func CanvasClaim(c *gin.Context) {
	setAuthNoStore(c)
	origin := c.GetHeader("Origin")
	if len(c.Request.Header.Values("Origin")) != 1 || origin == "" ||
		canvasOrigin(strings.TrimPrefix(origin, canvasLoopback)) != origin || c.ContentType() != "application/x-www-form-urlencoded" {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	ticket := c.PostForm("ticket")
	if b, err := hex.DecodeString(ticket); err != nil || len(b) != 32 {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	proof := service.CanvasDigest(origin + ":" + ticket)
	setCanvasCookie(c, proof, int(service.CanvasGrantTTL.Seconds()))
	c.Header("Referrer-Policy", "no-referrer")
	c.Redirect(http.StatusSeeOther, "/sign-in?canvas="+service.CanvasDigest(proof))
}

func CanvasExchange(c *gin.Context) {
	setAuthNoStore(c)
	proof, err := c.Cookie(canvasCookieName())
	var req struct{ Canvas string }
	if err != nil || len(proof) != 64 || c.ContentType() != "application/json" ||
		common.DecodeJson(c.Request.Body, &req) != nil || req.Canvas != service.CanvasDigest(proof) ||
		!common.PasswordLoginEnabled || common.TurnstileCheckEnabled {
		common.ApiErrorT(c, "Login flow expired. Please sign in again.")
		return
	}
	existing, _ := c.Cookie(service.RefreshCookieName)
	switchSID := c.GetHeader("X-Canvas-Switch")
	if sid, ok := service.RefreshTokenSID(existing); existing != "" && (!ok || sid != switchSID) || existing == "" && switchSID != "" {
		c.AbortWithStatus(http.StatusConflict)
		return
	}
	grant, ok := service.TakeCanvasGrant(c.Request.Context(), proof)
	setCanvasCookie(c, "", -1)
	if !ok {
		common.ApiErrorT(c, "Login flow expired. Please sign in again.")
		return
	}
	user, err := model.GetUserById(grant.UserID, false)
	if err != nil || user.Status != common.UserStatusEnabled || user.AuthVersion != grant.AuthVersion || user.Role != common.RoleCommonUser {
		common.ApiErrorT(c, "Login flow expired. Please sign in again.")
		return
	}
	if existing != "" {
		if err := service.RevokeByRefreshToken(existing, switchSID, "logout"); err != nil {
			writeAuthSessionError(c, err)
			return
		}
		service.ClearRefreshCookie(c)
	}
	c.Set("login_method", "canvas_registration")
	setupLogin(user, nil, c)
}
