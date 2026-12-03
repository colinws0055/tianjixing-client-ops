package service

import (
	"errors"
	"mime/multipart"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	checklistmodels "tianjixing/client-ops/app/checklist/models"
	checklistservice "tianjixing/client-ops/app/checklist/service"
	"tianjixing/client-ops/app/collect/models"
	projectmodels "tianjixing/client-ops/app/project/models"
	uploadmodels "tianjixing/client-ops/app/upload/models"
)

// 有效期天数边界（PRD §6.2：默认 14 天，范围 1–90）。
const (
	DefaultExpireDays = 14
	MinExpireDays     = 1
	MaxExpireDays     = 90
	// codeGenAttempts 撞码换码的最大尝试次数（含首次）。
	codeGenAttempts = 5
)

var (
	// ErrInvalidCode 凭码无效或已失效：不存在、已撤销、已过期共用同一
	// 哨兵错误，对外同一文案，不向外部访问者泄露失效细节（PRD §7）。
	ErrInvalidCode = errors.New("凭码无效或已失效")
	// ErrCodeGenRetryExhausted 撞码换码重试用尽（8 位去易混字符集 31^8
	// 的空间里连撞 5 次，实际是天文概率，报错兜底即可）。
	ErrCodeGenRetryExhausted = errors.New("凭码生成失败，请重试")
	// ErrLinkNotFound 链接不存在或已撤销（内部管理接口）。
	ErrLinkNotFound = errors.New("链接不存在或已撤销")
)

// CodeGenerator 生成一个凭码。抽出为类型便于测试注入固定序列（撞码重试）。
type CodeGenerator func() (string, error)

// CreateLink 为项目生成一条收集链接：凭码服务端生成，撞 code 唯一索引
// 时换码重试（≤5 次）；days 缺省（0）按 14 天计，取值范围 1–90 由调用方
//（内部 handler）校验；ExpireAt = now + days；初始状态启用。
// 项目归属校验也由调用方以 project 表数据权限 scope 前置完成，
// 与清单补项（AddItem）同口径。
func CreateLink(db *gorm.DB, projectId, days, createBy int, gen CodeGenerator) (*models.CollectLink, error) {
	if days == 0 {
		days = DefaultExpireDays
	}
	link := &models.CollectLink{
		ProjectId: projectId,
		ExpireAt:  time.Now().AddDate(0, 0, days),
		Status:    models.LinkStatusEnabled,
	}
	link.SetCreateBy(createBy)
	for attempt := 0; attempt < codeGenAttempts; attempt++ {
		code, err := gen()
		if err != nil {
			return nil, err
		}
		link.Code = code
		err = db.Create(link).Error
		if err == nil {
			return link, nil
		}
		if !isCodeDuplicate(err) {
			return nil, err
		}
	}
	return nil, ErrCodeGenRetryExhausted
}

// isCodeDuplicate 判断插入失败是否为 code 唯一索引冲突。
// 生产 MySQL 按 *mysql.MySQLError 1062 结构化判断；sqlite（本包测试）报
// "UNIQUE constraint failed"，按串识别——collect_link 上唯一索引只有
// code 一个，不会误判别的冲突。
func isCodeDuplicate(err error) bool {
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 {
		return true
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// VerifyItem verify 回执里的清单项。
type VerifyItem struct {
	ItemId   int    `json:"itemId"`
	ItemName string `json:"itemName"`
	Status   string `json:"status"`
}

// VerifyResult verify 回执：项目与交付清单（含收集状态）。
type VerifyResult struct {
	ProjectId   int          `json:"projectId"`
	ProjectName string       `json:"projectName"`
	Items       []VerifyItem `json:"items"`
}

// VerifyCode 校验凭码并回项目与清单（F10 外发通道的公开验码）。
//
// 有效 = 存在 + 状态启用 + now 早于 ExpireAt（到期时刻即失效）。
// 三种失效与项目已不存在共用 ErrInvalidCode：对外不泄露是哪一种。
func VerifyCode(db *gorm.DB, code string, now time.Time) (*VerifyResult, error) {
	var link models.CollectLink
	if err := db.Where("code = ?", code).First(&link).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidCode
		}
		return nil, err
	}
	if link.Status != models.LinkStatusEnabled || !now.Before(link.ExpireAt) {
		return nil, ErrInvalidCode
	}
	var p projectmodels.Project
	if err := db.Where("project_id = ?", link.ProjectId).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// 项目已不存在：对外视同凭码失效，不泄露项目细节。
			return nil, ErrInvalidCode
		}
		return nil, err
	}
	var items []checklistmodels.ChecklistItem
	if err := db.Where("project_id = ?", link.ProjectId).
		Order("sort asc").Order("id asc").Find(&items).Error; err != nil {
		return nil, err
	}
	out := &VerifyResult{
		ProjectId:   p.ProjectId,
		ProjectName: p.ProjectName,
		Items:       make([]VerifyItem, 0, len(items)),
	}
	for _, it := range items {
		out.Items = append(out.Items, VerifyItem{
			ItemId:   it.Id,
			ItemName: it.ItemName,
			Status:   it.Status,
		})
	}
	return out, nil
}

// UploadForCode 外发通道上传：校验凭码有效 + 清单项属于该链接的项目
// （否则 ErrInvalidCode，与凭码失效同文案，不泄露清单结构），然后复用
// ArchiveFile 原子归档（FOR UPDATE 行锁 + 落盘 + 素材行 + 状态置「已收集」）。
//
// collect 通道 uploader=0（ArchiveFile 据此把 material_file.uploader_id 与
// create_by 均写 0）：外发通道无内部操作人（R2 计划裁决），凭码本身就是
// 本次上传的全部授权凭据。
func UploadForCode(db *gorm.DB, code string, itemId int, fh *multipart.FileHeader, root string, now time.Time) error {
	res, err := VerifyCode(db, code, now)
	if err != nil {
		return err
	}
	var item checklistmodels.ChecklistItem
	if err := db.Where("id = ? AND project_id = ?", itemId, res.ProjectId).First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidCode
		}
		return err
	}
	return checklistservice.ArchiveFile(db, itemId, fh, root, uploadmodels.ChannelCollect, 0)
}

// RevokeLink 撤销收集链接：仅启用中的链接可撤销，置 Status=已撤销。
// scope 为 collect_link 表数据权限过滤（与列表接口一致），nil 表示不过滤
// （service 层测试用）；已撤销或不存在按 ErrLinkNotFound 回。
func RevokeLink(db *gorm.DB, id, updateBy int, scope func(*gorm.DB) *gorm.DB) error {
	q := db.Model(&models.CollectLink{}).
		Where("id = ? AND status = ?", id, models.LinkStatusEnabled)
	if scope != nil {
		q = q.Scopes(scope)
	}
	res := q.Updates(map[string]any{
		"status":    models.LinkStatusRevoked,
		"update_by": updateBy,
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrLinkNotFound
	}
	return nil
}
