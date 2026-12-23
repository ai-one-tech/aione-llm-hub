package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/pkg/reqctx"
)

// Excel 模板布局：第 1 行为各列填写说明，第 2 行为表头，第 3 行起为数据（一行 = 一个场景 + 其生效版本）。
const (
	excelHeaderRow   = 2
	excelDataRow     = 3
	excelMaxBytes    = 5 << 20
	excelTypeChat    = "推理"
	excelTypeEmbed   = "嵌入"
	excelProtoOpenAI = "OpenAI 兼容"
	excelProtoAnthro = "Anthropic"
)

type excelCol struct {
	Key    string // 解析时使用的表头
	Width  float64
	Prompt string // 第 1 行的填写说明
}

var excelCols = []excelCol{
	{"场景编码", 18, "【选填】场景编码，业务调用时使用。2~63 位字母、数字、下划线、点或连字符，以字母或数字开头，如 summary.news。\n留空则自动生成；编码已存在的行将被忽略。"},
	{"场景名称", 20, "【必填】场景名称，如：新闻摘要。"},
	{"场景类型", 12, "【选填】推理 或 嵌入，留空视为推理。\n嵌入场景只需填写模型、超时、重试，提示词与参数列会被忽略。"},
	{"描述", 24, "【选填】场景说明。"},
	{"系统提示词", 36, "【推理场景：系统提示词、用户提示词至少填一个】\n系统提示词，可用 {{变量名}} 引用变量。"},
	{"用户提示词", 36, "【推理场景：系统提示词、用户提示词至少填一个】\n用户提示词，可用 {{变量名}} 引用变量，如：请总结：{{text}}。\n多轮消息（few-shot）请改用 JSON 导入。"},
	{"变量定义", 36, "【选填】模板中使用的每个变量都必须在此声明。\n每行一个变量（单元格内 Alt+Enter 换行），格式：\n变量名|是否必填(是/否)|默认值|说明\n例：text|是||待总结的正文\n例：lang|否|中文|输出语言"},
	{"调用参数", 30, "【选填】JSON 对象，如：{\"temperature\":0.7,\"max_tokens\":1024}。留空表示不设置。"},
	{"供应商协议", 16, "【必填】OpenAI 兼容 或 Anthropic。\n与「供应商BaseURL」一起用于定位当前工作空间内已有的供应商。"},
	{"供应商BaseURL", 30, "【必填】供应商地址，需与「供应商与模型」页中配置一致，如：https://api.deepseek.com（末尾的 / 会忽略）。"},
	{"模型标识", 22, "【必填】上游模型标识（modelId），如：deepseek-chat。需已在该供应商下注册，找不到时可在预检时选择已有模型替代。"},
	{"降级供应商协议", 16, "【选填】降级模型；协议、BaseURL、模型标识三列要么都填，要么都留空。取值同「供应商协议」。"},
	{"降级供应商BaseURL", 30, "【选填】同上，降级模型的供应商地址。"},
	{"降级模型标识", 22, "【选填】同上，降级模型标识，不能与主模型相同。"},
	{"超时(ms)", 12, "【选填】整数毫秒，留空默认 60000。"},
	{"重试次数", 12, "【选填】0~5 的整数，留空默认 0。"},
	{"版本备注", 24, "【选填】生效版本（v1）的备注。"},
}

func protoLabel(t string) string {
	if t == domain.ProviderAnthropic {
		return excelProtoAnthro
	}
	return excelProtoOpenAI
}

func protoFromLabel(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "openai 兼容", "openai兼容", "openai_compatible", "openai":
		return domain.ProviderOpenAICompatible, true
	case "anthropic":
		return domain.ProviderAnthropic, true
	}
	return "", false
}

func newExcelFile(withValidation bool) (*excelize.File, string, error) {
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	if err := f.SetSheetName(sheet, "场景"); err != nil {
		return nil, "", err
	}
	sheet = "场景"
	note, _ := f.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#FFF4CE"}, Pattern: 1},
		Font:      &excelize.Font{Size: 9, Color: "#5C4B00"},
	})
	head, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#E7EEF8"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	body, _ := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"}})
	for i, c := range excelCols {
		col, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetColWidth(sheet, col, col, c.Width)
		_ = f.SetCellValue(sheet, fmt.Sprintf("%s1", col), c.Prompt)
		_ = f.SetCellValue(sheet, fmt.Sprintf("%s%d", col, excelHeaderRow), c.Key)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("%s1", col), fmt.Sprintf("%s1", col), note)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("%s%d", col, excelHeaderRow), fmt.Sprintf("%s%d", col, excelHeaderRow), head)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("%s%d", col, excelDataRow), fmt.Sprintf("%s%d", col, 1000), body)
	}
	_ = f.SetRowHeight(sheet, 1, 150)
	_ = f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: excelDataRow - 1, TopLeftCell: fmt.Sprintf("A%d", excelDataRow), ActivePane: "bottomLeft"})
	if withValidation {
		dv := func(col string, opts ...string) {
			v := excelize.NewDataValidation(true)
			v.Sqref = fmt.Sprintf("%s%d:%s1000", col, excelDataRow, col)
			_ = v.SetDropList(opts)
			_ = f.AddDataValidation(sheet, v)
		}
		dv("C", excelTypeChat, excelTypeEmbed)
		dv("I", excelProtoOpenAI, excelProtoAnthro)
		dv("L", excelProtoOpenAI, excelProtoAnthro)
	}
	return f, sheet, nil
}

// ExcelTemplate 实时生成导入模板。
func (u *SceneUsecase) ExcelTemplate() ([]byte, error) {
	f, _, err := newExcelFile(true)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer f.Close()
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return buf.Bytes(), nil
}

// ExportExcel 导出指定场景当前生效版本，格式与导入模板一致；无生效版本的场景跳过。
// 提示词不是「可选系统消息 + 一条用户消息」的场景无法用 Excel 表示，直接报错并提示改用 JSON。
func (u *SceneUsecase) ExportExcel(ctx context.Context, ids []int64) ([]byte, error) {
	data, err := u.export(ctx, ids, true)
	if err != nil {
		return nil, err
	}
	f, sheet, err := newExcelFile(true)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer f.Close()
	row, bad := excelDataRow, []string{}
	for _, s := range data.Scenes {
		var v *SceneTransferVer
		for i := range s.Versions {
			if s.Versions[i].Active {
				v = &s.Versions[i]
			}
		}
		if v == nil {
			continue
		}
		sys, user, ok := splitPrompt(v.Messages)
		if !ok {
			bad = append(bad, s.Code)
			continue
		}
		typ := excelTypeChat
		if s.TaskType == domain.SceneTaskEmbedding {
			typ = excelTypeEmbed
		}
		vars := make([]string, 0, len(v.Variables))
		for _, d := range v.Variables {
			req, def := "否", ""
			if d.Required {
				req = "是"
			}
			if d.Default != nil {
				def = *d.Default
			}
			vars = append(vars, strings.Join([]string{d.Name, req, def, d.Description}, "|"))
		}
		params := ""
		if len(v.Params) > 0 {
			b, _ := json.Marshal(v.Params)
			params = string(b)
		}
		var fbType, fbURL, fbModel string
		if v.Fallback != nil {
			fbType, fbURL, fbModel = protoLabel(v.Fallback.Type), v.Fallback.BaseURL, v.Fallback.ModelID
		}
		vals := []any{
			s.Code, s.Name, typ, s.Description, sys, user, strings.Join(vars, "\n"), params,
			protoLabel(v.Model.Type), v.Model.BaseURL, v.Model.ModelID, fbType, fbURL, fbModel,
			v.TimeoutMS, v.RetryTimes, v.Remark,
		}
		for i, val := range vals {
			cell, _ := excelize.CoordinatesToCellName(i+1, row)
			_ = f.SetCellValue(sheet, cell, val)
		}
		row++
	}
	if len(bad) > 0 {
		return nil, apperr.BadRequest("以下场景的提示词含多轮消息，Excel 无法表示，请改用 JSON 导出：" + strings.Join(bad, "、"))
	}
	if row == excelDataRow {
		return nil, apperr.BadRequest("所选场景均没有生效版本，无可导出内容")
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return buf.Bytes(), nil
}

// splitPrompt 提示词拆成系统 / 用户两段；仅支持「可选一条 system + 一条 user」，嵌入场景（无消息）视为空。
func splitPrompt(msgs []domain.PromptMessage) (sys, user string, ok bool) {
	switch {
	case len(msgs) == 0:
		return "", "", true
	case len(msgs) == 1 && msgs[0].Role == "system":
		return msgs[0].Content, "", true
	case len(msgs) == 1 && msgs[0].Role == "user":
		return "", msgs[0].Content, true
	case len(msgs) == 2 && msgs[0].Role == "system" && msgs[1].Role == "user":
		return msgs[0].Content, msgs[1].Content, true
	}
	return "", "", false
}

// ExcelRowResult 单行的预检 / 导入结果。Status：ok（预检通过）/ skip（忽略）/ error（预检未通过）/ imported / failed。
type ExcelRowResult struct {
	Row       int    `json:"row"` // Excel 行号
	SceneCode string `json:"sceneCode"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Reason    string `json:"reason,omitempty"`
}

// SceneExcelReport 预检 / 导入报告。预检无错误（Errors=0）才允许导入；
// Unresolved 为当前工作空间找不到的模型，可经 ModelMappings 指定替代后重新预检。
type SceneExcelReport struct {
	Rows       []ExcelRowResult `json:"rows"`
	Unresolved []ModelRef       `json:"unresolved"`
	OK         int              `json:"ok"`
	Skipped    int              `json:"skipped"`
	Errors     int              `json:"errors"`
	Imported   int              `json:"imported"`
}

type excelRow struct {
	row  int
	item SceneTransferItem
	err  string
}

// parseExcel 解析 xlsx：第 2 行表头（按表头名定位列），第 3 行起为数据，整行为空的忽略。
func parseExcel(r io.Reader) ([]excelRow, error) {
	b, err := io.ReadAll(io.LimitReader(r, excelMaxBytes+1))
	if err != nil || len(b) > excelMaxBytes {
		return nil, apperr.BadRequest("文件读取失败或超过 5MB")
	}
	f, err := excelize.OpenReader(bytes.NewReader(b))
	if err != nil {
		return nil, apperr.BadRequest("不是合法的 xlsx 文件")
	}
	defer f.Close()
	rows, err := f.GetRows(f.GetSheetName(0))
	if err != nil || len(rows) < excelHeaderRow {
		return nil, apperr.BadRequest("文件内容为空，请使用最新模板（第 1 行说明、第 2 行表头、第 3 行起数据）")
	}
	pos := map[string]int{}
	for i, h := range rows[excelHeaderRow-1] {
		pos[strings.TrimSpace(h)] = i
	}
	missing := []string{}
	for _, k := range []string{"场景名称", "供应商协议", "供应商BaseURL", "模型标识"} {
		if _, ok := pos[k]; !ok {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return nil, apperr.BadRequest("表头缺少：" + strings.Join(missing, "、") + "；请使用最新模板（第 1 行说明、第 2 行表头、第 3 行起数据）")
	}
	out := []excelRow{}
	for i := excelDataRow - 1; i < len(rows); i++ {
		cells := rows[i]
		get := func(k string) string {
			if p, ok := pos[k]; ok && p < len(cells) {
				return strings.TrimSpace(cells[p])
			}
			return ""
		}
		empty := true
		for _, c := range cells {
			if strings.TrimSpace(c) != "" {
				empty = false
				break
			}
		}
		if empty {
			continue
		}
		item, perr := buildExcelItem(get)
		out = append(out, excelRow{row: i + 1, item: item, err: perr})
	}
	if len(out) == 0 {
		return nil, apperr.BadRequest("没有可导入的数据行（数据从第 3 行开始）")
	}
	return out, nil
}

// buildExcelItem 把一行转成单版本（直接生效）的场景；返回的字符串非空表示该行有错误。
func buildExcelItem(get func(string) string) (SceneTransferItem, string) {
	it := SceneTransferItem{Code: get("场景编码"), Name: get("场景名称"), Description: get("描述"), TaskType: domain.SceneTaskChat}
	switch strings.ToLower(get("场景类型")) {
	case "", excelTypeChat, "chat":
	case excelTypeEmbed, "embedding":
		it.TaskType = domain.SceneTaskEmbedding
	default:
		return it, "场景类型仅支持「推理」或「嵌入」"
	}
	if it.Name == "" {
		return it, "场景名称不能为空"
	}
	if it.Code != "" && !sceneCodeRe.MatchString(it.Code) {
		return it, "场景编码需为 2~63 位字母、数字、下划线、点或连字符，且以字母或数字开头"
	}
	v := SceneTransferVer{VersionNo: 1, Status: domain.VersionActive, Active: true, Remark: get("版本备注"),
		Messages: []domain.PromptMessage{}, Variables: []domain.VariableDef{}, Params: map[string]any{}, TimeoutMS: 60000}

	if it.TaskType == domain.SceneTaskChat {
		if s := get("系统提示词"); s != "" {
			v.Messages = append(v.Messages, domain.PromptMessage{Role: "system", Content: s})
		}
		if s := get("用户提示词"); s != "" {
			v.Messages = append(v.Messages, domain.PromptMessage{Role: "user", Content: s})
		}
		if len(v.Messages) == 0 {
			return it, "推理场景的系统提示词、用户提示词至少填写一个"
		}
		for n, line := range strings.Split(get("变量定义"), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, "|", 4)
			for len(parts) < 4 {
				parts = append(parts, "")
			}
			d := domain.VariableDef{Name: strings.TrimSpace(parts[0]), Description: strings.TrimSpace(parts[3])}
			switch strings.ToLower(strings.TrimSpace(parts[1])) {
			case "", "否", "n", "no", "false":
			case "是", "y", "yes", "true":
				d.Required = true
			default:
				return it, fmt.Sprintf("变量定义第 %d 行：是否必填应填「是」或「否」", n+1)
			}
			if def := strings.TrimSpace(parts[2]); def != "" {
				d.Default = &def
			}
			v.Variables = append(v.Variables, d)
		}
		if err := domain.ValidateTemplate(v.Messages, v.Variables); err != nil {
			return it, err.Error()
		}
		if p := get("调用参数"); p != "" {
			if err := json.Unmarshal([]byte(p), &v.Params); err != nil || v.Params == nil {
				return it, "调用参数必须是 JSON 对象"
			}
		}
	}

	typ, ok := protoFromLabel(get("供应商协议"))
	if !ok {
		return it, "供应商协议仅支持「OpenAI 兼容」或「Anthropic」"
	}
	v.Model = ModelRef{Type: typ, BaseURL: normBaseURL(get("供应商BaseURL")), ModelID: get("模型标识")}
	if v.Model.BaseURL == "" || v.Model.ModelID == "" {
		return it, "供应商BaseURL、模型标识不能为空"
	}
	fbT, fbU, fbM := get("降级供应商协议"), normBaseURL(get("降级供应商BaseURL")), get("降级模型标识")
	if fbT != "" || fbU != "" || fbM != "" {
		ft, ok := protoFromLabel(fbT)
		if !ok || fbU == "" || fbM == "" {
			return it, "降级模型的协议、BaseURL、模型标识需全部填写且协议合法，或全部留空"
		}
		fb := ModelRef{Type: ft, BaseURL: fbU, ModelID: fbM}
		if fb.key() == v.Model.key() {
			return it, "降级模型不能与主模型相同"
		}
		v.Fallback = &fb
	}
	if s := get("超时(ms)"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			return it, "超时(ms)需为正整数"
		}
		v.TimeoutMS = int32(n)
	}
	if s := get("重试次数"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > 5 {
			return it, "重试次数取值范围 0~5"
		}
		v.RetryTimes = int32(n)
	}
	it.Versions = []SceneTransferVer{v}
	return it, ""
}

// ImportExcel 预检（commit=false）或导入（commit=true）Excel。导入前总是重新预检同一份文件，
// 只要存在错误行或找不到的模型就不写入任何数据；编码已存在或文件内重复的行忽略。
func (u *SceneUsecase) ImportExcel(ctx context.Context, r io.Reader, mappings []ModelMapping, commit bool) (*SceneExcelReport, error) {
	rows, err := parseExcel(r)
	if err != nil {
		return nil, err
	}
	idx, exists, err := u.modelIndex(ctx)
	if err != nil {
		return nil, err
	}
	if err := applyMappings(idx, exists, mappings); err != nil {
		return nil, err
	}
	old, err := u.repo.List(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	taken := make(map[string]bool, len(old))
	for _, s := range old {
		taken[s.Code] = true
	}

	rep := &SceneExcelReport{Rows: make([]ExcelRowResult, 0, len(rows)), Unresolved: []ModelRef{}}
	seen, missing := map[string]bool{}, map[string]bool{}
	todo := map[int]excelRow{}
	for _, x := range rows {
		res := ExcelRowResult{Row: x.row, SceneCode: x.item.Code, Name: x.item.Name, Status: "ok"}
		switch {
		case x.err != "":
			res.Status, res.Reason = "error", x.err
		case x.item.Code != "" && (taken[x.item.Code] || seen[x.item.Code]):
			res.Status = "skip"
			res.Reason = "场景已存在，忽略"
			if !taken[x.item.Code] {
				res.Reason = "文件内编码重复，忽略"
			}
		default:
			v := x.item.Versions[0]
			var lost []string
			for _, ref := range []*ModelRef{&v.Model, v.Fallback} {
				if ref == nil {
					continue
				}
				if _, ok := idx[ref.key()]; !ok {
					lost = append(lost, fmt.Sprintf("%s · %s · %s", protoLabel(ref.Type), ref.BaseURL, ref.ModelID))
					if !missing[ref.key()] {
						missing[ref.key()] = true
						rep.Unresolved = append(rep.Unresolved, *ref)
					}
				}
			}
			if len(lost) > 0 {
				res.Status, res.Reason = "error", "模型找不到："+strings.Join(lost, "；")
			}
		}
		if x.item.Code != "" {
			seen[x.item.Code] = true
		}
		switch res.Status {
		case "ok":
			rep.OK++
			todo[x.row] = x
		case "skip":
			rep.Skipped++
		default:
			rep.Errors++
		}
		rep.Rows = append(rep.Rows, res)
	}
	if !commit || rep.Errors > 0 {
		return rep, nil
	}
	mctx := reqctx.WithAuditMuted(ctx) // 逐个场景审计静默，结束后写一条汇总
	var importedCodes []string
	defer func() {
		emitAudit(ctx, u.rec, audit.Entry{
			Action: audit.ActionSceneImport, TargetType: "scene", TargetID: "batch",
			Summary: fmt.Sprintf("Excel 导入场景：成功 %d 个，失败 %d 个", rep.Imported, rep.Errors),
			Detail:  map[string]any{"imported": capList(importedCodes, 200), "importedCount": rep.Imported, "errorCount": rep.Errors, "format": "excel"},
		})
	}()
	for i := range rep.Rows {
		res := &rep.Rows[i]
		x, ok := todo[res.Row]
		if !ok {
			continue
		}
		code, err := u.importScene(mctx, x.item, idx)
		if err != nil {
			res.Status, res.Reason = "failed", "导入失败"
			if ae := apperr.As(err); ae.Status != 500 {
				res.Reason = ae.Message
			}
			rep.OK--
			rep.Errors++
			continue
		}
		res.Status, res.SceneCode = "imported", code
		importedCodes = append(importedCodes, code)
		rep.Imported++
	}
	return rep, nil
}
