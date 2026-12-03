// Package service 台账一次性导入（PRD F21）：客户/合同/云资源三模板的
// 解析、校验与整批写入。结构以 lead 导入（app/lead/service/import.go）
// 为参照：行级校验失败只回执不入库，写入失败整批回滚；表头/格式错误
// 以 ImportFormatError 返回，不进事务。
package service

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	cloudmodels "tianjixing/client-ops/app/cloud/models"
	"tianjixing/client-ops/app/cloud/provider"
	contractmodels "tianjixing/client-ops/app/contract/models"
	contractdto "tianjixing/client-ops/app/contract/service/dto"
	customermodels "tianjixing/client-ops/app/customer/models"
	leaddto "tianjixing/client-ops/app/lead/service/dto"
)

// 三模板表头，顺序与模板列序一致（F21 钉死，逐字使用）。
var (
	customerHeaders = []string{"公司名", "联系人", "手机号", "行业", "备注"}
	contractHeaders = []string{"客户公司名", "合同名称", "金额", "签订日", "服务起", "服务止", "年服务费", "年费到期日"}
	resourceHeaders = []string{"客户公司名", "云账号ID", "资源类型", "实例ID", "名称", "地域", "规格", "到期日", "成本价", "售价"}
)

// defaultIndustry 客户导入行「行业」为空时的默认值（行业为普通字符串字段）。
const defaultIndustry = "未分类"

// dateLayout 日期列格式，与 contract dto 的入参格式一致。
const dateLayout = "2006-01-02"

// allowedResourceTypes 资源类型白名单，取值与云资源同步（F13）一致。
var allowedResourceTypes = map[string]bool{
	provider.TypeECS:    true,
	provider.TypeDomain: true,
	provider.TypeCert:   true,
	provider.TypeOSS:    true,
}

// ImportRowError 失败行：行号从 1 计，表头为第 1 行，数据从第 2 行起。
type ImportRowError struct {
	Row    int    `json:"row"`
	Reason string `json:"reason"`
}

// ImportResult 导入回执。合法行照常入库，失败行只回执不入库。
// 导入即新建、不查重（重复导入产生重复行属用户操作问题）。
type ImportResult struct {
	Total   int              `json:"total"`
	Success int              `json:"success"`
	Failed  int              `json:"failed"`
	Errors  []ImportRowError `json:"errors"`
}

// ImportFormatError 文件格式或表头不合法，属于请求错误而非写入失败。
type ImportFormatError struct {
	Err error
}

func (e *ImportFormatError) Error() string { return e.Err.Error() }

func (e *ImportFormatError) Unwrap() error { return e.Err }

// ---------------------------------------------------------------------------
// 公共解析工具（复制自 lead 导入，模块独立、不跨包共享）
// ---------------------------------------------------------------------------

// cellAt 取行内第 i 列（0 起）并去首尾空白，越界返回空串。
func cellAt(row []string, i int) string {
	if i < len(row) {
		return strings.TrimSpace(row[i])
	}
	return ""
}

// isBlankRow 判断整行是否全空，空行跳过、不计入 Total。
func isBlankRow(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// checkHeader 校验表头逐列一致（列序即模板列序）。
func checkHeader(header, want []string) error {
	for i, w := range want {
		if cellAt(header, i) != w {
			return fmt.Errorf("表头第 %d 列应为「%s」，请使用下载的模板", i+1, w)
		}
	}
	return nil
}

// openSheet 读取 xlsx 首个工作表并校验表头，返回全部行（含表头行）。
func openSheet(r io.Reader, headers []string) ([][]string, error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, fmt.Errorf("无法读取 Excel 文件，请使用 .xlsx 格式：%w", err)
	}
	defer f.Close()
	sheet := f.GetSheetName(0)
	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("Excel 文件为空")
	}
	if err := checkHeader(rows[0], headers); err != nil {
		return nil, err
	}
	return rows, nil
}

// parseMoney 解析金额列：空串视为 0；解析失败或为负数返回原因。
func parseMoney(name, s string) (float64, string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, ""
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, name + "必须为数字"
	}
	if v < 0 {
		return 0, name + "不可为负数"
	}
	return v, ""
}

// parseDateCell 解析 YYYY-MM-DD 日期列：空串视为未填（返回 nil）。
func parseDateCell(name, s string) (*time.Time, string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, ""
	}
	t, err := time.ParseInLocation(dateLayout, s, time.Local)
	if err != nil {
		return nil, name + "格式应为 YYYY-MM-DD"
	}
	return &t, ""
}

// ---------------------------------------------------------------------------
// 客户模板
// ---------------------------------------------------------------------------

// parsedCustomer 解析出的合法客户行：每行导入时建客户与联系人各一行。
type parsedCustomer struct {
	Row      int
	Customer customermodels.Customer
	Contact  customermodels.CustomerContact // CustomerId 在写入时回填
}

// parseCustomerRows 逐行校验并返回可入库的客户行与失败行回执。
// 同一文件内重复出现的手机号只保留首次出现的行，后续行回执——避免
// 唯一索引在事务里把整批打成失败，用户拿不到行号。
func parseCustomerRows(r io.Reader) ([]parsedCustomer, ImportResult, error) {
	var result ImportResult
	rows, err := openSheet(r, customerHeaders)
	if err != nil {
		return nil, result, err
	}
	var parsed []parsedCustomer
	seenPhones := make(map[string]bool)
	for i := 1; i < len(rows); i++ {
		row := rows[i]
		if isBlankRow(row) {
			continue
		}
		result.Total++
		customer, contact, reason := parseCustomerRow(
			cellAt(row, 0), cellAt(row, 1), cellAt(row, 2), cellAt(row, 3), cellAt(row, 4))
		if reason == "" && seenPhones[contact.Phone] {
			reason = "手机号重复: " + contact.Phone
		}
		if reason != "" {
			result.Errors = append(result.Errors, ImportRowError{Row: i + 1, Reason: reason})
			result.Failed++
			continue
		}
		seenPhones[contact.Phone] = true
		parsed = append(parsed, parsedCustomer{Row: i + 1, Customer: customer, Contact: contact})
	}
	result.Success = len(parsed)
	return parsed, result, nil
}

// parseCustomerRow 校验单行：公司名与手机号必填，手机号复用 lead 的
// ValidatePhone（与手工新建同校验）；行业空则默认「未分类」。
func parseCustomerRow(company, contactName, phone, industry, remark string) (customermodels.Customer, customermodels.CustomerContact, string) {
	company = strings.TrimSpace(company)
	if company == "" {
		return customermodels.Customer{}, customermodels.CustomerContact{}, "公司名为必填"
	}
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return customermodels.Customer{}, customermodels.CustomerContact{}, "手机号为必填"
	}
	if err := leaddto.ValidatePhone(phone); err != nil {
		return customermodels.Customer{}, customermodels.CustomerContact{}, err.Error()
	}
	industry = strings.TrimSpace(industry)
	if industry == "" {
		industry = defaultIndustry
	}
	customer := customermodels.Customer{
		CompanyName: company,
		Industry:    industry,
		Remark:      strings.TrimSpace(remark),
	}
	contact := customermodels.CustomerContact{
		ContactName: strings.TrimSpace(contactName),
		Phone:       phone,
	}
	return customer, contact, ""
}

// ImportCustomers 解析并导入客户台账：每个合法行在一个事务内建客户与
// 联系人各一行。手机号冲突在校验期前移拦截——同一文件内重复（解析循环
// 检测）与库内已有（未软删联系人预查，与 customer 模块 checkPhoneFree
// 同口径）都走行回执，用户拿到行号；唯一索引仅作并发兜底，真被兜住时
// 按写入失败整批回滚。导入即新建，不查重。
func ImportCustomers(db *gorm.DB, r io.Reader, createBy int) (ImportResult, error) {
	parsed, result, err := parseCustomerRows(r)
	if err != nil {
		return ImportResult{}, &ImportFormatError{Err: err}
	}

	// 库内手机号占用预查：一条 IN 查询取全部撞号，命中行回执不入库。
	if len(parsed) > 0 {
		phones := make([]string, 0, len(parsed))
		for _, p := range parsed {
			phones = append(phones, p.Contact.Phone)
		}
		var taken []string
		if err := db.Model(&customermodels.CustomerContact{}).
			Where("phone IN ? AND deleted_at = 0", phones).
			Distinct().Pluck("phone", &taken).Error; err != nil {
			return ImportResult{}, err
		}
		if len(taken) > 0 {
			takenSet := make(map[string]bool, len(taken))
			for _, ph := range taken {
				takenSet[ph] = true
			}
			kept := make([]parsedCustomer, 0, len(parsed))
			for _, p := range parsed {
				if takenSet[p.Contact.Phone] {
					result.Failed++
					result.Errors = append(result.Errors, ImportRowError{Row: p.Row, Reason: "手机号已存在: " + p.Contact.Phone})
					continue
				}
				kept = append(kept, p)
			}
			parsed = kept
			result.Success = len(kept)
		}
	}

	err = db.Transaction(func(tx *gorm.DB) error {
		for _, p := range parsed {
			customer := p.Customer
			customer.CreateBy = createBy
			if err := tx.Create(&customer).Error; err != nil {
				return err
			}
			contact := p.Contact
			contact.CustomerId = customer.CustomerId
			contact.CreateBy = createBy
			if err := tx.Create(&contact).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return ImportResult{}, err
	}
	return result, nil
}

// ---------------------------------------------------------------------------
// 合同模板
// ---------------------------------------------------------------------------

// parsedContract 解析出的合法合同行；CompanyName 供事务前的客户匹配。
type parsedContract struct {
	Row         int
	CompanyName string
	Contract    contractmodels.Contract // CustomerId 在匹配客户后回填
}

// parseContractRows 逐行校验并返回可入库的合同行与失败行回执。
func parseContractRows(r io.Reader) ([]parsedContract, ImportResult, error) {
	var result ImportResult
	rows, err := openSheet(r, contractHeaders)
	if err != nil {
		return nil, result, err
	}
	var parsed []parsedContract
	for i := 1; i < len(rows); i++ {
		row := rows[i]
		if isBlankRow(row) {
			continue
		}
		result.Total++
		companyName, m, err := parseContractRow(
			cellAt(row, 0), cellAt(row, 1), cellAt(row, 2), cellAt(row, 3),
			cellAt(row, 4), cellAt(row, 5), cellAt(row, 6), cellAt(row, 7))
		if err != nil {
			result.Errors = append(result.Errors, ImportRowError{Row: i + 1, Reason: err.Error()})
			result.Failed++
			continue
		}
		parsed = append(parsed, parsedContract{Row: i + 1, CompanyName: companyName, Contract: m})
	}
	result.Success = len(parsed)
	return parsed, result, nil
}

// parseContractRow 校验单行：金额/年服务费非负、日期 YYYY-MM-DD、服务止
// 不早于服务起（复用 contract dto 的错误口径）。挂靠客户在导入时按公司名
// 匹配，行内不校验。年费到期日为空、年服务费大于 0 且服务止非空时取服务
// 止日期，与手工新建（ContractControl.ToModel）同构，供 R3 提醒扫描读取。
func parseContractRow(company, name, amount, sign, start, end, fee, due string) (string, contractmodels.Contract, error) {
	company = strings.TrimSpace(company)
	if company == "" {
		return "", contractmodels.Contract{}, errors.New("客户公司名为必填")
	}
	amountV, reason := parseMoney("金额", amount)
	if reason != "" {
		return "", contractmodels.Contract{}, errors.New(reason)
	}
	feeV, reason := parseMoney("年服务费", fee)
	if reason != "" {
		return "", contractmodels.Contract{}, errors.New(reason)
	}
	signT, reason := parseDateCell("签订日", sign)
	if reason != "" {
		return "", contractmodels.Contract{}, errors.New(reason)
	}
	startT, reason := parseDateCell("服务起日期", start)
	if reason != "" {
		return "", contractmodels.Contract{}, errors.New(reason)
	}
	endT, reason := parseDateCell("服务止日期", end)
	if reason != "" {
		return "", contractmodels.Contract{}, errors.New(reason)
	}
	dueT, reason := parseDateCell("年费到期日", due)
	if reason != "" {
		return "", contractmodels.Contract{}, errors.New(reason)
	}
	if startT != nil && endT != nil && endT.Before(*startT) {
		return "", contractmodels.Contract{}, contractdto.ErrServiceRange
	}
	if dueT == nil && feeV > 0 && endT != nil {
		dueT = endT
	}
	return company, contractmodels.Contract{
		ContractName: strings.TrimSpace(name),
		Amount:       amountV,
		SignDate:     signT,
		ServiceStart: startT,
		ServiceEnd:   endT,
		AnnualFee:    feeV,
		AnnualFeeDue: dueT,
	}, nil
}

// ImportContracts 解析并导入合同台账：「客户公司名」精确匹配未软删的
// customer.company_name（同名多行取 id 最小者），不存在该行失败；匹配
// 后再过一遍 ValidateContract 终检（与手工新建同校验红线）。写入整批
// 一个事务，任一行失败全部回滚。
func ImportContracts(db *gorm.DB, r io.Reader, createBy int) (ImportResult, error) {
	parsed, result, err := parseContractRows(r)
	if err != nil {
		return ImportResult{}, &ImportFormatError{Err: err}
	}

	// 公司名 -> customer_id（0 表示不存在，负缓存避免同名片段重复查询）。
	customerIds := make(map[string]int)
	ready := make([]parsedContract, 0, len(parsed))
	for _, p := range parsed {
		custId, ok := customerIds[p.CompanyName]
		if !ok {
			var c customermodels.Customer
			err := db.Where("company_name = ? AND deleted_at = 0", p.CompanyName).
				Order("customer_id").First(&c).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return ImportResult{}, err
			}
			customerIds[p.CompanyName] = c.CustomerId
			custId = c.CustomerId
		}
		if custId == 0 {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{Row: p.Row, Reason: "客户不存在: " + p.CompanyName})
			continue
		}
		m := p.Contract
		m.CustomerId = custId
		if err := contractdto.ValidateContract(&m); err != nil {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{Row: p.Row, Reason: err.Error()})
			continue
		}
		p.Contract = m
		ready = append(ready, p)
	}
	result.Success = len(ready)

	err = db.Transaction(func(tx *gorm.DB) error {
		for i := range ready {
			ready[i].Contract.CreateBy = createBy
			if err := tx.Create(&ready[i].Contract).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return ImportResult{}, err
	}
	return result, nil
}

// ---------------------------------------------------------------------------
// 云资源模板
// ---------------------------------------------------------------------------

// parsedResource 解析出的合法资源行；CompanyName 与 AccountId 供事务前
// 的「客户公司名 + 云账号ID」双匹配。
type parsedResource struct {
	Row         int
	CompanyName string
	AccountId   int
	Resource    cloudmodels.CloudResource // AccountId/Provider 在匹配账号后回填
}

// parseResourceRows 逐行校验并返回可入库的资源行与失败行回执。
// 同一文件内重复出现的「云账号ID|实例ID」只保留首次出现的行，后续行
// 回执（I6）——避免唯一索引在事务里把整批打成失败，用户拿不到行号。
func parseResourceRows(r io.Reader) ([]parsedResource, ImportResult, error) {
	var result ImportResult
	rows, err := openSheet(r, resourceHeaders)
	if err != nil {
		return nil, result, err
	}
	var parsed []parsedResource
	seenInstances := make(map[string]bool)
	for i := 1; i < len(rows); i++ {
		row := rows[i]
		if isBlankRow(row) {
			continue
		}
		result.Total++
		companyName, accountId, m, err := parseResourceRow(
			cellAt(row, 0), cellAt(row, 1), cellAt(row, 2), cellAt(row, 3),
			cellAt(row, 4), cellAt(row, 5), cellAt(row, 6), cellAt(row, 7),
			cellAt(row, 8), cellAt(row, 9))
		if err != nil {
			result.Errors = append(result.Errors, ImportRowError{Row: i + 1, Reason: err.Error()})
			result.Failed++
			continue
		}
		instanceKey := fmt.Sprintf("%d|%s", accountId, m.InstanceId)
		if seenInstances[instanceKey] {
			result.Errors = append(result.Errors, ImportRowError{Row: i + 1, Reason: "文件内实例重复: " + m.InstanceId})
			result.Failed++
			continue
		}
		seenInstances[instanceKey] = true
		parsed = append(parsed, parsedResource{Row: i + 1, CompanyName: companyName, AccountId: accountId, Resource: m})
	}
	result.Success = len(parsed)
	return parsed, result, nil
}

// parseResourceRow 校验单行：资源类型限 ecs/domain/cert/oss（与同步取值
// 一致）；到期日可空；成本价/售价非负，售价空默认 0。归属账号由导入时
// 双匹配校验，行内不校验。
func parseResourceRow(company, accountId, rtype, instanceId, name, region, spec, expire, cost, sale string) (string, int, cloudmodels.CloudResource, error) {
	company = strings.TrimSpace(company)
	if company == "" {
		return "", 0, cloudmodels.CloudResource{}, errors.New("客户公司名为必填")
	}
	accountId = strings.TrimSpace(accountId)
	acctId, err := strconv.Atoi(accountId)
	if err != nil {
		return "", 0, cloudmodels.CloudResource{}, errors.New("云账号ID必须为数字")
	}
	rtype = strings.TrimSpace(rtype)
	if !allowedResourceTypes[rtype] {
		return "", 0, cloudmodels.CloudResource{}, errors.New("资源类型仅支持 ecs/domain/cert/oss")
	}
	instanceId = strings.TrimSpace(instanceId)
	if instanceId == "" {
		return "", 0, cloudmodels.CloudResource{}, errors.New("实例ID为必填")
	}
	expireT, reason := parseDateCell("到期日", expire)
	if reason != "" {
		return "", 0, cloudmodels.CloudResource{}, errors.New(reason)
	}
	costV, reason := parseMoney("成本价", cost)
	if reason != "" {
		return "", 0, cloudmodels.CloudResource{}, errors.New(reason)
	}
	saleV, reason := parseMoney("售价", sale)
	if reason != "" {
		return "", 0, cloudmodels.CloudResource{}, errors.New(reason)
	}
	return company, acctId, cloudmodels.CloudResource{
		Type:       rtype,
		InstanceId: instanceId,
		Name:       strings.TrimSpace(name),
		Region:     strings.TrimSpace(region),
		Spec:       strings.TrimSpace(spec),
		ExpireAt:   expireT,
		CostPrice:  costV,
		SalePrice:  saleV,
	}, nil
}

// ImportResources 解析并导入云资源台账：行按「客户公司名 + 云账号ID」
// 双匹配——账号存在、status=1 启用、且 customer_id 与公司名匹配的客户
// 一致，任一不符该行失败；provider 取账号的云厂商（导入资源视同该账号
// 名下资源）。匹配通过后再过一遍库内已存在实例预查（I6，见函数体注释）。
// 写入整批一个事务，任一行失败全部回滚；库内实例冲突已在校验期前移
// 拦截，唯一键仅作并发兜底。
func ImportResources(db *gorm.DB, r io.Reader, createBy int) (ImportResult, error) {
	parsed, result, err := parseResourceRows(r)
	if err != nil {
		return ImportResult{}, &ImportFormatError{Err: err}
	}

	// 批量预取涉及的公司与云账号，行内只做内存匹配。
	nameSet := make(map[string]bool)
	acctSet := make(map[int]bool)
	for _, p := range parsed {
		nameSet[p.CompanyName] = true
		acctSet[p.AccountId] = true
	}
	custByName := make(map[string]int, len(nameSet))
	if len(nameSet) > 0 {
		names := make([]string, 0, len(nameSet))
		for n := range nameSet {
			names = append(names, n)
		}
		var customers []customermodels.Customer
		if err := db.Where("company_name IN ? AND deleted_at = 0", names).
			Order("customer_id").Find(&customers).Error; err != nil {
			return ImportResult{}, err
		}
		for _, c := range customers {
			if _, ok := custByName[c.CompanyName]; !ok { // 同名取 id 最小者，与合同匹配口径一致
				custByName[c.CompanyName] = c.CustomerId
			}
		}
	}
	acctById := make(map[int]cloudmodels.CloudAccount, len(acctSet))
	if len(acctSet) > 0 {
		ids := make([]int, 0, len(acctSet))
		for id := range acctSet {
			ids = append(ids, id)
		}
		var accounts []cloudmodels.CloudAccount
		// deleted_at = 0 显式排除软删账号（与客户匹配两处同口径）：
		// 软删行不能通过匹配把资源挂到死账号上。
		if err := db.Where("id IN ? AND deleted_at = 0", ids).Find(&accounts).Error; err != nil {
			return ImportResult{}, err
		}
		for _, a := range accounts {
			acctById[a.Id] = a
		}
	}

	ready := make([]parsedResource, 0, len(parsed))
	for _, p := range parsed {
		custId := custByName[p.CompanyName] // 未命中（公司不存在）得到 0
		if custId == 0 {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{Row: p.Row, Reason: "客户不存在: " + p.CompanyName})
			continue
		}
		acct, ok := acctById[p.AccountId]
		if !ok {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{Row: p.Row, Reason: fmt.Sprintf("云账号不存在: %d", p.AccountId)})
			continue
		}
		if acct.Status != cloudmodels.AccountStatusEnabled {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{Row: p.Row, Reason: fmt.Sprintf("云账号未启用: %d", p.AccountId)})
			continue
		}
		if acct.CustomerId != custId {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{Row: p.Row, Reason: "云账号不属于客户: " + p.CompanyName})
			continue
		}
		m := p.Resource
		m.AccountId = acct.Id
		m.Provider = acct.Provider
		p.Resource = m
		ready = append(ready, p)
	}

	// 库内已存在实例预查（I6）：按账号分组一条 IN 查询取全部撞键的
	// instance_id——云同步已写入的资源再次导入时行回执，不再让唯一索引
	// 把整批打成 500。软删行同样占用 (account_id, instance_id) 唯一键，
	// Unscoped 一并计入。
	if len(ready) > 0 {
		instancesByAccount := make(map[int][]string)
		for _, p := range ready {
			instancesByAccount[p.Resource.AccountId] = append(instancesByAccount[p.Resource.AccountId], p.Resource.InstanceId)
		}
		taken := make(map[string]bool)
		for accountId, instanceIds := range instancesByAccount {
			var found []string
			if err := db.Model(&cloudmodels.CloudResource{}).Unscoped().
				Where("account_id = ? AND instance_id IN ?", accountId, instanceIds).
				Distinct().Pluck("instance_id", &found).Error; err != nil {
				return ImportResult{}, err
			}
			for _, instanceId := range found {
				taken[fmt.Sprintf("%d|%s", accountId, instanceId)] = true
			}
		}
		if len(taken) > 0 {
			kept := make([]parsedResource, 0, len(ready))
			for _, p := range ready {
				if taken[fmt.Sprintf("%d|%s", p.Resource.AccountId, p.Resource.InstanceId)] {
					result.Failed++
					result.Errors = append(result.Errors, ImportRowError{
						Row:    p.Row,
						Reason: "实例已存在（可能已由云同步写入）: " + p.Resource.InstanceId,
					})
					continue
				}
				kept = append(kept, p)
			}
			ready = kept
		}
	}

	result.Success = len(ready)

	err = db.Transaction(func(tx *gorm.DB) error {
		for i := range ready {
			ready[i].Resource.CreateBy = createBy
			if err := tx.Create(&ready[i].Resource).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return ImportResult{}, err
	}
	return result, nil
}
