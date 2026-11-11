package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"

	"github.com/gin-gonic/gin"
)

// registerAuthzRoutes mounts the authorization API under its own /authz
// namespace. GET /authz/me returns the permission schema plus the caller's
// effective capabilities for any signed-in user; GET /authz/catalog returns
// the full role baselines used by the administrator permission editor.
func registerAuthzRoutes(apiRouter *gin.RouterGroup) {
	authzRoute := apiRouter.Group("/authz")
	authzRoute.GET("/me", middleware.UserAuth(), controller.GetMyPermissions)

	adminRoute := authzRoute.Group("")
	adminRoute.Use(middleware.AdminAuth())
	adminRoute.GET("/catalog", controller.GetPermissionCatalog)
}
