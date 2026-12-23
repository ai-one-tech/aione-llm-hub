package worker

import (
	"context"
	"testing"
	"time"
)

func TestAuditPurgeJob_RunOnceUsesCurrentRetention(t *testing.T) {
	var gotDays []int
	days := 30
	j := NewAuditPurgeJob(func(_ context.Context, _ time.Time, d int) (int64, error) {
		gotDays = append(gotDays, d)
		return 0, nil
	}, func() int { return days })
	j.RunOnce(context.Background())
	days = 0 // 运行期调整后下一轮立即读到新值
	j.RunOnce(context.Background())
	if len(gotDays) != 2 || gotDays[0] != 30 || gotDays[1] != 0 {
		t.Fatalf("每轮应读取最新保留天数: %v", gotDays)
	}
}
