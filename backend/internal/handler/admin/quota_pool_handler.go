package admin

import (
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type QuotaPoolHandler struct {
	service *service.QuotaPoolService
}

func NewQuotaPoolHandler(quotaPoolService *service.QuotaPoolService) *QuotaPoolHandler {
	return &QuotaPoolHandler{service: quotaPoolService}
}

type quotaPoolRequest struct {
	Name             string  `json:"name"`
	Platform         string  `json:"platform"`
	CredentialSource string  `json:"credential_source"`
	SourceAccountID  *int64  `json:"source_account_id"`
	ProbeBaseURL     *string `json:"probe_base_url"`
	ProbeAPIKey      string  `json:"probe_api_key"`
	QuotaSource      string  `json:"quota_source"`
	TotalLimit       float64 `json:"total_limit"`
	Enabled          *bool   `json:"enabled"`
}

type bindAccountQuotaPoolRequest struct {
	QuotaPoolID *int64 `json:"quota_pool_id"`
}

func (h *QuotaPoolHandler) List(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	items, total, err := h.service.List(c.Request.Context(), c.Query("platform"), c.Query("search"), page, pageSize)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, sanitizeQuotaPools(items), int64(total), page, pageSize)
}

func (h *QuotaPoolHandler) Get(c *gin.Context) {
	id, ok := parseQuotaPoolID(c)
	if !ok {
		return
	}
	pool, err := h.service.Get(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, sanitizeQuotaPool(pool))
}

func (h *QuotaPoolHandler) Create(c *gin.Context) {
	var req quotaPoolRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	pool, err := h.service.Create(c.Request.Context(), service.QuotaPoolCreateInput{
		Name: strings.TrimSpace(req.Name), Platform: strings.TrimSpace(req.Platform),
		CredentialSource: strings.TrimSpace(req.CredentialSource), SourceAccountID: req.SourceAccountID,
		ProbeBaseURL: req.ProbeBaseURL, ProbeAPIKey: req.ProbeAPIKey,
		QuotaSource: strings.TrimSpace(req.QuotaSource), TotalLimit: req.TotalLimit,
		Enabled: enabled,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Created(c, sanitizeQuotaPool(pool))
}

func (h *QuotaPoolHandler) Update(c *gin.Context) {
	id, ok := parseQuotaPoolID(c)
	if !ok {
		return
	}
	var req quotaPoolRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	name := strings.TrimSpace(req.Name)
	credentialSource := strings.TrimSpace(req.CredentialSource)
	quotaSource := strings.TrimSpace(req.QuotaSource)
	pool, err := h.service.Update(c.Request.Context(), id, service.QuotaPoolUpdateInput{
		Name: &name, CredentialSource: &credentialSource, SourceAccountID: &req.SourceAccountID,
		ProbeBaseURL: &req.ProbeBaseURL, ProbeAPIKey: &req.ProbeAPIKey, QuotaSource: &quotaSource,
		TotalLimit: &req.TotalLimit, Enabled: req.Enabled,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, sanitizeQuotaPool(pool))
}

func (h *QuotaPoolHandler) Delete(c *gin.Context) {
	id, ok := parseQuotaPoolID(c)
	if !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), id); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "Quota pool deleted successfully"})
}

func (h *QuotaPoolHandler) Probe(c *gin.Context) {
	id, ok := parseQuotaPoolID(c)
	if !ok {
		return
	}
	pool, err := h.service.Probe(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, sanitizeQuotaPool(pool))
}

func (h *QuotaPoolHandler) BindAccount(c *gin.Context) {
	accountID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || accountID <= 0 {
		response.BadRequest(c, "Invalid account ID")
		return
	}
	var req bindAccountQuotaPoolRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	if err := h.service.BindAccount(c.Request.Context(), accountID, req.QuotaPoolID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"quota_pool_id": req.QuotaPoolID})
}

func (h *QuotaPoolHandler) GetGroupSummary(c *gin.Context) {
	groupID, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || groupID <= 0 {
		response.BadRequest(c, "Invalid group ID")
		return
	}
	summary, err := h.service.GetGroupSummary(c.Request.Context(), groupID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, summary)
}

func parseQuotaPoolID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid quota pool ID")
		return 0, false
	}
	return id, true
}

func sanitizeQuotaPools(items []*service.QuotaPool) []*service.QuotaPool {
	for _, item := range items {
		sanitizeQuotaPool(item)
	}
	return items
}

func sanitizeQuotaPool(pool *service.QuotaPool) *service.QuotaPool {
	if pool != nil {
		pool.ProbeAPIKeyEncrypted = ""
	}
	return pool
}
