package eval

import (
	"context"
	"sync"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

// ---- Scene ----

type fakeScenes struct {
	scene    domain.Scene
	versions map[int64]*domain.SceneVersion
	unusable map[int64]bool
}

func (f *fakeScenes) List(context.Context) ([]domain.Scene, error) { return nil, nil }
func (f *fakeScenes) Get(context.Context, int64) (*domain.Scene, error) {
	s := f.scene
	return &s, nil
}
func (f *fakeScenes) Create(context.Context, *domain.Scene) (*domain.Scene, error) { return nil, nil }
func (f *fakeScenes) Update(context.Context, int64, string, string, string) (*domain.Scene, error) {
	return nil, nil
}
func (f *fakeScenes) Delete(context.Context, int64) error { return nil }
func (f *fakeScenes) CreateVersion(context.Context, int64, *domain.SceneVersion, *int64) (*domain.SceneVersion, error) {
	return nil, nil
}
func (f *fakeScenes) ListVersions(context.Context, int64) ([]domain.SceneVersion, error) {
	var out []domain.SceneVersion
	for _, v := range f.versions {
		out = append(out, *v)
	}
	return out, nil
}
func (f *fakeScenes) GetVersion(_ context.Context, _ int64, id int64) (*domain.SceneVersion, error) {
	if v, ok := f.versions[id]; ok {
		return v, nil
	}
	return nil, domain.ErrNotFound
}
func (f *fakeScenes) ArchiveVersion(context.Context, int64, int64) error   { return nil }
func (f *fakeScenes) Activate(context.Context, int64, int64, string) error { return nil }
func (f *fakeScenes) ListActivations(context.Context, int64) ([]domain.SceneActivation, error) {
	return nil, nil
}
func (f *fakeScenes) LoadRuntime(context.Context, int64, string) (*domain.SceneRuntime, error) {
	return nil, nil
}
func (f *fakeScenes) UpdateVersion(context.Context, int64, int64, *domain.SceneVersion) (*domain.SceneVersion, error) {
	return nil, nil
}
func (f *fakeScenes) LoadVersionRuntime(context.Context, int64, string, int32) (*domain.SceneRuntime, error) {
	return nil, nil
}
func (f *fakeScenes) ListInfos(context.Context, int64) ([]domain.SceneInfo, error) { return nil, nil }
func (f *fakeScenes) ModelUsable(_ context.Context, id int64) (bool, error) {
	return !f.unusable[id], nil
}

// ---- 评测集 ----

type fakeDatasets struct {
	ds    domain.EvalDataset
	items []domain.EvalItem
}

func (f *fakeDatasets) List(context.Context, *int64) ([]domain.EvalDataset, error) { return nil, nil }
func (f *fakeDatasets) Get(context.Context, int64) (*domain.EvalDataset, error) {
	d := f.ds
	return &d, nil
}
func (f *fakeDatasets) Create(_ context.Context, d *domain.EvalDataset) (*domain.EvalDataset, error) {
	return d, nil
}
func (f *fakeDatasets) Update(context.Context, int64, string, string) error    { return nil }
func (f *fakeDatasets) Delete(context.Context, int64) error                    { return nil }
func (f *fakeDatasets) CountActiveTasks(context.Context, int64) (int64, error) { return 0, nil }
func (f *fakeDatasets) CountItems(context.Context, int64) (int64, error) {
	return int64(len(f.items)), nil
}
func (f *fakeDatasets) ListItems(context.Context, int64, int, int) ([]domain.EvalItem, int64, error) {
	return f.items, int64(len(f.items)), nil
}
func (f *fakeDatasets) ListAllItems(_ context.Context, _ int64, limit int) ([]domain.EvalItem, error) {
	if len(f.items) > limit {
		return f.items[:limit], nil
	}
	return f.items, nil
}
func (f *fakeDatasets) GetItem(_ context.Context, _, id int64) (*domain.EvalItem, error) {
	for i := range f.items {
		if f.items[i].ID == id {
			return &f.items[i], nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *fakeDatasets) GetItemsByIDs(context.Context, []int64) ([]domain.EvalItem, error) {
	return f.items, nil
}
func (f *fakeDatasets) AddItems(_ context.Context, _ int64, items []domain.EvalItem) (int, error) {
	seen := map[string]bool{}
	for _, it := range f.items {
		seen[it.InputHash] = true
	}
	n := 0
	for _, it := range items {
		if seen[it.InputHash] {
			continue
		}
		seen[it.InputHash] = true
		it.ID = int64(len(f.items) + 1)
		f.items = append(f.items, it)
		n++
	}
	return n, nil
}
func (f *fakeDatasets) UpdateItem(context.Context, int64, *domain.EvalItem) error { return nil }
func (f *fakeDatasets) DeleteItem(context.Context, int64, int64) error            { return nil }

// ---- 任务 / 结果 / 租约 ----

type fakeTasks struct {
	task  domain.EvalTask
	cands []domain.EvalCandidate

	mu        sync.Mutex
	created   *domain.EvalTask
	published map[int64]int64
}

func (f *fakeTasks) Create(_ context.Context, t *domain.EvalTask, cs []domain.EvalCandidate) (*domain.EvalTask, []domain.EvalCandidate, error) {
	f.created = t
	for i := range cs {
		cs[i].ID = int64(i + 1)
	}
	return t, cs, nil
}
func (f *fakeTasks) Get(context.Context, int64) (*domain.EvalTask, error) {
	t := f.task
	return &t, nil
}
func (f *fakeTasks) List(context.Context, *int64, int, int) ([]port.EvalTaskListItem, int64, error) {
	return nil, 0, nil
}
func (f *fakeTasks) Candidates(context.Context, int64) ([]domain.EvalCandidate, error) {
	return f.cands, nil
}
func (f *fakeTasks) Candidate(_ context.Context, _, id int64) (*domain.EvalCandidate, error) {
	for i := range f.cands {
		if f.cands[i].ID == id {
			return &f.cands[i], nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *fakeTasks) Start(context.Context, int64) (bool, error)  { return true, nil }
func (f *fakeTasks) Cancel(context.Context, int64) (bool, error) { return true, nil }
func (f *fakeTasks) Delete(context.Context, int64) error         { return nil }
func (f *fakeTasks) SetCandidatePublished(_ context.Context, _, cid, vid int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.published == nil {
		f.published = map[int64]int64{}
	}
	f.published[cid] = vid
	return nil
}
func (f *fakeTasks) VersionReferenced(context.Context, int64) (bool, error) { return false, nil }

type fakeResults struct {
	mu     sync.Mutex
	rows   []domain.EvalResult
	done   map[[2]int64]bool
	manual *float64
	stats  []domain.CandidateStat
}

func (f *fakeResults) Insert(_ context.Context, r *domain.EvalResult) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := [2]int64{r.CandidateID, r.ItemID}
	if f.done == nil {
		f.done = map[[2]int64]bool{}
	}
	if f.done[k] {
		return false, nil
	}
	f.done[k] = true
	f.rows = append(f.rows, *r)
	return true, nil
}
func (f *fakeResults) DoneUnits(context.Context, int64) (map[[2]int64]bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[[2]int64]bool{}
	for k, v := range f.done {
		out[k] = v
	}
	return out, nil
}
func (f *fakeResults) Get(context.Context, int64, int64) (*domain.EvalResult, error) { return nil, nil }
func (f *fakeResults) SetManual(_ context.Context, _, id int64, score *float64, _, _ string) (*domain.EvalResult, error) {
	f.manual = score
	return &domain.EvalResult{ID: id, ManualScore: score}, nil
}
func (f *fakeResults) Aggregate(context.Context, int64, float64) ([]domain.CandidateStat, error) {
	return f.stats, nil
}
func (f *fakeResults) CompareItems(context.Context, int64, string, int, int) ([]int64, int64, error) {
	return nil, 0, nil
}
func (f *fakeResults) ByItems(context.Context, int64, []int64) ([]domain.EvalResult, error) {
	return nil, nil
}

type fakeLogs struct {
	reuse map[int64]port.LogReuse
	calls int
}

func (f *fakeLogs) Count(context.Context, port.EvalLogFilter) (int64, error) { return 0, nil }
func (f *fakeLogs) ListInputs(context.Context, port.EvalLogFilter, int) ([]port.LogInput, error) {
	return nil, nil
}
func (f *fakeLogs) InputsByIDs(context.Context, int64, []int64) ([]port.LogInput, error) {
	return nil, nil
}
func (f *fakeLogs) ReuseInfo(_ context.Context, _ int64, ids []int64) ([]port.LogReuse, error) {
	f.calls++
	var out []port.LogReuse
	for _, id := range ids {
		if r, ok := f.reuse[id]; ok {
			out = append(out, r)
		}
	}
	return out, nil
}

type fakePublisher struct {
	published []domain.CandidateConfig
	activated []int64
	remark    string
}

func (f *fakePublisher) Publish(_ context.Context, _ int64, cfg domain.CandidateConfig, remark string) (*domain.SceneVersion, error) {
	f.published = append(f.published, cfg)
	f.remark = remark
	return &domain.SceneVersion{ID: 100, VersionNo: 7}, nil
}
func (f *fakePublisher) Activate(_ context.Context, _, vid int64) error {
	f.activated = append(f.activated, vid)
	return nil
}
