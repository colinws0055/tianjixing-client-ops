package service

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	cloudmodels "tianjixing/client-ops/app/cloud/models"
	contractmodels "tianjixing/client-ops/app/contract/models"
	customermodels "tianjixing/client-ops/app/customer/models"
)

// buildXlsx 按行写入测试 xlsx，第 1 行为表头（夹具与 lead 导入测试同构）。
func buildXlsx(t *testing.T, rows [][]string) *bytes.Reader {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for r, row := range rows {
		for c, v := range row {
			cell, err := excelize.CoordinatesToCellName(c+1, r+1)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.SetCellValue("Sheet1", cell, v); err != nil {
				t.Fatal(err)
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(buf.Bytes())
}

func customerHeader() []string { return append([]string{}, customerHeaders...) }
func contractHeader() []string { return append([]string{}, contractHeaders...) }
func resourceHeader() []string { return append([]string{}, resourceHeaders...) }

// openLedgerDB 建独立内存库并迁移导入涉及的五张表，补建手机号唯一索引
// （AutoMigrate 不建迁移里的显式 SQL 索引，同 customer 模块测试口径）。
func openLedgerDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&customermodels.Customer{}, &customermodels.CustomerContact{},
		&contractmodels.Contract{},
		&cloudmodels.CloudAccount{}, &cloudmodels.CloudResource{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	if err := db.Exec("CREATE UNIQUE INDEX uk_customer_contact_phone ON customer_contact (phone, deleted_at)").Error; err != nil {
		t.Fatalf("create unique index: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	return db
}

func insertCustomer(t *testing.T, db *gorm.DB, name string) int {
	t.Helper()
	c := customermodels.Customer{CompanyName: name}
	if err := db.Create(&c).Error; err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	return c.CustomerId
}

// insertCloudAccount 建一个最小可用的云账号行（凭据列留空，导入只读 id/status/customer_id/provider）。
func insertCloudAccount(t *testing.T, db *gorm.DB, customerId, status int) int {
	t.Helper()
	a := cloudmodels.CloudAccount{CustomerId: customerId, Provider: "aliyun", Status: status}
	if err := db.Create(&a).Error; err != nil {
		t.Fatalf("insert cloud account: %v", err)
	}
	return a.Id
}

// wantError 断言某条失败回执的行号与原因关键词。
func wantError(t *testing.T, errs []ImportRowError, row int, keyword string) {
	t.Helper()
	for _, e := range errs {
		if e.Row == row {
			if !strings.Contains(e.Reason, keyword) {
				t.Errorf("第 %d 行原因 = %q, 应含 %q", row, e.Reason, keyword)
			}
			return
		}
	}
	t.Errorf("失败回执缺少第 %d 行（应含 %q）；实际回执: %+v", row, keyword, errs)
}

// ---------------------------------------------------------------------------
// 客户模板
// ---------------------------------------------------------------------------

func TestParseCustomerRowsReportsRowNumbersAndReasons(t *testing.T) {
	rows := [][]string{
		customerHeader(),
		{"甲公司", "张三", "13800000001", "软件", "重点客户"}, // 第2行 合法，行业显式
		{"乙公司", "李四", "12345", "", ""},             // 第3行 坏手机号
		{"", "王五", "13800000003", "", ""},          // 第4行 公司名为空
		{"丙公司", "赵六", "", "", ""},                  // 第5行 手机号为空
		{"丁公司", "钱七", "13800000005", "", ""},       // 第6行 合法，行业默认
		{"", "", "", "", ""},                       // 第7行 空行，跳过
	}
	parsed, result, err := parseCustomerRows(buildXlsx(t, rows))
	if err != nil {
		t.Fatalf("parseCustomerRows: %v", err)
	}
	if result.Total != 5 {
		t.Errorf("Total = %d, 应为 5（空行不计）", result.Total)
	}
	if result.Success != 2 || len(parsed) != 2 {
		t.Errorf("Success = %d, parsed = %d, 应为 2", result.Success, len(parsed))
	}
	if result.Failed != 3 || len(result.Errors) != 3 {
		t.Fatalf("Failed = %d, errors = %d, 应为 3", result.Failed, len(result.Errors))
	}
	wantRows := []int{3, 4, 5}
	for i, e := range result.Errors {
		if e.Row != wantRows[i] {
			t.Errorf("回执 %d 行号 = %d, 应为 %d", i, e.Row, wantRows[i])
		}
	}
	wantError(t, result.Errors, 3, "手机号")
	wantError(t, result.Errors, 4, "公司名")
	wantError(t, result.Errors, 5, "手机号")
	if parsed[0].Customer.Industry != "软件" {
		t.Errorf("显式行业 = %q, 应保留", parsed[0].Customer.Industry)
	}
	if parsed[1].Customer.Industry != "未分类" {
		t.Errorf("空行业默认 = %q, 应为 未分类", parsed[1].Customer.Industry)
	}
}

func TestImportCustomersWritesCustomersAndContacts(t *testing.T) {
	db := openLedgerDB(t)
	rows := [][]string{
		customerHeader(),
		{"甲公司", "张三", "13800000001", "软件", "重点客户"},
		{"乙公司", "", "13800000002", "", ""},
	}
	result, err := ImportCustomers(db, buildXlsx(t, rows), 7)
	if err != nil {
		t.Fatalf("ImportCustomers: %v", err)
	}
	if result.Total != 2 || result.Success != 2 || result.Failed != 0 {
		t.Fatalf("回执 = %+v, 应两行全成功", result)
	}

	var customers []customermodels.Customer
	if err := db.Order("customer_id").Find(&customers).Error; err != nil {
		t.Fatal(err)
	}
	if len(customers) != 2 {
		t.Fatalf("customer 表行数 = %d, 应为 2", len(customers))
	}
	if customers[0].CompanyName != "甲公司" || customers[0].Industry != "软件" || customers[0].Remark != "重点客户" {
		t.Errorf("甲公司行 = %+v", customers[0])
	}
	if customers[1].Industry != "未分类" {
		t.Errorf("乙公司行业 = %q, 应默认 未分类", customers[1].Industry)
	}
	if customers[0].CreateBy != 7 {
		t.Errorf("customer.CreateBy = %d, 应为 7", customers[0].CreateBy)
	}

	var contacts []customermodels.CustomerContact
	if err := db.Order("contact_id").Find(&contacts).Error; err != nil {
		t.Fatal(err)
	}
	if len(contacts) != 2 {
		t.Fatalf("customer_contact 表行数 = %d, 应为 2（每客户建一行联系人）", len(contacts))
	}
	if contacts[0].CustomerId != customers[0].CustomerId || contacts[0].ContactName != "张三" || contacts[0].Phone != "13800000001" {
		t.Errorf("甲联系人 = %+v", contacts[0])
	}
	if contacts[1].CustomerId != customers[1].CustomerId || contacts[1].Phone != "13800000002" {
		t.Errorf("乙联系人 = %+v", contacts[1])
	}
	if contacts[0].CreateBy != 7 {
		t.Errorf("contact.CreateBy = %d, 应为 7", contacts[0].CreateBy)
	}
}

// TestImportCustomersRejectsDuplicatePhonesInFile 同文件两行同手机号
// （复制行忘改号的典型场景）：第二行行回执「手机号重复」，第一行照常
// 入库——校验前移，不再让唯一索引把整批打成 500。
func TestImportCustomersRejectsDuplicatePhonesInFile(t *testing.T) {
	db := openLedgerDB(t)
	rows := [][]string{
		customerHeader(),
		{"甲公司", "张三", "13800000001", "", ""}, // 第2行 合法（首次出现）
		{"乙公司", "李四", "13800000001", "", ""}, // 第3行 与第2行同号
		{"丙公司", "王五", "13800000003", "", ""}, // 第4行 合法
	}
	result, err := ImportCustomers(db, buildXlsx(t, rows), 7)
	if err != nil {
		t.Fatalf("同文件重复手机号应行回执而非报错: %v", err)
	}
	if result.Total != 3 || result.Success != 2 || result.Failed != 1 {
		t.Fatalf("回执 = %+v, 应 Total=3 Success=2 Failed=1", result)
	}
	wantError(t, result.Errors, 3, "手机号重复: 13800000001")

	var n int64
	db.Model(&customermodels.Customer{}).Count(&n)
	if n != 2 {
		t.Errorf("customer 行数 = %d, 应为 2（首行与无关行照常入库）", n)
	}
	db.Model(&customermodels.CustomerContact{}).Count(&n)
	if n != 2 {
		t.Errorf("customer_contact 行数 = %d, 应为 2", n)
	}
}

// TestImportCustomersRejectsPhonesTakenInDb 库内已有同号联系人（未软删）
// 时该行回执「手机号已存在」，其余行照常入库；已软删的联系人不占用号码。
func TestImportCustomersRejectsPhonesTakenInDb(t *testing.T) {
	db := openLedgerDB(t)
	existing := customermodels.Customer{CompanyName: "旧公司"}
	if err := db.Create(&existing).Error; err != nil {
		t.Fatal(err)
	}
	taken := customermodels.CustomerContact{CustomerId: existing.CustomerId, ContactName: "旧联系人", Phone: "13800000001"}
	if err := db.Create(&taken).Error; err != nil {
		t.Fatal(err)
	}
	softDeleted := customermodels.CustomerContact{CustomerId: existing.CustomerId, ContactName: "已删联系人", Phone: "13800000002"}
	if err := db.Create(&softDeleted).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&customermodels.CustomerContact{}, softDeleted.ContactId).Error; err != nil {
		t.Fatal(err)
	}

	rows := [][]string{
		customerHeader(),
		{"甲公司", "张三", "13800000001", "", ""}, // 第2行 与库内活跃联系人撞号
		{"乙公司", "李四", "13800000002", "", ""}, // 第3行 号码的原持有者已软删，可用
	}
	result, err := ImportCustomers(db, buildXlsx(t, rows), 7)
	if err != nil {
		t.Fatalf("库内撞号应行回执而非报错: %v", err)
	}
	if result.Total != 2 || result.Success != 1 || result.Failed != 1 {
		t.Fatalf("回执 = %+v, 应 Total=2 Success=1 Failed=1", result)
	}
	wantError(t, result.Errors, 2, "手机号已存在: 13800000001")

	var n int64
	db.Model(&customermodels.Customer{}).Count(&n)
	if n != 2 { // 旧公司 + 乙公司；甲公司行失败未入库
		t.Errorf("customer 行数 = %d, 应为 2（撞号行的客户也未建）", n)
	}
	var contact customermodels.CustomerContact
	if err := db.Where("phone = ?", "13800000002").First(&contact).Error; err != nil {
		t.Errorf("软删释放的号码应可导入: %v", err)
	}
}

// ---------------------------------------------------------------------------
// 合同模板
// ---------------------------------------------------------------------------

func TestImportContractsResolvesCustomerAndReportsRows(t *testing.T) {
	db := openLedgerDB(t)
	custId := insertCustomer(t, db, "甲公司")
	rows := [][]string{
		contractHeader(),
		{"甲公司", "网站建设合同", "10000.5", "2026-01-15", "2026-02-01", "2027-01-31", "3000", ""}, // 第2行 合法，年费到期日由服务止推导
		{"乙公司", "未知客户合同", "100", "2026-01-15", "", "", "0", ""},                            // 第3行 客户不存在
		{"甲公司", "负金额合同", "-1", "", "", "", "", ""},                                         // 第4行 金额为负
		{"甲公司", "坏日期合同", "100", "2026/01/15", "", "", "", ""},                              // 第5行 签订日格式
		{"甲公司", "区间合同", "100", "", "2027-01-01", "2026-12-31", "", ""},                     // 第6行 服务止早于服务起
		{"", "", "", "", "", "", "", ""},                                                   // 第7行 空行
	}
	result, err := ImportContracts(db, buildXlsx(t, rows), 7)
	if err != nil {
		t.Fatalf("ImportContracts: %v", err)
	}
	if result.Total != 5 || result.Success != 1 || result.Failed != 4 {
		t.Fatalf("回执 = %+v, 应 Total=5 Success=1 Failed=4", result)
	}
	wantError(t, result.Errors, 3, "客户不存在: 乙公司")
	wantError(t, result.Errors, 4, "不可为负数")
	wantError(t, result.Errors, 5, "签订日格式应为 YYYY-MM-DD")
	wantError(t, result.Errors, 6, "服务止日期必须不早于服务起日期")

	var contracts []contractmodels.Contract
	if err := db.Find(&contracts).Error; err != nil {
		t.Fatal(err)
	}
	if len(contracts) != 1 {
		t.Fatalf("contract 表行数 = %d, 应为 1", len(contracts))
	}
	c := contracts[0]
	if c.CustomerId != custId {
		t.Errorf("CustomerId = %d, 应挂甲公司 %d", c.CustomerId, custId)
	}
	if c.ContractName != "网站建设合同" || c.Amount != 10000.5 || c.AnnualFee != 3000 {
		t.Errorf("合同基本字段 = %+v", c)
	}
	if c.SignDate == nil || c.SignDate.Format("2006-01-02") != "2026-01-15" {
		t.Errorf("签订日 = %v, 应为 2026-01-15", c.SignDate)
	}
	if c.ServiceEnd == nil || c.ServiceEnd.Format("2006-01-02") != "2027-01-31" {
		t.Errorf("服务止 = %v, 应为 2027-01-31", c.ServiceEnd)
	}
	if c.AnnualFeeDue == nil || c.AnnualFeeDue.Format("2006-01-02") != "2027-01-31" {
		t.Errorf("年费到期日 = %v, 应由服务止推导为 2027-01-31", c.AnnualFeeDue)
	}
	if c.CreateBy != 7 {
		t.Errorf("CreateBy = %d, 应为 7", c.CreateBy)
	}
}

// ---------------------------------------------------------------------------
// 云资源模板
// ---------------------------------------------------------------------------

func TestImportResourcesDoubleMatchesAccountAndCustomer(t *testing.T) {
	db := openLedgerDB(t)
	jia := insertCustomer(t, db, "甲公司")
	yi := insertCustomer(t, db, "乙公司")
	enabled := insertCloudAccount(t, db, jia, cloudmodels.AccountStatusEnabled)   // 甲公司 启用
	disabled := insertCloudAccount(t, db, jia, cloudmodels.AccountStatusDisabled) // 甲公司 停用
	insertCloudAccount(t, db, yi, cloudmodels.AccountStatusEnabled)               // 乙公司 启用
	en, dis := strconv.Itoa(enabled), strconv.Itoa(disabled)

	rows := [][]string{
		resourceHeader(),
		{"甲公司", en, "ecs", "i-001", "web服务器", "cn-hangzhou", "ecs.g6.large", "2027-01-31", "100.5", ""}, // 第2行 合法，售价空默认 0
		{"甲公司", en, "domain", "d-001", "a.com", "", "", "", "60", "80"},                                 // 第3行 合法
		{"甲公司", en, "vpc", "v-001", "非法类型", "", "", "", "", ""},                                         // 第4行 类型非法
		{"甲公司", "99", "ecs", "i-002", "未知账号", "", "", "", "", ""},                                       // 第5行 账号不存在
		{"甲公司", dis, "ecs", "i-003", "停用账号", "", "", "", "", ""},                                        // 第6行 账号停用
		{"乙公司", en, "ecs", "i-004", "客户不匹配", "", "", "", "", ""},                                        // 第7行 账号不属该客户
		{"甲公司", en, "ecs", "i-005", "坏日期", "", "", "2027/01/31", "", ""},                                // 第8行 到期日格式
		{"甲公司", en, "ecs", "i-006", "负成本价", "", "", "", "-1", ""},                                       // 第9行 成本价为负
		{"", "", "", "", "", "", "", "", "", ""},                                                        // 第10行 空行
	}
	result, err := ImportResources(db, buildXlsx(t, rows), 7)
	if err != nil {
		t.Fatalf("ImportResources: %v", err)
	}
	if result.Total != 8 || result.Success != 2 || result.Failed != 6 {
		t.Fatalf("回执 = %+v, 应 Total=8 Success=2 Failed=6", result)
	}
	wantError(t, result.Errors, 4, "资源类型")
	wantError(t, result.Errors, 5, "云账号不存在")
	wantError(t, result.Errors, 6, "云账号未启用")
	wantError(t, result.Errors, 7, "云账号不属于客户")
	wantError(t, result.Errors, 8, "到期日格式应为 YYYY-MM-DD")
	wantError(t, result.Errors, 9, "成本价不可为负数")

	var resources []cloudmodels.CloudResource
	if err := db.Order("id").Find(&resources).Error; err != nil {
		t.Fatal(err)
	}
	if len(resources) != 2 {
		t.Fatalf("cloud_resource 表行数 = %d, 应为 2", len(resources))
	}
	r1 := resources[0]
	if r1.AccountId != enabled {
		t.Errorf("AccountId = %d, 应为启用账号 %d", r1.AccountId, enabled)
	}
	if r1.Provider != "aliyun" || r1.Type != "ecs" || r1.InstanceId != "i-001" {
		t.Errorf("资源基本字段 = %+v", r1)
	}
	if r1.ExpireAt == nil || r1.ExpireAt.Format("2006-01-02") != "2027-01-31" {
		t.Errorf("到期日 = %v, 应为 2027-01-31", r1.ExpireAt)
	}
	if r1.CostPrice != 100.5 || r1.SalePrice != 0 {
		t.Errorf("成本价/售价 = %v/%v, 应为 100.5/0（售价空默认 0）", r1.CostPrice, r1.SalePrice)
	}
	if r1.CreateBy != 7 {
		t.Errorf("CreateBy = %d, 应为 7", r1.CreateBy)
	}
	if resources[1].SalePrice != 80 {
		t.Errorf("第二行售价 = %v, 应为 80", resources[1].SalePrice)
	}
}

// TestImportResourcesRejectsSoftDeletedAccount 已软删的云账号视同不存在：
// 行回执「云账号不存在」，不能把资源挂到死账号上（ModelTime 毫秒标记
// 软删，查询必须排除 deleted_at != 0 的行）。
func TestImportResourcesRejectsSoftDeletedAccount(t *testing.T) {
	db := openLedgerDB(t)
	jia := insertCustomer(t, db, "甲公司")
	dead := insertCloudAccount(t, db, jia, cloudmodels.AccountStatusEnabled)
	if err := db.Delete(&cloudmodels.CloudAccount{}, dead).Error; err != nil {
		t.Fatal(err)
	}

	rows := [][]string{
		resourceHeader(),
		{"甲公司", strconv.Itoa(dead), "ecs", "i-001", "挂死账号", "", "", "", "", ""},
	}
	result, err := ImportResources(db, buildXlsx(t, rows), 7)
	if err != nil {
		t.Fatalf("软删账号应行回执而非报错: %v", err)
	}
	if result.Total != 1 || result.Success != 0 || result.Failed != 1 {
		t.Fatalf("回执 = %+v, 应 Total=1 Success=0 Failed=1", result)
	}
	wantError(t, result.Errors, 2, "云账号不存在")
	var n int64
	db.Model(&cloudmodels.CloudResource{}).Count(&n)
	if n != 0 {
		t.Errorf("cloud_resource 行数 = %d, 应为 0", n)
	}
}

// TestImportResourcesRejectsInstancesTakenInDb 库内已有同 (account_id,
// instance_id) 资源（如云同步已写入）时该行回执「实例已存在」，其余行
// 照常入库——不再让唯一索引把整批打成 500（I6）。
func TestImportResourcesRejectsInstancesTakenInDb(t *testing.T) {
	db := openLedgerDB(t)
	jia := insertCustomer(t, db, "甲公司")
	en := insertCloudAccount(t, db, jia, cloudmodels.AccountStatusEnabled)
	// 库内已有实例：模拟云同步写入的同键资源。
	existing := cloudmodels.CloudResource{AccountId: en, Provider: "aliyun", Type: "ecs", InstanceId: "i-001", Name: "同步写入"}
	if err := db.Create(&existing).Error; err != nil {
		t.Fatal(err)
	}

	rows := [][]string{
		resourceHeader(),
		{"甲公司", strconv.Itoa(en), "ecs", "i-001", "撞库内实例", "", "", "", "", ""}, // 第2行 与库内同键
		{"甲公司", strconv.Itoa(en), "ecs", "i-002", "合法行", "", "", "", "", ""},   // 第3行 照常入库
	}
	result, err := ImportResources(db, buildXlsx(t, rows), 7)
	if err != nil {
		t.Fatalf("库内撞实例应行回执而非报错: %v", err)
	}
	if result.Total != 2 || result.Success != 1 || result.Failed != 1 {
		t.Fatalf("回执 = %+v, 应 Total=2 Success=1 Failed=1", result)
	}
	wantError(t, result.Errors, 2, "实例已存在（可能已由云同步写入）: i-001")

	var resources []cloudmodels.CloudResource
	if err := db.Order("id").Find(&resources).Error; err != nil {
		t.Fatal(err)
	}
	if len(resources) != 2 {
		t.Fatalf("cloud_resource 行数 = %d, 应为 2（库内原行 + 合法导入行）", len(resources))
	}
	if resources[1].InstanceId != "i-002" || resources[1].Name != "合法行" {
		t.Fatalf("合法行未入库: %+v", resources[1])
	}
}

// TestImportResourcesRejectsDuplicateInstancesInFile 同文件两行同
// (云账号ID, 实例ID)：第二行回执「文件内实例重复」，第一行照常入库（I6）。
func TestImportResourcesRejectsDuplicateInstancesInFile(t *testing.T) {
	db := openLedgerDB(t)
	jia := insertCustomer(t, db, "甲公司")
	en := insertCloudAccount(t, db, jia, cloudmodels.AccountStatusEnabled)

	rows := [][]string{
		resourceHeader(),
		{"甲公司", strconv.Itoa(en), "ecs", "i-001", "首次出现", "", "", "", "", ""}, // 第2行 合法（首次出现）
		{"甲公司", strconv.Itoa(en), "ecs", "i-001", "复制行忘改ID", "", "", "", "", ""}, // 第3行 与第2行同键
	}
	result, err := ImportResources(db, buildXlsx(t, rows), 7)
	if err != nil {
		t.Fatalf("同文件重复实例应行回执而非报错: %v", err)
	}
	if result.Total != 2 || result.Success != 1 || result.Failed != 1 {
		t.Fatalf("回执 = %+v, 应 Total=2 Success=1 Failed=1", result)
	}
	wantError(t, result.Errors, 3, "文件内实例重复: i-001")

	var n int64
	db.Model(&cloudmodels.CloudResource{}).Count(&n)
	if n != 1 {
		t.Errorf("cloud_resource 行数 = %d, 应为 1（首行入库、重复行不落）", n)
	}
}

// TestImportResourcesRollsBackOnWriteFailure R3-6 deferred：写入失败
// 整批回滚——第二条 Create 报错时，第一条已写入的行必须被事务回退。
// 通过 GORM After("gorm:create") 钩子对指定 instance_id 注入失败。
func TestImportResourcesRollsBackOnWriteFailure(t *testing.T) {
	db := openLedgerDB(t)
	jia := insertCustomer(t, db, "甲公司")
	en := insertCloudAccount(t, db, jia, cloudmodels.AccountStatusEnabled)

	// 先导入两行合法资源。
	rows := [][]string{
		resourceHeader(),
		{"甲公司", strconv.Itoa(en), "ecs", "i-001", "行一", "", "", "", "", ""},
		{"甲公司", strconv.Itoa(en), "ecs", "i-002", "行二", "", "", "", "", ""},
	}
	if _, err := ImportResources(db, buildXlsx(t, rows), 7); err != nil {
		t.Fatalf("预置导入: %v", err)
	}

	// 再导入两行：预查通过（库内尚无 i-010/i-011），用 GORM 钩子注入
	// 第二次 Create 失败，验证事务整批回滚——第一行不得残留。
	db.Callback().Create().After("gorm:create").Register("test/fail_second_create", func(tx *gorm.DB) {
		if tx.Statement.Table == "cloud_resource" && tx.Statement.Dest != nil {
			if r, ok := tx.Statement.Dest.(*cloudmodels.CloudResource); ok && r.InstanceId == "i-011" {
				tx.AddError(errors.New("注入的写入失败"))
			}
		}
	})
	t.Cleanup(func() {
		db.Callback().Create().Remove("test/fail_second_create")
	})

	failRows := [][]string{
		resourceHeader(),
		{"甲公司", strconv.Itoa(en), "ecs", "i-010", "应被回滚的行", "", "", "", "", ""},
		{"甲公司", strconv.Itoa(en), "ecs", "i-011", "注定失败的行", "", "", "", "", ""},
	}
	_, err := ImportResources(db, buildXlsx(t, failRows), 7)
	if err == nil {
		t.Fatal("注入的写入失败应使导入报错")
	}
	var n int64
	db.Model(&cloudmodels.CloudResource{}).Where("instance_id IN ?", []string{"i-010", "i-011"}).Count(&n)
	if n != 0 {
		t.Fatalf("写入失败后整批应回滚，残留 %d 行", n)
	}
	// 原有两行不受影响。
	db.Model(&cloudmodels.CloudResource{}).Where("instance_id IN ?", []string{"i-001", "i-002"}).Count(&n)
	if n != 2 {
		t.Fatalf("回滚不应波及库内原有行，剩 %d 行", n)
	}
}

// ---------------------------------------------------------------------------
// 模板下载与格式错误
// ---------------------------------------------------------------------------

// textFormatColumns 各模板需要预设文本格式（@）的日期列（0 起列索引，
// 与表头序一致）：Excel 会把输入自动转成日期类型，转后的表示不再是
// YYYY-MM-DD 而被行回执——列级文本格式从源头避免。
var textFormatColumns = map[string][]int{
	"客户":  nil,
	"合同":  {3, 4, 5, 7}, // 签订日/服务起/服务止/年费到期日
	"云资源": {7},          // 到期日
}

func TestTemplatesRoundTripHeaders(t *testing.T) {
	cases := []struct {
		name    string
		build   func() ([]byte, error)
		headers []string
	}{
		{"客户", BuildCustomerTemplate, customerHeaders},
		{"合同", BuildContractTemplate, contractHeaders},
		{"云资源", BuildResourceTemplate, resourceHeaders},
	}
	for _, tc := range cases {
		body, err := tc.build()
		if err != nil {
			t.Fatalf("%s 模板生成: %v", tc.name, err)
		}
		f, err := excelize.OpenReader(bytes.NewReader(body))
		if err != nil {
			t.Fatalf("%s 模板打开: %v", tc.name, err)
		}
		defer f.Close()
		got, err := f.GetRows(f.GetSheetName(0))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 {
			t.Fatalf("%s 模板无内容", tc.name)
		}
		for i, want := range tc.headers {
			if cellAt(got[0], i) != want {
				t.Errorf("%s 模板表头第 %d 列 = %q, 应为 %q", tc.name, i+1, cellAt(got[0], i), want)
			}
		}
		if err := checkHeader(got[0], tc.headers); err != nil {
			t.Errorf("%s 模板未通过自身表头校验: %v", tc.name, err)
		}
		for _, col := range textFormatColumns[tc.name] {
			colName, err := excelize.ColumnNumberToName(col + 1)
			if err != nil {
				t.Fatal(err)
			}
			styleID, err := f.GetColStyle(f.GetSheetName(0), colName)
			if err != nil {
				t.Fatalf("%s 模板读取列 %s 样式: %v", tc.name, colName, err)
			}
			style, err := f.GetStyle(styleID)
			if err != nil {
				t.Fatalf("%s 模板读取列 %s 样式定义: %v", tc.name, colName, err)
			}
			if style.CustomNumFmt == nil || *style.CustomNumFmt != "@" {
				t.Errorf("%s 模板日期列 %s 应为文本格式(@)，实际 %v", tc.name, colName, style.CustomNumFmt)
			}
		}
	}
}

// TestImportsRejectWrongHeader 表头不合法属于请求错误（ImportFormatError），
// apis 层据此返回 422，且不进事务。
func TestImportsRejectWrongHeader(t *testing.T) {
	db := openLedgerDB(t)
	wrong := buildXlsx(t, [][]string{{"列一", "列二"}, {"甲", "乙"}})
	imports := []struct {
		name string
		call func() (ImportResult, error)
	}{
		{"客户", func() (ImportResult, error) { return ImportCustomers(db, wrong, 7) }},
		{"合同", func() (ImportResult, error) { return ImportContracts(db, wrong, 7) }},
		{"云资源", func() (ImportResult, error) { return ImportResources(db, wrong, 7) }},
	}
	for _, tc := range imports {
		_, err := tc.call()
		if err == nil {
			t.Fatalf("%s 导入应因表头错误失败", tc.name)
		}
		var formatErr *ImportFormatError
		if !errors.As(err, &formatErr) {
			t.Errorf("%s 导入错误应为 *ImportFormatError, 实际 %T", tc.name, err)
		}
	}
}
