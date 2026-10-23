package eval

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
)

const (
	colExpected    = "期望输出"
	colTags        = "标签"
	maxImportBytes = 5 << 20
)

// RowError 导入错误行。
type RowError struct {
	Row    int    `json:"row"`
	Field  string `json:"field,omitempty"`
	Reason string `json:"reason"`
}

// ImportResult 导入结果；Errors 非空时整体未写入。
type ImportResult struct {
	Added   int        `json:"added"`
	Skipped int        `json:"skipped"`
	Errors  []RowError `json:"errors,omitempty"`
}

// Template 生成导入模板：表头 = Scene 变量 + 期望输出 + 标签。
func (u *DatasetUsecase) Template(ctx context.Context, datasetID int64) ([]byte, string, error) {
	d, err := u.Get(ctx, datasetID)
	if err != nil {
		return nil, "", err
	}
	defs, err := u.sceneVariableDefs(ctx, d.SceneID)
	if err != nil {
		return nil, "", err
	}
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	headers := make([]string, 0, len(defs)+2)
	for _, v := range defs {
		headers = append(headers, v.Name)
	}
	headers = append(headers, colExpected, colTags)
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if err := f.SetCellValue(sheet, cell, h); err != nil {
			return nil, "", apperr.Internal(err)
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, "", apperr.Internal(err)
	}
	return buf.Bytes(), fmt.Sprintf("eval-dataset-%d-template.xlsx", datasetID), nil
}

// parseExpected 合法 JSON 对象/数组按 JSON 存，否则存为字符串。
func parseExpected(s string) any {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if s[0] == '{' || s[0] == '[' {
		var v any
		if json.Unmarshal([]byte(s), &v) == nil {
			return v
		}
	}
	return s
}

func splitTags(s string) []string {
	s = strings.NewReplacer("，", ",", "；", ",", ";", ",").Replace(s)
	return cleanTags(strings.Split(s, ","))
}

// Import 导入 Excel：任一行校验失败则整体不写入并返回错误报告。
func (u *DatasetUsecase) Import(ctx context.Context, datasetID int64, r io.Reader) (*ImportResult, error) {
	d, err := u.Get(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(r, maxImportBytes+1))
	if err != nil {
		return nil, apperr.BadRequest("读取文件失败")
	}
	if len(data) > maxImportBytes {
		return nil, apperr.BadRequest("文件不能超过 5MB")
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, apperr.BadRequest("不是有效的 xlsx 文件")
	}
	defer f.Close()
	rows, err := f.GetRows(f.GetSheetName(0))
	if err != nil || len(rows) == 0 {
		return nil, apperr.BadRequest("文件为空")
	}
	defs, err := u.sceneVariableDefs(ctx, d.SceneID)
	if err != nil {
		return nil, err
	}

	header := map[string]int{}
	for i, h := range rows[0] {
		if h = strings.TrimSpace(h); h != "" {
			header[h] = i
		}
	}
	for _, v := range defs {
		if _, ok := header[v.Name]; !ok && v.Required && v.Default == nil {
			return nil, apperr.BadRequest("缺少必填变量列：" + v.Name)
		}
	}
	cell := func(row []string, name string) string {
		if i, ok := header[name]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}

	by := reqctx.Operator(ctx)
	res := &ImportResult{}
	var items []domain.EvalItem
	dataRows := 0
	for ri, row := range rows[1:] {
		line := ri + 2
		blank := true
		for _, c := range row {
			if strings.TrimSpace(c) != "" {
				blank = false
				break
			}
		}
		if blank {
			continue
		}
		dataRows++
		if dataRows > u.maxItems {
			return nil, apperr.BadRequest(fmt.Sprintf("导入行数不能超过 %d", u.maxItems))
		}
		in := map[string]any{}
		for _, v := range defs {
			if s := cell(row, v.Name); s != "" {
				in[v.Name] = s
			}
		}
		if len(in) == 0 {
			res.Errors = append(res.Errors, RowError{Row: line, Reason: "变量列均为空"})
			continue
		}
		for _, name := range missingRequired(defs, in) {
			res.Errors = append(res.Errors, RowError{Row: line, Field: name, Reason: "必填变量缺失"})
		}
		items = append(items, newItem(ItemInput{Input: in, ExpectedOutput: parseExpected(cell(row, colExpected)), Tags: splitTags(cell(row, colTags))}, by, nil))
	}
	if len(res.Errors) > 0 {
		return res, nil
	}
	if len(items) == 0 {
		return nil, apperr.BadRequest("没有可导入的数据行")
	}
	if err := u.checkCapacity(ctx, datasetID, len(items)); err != nil {
		return nil, err
	}
	added, err := u.repo.AddItems(ctx, datasetID, items)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	res.Added, res.Skipped = added, len(items)-added
	return res, nil
}
