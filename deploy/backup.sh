#!/bin/bash
# =============================================================================
# 客户全生命周期管理系统 · 一键备份（R4-2，与 backup.ps1 行为对齐；Linux 服务器版）
#
# 用法（在 deploy/ 目录执行，或任意目录执行——脚本自动切到自身所在目录）：
#   ./backup.sh              正常备份：MySQL 业务库 + 上传资料目录
#   ./backup.sh --dry-run    只打印将执行的命令序列与产物路径，不执行任何命令
#   KEEP=7 ./backup.sh       保留策略：mysql-*/uploads-* 两类别各保留最近 7 份
#                            （默认 14；须为正整数，经环境变量传入）
#
# 产物（deploy/backups/，目录不存在则自动创建）：
#   mysql-YYYYMMDD-HHmmss.sql.gz    业务库逻辑备份。mysqldump 在 mysql 容器内
#                                   执行（--single-transaction --triggers
#                                   --routines，不锁表），宿主机管道 gzip。
#   uploads-YYYYMMDD-HHmmss.tar.gz  上传资料目录（client-ops-app:/app/data/uploads）
#                                   docker cp 到临时目录后 tar 打包，包内顶层为
#                                   uploads/ 目录（与 ps1 版同格式）。
#
# 密码与库名：root 密码与库名都在 mysql 容器内读环境变量（compose 已注入
# MYSQL_ROOT_PASSWORD / MYSQL_DATABASE，deploy/.env 覆盖值同样生效），本脚本
# 不在宿主机保存、拼接或回显密码，mysqldump 的报错文案也不含密码。
# 提示：deploy/.env 自定义密码时，须与部署配置文件 DSN 的密码保持一致
# （docker-compose.yml 头部注释有同步说明）；建议沿用十六进制等不含特殊
# 字符的值（与部署配置文件 DSN 的既有限制一致）。
#
# 失败语义：mysqldump 非零退出立即中止（set -euo pipefail），删除半截产物、
# 不继续打包 uploads；app 容器不可达同样中止（已生成的 mysql 备份保留）；
# /app/data/uploads 尚不存在（部署后还没有任何上传）时跳过 uploads 打包并提示。
#
# ★已有部署升级注记（旧上传目录迁移，一次性）：
#   旧版本上传落在容器可写层 /app/uploads（未持久化，重建即丢），升级到本
#   版本（启用 app-data 卷 + extend.upload.path）前若旧容器内已有文件，按以下
#   顺序迁移：
#     1. docker cp client-ops-app:/app/uploads ./old-uploads      # 旧容器还在时抢救
#     2. docker compose up -d --build                             # 重建（启用 app-data 卷）
#     3. docker cp ./old-uploads/. client-ops-app:/app/data/uploads
#   迁移完成确认后 old-uploads/ 可删除。
# =============================================================================
set -euo pipefail

# 在 deploy/ 目录下执行（backups/ 与 .env 均相对本脚本目录解析）。
cd "$(dirname "$0")"

# ---------- 参数 ----------
KEEP="${KEEP:-14}"
DRY_RUN=0
for arg in "$@"; do
  case "$arg" in
    --dry-run) DRY_RUN=1 ;;
    *) echo "未知参数：$arg（本脚本仅支持 --dry-run；保留策略用环境变量 KEEP=N，如 KEEP=7 ./backup.sh）" >&2; exit 2 ;;
  esac
done
case "$KEEP" in
  ''|*[!0-9]*) echo "KEEP 必须是正整数：$KEEP" >&2; exit 2 ;;
esac
[ "$KEEP" -ge 1 ] || { echo "KEEP 必须 >= 1：$KEEP" >&2; exit 2; }

# ---------- 常量（容器名与 docker-compose.yml 的 container_name 一致） ----------
MYSQL_CONTAINER=client-ops-mysql
APP_CONTAINER=client-ops-app
UPLOADS_PATH=/app/data/uploads

TS=$(date +%Y%m%d-%H%M%S)
BACKUP_DIR=backups
SQL_GZ="$BACKUP_DIR/mysql-$TS.sql.gz"
TAR_GZ="$BACKUP_DIR/uploads-$TS.tar.gz"

# 容器内执行的 dump 命令：密码/库名由容器环境变量展开（单引号保证宿主机不展开；
# 密码加引号包裹，自定义密码含空格也不会被拆词）。
DUMP_SH='exec mysqldump -uroot -p"${MYSQL_ROOT_PASSWORD:-}" --single-transaction --triggers --routines "${MYSQL_DATABASE:-client_ops}"'

ENV_NOTE='使用 compose 默认密码/库名'
[ -f .env ] && ENV_NOTE='检测到 deploy/.env：密码/库名以容器内已注入的环境变量为准（含 .env 覆盖值）'

# ---------- dry-run：只打印命令序列与产物路径 ----------
if [ "$DRY_RUN" -eq 1 ]; then
  echo "== dry-run：以下为将执行的命令序列，未执行任何命令 =="
  echo "工作目录：$(pwd)"
  echo "[1] mkdir -p $BACKUP_DIR"
  echo "[2] docker exec $MYSQL_CONTAINER sh -c '$DUMP_SH' | gzip > $SQL_GZ"
  echo "[3] docker exec $APP_CONTAINER test -d $UPLOADS_PATH   # 上传目录存在性探测"
  echo "[4] docker cp $APP_CONTAINER:$UPLOADS_PATH \$TMP_DIR/uploads"
  echo "[5] tar -C \$TMP_DIR -czf $TAR_GZ uploads"
  echo "[6] rm -rf \$TMP_DIR   # 临时目录清理"
  echo "[7] 保留策略：mysql-*.sql.gz 与 uploads-*.tar.gz 各保留最近 $KEEP 份，超出删最旧"
  echo "[8] 打印产物清单与字节数：$SQL_GZ / $TAR_GZ"
  echo "== dry-run 结束 =="
  exit 0
fi

echo "一键备份开始（$TS）$ENV_NOTE"

# ① 输出目录（不存在则创建）
mkdir -p "$BACKUP_DIR"

# ② MySQL 逻辑备份（容器内 mysqldump，宿主机管道 gzip）
echo "MySQL 逻辑备份 → $SQL_GZ"
if ! docker exec "$MYSQL_CONTAINER" sh -c "$DUMP_SH" | gzip > "$SQL_GZ"; then
  rm -f "$SQL_GZ"
  echo "错误：mysqldump 失败（容器 $MYSQL_CONTAINER），已中止，不继续打包 uploads（半截产物已删除）" >&2
  exit 1
fi

# ③ 上传目录打包（docker cp 到临时目录 → tar；④ 临时目录清理，失败路径由 trap 兜底）
echo "上传目录打包 → $TAR_GZ"
TMP_DIR=$(mktemp -d "${TMPDIR:-/tmp}/client-ops-backup.XXXXXX")
trap 'rm -rf "$TMP_DIR"' EXIT
if docker exec "$APP_CONTAINER" test -d "$UPLOADS_PATH" 2>/dev/null; then
  docker cp "$APP_CONTAINER:$UPLOADS_PATH" "$TMP_DIR/uploads"
  tar -C "$TMP_DIR" -czf "$TAR_GZ" uploads
  rm -rf "$TMP_DIR"
  trap - EXIT
else
  # 区分「目录不存在」与「容器不可达」：后者属于异常，中止（mysql 备份已生成，保留）。
  docker exec "$APP_CONTAINER" true >/dev/null 2>&1 || {
    echo "错误：容器 $APP_CONTAINER 不可达，uploads 未打包（MySQL 备份已保留：$SQL_GZ）" >&2
    exit 1
  }
  echo "提示：$UPLOADS_PATH 尚不存在（部署后还没有任何上传），本次跳过 uploads 打包"
fi

# ⑤ 保留策略：两类别各自保留最近 $KEEP 份，超出删最旧
echo "保留策略：mysql-*/uploads-* 各保留最近 $KEEP 份"
for pattern in 'mysql-*.sql.gz' 'uploads-*.tar.gz'; do
  # 产物文件名内嵌时间戳，按文件名排序即按时间排序。不用 ls -t | head 管道：
  # set -o pipefail 下 head 读满提前退出（SIGPIPE）会以非零码拖垮整个脚本。
  files=()
  while IFS= read -r f; do
    files+=("$f")
  done < <(ls -1 "$BACKUP_DIR/$pattern" 2>/dev/null | sort)
  total=${#files[@]}
  if [ "$total" -gt "$KEEP" ]; then
    for f in "${files[@]:0:$((total - KEEP))}"; do
      rm -f "$f"
      echo "  删除最旧：$f"
    done
  fi
done

# ⑥ 产物清单与字节数
echo "备份完成，产物："
for f in "$SQL_GZ" "$TAR_GZ"; do
  if [ -f "$f" ]; then
    printf '  %s  %s 字节\n' "$f" "$(wc -c < "$f")"
  fi
done
