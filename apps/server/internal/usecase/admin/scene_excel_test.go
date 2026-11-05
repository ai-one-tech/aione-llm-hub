package admin

import (
	"bytes"
	"context"
	"testing"

	"github.com/xuri/excelize/v2"
)

func excelWith(t *testing.T, rows ...[]any) *bytes.Reader {
	t.Helper()
	tpl, err := (&SceneUsecase{}).ExcelTemplate()
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(tpl))
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range rows {
		for j, v := range r {
			cell, _ := excelize.CoordinatesToCellName(j+1, excelDataRow+i)
			_ = f.SetCellValue("场景", cell, v)
		}
	}
	buf, _ := f.WriteToBuffer()
	return bytes.NewReader(buf.Bytes())
}

func TestExcelTemplateLayout(t *testing.T) {
	tpl, _ := (&SceneUsecase{}).ExcelTemplate()
	f, _ := excelize.OpenReader(bytes.NewReader(tpl))
	rows, _ := f.GetRows("场景")
	if len(rows) < 2 || rows[0][1] == "" || rows[1][1] != "场景名称" {
		t.Fatalf("第 1 行应为说明、第 2 行为表头: %v", rows)
	}
}

func TestImportExcelPreviewAndCommit(t *testing.T) {
	repo := &xferScenes{existing: nil}
	u := NewSceneUsecase(repo, noopInv{})
	u.SetModelResolver(xferProviders{}, xferModels{})
	ctx := context.Background()

	good := []any{"a.b", "名称", "推理", "", "你是助手", "总结 {{text}}", "text|是||正文", `{"temperature":0.5}`,
		"OpenAI 兼容", "https://a.com/v1/", "gpt-x", "", "", "", 30000, 2, "备注"}
	noVar := []any{"c.d", "名称2", "", "", "", "总结 {{text}}", "", "", "OpenAI 兼容", "https://a.com/v1", "gpt-x"}
	noModel := []any{"e.f", "名称3", "", "", "", "hi", "", "", "Anthropic", "https://none", "m"}

	rep, err := u.ImportExcel(ctx, excelWith(t, good, noVar, noModel), nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.OK != 1 || rep.Errors != 2 || rep.Imported != 0 || len(rep.Unresolved) != 1 || repo.created != nil {
		t.Fatalf("有错误时不得写入: %+v", rep)
	}
	rep, err = u.ImportExcel(ctx, excelWith(t, good), nil, true)
	if err != nil || rep.Imported != 1 || repo.created == nil || repo.created.TimeoutMS != 30000 || repo.created.RetryTimes != 2 {
		t.Fatalf("导入失败: %+v err=%v created=%+v", rep, err, repo.created)
	}
}
