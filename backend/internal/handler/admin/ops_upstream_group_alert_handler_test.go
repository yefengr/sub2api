package admin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newUpstreamGroupAlertTestRouter(handler *OpsHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/status/:group_id", handler.GetUpstreamGroupAlertStatus)
	router.POST("/test-email/:group_id", handler.SendUpstreamGroupAlertTestEmail)
	return router
}

func TestUpstreamGroupAlertHandlersRejectInvalidGroupID(t *testing.T) {
	handler := NewOpsHandler(&service.OpsService{})
	handler.SetEmailService(&service.EmailService{})
	router := newUpstreamGroupAlertTestRouter(handler)

	for _, path := range []string{"/status/invalid", "/test-email/0"} {
		response := httptest.NewRecorder()
		method := http.MethodGet
		if path == "/test-email/0" {
			method = http.MethodPost
		}
		router.ServeHTTP(response, httptest.NewRequest(method, path, nil))
		require.Equal(t, http.StatusBadRequest, response.Code)
	}
}

func TestSendUpstreamGroupAlertTestEmailRequiresGlobalRecipients(t *testing.T) {
	settings := newTestSettingRepo()
	opsService := service.NewOpsService(
		nil,
		settings,
		&config.Config{Ops: config.OpsConfig{Enabled: true}},
		nil, nil, nil, nil, nil, nil, nil, nil,
	)
	handler := NewOpsHandler(opsService)
	handler.SetEmailService(&service.EmailService{})
	router := newUpstreamGroupAlertTestRouter(handler)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/test-email/7", nil))

	require.Equal(t, http.StatusBadRequest, response.Code)
	require.Contains(t, response.Body.String(), "请先在运维监控中启用告警邮件并配置收件人")
}
