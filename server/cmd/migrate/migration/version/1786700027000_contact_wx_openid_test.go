package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	customermodels "tianjixing/client-ops/app/customer/models"
	common "tianjixing/client-ops/common/models"
)

// preWxOpenidContact 迁移前的联系人形状：没有 wx_openid 列。先建出旧表，
// 让迁移走「已有表补列」路径，而不是全新建表。tag 与 1786700017000 当时
// 建表用的模型一致（sqlite 下主键/索引与列长都由 tag 决定，缺了会把
// contact_id 建成普通列、插入落 NULL，读回永远 record not found）。
type preWxOpenidContact struct {
	ContactId   int    `gorm:"primaryKey;autoIncrement;comment:编码"`
	CustomerId  int    `gorm:"index;comment:客户ID"`
	ContactName string `gorm:"size:64;comment:联系人姓名"`
	Phone       string `gorm:"size:11;index;comment:手机号"`
	common.ControlBy
	common.ModelTime
}

func (preWxOpenidContact) TableName() string { return "customer_contact" }

// openPreWxOpenidDB 建出迁移前的库形状：sys_migration + 旧版 customer_contact。
func openPreWxOpenidDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&common.Migration{}, &preWxOpenidContact{}); err != nil {
		t.Fatalf("automigrate pre-state: %v", err)
	}
	return db
}

// 迁移补出 wx_openid 列，且唯一索引 (wx_openid, deleted_at) 的语义成立：
// 多个未绑定行（NULL）互不冲突——否则第二个联系人就建不出来；同一个
// openid 在活行上至多一份；软删后 openid 可被新行复用（deleted_at 不同，
// 与 1786700017000 的 phone 索引同构）。HasTable 为真不代表列形状可用
//（1786700007000 同款钉子），全按行为断言。
func TestContactWxOpenidMigrationAddsColumnAndUniqueIndex(t *testing.T) {
	db := openPreWxOpenidDB(t)

	if err := _1786700027000ContactWxOpenid(db, "customer-1786700027000", "customer"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	if !db.Migrator().HasIndex(&customermodels.CustomerContact{}, "uk_customer_contact_wx_openid") {
		t.Fatal("uk_customer_contact_wx_openid 唯一索引未建")
	}

	// 未绑定的两行（openid 为 NULL）都能落库：NULL 不参与唯一性。
	// 这是「未绑定」必须是 NULL 而不是空串的原因：空串会把库内
	// 每一个未绑定联系人塞进同一个唯一键里。
	for i, name := range []string{"张三", "李四"} {
		c := customermodels.CustomerContact{CustomerId: 7, ContactName: name, Phone: "13800000001"}
		if err := db.Create(&c).Error; err != nil {
			t.Fatalf("第 %d 个未绑定联系人落库失败（NULL 不该冲突）: %v", i+1, err)
		}
	}

	// 绑定行写入与读回。
	bound := customermodels.CustomerContact{CustomerId: 8, ContactName: "王五", Phone: "13800000002"}
	openid := "oX-1"
	bound.WxOpenid = &openid
	if err := db.Create(&bound).Error; err != nil {
		t.Fatalf("insert bound contact: %v", err)
	}
	var got customermodels.CustomerContact
	if err := db.Where("contact_id = ?", bound.ContactId).First(&got).Error; err != nil {
		t.Fatalf("read back: %v", err)
	}
	if got.WxOpenid == nil || *got.WxOpenid != openid {
		t.Fatalf("wx_openid 读回不一致: %+v", got.WxOpenid)
	}

	// 活行上的 openid 唯一：同 openid 第二行被拒（一人一号的兜底）。
	dup := customermodels.CustomerContact{CustomerId: 9, ContactName: "赵六", Phone: "13800000003"}
	dup.WxOpenid = &openid
	if err := db.Create(&dup).Error; err == nil {
		t.Fatal("唯一索引未生效：同一 openid 写进了两行")
	}

	// 软删后 openid 可复用：deleted_at 变为非零毫秒标记，键不再冲突。
	if err := db.Delete(&customermodels.CustomerContact{}, bound.ContactId).Error; err != nil {
		t.Fatalf("soft delete: %v", err)
	}
	reuse := customermodels.CustomerContact{CustomerId: 10, ContactName: "孙七", Phone: "13800000004"}
	reuse.WxOpenid = &openid
	if err := db.Create(&reuse).Error; err != nil {
		t.Fatalf("软删后复用 openid 被拒（deleted_at 应参与键使其不再冲突）: %v", err)
	}
}

// 迁移记录自己的版本行，app_code 取注册时归属的 customer。
func TestContactWxOpenidMigrationRecordsItsVersion(t *testing.T) {
	db := openPreWxOpenidDB(t)

	if err := _1786700027000ContactWxOpenid(db, "customer-1786700027000", "customer"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var got common.Migration
	if err := db.Where("version = ?", "customer-1786700027000").First(&got).Error; err != nil {
		t.Fatalf("迁移未记录版本行（下次启动会重复执行）：%v", err)
	}
	if got.AppCode != "customer" {
		t.Errorf("app_code = %q, want customer", got.AppCode)
	}
}

// 迁移体可重跑：模拟执行中途失败（版本行未留、表已在）后重试不报错，
// 版本行不重复（框架层按 sys_migration 去重）。
func TestContactWxOpenidMigrationIsRepeatable(t *testing.T) {
	db := openPreWxOpenidDB(t)

	if err := _1786700027000ContactWxOpenid(db, "customer-1786700027000", "customer"); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := db.Where("version = ?", "customer-1786700027000").Delete(&common.Migration{}).Error; err != nil {
		t.Fatalf("remove version row: %v", err)
	}
	if err := _1786700027000ContactWxOpenid(db, "customer-1786700027000", "customer"); err != nil {
		t.Fatalf("re-run: %v", err)
	}

	var n int64
	if err := db.Model(&common.Migration{}).Where("version = ?", "customer-1786700027000").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("重跑后版本行 = %d, want 1", n)
	}
}
