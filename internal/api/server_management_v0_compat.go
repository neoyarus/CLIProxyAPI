package api

import "github.com/gin-gonic/gin"

// registerLegacyManagementCompatRoutes keeps the four retired /v0/management
// endpoints that T3 Code's CLIProxyAPI hub integration still calls. They use the
// same handlers as their /v8/management equivalents:
//
//	GET  auth-files         credentials              list accounts
//	GET  auth-files/models  credentials/models       which models an account serves
//	POST api-call           requests/api-call        read an account's usage
//	POST reset-quota        routing/cooldown/reset   clear a cooldown after a redeemed reset
//
// The rest of the retired v0 surface stays removed. Drop this once T3 Code calls v8
// (pingdotgg/t3code#55686).
func (s *Server) registerLegacyManagementCompatRoutes(mgmt *gin.RouterGroup) {
	mgmt.GET("/auth-files", s.mgmt.ListAuthFiles)
	mgmt.GET("/auth-files/models", s.mgmt.GetAuthFileModels)
	mgmt.POST("/api-call", s.mgmt.APICall)
	mgmt.POST("/reset-quota", s.mgmt.ResetQuota)
}
