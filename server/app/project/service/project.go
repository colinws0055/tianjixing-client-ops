package service

import (
	"errors"
	"strings"

	"gorm.io/gorm"

	checklistsvc "tianjixing/client-ops/app/checklist/service"
	"tianjixing/client-ops/app/project/models"
	"tianjixing/client-ops/config"
)

// CreateProject 新建项目，状态初始为「进行中」，并在同一事务内生成交付清单。
//
// 清单生成失败则整个事务回滚，项目不落库。p.Forms 须已是规范化的逗号串。
// 新建项目无旧清单项可清，purgedFiles 恒为空，仍统一走提交后清理路径。
func CreateProject(db *gorm.DB, p *models.Project, createBy int) error {
	p.Status = models.StatusInProgress
	p.SetCreateBy(createBy)
	var purged []string
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(p).Error; err != nil {
			return err
		}
		var err error
		purged, err = checklistsvc.GenerateForProject(tx, p.ProjectId, strings.Split(p.Forms, ","))
		return err
	})
	if err != nil {
		return err
	}
	// 事务已提交：清理清旧带出的素材文件（新建项目通常为空名单）。
	checklistsvc.RemoveMaterialFiles(config.ExtConfig.Upload.Root(), purged)
	return nil
}

// UpdateProject 编辑项目。Status 不走这里，只能经 Transition 流转。
//
// 只有形态变化时才重新生成清单（清旧插新）。scope 为数据权限过滤，与通用 Update 一致。
// 形态变更触发清旧时，被删素材行对应的盘上文件在事务提交成功后清理
// （最终审查修复 1），文件删失败只记日志、不影响项目编辑结果。
func UpdateProject(db *gorm.DB, p *models.Project, updateBy int, scope func(*gorm.DB) *gorm.DB) error {
	var purged []string
	err := db.Transaction(func(tx *gorm.DB) error {
		var old models.Project
		if err := tx.Scopes(scope).Where("project_id = ?", p.ProjectId).First(&old).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrProjectNotFound
			}
			return err
		}
		res := tx.Model(&models.Project{}).Scopes(scope).
			Where("project_id = ?", p.ProjectId).
			Updates(map[string]any{
				"project_name": p.ProjectName,
				"customer_id":  p.CustomerId,
				"contract_id":  p.ContractId,
				"forms":        p.Forms,
				"owner":        p.Owner,
				"update_by":    updateBy,
			})
		if res.Error != nil {
			return res.Error
		}
		if old.Forms == p.Forms {
			return nil
		}
		var err error
		purged, err = checklistsvc.GenerateForProject(tx, p.ProjectId, strings.Split(p.Forms, ","))
		return err
	})
	if err != nil {
		return err
	}
	// 事务已提交：清理清旧带出的素材文件。
	checklistsvc.RemoveMaterialFiles(config.ExtConfig.Upload.Root(), purged)
	return nil
}
