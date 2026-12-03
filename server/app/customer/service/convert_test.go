package service

import (
	"errors"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/customer/models"
	leadmodels "tianjixing/client-ops/app/lead/models"
)

// openDB 打开独立的内存库，迁移线索与客户三张表，并建手机号唯一索引。
//
// sqlite 下 AutoMigrate 不会建 uk_customer_contact_phone（它是迁移里的显式 SQL），
// 因此测试里自己建同样的索引，让数据库层的唯一性兜底真实生效；业务层 checkPhoneFree 同样覆盖。
func openDB(t *testing.T, name string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+name+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&leadmodels.Lead{}, &models.Customer{}, &models.CustomerContact{}, &models.CustomerTimeline{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	if err := db.Exec("CREATE UNIQUE INDEX uk_customer_contact_phone ON customer_contact (phone, deleted_at)").Error; err != nil {
		t.Fatalf("create unique index: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	// 内存库在连接关闭后即消失，单连接保证整个用例看到同一份数据。
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	return db
}

// allowAll 不做数据范围过滤，等价于「全部」数据权限。
func allowAll(d *gorm.DB) *gorm.DB { return d }

func insertLead(t *testing.T, db *gorm.DB, status, phone string) int {
	t.Helper()
	l := leadmodels.Lead{CompanyName: "示例公司", Contact: "张三", Phone: phone, Status: status}
	if err := db.Create(&l).Error; err != nil {
		t.Fatalf("insert lead: %v", err)
	}
	return l.LeadId
}

func insertCustomer(t *testing.T, db *gorm.DB, name string) int {
	t.Helper()
	c := models.Customer{CompanyName: name}
	if err := db.Create(&c).Error; err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	return c.CustomerId
}

func count(t *testing.T, db *gorm.DB, m any) int64 {
	t.Helper()
	var n int64
	if err := db.Model(m).Count(&n).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func leadStatus(t *testing.T, db *gorm.DB, id int) string {
	t.Helper()
	var l leadmodels.Lead
	if err := db.First(&l, id).Error; err != nil {
		t.Fatalf("load lead: %v", err)
	}
	return l.Status
}

func TestConvertLeadSuccess(t *testing.T) {
	db := openDB(t, "TestConvertLeadSuccess")
	leadId := insertLead(t, db, "跟进中", "13800000001")

	customerId, err := ConvertLead(db, leadId, 7, allowAll)
	if err != nil {
		t.Fatalf("ConvertLead: %v", err)
	}
	if customerId <= 0 {
		t.Fatalf("customerId = %d, want > 0", customerId)
	}
	if got := leadStatus(t, db, leadId); got != "已转化" {
		t.Errorf("lead status = %q, want 已转化", got)
	}
	if n := count(t, db, &models.Customer{}); n != 1 {
		t.Errorf("customer rows = %d, want 1", n)
	}
	if n := count(t, db, &models.CustomerContact{}); n != 1 {
		t.Errorf("contact rows = %d, want 1", n)
	}
	if n := count(t, db, &models.CustomerTimeline{}); n != 1 {
		t.Errorf("timeline rows = %d, want 1", n)
	}
	var c models.Customer
	if err := db.First(&c, customerId).Error; err != nil {
		t.Fatal(err)
	}
	if c.FromLeadId != leadId {
		t.Errorf("FromLeadId = %d, want %d", c.FromLeadId, leadId)
	}
	if c.CompanyName != "示例公司" {
		t.Errorf("CompanyName = %q", c.CompanyName)
	}
	if c.Industry != "" {
		t.Errorf("Industry = %q, want empty (待编辑)", c.Industry)
	}
}

func TestConvertLeadRejectsRepeat(t *testing.T) {
	db := openDB(t, "TestConvertLeadRejectsRepeat")
	leadId := insertLead(t, db, "新线索", "13800000002")

	if _, err := ConvertLead(db, leadId, 7, allowAll); err != nil {
		t.Fatalf("first ConvertLead: %v", err)
	}
	_, err := ConvertLead(db, leadId, 7, allowAll)
	if !errors.Is(err, ErrLeadAlreadyConverted) {
		t.Fatalf("second ConvertLead err = %v, want ErrLeadAlreadyConverted", err)
	}
	if n := count(t, db, &models.Customer{}); n != 1 {
		t.Errorf("customer rows = %d after rejected repeat, want 1", n)
	}
	if n := count(t, db, &models.CustomerContact{}); n != 1 {
		t.Errorf("contact rows = %d after rejected repeat, want 1", n)
	}
	if n := count(t, db, &models.CustomerTimeline{}); n != 1 {
		t.Errorf("timeline rows = %d after rejected repeat, want 1", n)
	}
}

func TestConvertLeadRejectsMerged(t *testing.T) {
	db := openDB(t, "TestConvertLeadRejectsMerged")
	leadId := insertLead(t, db, "已合并", "13800000003")

	_, err := ConvertLead(db, leadId, 7, allowAll)
	if !errors.Is(err, ErrLeadMerged) {
		t.Fatalf("err = %v, want ErrLeadMerged", err)
	}
	if n := count(t, db, &models.Customer{}); n != 0 {
		t.Errorf("customer rows = %d, want 0", n)
	}
	if got := leadStatus(t, db, leadId); got != "已合并" {
		t.Errorf("lead status = %q, want unchanged 已合并", got)
	}
}

func TestConvertLeadNotFound(t *testing.T) {
	db := openDB(t, "TestConvertLeadNotFound")

	_, err := ConvertLead(db, 9999, 7, allowAll)
	if !errors.Is(err, ErrLeadNotFound) {
		t.Fatalf("err = %v, want ErrLeadNotFound", err)
	}
	if n := count(t, db, &models.Customer{}); n != 0 {
		t.Errorf("customer rows = %d, want 0", n)
	}
}

// 线索不在调用方数据范围内时视同不存在，且不产生任何写入。
func TestConvertLeadOutOfScopeIsNotFound(t *testing.T) {
	db := openDB(t, "TestConvertLeadOutOfScopeIsNotFound")
	l := leadmodels.Lead{CompanyName: "他人线索", Phone: "13800000010", Status: "新线索"}
	l.CreateBy = 2
	if err := db.Create(&l).Error; err != nil {
		t.Fatal(err)
	}
	onlyMine := func(d *gorm.DB) *gorm.DB { return d.Where("create_by = ?", 1) }

	_, err := ConvertLead(db, l.LeadId, 1, onlyMine)
	if !errors.Is(err, ErrLeadNotFound) {
		t.Fatalf("err = %v, want ErrLeadNotFound", err)
	}
	if n := count(t, db, &models.Customer{}); n != 0 {
		t.Errorf("customer rows = %d, want 0", n)
	}
	if got := leadStatus(t, db, l.LeadId); got != "新线索" {
		t.Errorf("lead status = %q, want unchanged 新线索", got)
	}
}

// 转化在事务中途失败（联系人插入被拒）时整体回滚：客户与时间线都不落库，线索状态不变。
//
// 不走前置校验：手机号是空闲的，checkPhoneFree 放行，失败由 customer_contact 的 Create 注入触发，
// 确实发生在「客户已插入、联系人未插入」的时点，覆盖的是事务回滚路径。
func TestConvertLeadRollsBackWhenContactInsertFails(t *testing.T) {
	db := openDB(t, "TestConvertLeadRollsBackWhenContactInsertFails")
	leadId := insertLead(t, db, "新线索", "13800000007")

	injected := errors.New("injected contact insert failure")
	if err := db.Callback().Create().Before("gorm:create").Register("test:fail_contact", func(tx *gorm.DB) {
		if tx.Statement.Table == "customer_contact" {
			tx.AddError(injected)
		}
	}); err != nil {
		t.Fatal(err)
	}

	_, err := ConvertLead(db, leadId, 7, allowAll)
	if !errors.Is(err, injected) {
		t.Fatalf("err = %v, want injected failure", err)
	}
	if n := count(t, db, &models.Customer{}); n != 0 {
		t.Errorf("customer rows = %d after rollback, want 0", n)
	}
	if n := count(t, db, &models.CustomerContact{}); n != 0 {
		t.Errorf("contact rows = %d after rollback, want 0", n)
	}
	if n := count(t, db, &models.CustomerTimeline{}); n != 0 {
		t.Errorf("timeline rows = %d after rollback, want 0", n)
	}
	if got := leadStatus(t, db, leadId); got != "新线索" {
		t.Errorf("lead status = %q, want unchanged 新线索", got)
	}
}

// 手机号被占用时前置校验拦截，整体不落库。
func TestConvertLeadRejectsTakenPhone(t *testing.T) {
	db := openDB(t, "TestConvertLeadRejectsTakenPhone")
	other := models.CustomerContact{CustomerId: 99, ContactName: "已有联系人", Phone: "13800000004"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	leadId := insertLead(t, db, "新线索", "13800000004")

	_, err := ConvertLead(db, leadId, 7, allowAll)
	if !errors.Is(err, ErrPhoneTaken) {
		t.Fatalf("err = %v, want ErrPhoneTaken", err)
	}
	if n := count(t, db, &models.Customer{}); n != 0 {
		t.Errorf("customer rows = %d after failed convert, want 0", n)
	}
	if got := leadStatus(t, db, leadId); got != "新线索" {
		t.Errorf("lead status = %q, want unchanged 新线索", got)
	}
}

func TestCreateContactRejectsDuplicatePhone(t *testing.T) {
	db := openDB(t, "TestCreateContactRejectsDuplicatePhone")
	c1 := insertCustomer(t, db, "甲公司")
	c2 := insertCustomer(t, db, "乙公司")
	first := models.CustomerContact{CustomerId: c1, ContactName: "甲", Phone: "13800000005"}
	if err := CreateContact(db, &first, 7, allowAll); err != nil {
		t.Fatalf("first CreateContact: %v", err)
	}
	second := models.CustomerContact{CustomerId: c2, ContactName: "乙", Phone: "13800000005"}
	err := CreateContact(db, &second, 7, allowAll)
	if !errors.Is(err, ErrPhoneTaken) {
		t.Fatalf("second CreateContact err = %v, want ErrPhoneTaken", err)
	}
	if n := count(t, db, &models.CustomerContact{}); n != 1 {
		t.Errorf("contact rows = %d, want 1", n)
	}
}

// 挂到范围外客户下的联系人写入被拒，且不产生联系人行。
func TestCreateContactRejectsOutOfScopeCustomer(t *testing.T) {
	db := openDB(t, "TestCreateContactRejectsOutOfScopeCustomer")
	c := models.Customer{CompanyName: "他人客户"}
	c.CreateBy = 2
	if err := db.Create(&c).Error; err != nil {
		t.Fatal(err)
	}
	onlyMine := func(d *gorm.DB) *gorm.DB { return d.Where("create_by = ?", 1) }

	ct := models.CustomerContact{CustomerId: c.CustomerId, ContactName: "丙", Phone: "13800000011"}
	err := CreateContact(db, &ct, 1, onlyMine)
	if !errors.Is(err, ErrCustomerNotFound) {
		t.Fatalf("err = %v, want ErrCustomerNotFound", err)
	}
	if n := count(t, db, &models.CustomerContact{}); n != 0 {
		t.Errorf("contact rows = %d, want 0", n)
	}
}

// 编辑时改挂到不存在的客户：被拒，联系人原记录不变。
func TestUpdateContactRejectsMissingTargetCustomer(t *testing.T) {
	db := openDB(t, "TestUpdateContactRejectsMissingTargetCustomer")
	cid := insertCustomer(t, db, "甲公司")
	ct := models.CustomerContact{CustomerId: cid, ContactName: "甲", Phone: "13800000012"}
	if err := CreateContact(db, &ct, 7, allowAll); err != nil {
		t.Fatal(err)
	}

	edit := models.CustomerContact{ContactId: ct.ContactId, CustomerId: 9999, ContactName: "甲", Phone: "13800000012"}
	err := UpdateContact(db, &edit, 7, allowAll)
	if !errors.Is(err, ErrCustomerNotFound) {
		t.Fatalf("err = %v, want ErrCustomerNotFound", err)
	}
	var got models.CustomerContact
	if err := db.First(&got, ct.ContactId).Error; err != nil {
		t.Fatal(err)
	}
	if got.CustomerId != cid {
		t.Errorf("CustomerId = %d, want unchanged %d", got.CustomerId, cid)
	}
}

// 数据库唯一索引（含 deleted_at）拒绝同号的存活行。
func TestPhoneUniqueIndexRejectsDuplicateLiveRow(t *testing.T) {
	db := openDB(t, "TestPhoneUniqueIndexRejectsDuplicateLiveRow")
	if err := db.Create(&models.CustomerContact{CustomerId: 1, Phone: "13800000006"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.CustomerContact{CustomerId: 2, Phone: "13800000006"}).Error; err == nil {
		t.Fatal("duplicate live phone accepted, want unique index violation")
	}
}

// 并发下前置校验放行、唯一索引拒绝时，生产（MySQL）的 1062 冲突错误须映射为
// ErrPhoneTaken，而非通用错误。生产只见 MySQL，这里注入与驱动一致的 *mysql.MySQLError
// 值做断言；sqlite 仅供本包测试，其真实唯一索引仍会拒绝同号存活行，但错误自本次
// 清理起原样上抛，sqlite 报错文本不再进入生产代码。
func TestMapPhoneDuplicate(t *testing.T) {
	// 生产路径：1062 且报错指向手机号唯一索引。
	conflict := &mysql.MySQLError{
		Number:  1062,
		Message: "Duplicate entry '13800000008' for key 'customer_contact.uk_customer_contact_phone'",
	}
	if got := mapPhoneDuplicate(conflict); !errors.Is(got, ErrPhoneTaken) {
		t.Fatalf("mapPhoneDuplicate(1062 手机号索引冲突) = %v, want ErrPhoneTaken", got)
	}
	// 其他索引的 1062 不得误判为手机号冲突，须原样上抛。
	other := &mysql.MySQLError{Number: 1062, Message: "Duplicate entry 'x' for key 'uk_other_index'"}
	if got := mapPhoneDuplicate(other); got != other {
		t.Fatalf("mapPhoneDuplicate(1062 其他索引) = %v, want 原样上抛 %v", got, other)
	}

	// sqlite 真实冲突：唯一索引照常生效，但错误原样上抛，不再被映射吞掉。
	db := openDB(t, "TestMapPhoneDuplicate")
	if err := db.Create(&models.CustomerContact{CustomerId: 1, Phone: "13800000008"}).Error; err != nil {
		t.Fatal(err)
	}
	err := db.Create(&models.CustomerContact{CustomerId: 2, Phone: "13800000008"}).Error
	if err == nil {
		t.Fatal("duplicate live phone accepted")
	}
	if got := mapPhoneDuplicate(err); got != err {
		t.Fatalf("mapPhoneDuplicate(sqlite 冲突) = %v, want 原样上抛 %v", got, err)
	}
}
