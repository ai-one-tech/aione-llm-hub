package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/admin"
	"aione-llm-hub/server/internal/usecase/port"
)

// scRepo 内存版 SceneRepository（仅覆盖场景工具用到的方法，其余由嵌入的接口兜底）。
type scRepo struct {
	port.SceneRepository
	mu     sync.Mutex
	scenes map[int64]*domain.Scene
	vers   map[int64][]domain.SceneVersion // 按创建顺序
	acts   map[int64][]domain.SceneActivation
	seq    int64
}

func newScRepo() *scRepo {
	return &scRepo{scenes: map[int64]*domain.Scene{}, vers: map[int64][]domain.SceneVersion{}, acts: map[int64][]domain.SceneActivation{}}
}

func (r *scRepo) next() int64 { r.seq++; return r.seq }

func (r *scRepo) List(context.Context) ([]domain.Scene, error) {
	var out []domain.Scene
	for _, s := range r.scenes {
		out = append(out, *s)
	}
	return out, nil
}

func (r *scRepo) Get(_ context.Context, id int64) (*domain.Scene, error) {
	s, ok := r.scenes[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	c := *s
	return &c, nil
}

func (r *scRepo) Create(_ context.Context, s *domain.Scene) (*domain.Scene, error) {
	for _, e := range r.scenes {
		if e.Code == s.Code {
			return nil, domain.ErrConflict
		}
	}
	c := *s
	c.ID, c.Status = r.next(), "active"
	r.scenes[c.ID] = &c
	out := c
	return &out, nil
}

func (r *scRepo) CreateVersion(_ context.Context, sceneID int64, v *domain.SceneVersion, _ *int64) (*domain.SceneVersion, error) {
	c := *v
	c.ID, c.SceneID, c.VersionNo, c.Status = r.next(), sceneID, int32(len(r.vers[sceneID])+1), domain.VersionActive
	r.vers[sceneID] = append(r.vers[sceneID], c)
	return &c, nil
}

func (r *scRepo) ListVersions(_ context.Context, sceneID int64) ([]domain.SceneVersion, error) {
	src := r.vers[sceneID]
	out := make([]domain.SceneVersion, 0, len(src))
	for i := len(src) - 1; i >= 0; i-- { // 倒序，首项最新
		out = append(out, src[i])
	}
	return out, nil
}

func (r *scRepo) GetVersion(_ context.Context, sceneID, versionID int64) (*domain.SceneVersion, error) {
	for _, v := range r.vers[sceneID] {
		if v.ID == versionID {
			c := v
			return &c, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *scRepo) ArchiveVersion(_ context.Context, sceneID, versionID int64) error {
	for i := range r.vers[sceneID] {
		if r.vers[sceneID][i].ID == versionID {
			r.vers[sceneID][i].Status = domain.VersionArchived
			return nil
		}
	}
	return domain.ErrNotFound
}

func (r *scRepo) Activate(_ context.Context, sceneID, versionID int64, operator string) error {
	s := r.scenes[sceneID]
	r.acts[sceneID] = append(r.acts[sceneID], domain.SceneActivation{ID: r.next(), SceneID: sceneID, FromVersionID: s.ActiveVersionID, ToVersionID: versionID, Operator: operator})
	s.ActiveVersionID = &versionID
	return nil
}

func (r *scRepo) ListActivations(_ context.Context, sceneID int64) ([]domain.SceneActivation, error) {
	return r.acts[sceneID], nil
}

func (r *scRepo) ModelUsable(context.Context, int64) (bool, error) { return true, nil }

type scInv struct{}

func (scInv) Invalidate(int64, string) {}
func (scInv) InvalidateAll()           {}

func scTools(t *testing.T) map[string]Tool {
	t.Helper()
	m := map[string]Tool{}
	for _, tl := range sceneTools(Deps{Scene: admin.NewSceneUsecase(newScRepo(), scInv{})}) {
		m[tl.Name] = tl
	}
	return m
}

func scCall(t *testing.T, tools map[string]Tool, name, in string) (map[string]any, error) {
	t.Helper()
	ctx := reqctx.WithOperator(reqctx.WithWorkspace(context.Background(), 1), "tester")
	out, err := tools[name].Handler(ctx, &admin.McpPrincipal{}, json.RawMessage(in))
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(out)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m, nil
}

func scNum(m map[string]any, k string) int64 { return int64(m[k].(float64)) }

func TestSceneToolsRegistered(t *testing.T) {
	tools := scTools(t)
	for _, n := range []string{"scene_list", "scene_get", "scene_create", "scene_update", "scene_delete", "scene_copy",
		"scene_version_list", "scene_version_get", "scene_version_create", "scene_version_update", "scene_version_compare",
		"scene_version_activate", "scene_version_archive", "scene_activation_list"} {
		tl, ok := tools[n]
		if !ok || tl.Description == "" || tl.InputSchema == nil {
			t.Fatalf("工具 %s 缺失或不完整", n)
		}
	}
}

func TestSceneCreateVersionActivateFlow(t *testing.T) {
	tools := scTools(t)
	sc, err := scCall(t, tools, "scene_create", `{"sceneCode":"demo-1","name":"演示"}`)
	if err != nil {
		t.Fatal(err)
	}
	sid := scNum(sc, "id")
	if sc["sceneCode"] != "demo-1" || sc["taskType"] != "chat" {
		t.Fatalf("创建结果异常: %v", sc)
	}
	body := `{"sceneId":` + itoa(sid) + `,"modelId":9,"promptTemplate":[{"role":"user","content":"hi {{name}}"}],"variableDefs":[{"name":"name","required":true}],"retryTimes":1}`
	v, err := scCall(t, tools, "scene_version_create", body)
	if err != nil {
		t.Fatal(err)
	}
	vid := scNum(v, "id")
	if v["versionNo"].(float64) != 1 || v["timeoutMs"].(float64) != 60000 {
		t.Fatalf("版本异常: %v", v)
	}
	// 相同内容再建应被拒
	if _, err := scCall(t, tools, "scene_version_create", body); apperr.As(err).Status != 400 {
		t.Fatalf("重复内容应 400: %v", err)
	}
	if _, err := scCall(t, tools, "scene_version_activate", `{"sceneId":`+itoa(sid)+`,"versionId":`+itoa(vid)+`}`); err != nil {
		t.Fatal(err)
	}
	got, err := scCall(t, tools, "scene_get", `{"sceneId":`+itoa(sid)+`}`)
	if err != nil || scNum(got, "activeVersionId") != vid {
		t.Fatalf("应激活版本 %d: %v %v", vid, got, err)
	}
	acts, err := scCall(t, tools, "scene_activation_list", `{"sceneId":`+itoa(sid)+`}`)
	_ = acts
	if err != nil {
		t.Fatal(err)
	}
}

func TestSceneArchiveActiveRejected(t *testing.T) {
	tools := scTools(t)
	sc, _ := scCall(t, tools, "scene_create", `{"name":"x"}`)
	sid := itoa(scNum(sc, "id"))
	v, err := scCall(t, tools, "scene_version_create", `{"sceneId":`+sid+`,"modelId":1,"promptTemplate":[{"role":"user","content":"a"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	vid := itoa(scNum(v, "id"))
	if _, err := scCall(t, tools, "scene_version_activate", `{"sceneId":`+sid+`,"versionId":`+vid+`}`); err != nil {
		t.Fatal(err)
	}
	_, err = scCall(t, tools, "scene_version_archive", `{"sceneId":`+sid+`,"versionId":`+vid+`}`)
	ae := apperr.As(err)
	if err == nil || ae.Status >= 500 || !strings.Contains(ae.Message, "生效") {
		t.Fatalf("归档生效版本应被拒并提示生效: %v", err)
	}
}

func TestSceneCompare(t *testing.T) {
	tools := scTools(t)
	sc, _ := scCall(t, tools, "scene_create", `{"name":"x"}`)
	sid := itoa(scNum(sc, "id"))
	a, _ := scCall(t, tools, "scene_version_create", `{"sceneId":`+sid+`,"modelId":1,"promptTemplate":[{"role":"user","content":"a"}]}`)
	b, _ := scCall(t, tools, "scene_version_create", `{"sceneId":`+sid+`,"modelId":2,"promptTemplate":[{"role":"user","content":"a"}]}`)
	out, err := scCall(t, tools, "scene_version_compare", `{"sceneId":`+sid+`,"versionIdA":`+itoa(scNum(a, "id"))+`,"versionIdB":`+itoa(scNum(b, "id"))+`}`)
	if err != nil {
		t.Fatal(err)
	}
	if out["a"] == nil || out["b"] == nil || len(out["diffs"].([]any)) == 0 {
		t.Fatalf("对比结果异常: %v", out)
	}
}

func TestSceneInvalidInput(t *testing.T) {
	tools := scTools(t)
	if _, err := scCall(t, tools, "scene_create", `{"sceneCode":"a b!","name":"x"}`); apperr.As(err).Status != 400 {
		t.Fatalf("非法编码应 400: %v", err)
	}
	if _, err := scCall(t, tools, "scene_get", `{"sceneId":"abc"}`); apperr.As(err).Status != 400 {
		t.Fatalf("类型错误应 400: %v", err)
	}
	if _, err := scCall(t, tools, "scene_get", `{}`); apperr.As(err).Status != 400 {
		t.Fatalf("缺 sceneId 应 400: %v", err)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestSceneListPagingAndFilter(t *testing.T) {
	tools := scTools(t)
	for _, c := range []string{`{"sceneCode":"alpha-1","name":"Alpha"}`, `{"sceneCode":"beta-1","name":"Beta"}`, `{"sceneCode":"beta-2","name":"Beta Two","description":"长描述"}`} {
		if _, err := scCall(t, tools, "scene_create", c); err != nil {
			t.Fatal(err)
		}
	}
	m, err := scCall(t, tools, "scene_list", `{}`)
	if err != nil || scNum(m, "total") != 3 || scNum(m, "pageSize") != 50 || len(m["items"].([]any)) != 3 {
		t.Fatalf("默认列表异常: %v %v", m, err)
	}
	if _, has := m["items"].([]any)[0].(map[string]any)["description"]; has {
		t.Fatal("摘要不应包含 description")
	}
	m, _ = scCall(t, tools, "scene_list", `{"keyword":"BETA"}`)
	if scNum(m, "total") != 2 {
		t.Fatalf("keyword 过滤异常: %v", m)
	}
	m, _ = scCall(t, tools, "scene_list", `{"page":2,"pageSize":2}`)
	if scNum(m, "total") != 3 || len(m["items"].([]any)) != 1 {
		t.Fatalf("分页异常: %v", m)
	}
	m, _ = scCall(t, tools, "scene_list", `{"page":9}`)
	if len(m["items"].([]any)) != 0 {
		t.Fatalf("越界页应为空: %v", m)
	}
}

func TestSceneVersionListFiltersAndPaging(t *testing.T) {
	tools := scTools(t)
	sc, err := scCall(t, tools, "scene_create", `{"name":"演示"}`)
	if err != nil {
		t.Fatal(err)
	}
	sid := scNum(sc, "id")
	var firstVid int64
	for i := 0; i < 3; i++ {
		body := `{"sceneId":` + itoa(sid) + `,"modelId":9,"promptTemplate":[{"role":"user","content":"hi ` + itoa(int64(i)) + `"}]}`
		v, err := scCall(t, tools, "scene_version_create", body)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			firstVid = scNum(v, "id")
		}
	}
	// 归档最早创建的版本
	if _, err := scCall(t, tools, "scene_version_archive", `{"sceneId":`+itoa(sid)+`,"versionId":`+itoa(firstVid)+`}`); err != nil {
		t.Fatal(err)
	}

	out, err := scCall(t, tools, "scene_version_list", `{"sceneId":`+itoa(sid)+`}`)
	if err != nil {
		t.Fatal(err)
	}
	if out["total"].(float64) != 3 {
		t.Fatalf("默认列表 total 异常: %v", out)
	}
	out, _ = scCall(t, tools, "scene_version_list", `{"sceneId":`+itoa(sid)+`,"status":"archived"}`)
	if out["total"].(float64) != 1 {
		t.Fatalf("status 过滤异常: %v", out)
	}
	out, _ = scCall(t, tools, "scene_version_list", `{"sceneId":`+itoa(sid)+`,"page":2,"pageSize":1}`)
	if out["total"].(float64) != 3 || len(out["items"].([]any)) != 1 {
		t.Fatalf("分页异常: %v", out)
	}
}

func TestSceneActivationListPaging(t *testing.T) {
	tools := scTools(t)
	sc, err := scCall(t, tools, "scene_create", `{"name":"演示"}`)
	if err != nil {
		t.Fatal(err)
	}
	sid := scNum(sc, "id")
	var lastVid int64
	for i := 0; i < 3; i++ {
		body := `{"sceneId":` + itoa(sid) + `,"modelId":9,"promptTemplate":[{"role":"user","content":"hi ` + itoa(int64(i)) + `"}]}`
		v, err := scCall(t, tools, "scene_version_create", body)
		if err != nil {
			t.Fatal(err)
		}
		lastVid = scNum(v, "id")
		if _, err := scCall(t, tools, "scene_version_activate", `{"sceneId":`+itoa(sid)+`,"versionId":`+itoa(lastVid)+`}`); err != nil {
			t.Fatal(err)
		}
	}
	out, err := scCall(t, tools, "scene_activation_list", `{"sceneId":`+itoa(sid)+`}`)
	if err != nil {
		t.Fatal(err)
	}
	if out["total"].(float64) != 3 {
		t.Fatalf("默认列表 total 异常: %v", out)
	}
	out, _ = scCall(t, tools, "scene_activation_list", `{"sceneId":`+itoa(sid)+`,"page":1,"pageSize":2}`)
	if out["total"].(float64) != 3 || len(out["items"].([]any)) != 2 {
		t.Fatalf("分页异常: %v", out)
	}
}
