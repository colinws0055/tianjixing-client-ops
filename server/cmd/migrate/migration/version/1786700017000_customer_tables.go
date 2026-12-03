package version

import (
	"runtime"

	"gorm.io/gorm"

	adminmodels "tianjixing/client-ops/app/admin/models"
	customermodels "tianjixing/client-ops/app/customer/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 建客户、联系人、时间线三张表，并写入行业字典种子与手机号唯一索引。
//
// 迁移体在独立会话中执行，原因与 1786700014000 相同：共享句柄跨模型复用会 Statement 残留 panic，
// Set 表选项只作用于 AutoMigrate 单条链，不赋回变量。
//
// DDL 在 MySQL 隐式提交，故本迁移不包事务、写成可重跑：每一步先查是否已完成；
// 字典种子以 industry 字典类型是否已存在为幂等保护，存在则整段跳过；版本记录最后写入。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.SetVersion(migration.GetFilename(fileName), _1786700017000CustomerTables)
}

// 由本迁移直接以毫秒标记建成的表。schema_coverage_test 据此确认它们已有迁移保证。
var customerTables = []string{"customer", "customer_contact", "customer_timeline"}

// 行业字典项，与 PRD F4「行业分类可配置」对应，经 sys_dict 机制维护。
var industrySeeds = []string{
	"制造业", "零售贸易", "信息技术", "教育培训", "医疗健康", "生活服务", "文化传媒", "其他",
}

func _1786700017000CustomerTables(db *gorm.DB, version string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	// 表选项只作用于建表这一条链：不把 Set 的结果赋回会话变量 s，否则它会残留到之后的步骤。
	migrator := s.Set("gorm:table_options", "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4").Migrator()
	if err := migrator.AutoMigrate(
		new(customermodels.Customer),
		new(customermodels.CustomerContact),
		new(customermodels.CustomerTimeline),
	); err != nil {
		return err
	}
	// 表很小，直接执行；列已是目标定义时 MODIFY 无害。
	for _, table := range customerTables {
		if err := s.Exec("ALTER TABLE `" + table + "` MODIFY deleted_at BIGINT NOT NULL DEFAULT 0").Error; err != nil {
			return err
		}
	}
	if err := createPhoneUniqueIndex(s); err != nil {
		return err
	}
	if err := seedIndustryDict(s); err != nil {
		return err
	}
	return s.Create(&common.Migration{Version: version}).Error
}

// createPhoneUniqueIndex 建联系人手机号唯一索引，列组合为 (phone, deleted_at)。
//
// 含 deleted_at 的原因同 1786700003000：软删行占用手机号会导致号码永久不可复用，
// 而 deleted_at 为非空毫秒标记，软删后各行标记不同，不会与新行冲突。
// 按 information_schema 先查，已存在则跳过，保证可重跑。
func createPhoneUniqueIndex(s *gorm.DB) error {
	var n int64
	if err := s.Raw(
		"SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?",
		"customer_contact", "uk_customer_contact_phone",
	).Scan(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	return s.Exec("CREATE UNIQUE INDEX uk_customer_contact_phone ON customer_contact (phone, deleted_at)").Error
}

// seedIndustryDict 写入 industry 字典类型与行业项。以字典类型是否已存在做幂等保护，
// 存在则整段跳过，不重复写入数据项。
func seedIndustryDict(s *gorm.DB) error {
	var count int64
	if err := s.Model(&adminmodels.SysDictType{}).Where("dict_type = ?", "industry").Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	dictType := adminmodels.SysDictType{
		DictName: "行业分类",
		DictType: "industry",
		Status:   1,
		Remark:   "客户行业分类，由客户档案使用",
	}
	if err := s.Create(&dictType).Error; err != nil {
		return err
	}
	items := make([]adminmodels.SysDictData, 0, len(industrySeeds))
	for i, label := range industrySeeds {
		items = append(items, adminmodels.SysDictData{
			DictSort:  i + 1,
			DictLabel: label,
			DictValue: label,
			DictType:  "industry",
			Status:    1,
			IsDefault: "N",
			Default:   "N",
		})
	}
	return s.Create(&items).Error
}
