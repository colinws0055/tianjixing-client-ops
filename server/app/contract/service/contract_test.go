package service

import (
	"errors"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/contract/models"
	dto "tianjixing/client-ops/app/contract/service/dto"
	customermodels "tianjixing/client-ops/app/customer/models"
)

// openDB 打开独立的内存库，迁移合同与客户两张表。
func openDB(t *testing.T, name string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+name+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.Contract{}, &customermodels.Customer{}); err != nil {
		t.Fatalf("automigrate: %v", err)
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

func insertCustomer(t *testing.T, db *gorm.DB, name string) int {
	t.Helper()
	c := customermodels.Customer{CompanyName: name}
	if err := db.Create(&c).Error; err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	return c.CustomerId
}

func strp(s string) *string { return &s }

func day(s string) *time.Time {
	t, _ := time.ParseInLocation("2006-01-02", s, time.Local)
	return &t
}

// 止早于起被服务入口拒绝且不落库：DTO 层与服务层共用同一份校验，绕过 DTO 直接调用服务层也必须被拒。
func TestContractServiceEndBeforeStartRejected(t *testing.T) {
	db := openDB(t, "TestContractServiceEndBeforeStartRejected")
	cid := insertCustomer(t, db, "示例公司")

	req := dto.ContractControl{
		ContractName: "年度运维", CustomerId: cid,
		ServiceStart: strp("2026-06-01"), ServiceEnd: strp("2026-05-31"),
	}
	if _, err := req.ToModel(); !errors.Is(err, dto.ErrServiceRange) {
		t.Fatalf("ToModel err = %v, want ErrServiceRange", err)
	}

	// 绕过 DTO，直接以违规模型进入服务层入口。
	bad := &models.Contract{
		ContractName: "年度运维", CustomerId: cid,
		ServiceStart: day("2026-06-01"), ServiceEnd: day("2026-05-31"),
	}
	if err := CreateContract(db, bad, 1, allowAll); !errors.Is(err, dto.ErrServiceRange) {
		t.Fatalf("CreateContract err = %v, want ErrServiceRange", err)
	}
	var n int64
	db.Model(&models.Contract{}).Count(&n)
	if n != 0 {
		t.Fatalf("rejected contract was stored, count = %d", n)
	}
}

// 编辑入口同样拒绝止早于起，且原记录保持不变。
func TestContractUpdateEndBeforeStartRejected(t *testing.T) {
	db := openDB(t, "TestContractUpdateEndBeforeStartRejected")
	cid := insertCustomer(t, db, "示例公司")
	m := &models.Contract{ContractName: "原合同", CustomerId: cid, ServiceStart: day("2026-01-01"), ServiceEnd: day("2026-12-31")}
	if err := CreateContract(db, m, 1, allowAll); err != nil {
		t.Fatalf("CreateContract: %v", err)
	}

	bad := &models.Contract{
		ContractId: m.ContractId, ContractName: "被改坏", CustomerId: cid,
		ServiceStart: day("2026-06-01"), ServiceEnd: day("2026-05-31"),
	}
	if err := UpdateContract(db, bad, 1, allowAll); !errors.Is(err, dto.ErrServiceRange) {
		t.Fatalf("UpdateContract err = %v, want ErrServiceRange", err)
	}
	got, err := GetContract(db, m.ContractId, allowAll)
	if err != nil {
		t.Fatalf("GetContract: %v", err)
	}
	if got.ContractName != "原合同" {
		t.Fatalf("rejected update was persisted: %+v", got)
	}
}

// 止等于起合法，表示同日服务。
func TestContractServiceEndEqualStartAllowed(t *testing.T) {
	db := openDB(t, "TestContractServiceEndEqualStartAllowed")
	cid := insertCustomer(t, db, "示例公司")
	req := dto.ContractControl{
		ContractName: "一日服务", CustomerId: cid,
		ServiceStart: strp("2026-06-01"), ServiceEnd: strp("2026-06-01"),
	}
	m, err := req.ToModel()
	if err != nil {
		t.Fatalf("ToModel: %v", err)
	}
	if err := CreateContract(db, m, 1, allowAll); err != nil {
		t.Fatalf("CreateContract: %v", err)
	}
}

// 年费到期日缺省且有年费、服务止非空时，由服务止推导。
func TestContractAnnualFeeDueDerivedFromServiceEnd(t *testing.T) {
	req := dto.ContractControl{
		ContractName: "推导", CustomerId: 1, AnnualFee: 3000,
		ServiceStart: strp("2026-01-01"), ServiceEnd: strp("2026-12-31"),
	}
	m, err := req.ToModel()
	if err != nil {
		t.Fatalf("ToModel: %v", err)
	}
	if m.AnnualFeeDue == nil || !m.AnnualFeeDue.Equal(*day("2026-12-31")) {
		t.Fatalf("AnnualFeeDue = %v, want 2026-12-31", m.AnnualFeeDue)
	}

	// 显式填写的到期日优先，不被推导覆盖。
	req.AnnualFeeDue = strp("2027-01-15")
	m, err = req.ToModel()
	if err != nil {
		t.Fatalf("ToModel: %v", err)
	}
	if m.AnnualFeeDue == nil || !m.AnnualFeeDue.Equal(*day("2027-01-15")) {
		t.Fatalf("AnnualFeeDue = %v, want 2027-01-15", m.AnnualFeeDue)
	}
}

// 金额为负被拒。
func TestContractNegativeAmountRejected(t *testing.T) {
	req := dto.ContractControl{ContractName: "负数", CustomerId: 1, Amount: -1}
	if _, err := req.ToModel(); !errors.Is(err, dto.ErrNegativeAmount) {
		t.Fatalf("Amount=-1 err = %v, want ErrNegativeAmount", err)
	}
	req = dto.ContractControl{ContractName: "负年费", CustomerId: 1, AnnualFee: -0.01}
	if _, err := req.ToModel(); !errors.Is(err, dto.ErrNegativeAmount) {
		t.Fatalf("AnnualFee=-0.01 err = %v, want ErrNegativeAmount", err)
	}
}

// 正常新增、查询、编辑、再查询，往返一致。
func TestContractCRUDRoundTrip(t *testing.T) {
	db := openDB(t, "TestContractCRUDRoundTrip")
	cid := insertCustomer(t, db, "示例公司")

	req := dto.ContractControl{
		ContractName: "年度运维", CustomerId: cid, Amount: 12000.5, AnnualFee: 3000,
		SignDate: strp("2026-01-05"), ServiceStart: strp("2026-01-01"), ServiceEnd: strp("2026-12-31"),
	}
	m, err := req.ToModel()
	if err != nil {
		t.Fatalf("ToModel: %v", err)
	}
	// 客户端指定的主键必须被忽略，由数据库分配。
	m.ContractId = 999
	if err := CreateContract(db, m, 9, allowAll); err != nil {
		t.Fatalf("CreateContract: %v", err)
	}
	if m.ContractId == 999 || m.ContractId <= 0 {
		t.Fatalf("ContractId = %d, want database-assigned id (not the client-supplied 999)", m.ContractId)
	}

	got, err := GetContract(db, m.ContractId, allowAll)
	if err != nil {
		t.Fatalf("GetContract: %v", err)
	}
	if got.ContractName != "年度运维" || got.Amount != 12000.5 || got.AnnualFee != 3000 || got.CustomerId != cid {
		t.Fatalf("round trip mismatch: %+v", got)
	}
	if got.AnnualFeeDue == nil || !got.AnnualFeeDue.Equal(*day("2026-12-31")) {
		t.Fatalf("AnnualFeeDue not stored: %v", got.AnnualFeeDue)
	}
	if got.CreateBy != 9 {
		t.Fatalf("CreateBy = %d, want 9", got.CreateBy)
	}

	upd := dto.ContractControl{
		ContractId: got.ContractId, ContractName: "年度运维（续）", CustomerId: cid, Amount: 15000,
		ServiceStart: strp("2027-01-01"), ServiceEnd: strp("2027-12-31"), AnnualFee: 3500,
	}
	um, err := upd.ToModel()
	if err != nil {
		t.Fatalf("ToModel update: %v", err)
	}
	if err := UpdateContract(db, um, 10, allowAll); err != nil {
		t.Fatalf("UpdateContract: %v", err)
	}
	got, err = GetContract(db, got.ContractId, allowAll)
	if err != nil {
		t.Fatalf("GetContract after update: %v", err)
	}
	if got.ContractName != "年度运维（续）" || got.Amount != 15000 || got.AnnualFee != 3500 {
		t.Fatalf("update not persisted: %+v", got)
	}
	if got.AnnualFeeDue == nil || !got.AnnualFeeDue.Equal(*day("2027-12-31")) {
		t.Fatalf("AnnualFeeDue after update = %v, want 2027-12-31", got.AnnualFeeDue)
	}
}

// 挂靠到范围外的客户时视同客户不存在。
func TestContractOutOfScopeCustomerNotFound(t *testing.T) {
	db := openDB(t, "TestContractOutOfScopeCustomerNotFound")
	cid := insertCustomer(t, db, "示例公司")
	none := func(d *gorm.DB) *gorm.DB { return d.Where("1 = 0") }

	m := &models.Contract{ContractName: "越权", CustomerId: cid}
	if err := CreateContract(db, m, 1, none); !errors.Is(err, ErrCustomerNotFound) {
		t.Fatalf("CreateContract out of scope err = %v, want ErrCustomerNotFound", err)
	}
	if _, err := GetContract(db, 1, none); !errors.Is(err, ErrContractNotFound) {
		t.Fatalf("GetContract out of scope err = %v, want ErrContractNotFound", err)
	}
}

// onlyCustomer 模拟调用方的客户数据范围：仅 customer_id 为 id 的客户可见。
func onlyCustomer(id int) func(*gorm.DB) *gorm.DB {
	return func(d *gorm.DB) *gorm.DB { return d.Where("customer_id = ?", id) }
}

// 列表只返回挂靠于范围内客户的合同，范围外客户的合同不可见。
func TestContractListRespectsCustomerScope(t *testing.T) {
	db := openDB(t, "TestContractListRespectsCustomerScope")
	inCid := insertCustomer(t, db, "范围内客户")
	outCid := insertCustomer(t, db, "范围外客户")
	for _, m := range []*models.Contract{
		{ContractName: "范围内合同", CustomerId: inCid},
		{ContractName: "范围外合同", CustomerId: outCid},
	} {
		if err := CreateContract(db, m, 1, allowAll); err != nil {
			t.Fatalf("CreateContract: %v", err)
		}
	}

	list, count, err := ListContracts(db, onlyCustomer(inCid), nil, func(d *gorm.DB) *gorm.DB { return d })
	if err != nil {
		t.Fatalf("ListContracts: %v", err)
	}
	if count != 1 || len(list) != 1 || list[0].ContractName != "范围内合同" {
		t.Fatalf("scoped list = %d rows (count %d), want only 范围内合同: %+v", len(list), count, list)
	}
}

// 详情：范围外的合同视同不存在。
func TestContractGetOutOfScopeNotFound(t *testing.T) {
	db := openDB(t, "TestContractGetOutOfScopeNotFound")
	outCid := insertCustomer(t, db, "范围外客户")
	m := &models.Contract{ContractName: "范围外合同", CustomerId: outCid}
	if err := CreateContract(db, m, 1, allowAll); err != nil {
		t.Fatalf("CreateContract: %v", err)
	}
	inCid := insertCustomer(t, db, "范围内客户")
	if _, err := GetContract(db, m.ContractId, onlyCustomer(inCid)); !errors.Is(err, ErrContractNotFound) {
		t.Fatalf("GetContract out of scope err = %v, want ErrContractNotFound", err)
	}
}

// 编辑：原合同挂靠的客户已越界，拒绝且不改动记录。
func TestContractUpdateOriginalOutOfScope(t *testing.T) {
	db := openDB(t, "TestContractUpdateOriginalOutOfScope")
	inCid := insertCustomer(t, db, "范围内客户")
	outCid := insertCustomer(t, db, "范围外客户")
	m := &models.Contract{ContractName: "原合同", CustomerId: outCid}
	if err := CreateContract(db, m, 1, allowAll); err != nil {
		t.Fatalf("CreateContract: %v", err)
	}

	upd := &models.Contract{ContractId: m.ContractId, ContractName: "越界改写", CustomerId: inCid}
	if err := UpdateContract(db, upd, 1, onlyCustomer(inCid)); !errors.Is(err, ErrContractNotFound) {
		t.Fatalf("UpdateContract err = %v, want ErrContractNotFound", err)
	}
	got, err := GetContract(db, m.ContractId, allowAll)
	if err != nil {
		t.Fatalf("GetContract: %v", err)
	}
	if got.ContractName != "原合同" || got.CustomerId != outCid {
		t.Fatalf("out-of-scope update was persisted: %+v", got)
	}
}

// 编辑：原合同在范围内，但改挂到范围外的客户，拒绝且不改动记录。
func TestContractUpdateRetargetOutOfScope(t *testing.T) {
	db := openDB(t, "TestContractUpdateRetargetOutOfScope")
	inCid := insertCustomer(t, db, "范围内客户")
	outCid := insertCustomer(t, db, "范围外客户")
	m := &models.Contract{ContractName: "原合同", CustomerId: inCid}
	if err := CreateContract(db, m, 1, allowAll); err != nil {
		t.Fatalf("CreateContract: %v", err)
	}

	upd := &models.Contract{ContractId: m.ContractId, ContractName: "改挂", CustomerId: outCid}
	if err := UpdateContract(db, upd, 1, onlyCustomer(inCid)); !errors.Is(err, ErrCustomerNotFound) {
		t.Fatalf("UpdateContract retarget err = %v, want ErrCustomerNotFound", err)
	}
	got, err := GetContract(db, m.ContractId, allowAll)
	if err != nil {
		t.Fatalf("GetContract: %v", err)
	}
	if got.CustomerId != inCid || got.ContractName != "原合同" {
		t.Fatalf("retarget to out-of-scope customer was persisted: %+v", got)
	}
}

// 删除：合同挂靠的客户已移出范围，即使是合同创建人也不可删除，且合同仍存在。
func TestContractDeleteOutOfScope(t *testing.T) {
	db := openDB(t, "TestContractDeleteOutOfScope")
	inCid := insertCustomer(t, db, "范围内客户")
	outCid := insertCustomer(t, db, "范围外客户")
	m := &models.Contract{ContractName: "待删合同", CustomerId: outCid}
	if err := CreateContract(db, m, 7, allowAll); err != nil {
		t.Fatalf("CreateContract: %v", err)
	}

	// 创建人 7 仍在调用方范围内，但合同所挂客户已越界：通用删除会放行，这里必须拒绝。
	if err := DeleteContract(db, m.ContractId, 7, onlyCustomer(inCid)); !errors.Is(err, ErrContractNotFound) {
		t.Fatalf("DeleteContract out of scope err = %v, want ErrContractNotFound", err)
	}
	if _, err := GetContract(db, m.ContractId, allowAll); err != nil {
		t.Fatalf("out-of-scope delete removed the contract: %v", err)
	}
}

// 删除：范围内的合同正常软删除，之后不可再查。
func TestContractDeleteInScope(t *testing.T) {
	db := openDB(t, "TestContractDeleteInScope")
	inCid := insertCustomer(t, db, "范围内客户")
	m := &models.Contract{ContractName: "待删合同", CustomerId: inCid}
	if err := CreateContract(db, m, 7, allowAll); err != nil {
		t.Fatalf("CreateContract: %v", err)
	}
	if err := DeleteContract(db, m.ContractId, 7, onlyCustomer(inCid)); err != nil {
		t.Fatalf("DeleteContract: %v", err)
	}
	if _, err := GetContract(db, m.ContractId, allowAll); !errors.Is(err, ErrContractNotFound) {
		t.Fatalf("deleted contract still visible, err = %v", err)
	}
}
