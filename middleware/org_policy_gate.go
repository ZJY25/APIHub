package middleware

import (
	"errors"
	"net/http"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service/authz"

	"github.com/gin-gonic/gin"
)

// OrgPolicyGate invalidates API keys whose compiled organization snapshot no
// longer matches the live policy. The fast path performs no database query: it
// compares the packed version carried by the key with the in-memory snapshot.
// A mismatch reloads the organization state once, rejects a disabled unit or a
// removed project member, and writes the refreshed snapshot back to the key.
func OrgPolicyGate() gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenID := c.GetInt("token_id")
		if tokenID <= 0 {
			c.Next()
			return
		}
		userID := c.GetInt("id")
		projectID := c.GetInt("token_project_id")
		whitelist := authz.UnmarshalModelWhitelist(c.GetString("token_model_whitelist"))

		if authz.LiveOrgVersion(userID, projectID) != c.GetInt64("token_org_version") {
			policy, err := authz.CompileOrgPolicy(userID, projectID, whitelist)
			if err != nil {
				writeOrgPolicyError(c, err)
				return
			}
			if err := model.UpdateOrgPolicySnapshot(tokenID, c.GetString("token_key"),
				policy.Version, authz.MarshalModelWhitelist(policy.ModelWhitelist)); err != nil {
				common.SysLog(common.LogText("failed to refresh token org policy snapshot: %s", err.Error()))
			}
			c.Set("token_org_version", policy.Version)
			whitelist = policy.ModelWhitelist
		}

		if len(whitelist) > 0 {
			modelRequest, shouldSelectChannel, err := getModelRequest(c)
			if err == nil && modelRequest != nil && shouldSelectChannel && modelRequest.Model != "" &&
				!slices.Contains(whitelist, modelRequest.Model) {
				abortWithOpenAiMessage(c, http.StatusForbidden,
					i18n.T(c, i18n.MsgOrgModelNotAllowed, map[string]any{"Model": modelRequest.Model}),
					types.ErrorCodeAccessDenied)
				return
			}
		}
		c.Next()
	}
}

func writeOrgPolicyError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, authz.ErrOrgUnitDisabled):
		abortWithOpenAiMessage(c, http.StatusForbidden, i18n.T(c, i18n.MsgOrgUnitDisabled), types.ErrorCodeAccessDenied)
	case errors.Is(err, authz.ErrProjectMemberRequired):
		abortWithOpenAiMessage(c, http.StatusForbidden, i18n.T(c, i18n.MsgOrgProjectMembershipRequired), types.ErrorCodeAccessDenied)
	case errors.Is(err, model.ErrProjectDisabled):
		abortWithOpenAiMessage(c, http.StatusForbidden, i18n.T(c, i18n.MsgOrgProjectClosed), types.ErrorCodeAccessDenied)
	default:
		common.SysLog(common.LogText("failed to reload org policy: %s", err.Error()))
		abortWithOpenAiMessage(c, http.StatusInternalServerError,
			common.TranslateMessage(c, i18n.MsgDatabaseError), types.ErrorCodeAccessDenied)
	}
}
