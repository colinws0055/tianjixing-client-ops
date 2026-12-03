package service

import (
	"errors"
	"fmt"
	"mime/multipart"
	"os"
	"path/filepath"
	"unicode/utf8"

	log "github.com/go-admin-team/go-admin-core/v2/logger"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"tianjixing/client-ops/app/checklist/models"
	uploadmodels "tianjixing/client-ops/app/upload/models"
	uploadservice "tianjixing/client-ops/app/upload/service"
)

// ErrOriginalNameTooLong 原始文件名超出 material_file.original_name 列宽。
// 类别化文案，不回显原始文件名（原始名是用户输入，进错误文案等于把它再广播一遍）。
var ErrOriginalNameTooLong = errors.New("文件名过长")

// maxOriginalName 原始文件名长度上限，与列定义 gorm:"size:255" 对齐。
// VARCHAR(255) 按字符计（utf8mb4），故数 rune 而不是字节——中文文件名
// 不会因字节膨胀被误伤。
const maxOriginalName = 255

// ArchiveFile 把一份资料归档到清单项（F10）：内部代录、外发凭码收集、
// 客户端小程序三条通道共用的原子操作。
//
// 纯归档：不做数据权限校验——权限/归属由各调用方前置完成（内部 handler 用
// 数据权限 scope 查清单项；收集页校验凭码与归属；客户端校验客户归属），
// 查到后带 itemId 调本函数。channel 取 upload/models 的 Channel* 常量；
// uploader 按通道解释（internal 为内部用户 ID，miniapp/collect 为客户联系人 ID）。
//
// 事务内依次：FOR UPDATE 行锁读清单项 → upload/service.Save 落盘（白名单/
// 大小/UUID 重命名）→ 插 material_file → 更新清单项状态。状态映射为
// 「未收集/已收集」→「已收集」、「已确认」→ 回落「已收集」（重传更正，
// 需重新确认）；三个起点都归到「已收集」，故状态列为无条件更新。
// 不写 update_by：上传者已记在 material_file 的 uploader_id/create_by，
// 外部通道的上传者是客户联系人，写进 checklist_item.update_by 语义错位。
//
// 行锁贯穿落盘全程（First 在 Save 之前，锁持有到事务提交）：并发的
// DeleteItem 事务会阻塞到归档提交，其连带清理随后能看到已提交的素材行
// 并清掉；反向时序（删除先提交）下 First 直接落空返回 ErrItemNotFound，
// 连盘都不落。不用 Update 的 RowsAffected==0 判断兜并发：go-sql-driver
// 默认不含 CLIENT_FOUND_ROWS，「已收集→已收集」同值更新在 MySQL 上
// RowsAffected 为 0，按 0 判失败会把重传已收集项误判成失败（sqlite 测
// 不出这个方言差异）。sqlite 不支持行级锁，glebarez/sqlite 方言静默丢弃
// FOR 子句，行为退化为无锁（单机测试库可接受，生产走 MySQL）。
//
// 回滚补偿：落盘成功而事务失败时删除已落盘文件，不留孤儿文件；文件名
// 超长与清单项不存在在落盘之前就被拒，根本不写盘。
func ArchiveFile(db *gorm.DB, itemId int, fh *multipart.FileHeader, root, channel string, uploader int) error {
	if utf8.RuneCountInString(fh.Filename) > maxOriginalName {
		return fmt.Errorf("%w（上限 %d 字符）", ErrOriginalNameTooLong, maxOriginalName)
	}

	storedName := ""
	err := db.Transaction(func(tx *gorm.DB) error {
		var item models.ChecklistItem
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", itemId).First(&item).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrItemNotFound
			}
			return err
		}
		name, size, err := uploadservice.Save(root, fh)
		if err != nil {
			return err
		}
		storedName = name

		mf := uploadmodels.MaterialFile{
			ChecklistItemId: itemId,
			OriginalName:    fh.Filename,
			StoredName:       name,
			Size:             size,
			Channel:          channel,
			UploaderId:       uploader,
		}
		// internal 通道两者同源；CreateBy 是数据权限过滤的挂点，必须随行写入。
		mf.SetCreateBy(uploader)
		if err := tx.Create(&mf).Error; err != nil {
			return err
		}
		// 无条件更新、不检查 RowsAffected：go-sql-driver 默认不含
		// CLIENT_FOUND_ROWS，「已收集→已收集」同值更新在 MySQL 上
		// RowsAffected 为 0，按 0 判失败会误拒重传；并发删除由 First
		// 的行锁兜住，不靠这里的行数。
		return tx.Model(&models.ChecklistItem{}).
			Where("id = ?", itemId).
			Update("status", models.StatusCollected).Error
	})
	if err != nil {
		if storedName != "" {
			// 落盘成功而事务失败：删掉已落盘文件。补偿失败并入原错误返回
			// （errors.Join 不影响 errors.Is 匹配原错误），不静默吞掉孤儿文件。
			if rerr := os.Remove(filepath.Join(root, storedName)); rerr != nil && !os.IsNotExist(rerr) {
				return errors.Join(err, fmt.Errorf("清理已落盘文件失败: %w", rerr))
			}
		}
		return err
	}
	return nil
}

// purgeItemMaterials 连带物理删除清单项的 material_file 行：素材是清单项的
// 从属物，清单项被物理删除时一并清走，不留孤儿素材。Unscoped 保证连
// 软删行也清干净。DeleteItem 与 GenerateForProject 的清旧路径共用。
//
// 删行前把 storedName 收进 names（调用方在事务提交成功后按它清理盘上
// 文件——文件名是 UUID，行删掉后没有任何机制能再定位它，不带走名单
// 就只能留下孤儿文件）。
func purgeItemMaterials(tx *gorm.DB, itemIds []int, names *[]string) error {
	if len(itemIds) == 0 {
		return nil
	}
	if names != nil {
		var rows []uploadmodels.MaterialFile
		if err := tx.Unscoped().Where("checklist_item_id IN ?", itemIds).
			Find(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			*names = append(*names, r.StoredName)
		}
	}
	return tx.Unscoped().Where("checklist_item_id IN ?", itemIds).
		Delete(&uploadmodels.MaterialFile{}).Error
}

// RemoveMaterialFiles 事务提交成功后删除盘上的素材文件（最终审查修复 1）。
//
// 数据库行与磁盘文件分属两个系统，无法做原子删除，顺序上先提交行删除、
// 再清文件：文件删失败只记 ERROR，不回滚也不报错——回滚已提交的事务既
// 做不到也不该做（行已删是业务事实），孤儿文件泄漏只是磁盘占用，重于
// 丢弃业务结果。文件不存在（os.IsNotExist）视为已清理，不报错（幂等）。
// 导出供 project/service 在其外层事务提交后调用（GenerateForProject 只
// 能返回文件名单，提交权在调用方手里）。
func RemoveMaterialFiles(root string, names []string) {
	if root == "" || len(names) == 0 {
		return
	}
	for _, name := range names {
		if name == "" {
			continue
		}
		if err := os.Remove(filepath.Join(root, name)); err != nil && !os.IsNotExist(err) {
			log.Errorf("[Checklist] 连带清理素材文件失败（root=%s name=%s，需人工清理）: %v", root, name, err)
		}
	}
}
