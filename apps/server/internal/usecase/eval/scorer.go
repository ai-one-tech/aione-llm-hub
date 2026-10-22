package eval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"aione-llm-hub/server/internal/domain"
)

// ScoreInput 评分入参。
type ScoreInput struct {
	Input    map[string]any
	Output   string
	Expected any // 为空表示条目没有期望输出
}

// ScoreOutput 单个评分器的输出；Score 为空表示该评分器不适用或失败（见 Detail）。
type ScoreOutput struct {
	Score    *float64
	FormatOK *bool
	Detail   domain.ScoreDetail
	// 评审调用的 token（计入评测结果）
	PromptTokens, CompletionTokens int
}

// Scorer 评分策略接口：返回 0~100。
type Scorer interface {
	Name() string
	Score(ctx context.Context, in ScoreInput) (ScoreOutput, error)
}

func fptr(v float64) *float64 { return &v }

// expectedText 期望输出的文本形式：字符串原样，其余紧凑 JSON。
func expectedText(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// ---- 规则校验 ----

// RuleScorer 规则校验：规则通过比例 × 100；json_valid / required_fields 属于格式类规则。
type RuleScorer struct{ Rules []domain.RuleSpec }

func (RuleScorer) Name() string { return "rule" }

func parseJSONObject(out string) (map[string]any, bool) {
	var m map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &m); err != nil || m == nil {
		return nil, false
	}
	return m, true
}

func (s RuleScorer) Score(_ context.Context, in ScoreInput) (ScoreOutput, error) {
	var res ScoreOutput
	var applied, passed int
	formatApplied, formatPassed := 0, 0
	for _, r := range s.Rules {
		o := domain.RuleOutcome{Type: r.Type}
		isFormat := false
		switch r.Type {
		case domain.RuleJSONValid:
			isFormat = true
			var v any
			o.Passed = json.Unmarshal([]byte(strings.TrimSpace(in.Output)), &v) == nil
			if !o.Passed {
				o.Reason = "输出不是合法 JSON"
			}
		case domain.RuleRequiredFields:
			isFormat = true
			m, ok := parseJSONObject(in.Output)
			o.Passed = ok
			if !ok {
				o.Reason = "输出不是 JSON 对象"
				break
			}
			var miss []string
			for _, f := range r.Fields {
				if _, has := m[f]; !has {
					miss = append(miss, f)
				}
			}
			if len(miss) > 0 {
				o.Passed, o.Reason = false, "缺少字段："+strings.Join(miss, "、")
			}
		case domain.RuleRegex:
			re, err := regexp.Compile(r.Pattern)
			switch {
			case err != nil:
				o.Reason = "正则非法：" + err.Error()
			case !re.MatchString(in.Output):
				o.Reason = "输出未匹配正则"
			default:
				o.Passed = true
			}
		case domain.RuleEqualsExpected:
			if in.Expected == nil {
				o.Skipped, o.Reason = true, "条目无期望输出"
				break
			}
			o.Passed = equalsExpected(in.Output, in.Expected)
			if !o.Passed {
				o.Reason = "输出与期望不一致"
			}
		case domain.RuleContainsExpected:
			if in.Expected == nil {
				o.Skipped, o.Reason = true, "条目无期望输出"
				break
			}
			o.Passed = strings.Contains(in.Output, expectedText(in.Expected))
			if !o.Passed {
				o.Reason = "输出未包含期望内容"
			}
		default:
			o.Skipped, o.Reason = true, "未知规则类型"
		}
		res.Detail.Rules = append(res.Detail.Rules, o)
		if o.Skipped {
			continue
		}
		applied++
		if o.Passed {
			passed++
		}
		if isFormat {
			formatApplied++
			if o.Passed {
				formatPassed++
			}
		}
	}
	if applied > 0 {
		res.Score = fptr(100 * float64(passed) / float64(applied))
		res.Detail.Rule = res.Score
	}
	if formatApplied > 0 {
		ok := formatPassed == formatApplied
		res.FormatOK = &ok
	}
	return res, nil
}

// equalsExpected 先按文本（去首尾空白）比较；两边都是合法 JSON 时按结构比较。
func equalsExpected(out string, expected any) bool {
	if strings.TrimSpace(out) == strings.TrimSpace(expectedText(expected)) {
		return true
	}
	var a any
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &a) != nil {
		return false
	}
	if _, isStr := expected.(string); isStr {
		var b any
		if json.Unmarshal([]byte(strings.TrimSpace(expected.(string))), &b) != nil {
			return false
		}
		return reflect.DeepEqual(a, b)
	}
	return reflect.DeepEqual(a, expected)
}

// ---- LLM 评审 ----

// DefaultJudgePrompt 未自定义评审提示词时使用。
const DefaultJudgePrompt = `你是严格的评审员。请根据【输入】评估【输出】的质量（准确性、完整性、格式规范性），如有【期望输出】请以其为参照。
只返回一个 JSON 对象：{"score": 0 到 100 的数字, "reason": "一句话理由"}，不要输出其他内容。

【输入】
{{input}}

【输出】
{{output}}

【期望输出】
{{expected}}`

// ErrJudgeParse 评审模型输出无法解析为分数。
var ErrJudgeParse = errors.New("评审输出无法解析为分数")

// LLMJudgeScorer 使用评审模型打分。
type LLMJudgeScorer struct {
	Invoker Invoker
	Spec    domain.JudgeSpec
	Timeout time.Duration
}

func (LLMJudgeScorer) Name() string { return "llm_judge" }

func (s LLMJudgeScorer) Score(ctx context.Context, in ScoreInput) (ScoreOutput, error) {
	prompt := s.Spec.Prompt
	if strings.TrimSpace(prompt) == "" {
		prompt = DefaultJudgePrompt
	}
	inputJSON, _ := json.Marshal(in.Input)
	exp := expectedText(in.Expected)
	if exp == "" {
		exp = "（无）"
	}
	prompt = strings.NewReplacer("{{input}}", string(inputJSON), "{{output}}", in.Output, "{{expected}}", exp).Replace(prompt)

	to := s.Timeout
	if to <= 0 {
		to = 60 * time.Second
	}
	r, err := s.Invoker.Chat(ctx, ChatRequest{
		ModelID: s.Spec.ModelID, Params: map[string]any{"temperature": 0},
		Messages: []domain.PromptMessage{{Role: "user", Content: prompt}}, Timeout: to, Retries: 1,
	})
	var out ScoreOutput
	if err != nil {
		return out, fmt.Errorf("评审调用失败: %w", err)
	}
	out.PromptTokens, out.CompletionTokens = r.PromptTokens, r.CompletionTokens
	score, reason, perr := ParseJudge(r.Content)
	if perr != nil {
		return out, perr
	}
	out.Score = fptr(score)
	out.Detail.Judge, out.Detail.Reason = out.Score, reason
	return out, nil
}

var fenceRe = regexp.MustCompile("(?s)```(?:json)?\\s*(.*?)```")

// ParseJudge 容错解析评审输出：剥离代码围栏，取首个 JSON 对象，score 限制在 0~100。
func ParseJudge(content string) (float64, string, error) {
	s := strings.TrimSpace(content)
	if m := fenceRe.FindStringSubmatch(s); m != nil {
		s = strings.TrimSpace(m[1])
	}
	start := strings.Index(s, "{")
	if start < 0 {
		return 0, "", ErrJudgeParse
	}
	dec := json.NewDecoder(strings.NewReader(s[start:]))
	var raw struct {
		Score  any    `json:"score"`
		Reason string `json:"reason"`
	}
	if err := dec.Decode(&raw); err != nil {
		return 0, "", ErrJudgeParse
	}
	var score float64
	switch v := raw.Score.(type) {
	case float64:
		score = v
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0, "", ErrJudgeParse
		}
		score = f
	default:
		return 0, "", ErrJudgeParse
	}
	if math.IsNaN(score) || math.IsInf(score, 0) {
		return 0, "", ErrJudgeParse
	}
	return math.Max(0, math.Min(100, score)), raw.Reason, nil
}

// ---- 组合 ----

// Composite 按权重组合规则分与评审分。分项失败/不适用时降级为另一项并在 Detail.Note 标注。
type Composite struct {
	Rule       *RuleScorer
	RuleWeight float64
	Judge      *LLMJudgeScorer
	JudgeW     float64
}

// Enabled 是否配置了任何评分策略。
func (c Composite) Enabled() bool { return c.Rule != nil || c.Judge != nil }

func (c Composite) Score(ctx context.Context, in ScoreInput) ScoreOutput {
	var out ScoreOutput
	var ruleScore, judgeScore *float64
	if c.Rule != nil {
		r, _ := c.Rule.Score(ctx, in)
		ruleScore, out.FormatOK = r.Score, r.FormatOK
		out.Detail.Rules, out.Detail.Rule = r.Detail.Rules, r.Score
	}
	var notes []string
	if c.Judge != nil {
		j, err := c.Judge.Score(ctx, in)
		out.PromptTokens, out.CompletionTokens = j.PromptTokens, j.CompletionTokens
		if err != nil {
			notes = append(notes, err.Error())
		} else {
			judgeScore = j.Score
			out.Detail.Judge, out.Detail.Reason = j.Score, j.Detail.Reason
		}
	}
	switch {
	case ruleScore != nil && judgeScore != nil:
		wr, wj := c.RuleWeight, c.JudgeW
		if wr <= 0 && wj <= 0 {
			wr, wj = 0.5, 0.5
		}
		out.Score = fptr((*ruleScore*wr + *judgeScore*wj) / (wr + wj))
	case ruleScore != nil:
		out.Score = ruleScore
		if c.Judge != nil {
			notes = append(notes, "评审不可用，仅使用规则分")
		}
	case judgeScore != nil:
		out.Score = judgeScore
		if c.Rule != nil {
			notes = append(notes, "规则均不适用，仅使用评审分")
		}
	}
	out.Detail.Note = strings.Join(notes, "；")
	return out
}
