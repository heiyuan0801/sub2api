package handler

import (
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// A passkey proof is valid only on this admin session and for financial changes.
// It must never mint a login token or unlock unrelated administrative actions.
func fundsSession(c *gin.Context) (int64, string, bool) {
	sub, ok := middleware.GetAuthSubjectFromContext(c)
	sid := c.GetString(middleware.ContextKeySessionID)
	role, _ := middleware.GetUserRoleFromContext(c)
	if role != service.RoleAdmin || !ok || sub.UserID <= 0 || sid == "" || c.GetString("auth_method") != "jwt" {
		middleware.AbortWithError(c, 403, "SESSION_REQUIRED", "Sign in again with an administrator account")
		return 0, "", false
	}
	return sub.UserID, sid, true
}

func (h *TotpHandler) RequireFundsProof(c *gin.Context) {
	uid, sid, ok := fundsSession(c)
	if !ok {
		return
	}
	for _, key := range []string{sid, "funds:" + sid} {
		valid, err := h.totpService.HasStepUpGrant(c.Request.Context(), uid, key)
		if err != nil {
			middleware.AbortWithError(c, 503, "STEP_UP_UNAVAILABLE", "Verification unavailable")
			return
		}
		if valid {
			c.Next()
			return
		}
	}
	middleware.AbortWithError(c, 403, "STEP_UP_REQUIRED", "Confirm with an authenticator or passkey")
}
func (h *PasskeyHandler) BeginFunds(c *gin.Context) {
	uid, sid, ok := fundsSession(c)
	if !ok || !h.requirePasskeysEnabled(c) {
		return
	}
	assertion, token, err := h.passkeys.BeginVerification(c.Request.Context(), uid, "funds:"+sid)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, passkeyOptionsResponse{SessionToken: token, Options: assertion})
}
func (h *PasskeyHandler) FinishFunds(t *TotpHandler) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid, sid, ok := fundsSession(c)
		if !ok || !h.requirePasskeysEnabled(c) {
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 65536)
		req, ok := bindPasskeyFinishRequest(c)
		if !ok {
			return
		}
		key := "funds:" + sid
		_, err := h.passkeys.FinishVerification(c.Request.Context(), req.SessionToken, cloneRequestWithJSON(c.Request, req.Credential), uid, key)
		if response.ErrorFrom(c, err) {
			return
		}
		if err = t.totpService.GrantVerifiedFundsSession(c.Request.Context(), uid, sid, 5*time.Minute); err != nil {
			response.Error(c, 503, "Verification unavailable")
			return
		}
		response.Success(c, gin.H{"verified": true})
	}
}
