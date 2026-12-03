package dto

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"tianjixing/client-ops/app/alert/models"
	"tianjixing/client-ops/common/dto"
)

// RuleSearch 提醒规则列表查询，支持按事件类型与启停状态过滤。
type RuleSearch struct {
	dto.Pagination `search:"-"`
	Type           string `form:"type" search:"type:exact;column:type;table:alert_rule"`
	Status         int    `form:"status" search:"type:exact;column:status;table:alert_rule"`
}

func (m *RuleSearch) GetNeedSearch() interface{} {
	return *m
}

func (m *RuleSearch) Bind(ctx *gin.Context) error {
	log := api.GetRequestLogger(ctx)
	err := ctx.ShouldBind(m)
	if err != nil {
		log.Errorf("Bind error: %s", err)
	}
	return err
}

// RuleControl 提醒规则新增与编辑。
type RuleControl struct {
	Id             int    `json:"id"`
	Type           string `json:"type" validate:"required"`
	Days           string `json:"days" validate:"required"`
	UsageThreshold int    `json:"usageThreshold"`
	Webhook        string `json:"webhook"`
	Status         int    `json:"status"`
}

func (s *RuleControl) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

// ToModel 校验提醒配置并转为模型。事件类型仅限四种扫描器已实现的值；
// 非用量类的阈值无业务意义，统一存 0；启停状态仅允许 1（启用）或
// 2（停用），其余值（含缺省 0）拒绝，防止落库成不可解释的第三态。
func (s *RuleControl) ToModel() (*models.AlertRule, error) {
	switch s.Type {
	case models.TypeResourceExpire, models.TypeUsageThreshold, models.TypeAkExpire, models.TypeAnnualFeeExpire:
	default:
		return nil, fmt.Errorf("事件类型不合法: %q", s.Type)
	}
	if err := ValidateDays(s.Days); err != nil {
		return nil, err
	}
	if err := ValidateWebhook(s.Webhook); err != nil {
		return nil, err
	}
	if s.Status != models.RuleStatusEnabled && s.Status != models.RuleStatusDisabled {
		return nil, errors.New("启停状态仅允许 1（启用）或 2（停用）")
	}
	threshold := 0
	if s.Type == models.TypeUsageThreshold {
		if s.UsageThreshold < 1 || s.UsageThreshold > 10000000 {
			return nil, errors.New("用量阈值必填且范围为 1–10000000 元")
		}
		threshold = s.UsageThreshold
	}
	return &models.AlertRule{
		Id:             s.Id,
		Type:           s.Type,
		Days:           s.Days,
		UsageThreshold: threshold,
		Webhook:        s.Webhook,
		Status:         s.Status,
	}, nil
}

// ValidateDays 校验提前量为严格递增的整数 JSON 数组，元素范围 0–365；
// 严格递增同时拒绝重复值与乱序值。
func ValidateDays(s string) error {
	var days []int
	if err := json.Unmarshal([]byte(s), &days); err != nil {
		return fmt.Errorf("提前量必须是整数 JSON 数组: %w", err)
	}
	if days == nil {
		return errors.New("提前量必须是整数 JSON 数组")
	}
	for i, day := range days {
		if day < 0 || day > 365 {
			return fmt.Errorf("提前量元素 %d 超出 0–365 范围", day)
		}
		if i > 0 && day <= days[i-1] {
			return errors.New("提前量必须严格递增且不得重复")
		}
	}
	return nil
}

// ValidateWebhook 空串表示未配置；非空仅接受 http:// 或 https:// 前缀。
func ValidateWebhook(s string) error {
	if s == "" || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return nil
	}
	return errors.New("Webhook 必须以 http:// 或 https:// 开头")
}

// RuleById 按 id 查详情/删除，继承 dto.ObjectById 的 Bind 与 GetId。
type RuleById struct {
	dto.ObjectById
}
