package service

import (
	"errors"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/cloud/models"
	"tianjixing/client-ops/app/cloud/service/dto"
	cdto "tianjixing/client-ops/common/dto"
)

// ErrAccountNotFound 云账号不存在（或已软删、数据范围外）。
var ErrAccountNotFound = errors.New("云账号不存在或无权操作")

// CreateAccount 建立云账号（F12）：AK/SK 先经 AES-GCM 加密再落库。
// 明文只在本次调用栈内存在，之后即弃；SQL 里出现的只有密文与末 4 位，
// 因此任何层级的 SQL 日志都带不出明文（PRD §5/§7）。
func CreateAccount(db *gorm.DB, account *models.CloudAccount, akPlain, skPlain string, enc *Encryptor, createBy int) error {
	if enc == nil {
		return errors.New("加密器未初始化")
	}
	if err := seal(account, akPlain, skPlain, enc); err != nil {
		return err
	}
	account.SetCreateBy(createBy)
	return db.Create(account).Error
}

// seal 加密 AK/SK 并填入密文列与末 4 位明文尾巴。
func seal(account *models.CloudAccount, akPlain, skPlain string, enc *Encryptor) error {
	akCipher, err := enc.Encrypt(akPlain)
	if err != nil {
		return err
	}
	skCipher, err := enc.Encrypt(skPlain)
	if err != nil {
		return err
	}
	account.AkCipher = akCipher
	account.SkCipher = skCipher
	account.AkTail = akTail(akPlain)
	return nil
}

// akTail 取 AK 末 4 位（短于 4 位取整串）——后台展示的唯一明文（PRD §5）。
func akTail(ak string) string {
	if len(ak) <= 4 {
		return ak
	}
	return ak[len(ak)-4:]
}

// UpdateAccount 编辑元数据，可选重置 AK/SK：fields.ResetAK/ResetSK 同时
// 非空时重新加密落库（enc 须非 nil），同时为空时不碰密文列（计划裁决）。
//
// scope 为 cloud_account 表数据权限过滤，与列表接口一致：数据范围外的
// 行视同不存在（ErrAccountNotFound）。
func UpdateAccount(db *gorm.DB, fields *dto.AccountUpdateFields, enc *Encryptor, updateBy int, scope func(*gorm.DB) *gorm.DB) error {
	// 可空时间列：非 nil 拆值写入，nil 显式写 NULL（避免 typed-nil 挂到驱动）。
	var expireVal any
	if fields.ExpireAt != nil {
		expireVal = *fields.ExpireAt
	}
	updates := map[string]any{
		"purpose":   fields.Purpose,
		"expire_at": expireVal,
		"status":    fields.Status,
		"update_by": updateBy,
	}
	if fields.ResetAK != "" || fields.ResetSK != "" {
		if enc == nil {
			return errors.New("加密器未初始化")
		}
		akCipher, err := enc.Encrypt(fields.ResetAK)
		if err != nil {
			return err
		}
		skCipher, err := enc.Encrypt(fields.ResetSK)
		if err != nil {
			return err
		}
		updates["ak_cipher"] = akCipher
		updates["sk_cipher"] = skCipher
		updates["ak_tail"] = akTail(fields.ResetAK)
	}
	res := db.Model(&models.CloudAccount{}).Scopes(scope).
		Where("id = ?", fields.Id).Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrAccountNotFound
	}
	return nil
}

// ListAccounts 脱敏列表：customerId 过滤（0=全部）+ 数据权限 scope + 分页。
// 返回物理隔离的 AccountItem——密文列不出本层。
func ListAccounts(db *gorm.DB, req *dto.AccountSearch, scope func(*gorm.DB) *gorm.DB) ([]dto.AccountItem, int64, error) {
	var rows []models.CloudAccount
	var count int64
	err := db.Model(&models.CloudAccount{}).
		Scopes(
			cdto.MakeCondition(req.GetNeedSearch()),
			cdto.Paginate(req.GetPageSize(), req.GetPageIndex()),
			scope,
		).
		Find(&rows).Limit(-1).Offset(-1).Count(&count).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, 0, err
	}
	out := make([]dto.AccountItem, 0, len(rows))
	for i := range rows {
		out = append(out, toItem(&rows[i]))
	}
	return out, count, nil
}

// GetAccount 脱敏详情；数据范围外视同不存在（ErrAccountNotFound）。
func GetAccount(db *gorm.DB, id int, scope func(*gorm.DB) *gorm.DB) (*dto.AccountItem, error) {
	var row models.CloudAccount
	err := db.Scopes(scope).Where("id = ?", id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrAccountNotFound
	}
	if err != nil {
		return nil, err
	}
	item := toItem(&row)
	return &item, nil
}

// DeleteAccount 软删（计划裁决）：ModelTime 自带毫秒标记 DeletedAt，
// GORM Delete 即置标记；行不物理抹除，常规查询自动排除。数据范围外的行
// 视同不存在（ErrAccountNotFound）。
func DeleteAccount(db *gorm.DB, id int, scope func(*gorm.DB) *gorm.DB) error {
	res := db.Scopes(scope).Where("id = ?", id).Delete(&models.CloudAccount{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrAccountNotFound
	}
	return nil
}

// toItem 模型 → 脱敏 DTO：只拷元数据字段，密文在此截断、不出 service 层。
func toItem(m *models.CloudAccount) dto.AccountItem {
	return dto.AccountItem{
		Id:         m.Id,
		CustomerId: m.CustomerId,
		Provider:   m.Provider,
		AkTail:     m.AkTail,
		Purpose:    m.Purpose,
		ExpireAt:   m.ExpireAt,
		Status:     m.Status,
	}
}
