package service

import (
	"bytes"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/lead/models"
)

// buildXlsx 按行写入测试 xlsx，第 1 行为表头。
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

func header() []string { return append([]string{}, importHeaders...) }

func TestParseLeadRowsReportsRowNumbersAndReasons(t *testing.T) {
	rows := [][]string{
		header(),
		{"甲公司", "张三", "13800000001", "官网", "高", ""},  // 第2行 合法
		{"乙公司", "李四", "12345", "官网", "中", ""},        // 第3行 非法手机号
		{"", "王五", "13800000003", "展会", "低", ""},        // 第4行 公司名为空
		{"丙公司", "赵六", "", "官网", "高", ""},             // 第5行 手机号为空
		{"丁公司", "钱七", "13800000005", "官网", "中", "跟进中"}, // 第6行 合法
		{"", "", "", "", "", ""},                             // 第7行 空行，跳过
	}
	leads, result, err := ParseLeadRows(buildXlsx(t, rows))
	if err != nil {
		t.Fatalf("ParseLeadRows: %v", err)
	}
	if result.Total != 5 {
		t.Errorf("Total = %d, want 5 (blank row must not count)", result.Total)
	}
	if len(leads) != 2 || result.Success != 2 {
		t.Errorf("valid rows = %d (Success %d), want 2", len(leads), result.Success)
	}
	if result.Failed != 3 || len(result.Errors) != 3 {
		t.Fatalf("Failed = %d, errors = %d, want 3", result.Failed, len(result.Errors))
	}
	wantRows := []int{3, 4, 5}
	for i, e := range result.Errors {
		if e.Row != wantRows[i] {
			t.Errorf("error %d row = %d, want %d", i, e.Row, wantRows[i])
		}
		if strings.TrimSpace(e.Reason) == "" {
			t.Errorf("error %d has empty reason", i)
		}
	}
	if !strings.Contains(result.Errors[0].Reason, "手机号") {
		t.Errorf("row 3 reason = %q, want phone reason", result.Errors[0].Reason)
	}
	if !strings.Contains(result.Errors[1].Reason, "公司名") {
		t.Errorf("row 4 reason = %q, want company reason", result.Errors[1].Reason)
	}
	if leads[1].Status != "跟进中" {
		t.Errorf("explicit status not kept: %q", leads[1].Status)
	}
	if leads[0].Status != "新线索" {
		t.Errorf("default status = %q, want 新线索", leads[0].Status)
	}
}

func TestParseLeadRowsRejectsWrongHeader(t *testing.T) {
	rows := [][]string{{"公司", "联系人"}, {"甲", "张三"}}
	if _, _, err := ParseLeadRows(buildXlsx(t, rows)); err == nil {
		t.Fatal("expected header error, got nil")
	}
}

func TestTemplateRoundTripsHeaders(t *testing.T) {
	body, err := BuildTemplate()
	if err != nil {
		t.Fatalf("BuildTemplate: %v", err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("open template: %v", err)
	}
	defer f.Close()
	rows, err := f.GetRows(f.GetSheetName(0))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("template has no rows")
	}
	for i, want := range importHeaders {
		if cellAt(rows[0], i) != want {
			t.Errorf("template header %d = %q, want %q", i, cellAt(rows[0], i), want)
		}
	}
	if err := checkHeader(rows[0]); err != nil {
		t.Errorf("template fails its own header check: %v", err)
	}
}

func TestSaveLeadsWritesOnlyValidRows(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:TestSaveLeadsWritesOnlyValidRows?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.Lead{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	rows := [][]string{
		header(),
		{"甲公司", "张三", "13800000001", "官网", "高", ""},
		{"乙公司", "李四", "12345", "官网", "中", ""},
		{"丙公司", "王五", "13800000003", "展会", "低", ""},
	}
	leads, _, err := ParseLeadRows(buildXlsx(t, rows))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := SaveLeads(db, leads, 7)
	if err != nil {
		t.Fatalf("SaveLeads: %v", err)
	}
	if saved != 2 {
		t.Errorf("saved = %d, want 2", saved)
	}
	var count int64
	db.Model(&models.Lead{}).Count(&count)
	if count != 2 {
		t.Errorf("rows in table = %d, want 2 (invalid row must not be stored)", count)
	}
	var first models.Lead
	db.Where("phone = ?", "13800000001").First(&first)
	if first.CreateBy != 7 {
		t.Errorf("CreateBy = %d, want 7", first.CreateBy)
	}
}
