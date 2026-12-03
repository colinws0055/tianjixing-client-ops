package service

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/lead/models"
	dto "tianjixing/client-ops/app/lead/service/dto"
)

// 导入表头，顺序与模板一致。
var importHeaders = []string{"公司名", "联系人", "手机号", "来源渠道", "意向等级", "状态"}

// ImportRowError 失败行：行号从 1 计，表头为第 1 行，数据从第 2 行起。
type ImportRowError struct {
	Row    int    `json:"row"`
	Reason string `json:"reason"`
}

// ImportResult 导入回执。合法行照常入库，失败行只回执不入库；命中既有线索的行记入 Duplicates（不阻断入库）。
type ImportResult struct {
	Total      int               `json:"total"`
	Success    int               `json:"success"`
	Failed     int               `json:"failed"`
	Errors     []ImportRowError  `json:"errors"`
	Duplicates []ImportDuplicate `json:"duplicates"`
}

// ImportFormatError 文件格式或表头不合法，属于请求错误而非写入失败。
type ImportFormatError struct {
	Err error
}

func (e *ImportFormatError) Error() string { return e.Err.Error() }

func (e *ImportFormatError) Unwrap() error { return e.Err }

// parsedLead 解析出的合法行及其行号。
type parsedLead struct {
	Row  int
	Lead models.Lead
}

// BuildTemplate 生成带表头的空模板。
func BuildTemplate() ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "线索"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}
	for i, h := range importHeaders {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return nil, err
		}
		if err := f.SetCellValue(sheet, cell, h); err != nil {
			return nil, err
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ParseLeadRows 读取 xlsx 的首个工作表，逐行校验并返回可入库的线索与失败行。
// 空行直接跳过，不计入 Total。
func ParseLeadRows(r io.Reader) ([]models.Lead, ImportResult, error) {
	parsed, result, err := parseLeadRows(r)
	if err != nil {
		return nil, result, err
	}
	leads := make([]models.Lead, 0, len(parsed))
	for _, p := range parsed {
		leads = append(leads, p.Lead)
	}
	return leads, result, nil
}

// ImportLeads 解析并导入 xlsx：每个合法行入库前查重，命中结果汇总进 Duplicates，行照常入库。
// 整批在一个事务内写入，任一行写入失败则全部回滚。scope 为调用方的数据权限过滤。
func ImportLeads(db *gorm.DB, r io.Reader, createBy int, scope func(*gorm.DB) *gorm.DB) (ImportResult, error) {
	parsed, result, err := parseLeadRows(r)
	if err != nil {
		return ImportResult{}, &ImportFormatError{Err: err}
	}
	result.Duplicates = make([]ImportDuplicate, 0)
	err = db.Transaction(func(tx *gorm.DB) error {
		for _, p := range parsed {
			lead := p.Lead
			lead.CreateBy = createBy
			if err := tx.Create(&lead).Error; err != nil {
				return err
			}
			cands, err := FindDuplicates(tx, p.Lead.CompanyName, p.Lead.Phone, lead.LeadId, scope)
			if err != nil {
				return err
			}
			for _, d := range DescribeDuplicates(cands, p.Lead.CompanyName, p.Lead.Phone) {
				result.Duplicates = append(result.Duplicates, ImportDuplicate{Row: p.Row, DupLeadId: lead.LeadId, LeadDuplicate: d})
			}
		}
		return nil
	})
	if err != nil {
		return ImportResult{}, err
	}
	result.Success = len(parsed)
	return result, nil
}

// SaveLeads 把合法行写入库，返回实际写入条数。
func SaveLeads(db *gorm.DB, leads []models.Lead, createBy int) (int, error) {
	if len(leads) == 0 {
		return 0, nil
	}
	for i := range leads {
		leads[i].CreateBy = createBy
	}
	if err := db.Create(&leads).Error; err != nil {
		return 0, err
	}
	return len(leads), nil
}

func parseLeadRows(r io.Reader) ([]parsedLead, ImportResult, error) {
	var result ImportResult
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, result, fmt.Errorf("无法读取 Excel 文件，请使用 .xlsx 格式：%w", err)
	}
	defer f.Close()

	sheet := f.GetSheetName(0)
	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, result, err
	}
	if len(rows) == 0 {
		return nil, result, errors.New("Excel 文件为空")
	}
	if err := checkHeader(rows[0]); err != nil {
		return nil, result, err
	}

	var leads []parsedLead
	for i := 1; i < len(rows); i++ {
		row := rows[i]
		if isBlankRow(row) {
			continue
		}
		result.Total++
		lineNo := i + 1
		lead, reason := parseRow(cellAt(row, 0), cellAt(row, 1), cellAt(row, 2), cellAt(row, 3), cellAt(row, 4), cellAt(row, 5))
		if reason != "" {
			result.Errors = append(result.Errors, ImportRowError{Row: lineNo, Reason: reason})
			result.Failed++
			continue
		}
		leads = append(leads, parsedLead{Row: lineNo, Lead: lead})
	}
	result.Success = len(leads)
	return leads, result, nil
}

func checkHeader(header []string) error {
	for i, want := range importHeaders {
		if cellAt(header, i) != want {
			return fmt.Errorf("表头第 %d 列应为「%s」，请使用下载的模板", i+1, want)
		}
	}
	return nil
}

func parseRow(company, contact, phone, source, intention, status string) (models.Lead, string) {
	company = strings.TrimSpace(company)
	phone = strings.TrimSpace(phone)
	if company == "" {
		return models.Lead{}, "公司名为必填"
	}
	if phone == "" {
		return models.Lead{}, "手机号为必填"
	}
	if err := dto.ValidatePhone(phone); err != nil {
		return models.Lead{}, err.Error()
	}
	if status == "" {
		status = "新线索"
	}
	return models.Lead{
		CompanyName: company,
		Contact:     strings.TrimSpace(contact),
		Phone:       phone,
		Source:      strings.TrimSpace(source),
		Intention:   strings.TrimSpace(intention),
		Status:      strings.TrimSpace(status),
	}, ""
}

func cellAt(row []string, i int) string {
	if i < len(row) {
		return strings.TrimSpace(row[i])
	}
	return ""
}

func isBlankRow(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}
