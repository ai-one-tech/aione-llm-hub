package eval

import (
	"context"
	"errors"
	"testing"

	"aione-llm-hub/server/internal/domain"
)

type fakeInvoker struct {
	content string
	err     error
	calls   int
}

func (f *fakeInvoker) Chat(_ context.Context, _ ChatRequest) (*ChatResult, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return &ChatResult{Content: f.content, PromptTokens: 10, CompletionTokens: 5}, nil
}

func TestRuleScorer(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name       string
		rules      []domain.RuleSpec
		in         ScoreInput
		wantScore  *float64
		wantFormat *bool
	}{
		{"json 合法", []domain.RuleSpec{{Type: domain.RuleJSONValid}}, ScoreInput{Output: `{"a":1}`}, fptr(100), boolp(true)},
		{"json 非法", []domain.RuleSpec{{Type: domain.RuleJSONValid}}, ScoreInput{Output: `abc`}, fptr(0), boolp(false)},
		{"必填字段缺失", []domain.RuleSpec{{Type: domain.RuleRequiredFields, Fields: []string{"a", "b"}}}, ScoreInput{Output: `{"a":1}`}, fptr(0), boolp(false)},
		{"必填字段齐全", []domain.RuleSpec{{Type: domain.RuleRequiredFields, Fields: []string{"a"}}}, ScoreInput{Output: `{"a":1}`}, fptr(100), boolp(true)},
		{"正则", []domain.RuleSpec{{Type: domain.RuleRegex, Pattern: `^\d+$`}}, ScoreInput{Output: "123"}, fptr(100), nil},
		{"精确匹配", []domain.RuleSpec{{Type: domain.RuleEqualsExpected}}, ScoreInput{Output: " yes ", Expected: "yes"}, fptr(100), nil},
		{"精确匹配 JSON 结构", []domain.RuleSpec{{Type: domain.RuleEqualsExpected}}, ScoreInput{Output: `{"b":2,"a":1}`, Expected: map[string]any{"a": float64(1), "b": float64(2)}}, fptr(100), nil},
		{"精确不一致", []domain.RuleSpec{{Type: domain.RuleEqualsExpected}}, ScoreInput{Output: "no", Expected: "yes"}, fptr(0), nil},
		{"包含", []domain.RuleSpec{{Type: domain.RuleContainsExpected}}, ScoreInput{Output: "the answer is yes", Expected: "yes"}, fptr(100), nil},
		{"无期望输出跳过匹配类", []domain.RuleSpec{{Type: domain.RuleEqualsExpected}}, ScoreInput{Output: "x"}, nil, nil},
		{"混合：一半通过", []domain.RuleSpec{{Type: domain.RuleJSONValid}, {Type: domain.RuleRegex, Pattern: "zzz"}}, ScoreInput{Output: `{}`}, fptr(50), boolp(true)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o, _ := RuleScorer{Rules: c.rules}.Score(ctx, c.in)
			switch {
			case c.wantScore == nil && o.Score != nil:
				t.Fatalf("期望无分数，得到 %v", *o.Score)
			case c.wantScore != nil && (o.Score == nil || *o.Score != *c.wantScore):
				t.Fatalf("分数不符: %v want %v", o.Score, *c.wantScore)
			}
			if (c.wantFormat == nil) != (o.FormatOK == nil) || (c.wantFormat != nil && *o.FormatOK != *c.wantFormat) {
				t.Fatalf("formatOk 不符: %v", o.FormatOK)
			}
		})
	}
}

func boolp(b bool) *bool { return &b }

func TestParseJudge(t *testing.T) {
	ok := map[string]float64{
		`{"score": 85, "reason": "好"}`:                  85,
		"```json\n{\"score\": 70}\n```":                 70,
		"评分如下：{\"score\":\"92.5\",\"reason\":\"x\"} 结束": 92.5,
		`{"score": 150}`:                                100,
		`{"score": -5}`:                                 0,
	}
	for in, want := range ok {
		got, _, err := ParseJudge(in)
		if err != nil || got != want {
			t.Errorf("ParseJudge(%q)=%v,%v want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"没有分数", `{"reason":"x"}`, `{"score":"abc"}`, `{"score":`} {
		if _, _, err := ParseJudge(bad); !errors.Is(err, ErrJudgeParse) {
			t.Errorf("ParseJudge(%q) 应返回解析错误, got %v", bad, err)
		}
	}
}

func TestCompositeWeighted(t *testing.T) {
	inv := &fakeInvoker{content: `{"score": 100}`}
	c := Composite{
		Rule: &RuleScorer{Rules: []domain.RuleSpec{{Type: domain.RuleRegex, Pattern: "zzz"}}}, RuleWeight: 1,
		Judge: &LLMJudgeScorer{Invoker: inv, Spec: domain.JudgeSpec{ModelID: 9}}, JudgeW: 3,
	}
	o := c.Score(context.Background(), ScoreInput{Output: "abc"})
	if o.Score == nil || *o.Score != 75 { // (0*1 + 100*3)/4
		t.Fatalf("加权分应为 75, got %v", o.Score)
	}
	if o.PromptTokens != 10 || o.CompletionTokens != 5 {
		t.Fatalf("评审 token 应计入: %+v", o)
	}
}

func TestCompositeJudgeFailureDegrades(t *testing.T) {
	c := Composite{
		Rule:  &RuleScorer{Rules: []domain.RuleSpec{{Type: domain.RuleJSONValid}}},
		Judge: &LLMJudgeScorer{Invoker: &fakeInvoker{content: "垃圾输出"}, Spec: domain.JudgeSpec{ModelID: 9}},
	}
	o := c.Score(context.Background(), ScoreInput{Output: `{}`})
	if o.Score == nil || *o.Score != 100 || o.Detail.Note == "" {
		t.Fatalf("评审失败应降级为规则分并注明: %+v", o)
	}
	// 仅评审且失败：无分数，不 panic
	c2 := Composite{Judge: &LLMJudgeScorer{Invoker: &fakeInvoker{err: errors.New("boom")}, Spec: domain.JudgeSpec{ModelID: 9}}}
	if o := c2.Score(context.Background(), ScoreInput{Output: "x"}); o.Score != nil || o.Detail.Note == "" {
		t.Fatalf("仅评审失败应无分数: %+v", o)
	}
}

func TestCompositeNoStrategyDisabled(t *testing.T) {
	if (Composite{}).Enabled() {
		t.Fatal("未配置策略时不应启用评分")
	}
}
