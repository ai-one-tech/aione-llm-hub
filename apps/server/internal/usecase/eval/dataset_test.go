package eval

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

type logSource struct {
	inputs  []port.LogInput
	matched int64
}

func (l *logSource) Count(context.Context, port.EvalLogFilter) (int64, error) { return l.matched, nil }
func (l *logSource) ListInputs(_ context.Context, f port.EvalLogFilter, limit int) ([]port.LogInput, error) {
	if len(l.inputs) > limit {
		return l.inputs[:limit], nil
	}
	return l.inputs, nil
}
func (l *logSource) InputsByIDs(context.Context, int64, []int64) ([]port.LogInput, error) {
	return l.inputs, nil
}
func (l *logSource) ReuseInfo(context.Context, int64, []int64) ([]port.LogReuse, error) {
	return nil, nil
}

func datasetFixture(max int) (*DatasetUsecase, *fakeDatasets, *logSource) {
	act := int64(11)
	v := baseVersion()
	v.Variables = []domain.VariableDef{{Name: "q", Required: true}, {Name: "lang"}}
	scenes := &fakeScenes{scene: domain.Scene{ID: 5, ActiveVersionID: &act}, versions: map[int64]*domain.SceneVersion{11: v}}
	ds := &fakeDatasets{ds: domain.EvalDataset{ID: 1, SceneID: 5}}
	logs := &logSource{}
	u := NewDatasetUsecase(ds, scenes, logs, max)
	u.now = func() time.Time { return time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC) }
	return u, ds, logs
}

func TestAddItemValidatesRequiredAndDedups(t *testing.T) {
	u, ds, _ := datasetFixture(100)
	if _, err := u.AddItem(ctx(), 1, ItemInput{Input: map[string]any{"lang": "zh"}}); status(err) != 400 {
		t.Fatalf("缺必填变量 q 应 400: %v", err)
	}
	r, err := u.AddItem(ctx(), 1, ItemInput{Input: map[string]any{"q": "a", "lang": "zh"}})
	if err != nil || r.Added != 1 {
		t.Fatalf("首次应新增: %+v %v", r, err)
	}
	r, _ = u.AddItem(ctx(), 1, ItemInput{Input: map[string]any{"lang": "zh", "q": "a"}}) // 键序不同
	if r.Added != 0 || r.Skipped != 1 || len(ds.items) != 1 {
		t.Fatalf("相同输入应去重: %+v", r)
	}
}

func TestCapacityLimit(t *testing.T) {
	u, _, _ := datasetFixture(1)
	_, _ = u.AddItem(ctx(), 1, ItemInput{Input: map[string]any{"q": "a"}})
	if _, err := u.AddItem(ctx(), 1, ItemInput{Input: map[string]any{"q": "b"}}); status(err) != 400 {
		t.Fatalf("超过条目上限应 400: %v", err)
	}
}

func TestCreateFromLogsTruncatesAndRecordsSource(t *testing.T) {
	u, ds, logs := datasetFixture(100)
	for i := 0; i < 5; i++ {
		logs.inputs = append(logs.inputs, port.LogInput{ID: int64(100 + i), SceneID: 5, Variables: map[string]any{"q": i}})
	}
	logs.matched = 5
	r, err := u.CreateFromLogs(ctx(), 1, LogFilter{Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	if r.Added != 3 || r.Matched != 5 || !r.Truncated {
		t.Fatalf("应截断为 3 条并提示: %+v", r)
	}
	if ds.items[0].SourceLogID == nil || *ds.items[0].SourceLogID != 100 {
		t.Fatal("应记录来源日志 ID")
	}
}

func TestAddFromLogIDsRejectsOtherScene(t *testing.T) {
	u, _, logs := datasetFixture(100)
	logs.inputs = []port.LogInput{{ID: 1, SceneID: 999, Variables: map[string]any{"q": 1}}}
	if _, err := u.AddFromLogIDs(ctx(), 1, []int64{1}); status(err) != 400 {
		t.Fatalf("日志 Scene 与评测集不一致应拒绝: %v", err)
	}
}

func TestAddFromLogIDsRejectsPlaygroundSource(t *testing.T) {
	u, ds, logs := datasetFixture(100)
	logs.inputs = []port.LogInput{
		{ID: 1, SceneID: 5, Source: domain.SourceAPI, Variables: map[string]any{"q": 1}},
		{ID: 2, SceneID: 5, Source: domain.SourcePlayground, Variables: map[string]any{"q": 2}},
	}
	if _, err := u.AddFromLogIDs(ctx(), 1, []int64{1, 2}); status(err) != 400 {
		t.Fatalf("含测试调用应整体拒绝: %v", err)
	}
	if len(ds.items) != 0 {
		t.Fatalf("被拒绝时不应创建任何条目: %d", len(ds.items))
	}
}

func xlsx(t *testing.T, rows [][]any) *bytes.Reader {
	t.Helper()
	f := excelize.NewFile()
	for r, row := range rows {
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
			_ = f.SetCellValue(f.GetSheetName(0), cell, v)
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(buf.Bytes())
}

func TestImportSuccessWithExpectedAndTags(t *testing.T) {
	u, ds, _ := datasetFixture(100)
	res, err := u.Import(ctx(), 1, xlsx(t, [][]any{
		{"q", "lang", "期望输出", "标签"},
		{"你好", "zh", `{"a":1}`, "冒烟,回归"},
		{"hi", "en", "plain", ""},
		{"你好", "zh", "", ""}, // 与首行输入重复
	}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 2 || res.Skipped != 1 || len(res.Errors) != 0 {
		t.Fatalf("导入结果不符: %+v", res)
	}
	if m, ok := ds.items[0].ExpectedOutput.(map[string]any); !ok || m["a"] != float64(1) {
		t.Fatalf("JSON 期望输出应按 JSON 存: %#v", ds.items[0].ExpectedOutput)
	}
	if ds.items[1].ExpectedOutput != "plain" || len(ds.items[0].Tags) != 2 {
		t.Fatalf("文本期望输出/标签不符: %+v", ds.items)
	}
}

func TestImportErrorRowsRollBackWholeFile(t *testing.T) {
	u, ds, _ := datasetFixture(100)
	res, err := u.Import(ctx(), 1, xlsx(t, [][]any{
		{"q", "lang"},
		{"ok", "zh"},
		{"", "en"}, // 第 3 行缺必填 q
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) != 1 || res.Errors[0].Row != 3 || res.Errors[0].Field != "q" {
		t.Fatalf("应报告第 3 行 q 缺失: %+v", res.Errors)
	}
	if len(ds.items) != 0 || res.Added != 0 {
		t.Fatal("存在错误行时不得写入任何条目")
	}
}

func TestImportRowLimitAndMissingColumn(t *testing.T) {
	u, _, _ := datasetFixture(2)
	rows := [][]any{{"q"}, {"a"}, {"b"}, {"c"}}
	if _, err := u.Import(ctx(), 1, xlsx(t, rows)); status(err) != 400 {
		t.Fatalf("超出行数上限应拒绝: %v", err)
	}
	if _, err := u.Import(ctx(), 1, xlsx(t, [][]any{{"lang"}, {"zh"}})); status(err) != 400 {
		t.Fatalf("缺少必填变量列应拒绝: %v", err)
	}
	if _, err := u.Import(ctx(), 1, bytes.NewReader([]byte("not xlsx"))); status(err) != 400 {
		t.Fatalf("非 xlsx 应拒绝: %v", err)
	}
}

func TestTemplateHeaders(t *testing.T) {
	u, _, _ := datasetFixture(100)
	data, _, err := u.Template(ctx(), 1)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := f.GetRows(f.GetSheetName(0))
	want := []string{"q", "lang", "期望输出", "标签"}
	if len(rows) != 1 || len(rows[0]) != 4 {
		t.Fatalf("模板表头不符: %v", rows)
	}
	for i, w := range want {
		if rows[0][i] != w {
			t.Fatalf("表头[%d]=%q want %q", i, rows[0][i], w)
		}
	}
}
