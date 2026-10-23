// Command migrate 执行数据库迁移：migrate up | down [N] | new <name> | version。
// 用法：APP_ENV=local-dev go run ./cmd/migrate up
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"aione-llm-hub/server/internal/infra/config"
	"aione-llm-hub/server/internal/infra/db"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("用法: migrate up | down [N] | new <name> | version")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if args[0] != "new" && cfg.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL 未配置，无法执行 %s（可通过环境变量或设置文件提供）", args[0])
	}
	switch args[0] {
	case "up":
		fmt.Printf("[%s] 执行迁移 up\n", cfg.Env)
		return db.MigrateUp(cfg.DatabaseURL, cfg.MigrationsDir)
	case "down":
		n := 1
		if len(args) > 1 {
			if n, err = strconv.Atoi(args[1]); err != nil {
				return fmt.Errorf("N 不是合法整数: %w", err)
			}
		}
		fmt.Printf("[%s] 回退 %d 步\n", cfg.Env, n)
		return db.MigrateDown(cfg.DatabaseURL, cfg.MigrationsDir, n)
	case "version":
		v, err := db.LatestVersion(cfg.MigrationsDir)
		if err != nil {
			return err
		}
		fmt.Println("代码期望版本:", v)
		return db.CheckMigrated(cfg.DatabaseURL, cfg.MigrationsDir)
	case "new":
		if len(args) < 2 {
			return fmt.Errorf("用法: migrate new <name>")
		}
		v, err := db.LatestVersion(cfg.MigrationsDir)
		if err != nil {
			return err
		}
		base := fmt.Sprintf("%06d_%s", v+1, args[1])
		for _, suf := range []string{".up.sql", ".down.sql"} {
			p := filepath.Join(cfg.MigrationsDir, base+suf)
			if err := os.WriteFile(p, []byte("-- "+time.Now().Format("2006-01-02")+"\n"), 0o644); err != nil {
				return err
			}
			fmt.Println("创建", p)
		}
		return nil
	}
	return fmt.Errorf("未知命令 %q", args[0])
}
