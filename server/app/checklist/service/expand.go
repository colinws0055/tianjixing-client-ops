package service

import (
	"gorm.io/gorm"

	"tianjixing/client-ops/app/checklist/models"
)

// Expand 把形态集合展开为清单项：按 models.FormOrder 的形态顺序从
// checklist_template_item 读各形态模板项，同项名只保留一次（取先出现形态），
// 同形态内按 Sort（并列时按 Id）排序。
//
// 模板以表为准（后台可经 /v1/checklist-template 维护），修改模板只影响
// 之后新生成的项目清单，已生成项目的 checklist_item 不受影响。
// 未知形态与空集合不产生任何项。
func Expand(db *gorm.DB, forms []string) ([]models.ChecklistItem, error) {
	want := make(map[string]bool, len(forms))
	for _, f := range forms {
		want[f] = true
	}

	seen := make(map[string]bool)
	var items []models.ChecklistItem
	for _, f := range models.FormOrder {
		if !want[f] {
			continue
		}
		var templates []models.ChecklistTemplateItem
		if err := db.Where("form = ?", f).Order("sort asc").Order("id asc").Find(&templates).Error; err != nil {
			return nil, err
		}
		for _, t := range templates {
			if seen[t.ItemName] {
				continue
			}
			seen[t.ItemName] = true
			// Status 显式置「未收集」：GORM Create 对空串字段会插零值 ''，
			// 绕过列默认值，不显式赋值则迁移的 DEFAULT 对生成路径无效。
			items = append(items, models.ChecklistItem{
				ItemName: t.ItemName,
				Form:     t.Form,
				Sort:     len(items) + 1,
				Status:   models.StatusPending,
			})
		}
	}
	return items, nil
}

// GenerateForProject 建项目钩子：按形态展开并写入 checklist_item。
//
// 幂等策略为「清旧插新」：先物理删除该项目已有的清单项，再插入展开结果，
// 因此同一项目重复调用不会产生重复行。清单项是生成物而非业务档案，故不走软删除。
// 清旧时连带物理删除被删项的 material_file 行（R2-4）：素材是清单项的从属物，
// 项目形态变更不应留下指向已删项的孤儿素材。
// 模板读取与清旧插新共用同一事务句柄，保证展开依据与写入的一致性。
// 写入的清单项显式置「未收集」（Expand 构造时已置，这里再兜底一次，
// 防御未来 Expand 产出变化时落库空串绕过列默认值）。
//
// 返回被清旧的素材落盘文件名（storedName）：本函数经常运行在调用方的
// 外层事务内（CreateProject/UpdateProject，GORM 嵌套事务用 SAVEPOINT，
// 提交由最外层完成），这里无法知道事务何时提交，文件清理只能由拥有
// 提交权的一方在提交成功后执行——调用方拿到名单后自行调
// removeMaterialFiles(root, names)。
func GenerateForProject(db *gorm.DB, projectId int, forms []string) (purgedFiles []string, err error) {
	err = db.Transaction(func(tx *gorm.DB) error {
		items, err := Expand(tx, forms)
		if err != nil {
			return err
		}
		// 先取将被清旧的清单项 id：连带清理要在删项前知道删的是谁。
		var oldIds []int
		if err := tx.Unscoped().Model(&models.ChecklistItem{}).
			Where("project_id = ?", projectId).Pluck("id", &oldIds).Error; err != nil {
			return err
		}
		if err := purgeItemMaterials(tx, oldIds, &purgedFiles); err != nil {
			return err
		}
		if err := tx.Unscoped().Where("project_id = ?", projectId).Delete(&models.ChecklistItem{}).Error; err != nil {
			return err
		}
		for i := range items {
			items[i].ProjectId = projectId
			items[i].Status = models.StatusPending
		}
		if len(items) == 0 {
			return nil
		}
		return tx.Create(&items).Error
	})
	if err != nil {
		return nil, err
	}
	return purgedFiles, nil
}
