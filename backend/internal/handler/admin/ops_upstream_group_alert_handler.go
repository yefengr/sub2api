package admin

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// GetUpstreamGroupAlertStatus 返回分组当前可评估的额度与倍率指标。
func (h *OpsHandler) GetUpstreamGroupAlertStatus(c *gin.Context) {
	if h.opsService == nil {
		response.Error(c, http.StatusServiceUnavailable, "Ops service not available")
		return
	}
	groupID, ok := parseUpstreamAlertGroupID(c)
	if !ok {
		return
	}
	metrics, available := h.opsService.GetUpstreamGroupMetrics(c.Request.Context(), groupID)
	if !available {
		response.Success(c, gin.H{"available": false, "group_id": groupID})
		return
	}
	response.Success(c, gin.H{"available": true, "metrics": metrics})
}

// SendUpstreamGroupAlertTestEmail 使用全局 Ops 告警收件人发送测试邮件。
func (h *OpsHandler) SendUpstreamGroupAlertTestEmail(c *gin.Context) {
	if h.opsService == nil || h.emailService == nil {
		response.Error(c, http.StatusServiceUnavailable, "Email service not available")
		return
	}
	groupID, ok := parseUpstreamAlertGroupID(c)
	if !ok {
		return
	}
	config, err := h.opsService.GetEmailNotificationConfig(c.Request.Context())
	if err != nil || config == nil || !config.Alert.Enabled || len(config.Alert.Recipients) == 0 {
		response.BadRequest(c, "请先在运维监控中启用告警邮件并配置收件人")
		return
	}

	subject := fmt.Sprintf("[Sub2API] 分组 #%d 上游额度与倍率预警测试", groupID)
	body := fmt.Sprintf("<p>这是一封上游额度与倍率预警测试邮件。</p><p>分组 ID：%d</p><p>发送时间：%s</p>", groupID, html.EscapeString(time.Now().Format(time.RFC3339)))
	sent := 0
	for _, recipient := range config.Alert.Recipients {
		to := strings.TrimSpace(recipient)
		if to == "" {
			continue
		}
		ctx, cancel := contextWithEmailTimeout(c.Request.Context())
		err := h.emailService.SendEmail(ctx, to, subject, body)
		cancel()
		if err != nil {
			response.Error(c, http.StatusBadGateway, "发送测试邮件失败")
			return
		}
		sent++
	}
	response.Success(c, gin.H{"sent": sent})
}

func parseUpstreamAlertGroupID(c *gin.Context) (int64, bool) {
	groupID, err := strconv.ParseInt(strings.TrimSpace(c.Param("group_id")), 10, 64)
	if err != nil || groupID <= 0 {
		response.BadRequest(c, "Invalid group ID")
		return 0, false
	}
	return groupID, true
}

func contextWithEmailTimeout(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, 30*time.Second)
}
