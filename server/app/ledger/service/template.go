package service

import (
	"bytes"

	"github.com/xuri/excelize/v2"
)

// textNumFmt Excel 内置文本格式代码：设置为列格式后，用户在该列输入
// 的一切内容都保持原样文本，Excel 不再把「2026-01-15」转成日期类型。
const textNumFmt = "@"

// textFmtStyleID 惰性创建文本格式样式（多个模板文件各自创建，不共享）。
func textFmtStyleID(f *excelize.File) (int, error) {
	return f.NewStyle(&excelize.Style{CustomNumFmt: ptrStr(textNumFmt)})
}

// ptrStr 返回 s 的指针（CustomNumFmt 需要指针以区分「未设置」与空串）。
func ptrStr(s string) *string { return &s }

// buildTemplate 生成带指定表头的空模板（首行为表头，单工作表）。
// textCols 为需要预设文本格式（@）的列（0 起索引）——日期列若不预设，
// Excel 会把用户输入自动转成日期类型，转后的表示不再是 YYYY-MM-DD，
// 导入解析时整行被拒；列级文本格式从源头避免。
func buildTemplate(sheet string, headers []string, textCols []int) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}
	for i, h := range headers {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return nil, err
		}
		if err := f.SetCellValue(sheet, cell, h); err != nil {
			return nil, err
		}
	}
	if len(textCols) > 0 {
		styleID, err := textFmtStyleID(f)
		if err != nil {
			return nil, err
		}
		for _, col := range textCols {
			colName, err := excelize.ColumnNumberToName(col + 1)
			if err != nil {
				return nil, err
			}
			if err := f.SetColStyle(sheet, colName, styleID); err != nil {
				return nil, err
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// 合同模板的日期列（0 起索引）：签订日/服务起/服务止/年费到期日。
var contractDateCols = []int{3, 4, 5, 7}

// 云资源模板的日期列（0 起索引）：到期日。
var resourceDateCols = []int{7}

// BuildCustomerTemplate 客户台账导入模板（无日期列）。
func BuildCustomerTemplate() ([]byte, error) {
	return buildTemplate("客户", customerHeaders, nil)
}

// BuildContractTemplate 合同台账导入模板（日期列预设文本格式）。
func BuildContractTemplate() ([]byte, error) {
	return buildTemplate("合同", contractHeaders, contractDateCols)
}

// BuildResourceTemplate 云资源台账导入模板（到期日列预设文本格式）。
func BuildResourceTemplate() ([]byte, error) {
	return buildTemplate("云资源", resourceHeaders, resourceDateCols)
}
