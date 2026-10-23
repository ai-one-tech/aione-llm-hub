#!/bin/sh
# 内置 PostgreSQL 首次初始化数据目录时执行一次（官方镜像的 /docker-entrypoint-initdb.d 机制）。
# 创建专用于应用的「非超级用户」账号及其拥有的业务库：
#   - NOSUPERUSER NOBYPASSRLS：行级安全（RLS）对该账号生效，多租户隔离才有意义；
#   - 库由该账号拥有：迁移创建的表/函数/策略都归它，FORCE ROW LEVEL SECURITY 才能约束到它。
# 账号、库名、密码来自环境变量 APP_DB_USER / APP_DB_NAME / APP_DB_PASSWORD；
# 通过 psql 变量 + format(%I/%L) 引用，密码含单引号、$ 等字符也不会破坏 SQL。
# 注意：只在数据目录为空时执行；已有数据卷再改这些变量不会生效。
set -eu

: "${APP_DB_USER:?APP_DB_USER 未设置}"
: "${APP_DB_PASSWORD:?APP_DB_PASSWORD 未设置}"
: "${APP_DB_NAME:?APP_DB_NAME 未设置}"

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres \
  -v app_user="$APP_DB_USER" -v app_password="$APP_DB_PASSWORD" -v app_db="$APP_DB_NAME" <<'EOSQL'
SELECT format('CREATE ROLE %I LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE PASSWORD %L',
              :'app_user', :'app_password') \gexec
SELECT format('CREATE DATABASE %I OWNER %I', :'app_db', :'app_user') \gexec
EOSQL
