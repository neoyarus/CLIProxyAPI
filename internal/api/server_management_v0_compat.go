package api

import "github.com/gin-gonic/gin"

// registerLegacyManagementCompatRoutes keeps the two retired /v0/management
// endpoints that T3 Code's CLIProxyAPI hub integration still calls to read
// account usage: it lists credentials with GET auth-files and asks for each
// Claude account's usage through POST api-call. Both use the same handlers as
// their /v8/management equivalents (GET credentials, POST requests/api-call).
// The rest of the retired v0 surface stays removed.
func (s *Server) registerLegacyManagementCompatRoutes(mgmt *gin.RouterGroup) {
	mgmt.GET("/auth-files", s.mgmt.ListAuthFiles)
	mgmt.POST("/api-call", s.mgmt.APICall)
}
