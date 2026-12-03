package service

import (
	"errors"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/checklist/models"
	projectmodels "tianjixing/client-ops/app/project/models"
)

// ErrProjectNotFound 目标项目不存在（或已软删、无权操作）。
// 文案与 project/service.ErrProjectNotFound 一致；不复用那个变量是因
// project/service 依赖本包（GenerateForProject/MissingItems），反向引用会成环。
var ErrProjectNotFound = errors.New("项目不存在或无权操作")

// AddItem 手工补一项清单（PRD §6.2「可增删改，模板为准」）：
// 初始状态固定「未收集」，此后只能经收集/确认流转改变。
//
// 落库前以 project 表 scope 校验目标项目归属：项目不存在或数据范围外视同
// 不存在（ErrProjectNotFound），不产生孤儿清单行。projectScope 为项目表的
// 数据权限过滤（与项目编辑接口同键），区别于本包其余函数的 checklist_item
// 表 scope。item 须已通过 DTO 校验（projectId/itemName/form 已核）。
func AddItem(db *gorm.DB, item *models.ChecklistItem, createBy int, projectScope func(*gorm.DB) *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var p projectmodels.Project
		if err := tx.Scopes(projectScope).Where("project_id = ?", item.ProjectId).First(&p).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrProjectNotFound
			}
			return err
		}
		item.Status = models.StatusPending
		item.SetCreateBy(createBy)
		return tx.Create(item).Error
	})
}

// UpdateItem 编辑清单项的项名与排序；status 不在此，只能经确认接口流转。
//
// scope 为数据权限过滤，与列表接口一致：数据范围外的项视同不存在（ErrItemNotFound）。
func UpdateItem(db *gorm.DB, item *models.ChecklistItem, updateBy int, scope func(*gorm.DB) *gorm.DB) error {
	res := db.Model(&models.ChecklistItem{}).Scopes(scope).
		Where("id = ?", item.Id).
		Updates(map[string]any{
			"item_name": item.ItemName,
			"sort":      item.Sort,
			"update_by": updateBy,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrItemNotFound
	}
	return nil
}

// DeleteItem 物理删除清单项：清单项是生成物而非业务档案，与 GenerateForProject
// 的清旧策略一致，不走软删除。素材是清单项的从属物，同一事务内连带物理删除
// 其 material_file 行（R2-4），事务提交成功后清理 uploads/ 下对应的落盘文件
// （最终审查修复 1：此前只删行不删文件，UUID 文件名在行删掉后无法再定位，
// 每次删除都泄漏磁盘孤儿文件）。
//
// scope 为数据权限过滤，与列表接口一致：数据范围外的项视同不存在（ErrItemNotFound）。
// root 为素材落盘根目录（config.ExtConfig.Upload.Root()），由 handler 层传入。
func DeleteItem(db *gorm.DB, itemId int, scope func(*gorm.DB) *gorm.DB, root string) error {
	var storedNames []string
	err := db.Transaction(func(tx *gorm.DB) error {
		res := tx.Unscoped().Scopes(scope).
			Where("id = ?", itemId).Delete(&models.ChecklistItem{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrItemNotFound
		}
		return purgeItemMaterials(tx, []int{itemId}, &storedNames)
	})
	if err != nil {
		return err
	}
	// 事务已提交：清文件删失败只记日志，不影响删除结果。
	RemoveMaterialFiles(root, storedNames)
	return nil
}
