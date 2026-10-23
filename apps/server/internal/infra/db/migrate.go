package db

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // pgx5 驱动
	_ "github.com/golang-migrate/migrate/v4/source/file"     // file 源
)

func newMigrator(dsn, dir string) (*migrate.Migrate, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	// golang-migrate 的 pgx/v5 驱动使用 pgx5:// 协议头
	url := strings.Replace(dsn, "postgres://", "pgx5://", 1)
	url = strings.Replace(url, "postgresql://", "pgx5://", 1)
	return migrate.New("file://"+filepath.ToSlash(abs), url)
}

// MigrateUp 执行全部未应用的迁移。
func MigrateUp(dsn, dir string) error {
	m, err := newMigrator(dsn, dir)
	if err != nil {
		return err
	}
	defer m.Close()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}

// ErrDirty 迁移记录处于 dirty 状态，需要人工修复；不会自动强制修复版本。
var ErrDirty = errors.New("数据库迁移处于 dirty 状态，需要人工修复")

// MigrateUpWithProgress 逐个迁移执行并回调进度：applied 为已应用步数，total 为本次需要应用的总步数。
// dirty 状态直接返回 ErrDirty，不做 Force。
func MigrateUpWithProgress(dsn, dir string, cb func(applied, total int)) error {
	want, err := LatestVersion(dir)
	if err != nil {
		return fmt.Errorf("读取迁移目录失败: %w", err)
	}
	m, err := newMigrator(dsn, dir)
	if err != nil {
		return err
	}
	defer m.Close()
	cur, dirty, err := m.Version()
	if err != nil && !errors.Is(err, migrate.ErrNilVersion) {
		return err
	}
	if dirty {
		return fmt.Errorf("%w（版本 %d）", ErrDirty, cur)
	}
	total := int(want) - int(cur) // 迁移版本号连续递增（由 migrate new 保证）
	if total < 0 {
		total = 0
	}
	if cb != nil {
		cb(0, total)
	}
	for i := 1; i <= total; i++ {
		if err := m.Steps(1); err != nil {
			if errors.Is(err, migrate.ErrNoChange) {
				break
			}
			return err
		}
		if cb != nil {
			cb(i, total)
		}
	}
	return nil
}

// MigrateDown 回退 steps 步迁移（steps<=0 视为 1）。
func MigrateDown(dsn, dir string, steps int) error {
	if steps <= 0 {
		steps = 1
	}
	m, err := newMigrator(dsn, dir)
	if err != nil {
		return err
	}
	defer m.Close()
	if err := m.Steps(-steps); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}

var upFile = regexp.MustCompile(`^(\d+)_.*\.up\.sql$`)

// LatestVersion 扫描迁移目录，返回代码期望的最高迁移版本。
func LatestVersion(dir string) (uint, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	var max uint64
	for _, e := range entries {
		if m := upFile.FindStringSubmatch(e.Name()); m != nil {
			n, _ := strconv.ParseUint(m[1], 10, 64)
			if n > max {
				max = n
			}
		}
	}
	return uint(max), nil
}

// CheckMigrated 校验数据库迁移版本与代码期望一致；落后或 dirty 时返回错误。
func CheckMigrated(dsn, dir string) error {
	want, err := LatestVersion(dir)
	if err != nil {
		return fmt.Errorf("读取迁移目录失败: %w", err)
	}
	m, err := newMigrator(dsn, dir)
	if err != nil {
		return err
	}
	defer m.Close()
	got, dirty, err := m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		return fmt.Errorf("数据库尚未迁移，请先执行 make migrate-up（期望版本 %d）", want)
	}
	if err != nil {
		return err
	}
	if dirty {
		return fmt.Errorf("数据库迁移处于 dirty 状态（版本 %d），请人工修复", got)
	}
	if got < want {
		return fmt.Errorf("数据库迁移版本落后：当前 %d，期望 %d，请先执行 make migrate-up", got, want)
	}
	return nil
}
