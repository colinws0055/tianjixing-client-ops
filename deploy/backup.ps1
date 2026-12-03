# =============================================================================
# 客户全生命周期管理系统 · 一键备份（R4-2，与 backup.sh 行为对齐；Windows pwsh 版）
#
# 用法（在 deploy/ 目录执行，或任意目录执行——脚本自动切到自身所在目录）：
#   pwsh -NoProfile -File backup.ps1            正常备份：MySQL 业务库 + 上传资料目录
#   pwsh -NoProfile -File backup.ps1 -DryRun    只打印将执行的命令序列与产物路径，不执行任何命令
#   pwsh -NoProfile -File backup.ps1 -Keep 7    保留策略：mysql-*/uploads-* 两类别各保留最近 7 份（默认 14）
#
# 产物（deploy/backups/，目录不存在则自动创建）：
#   mysql-YYYYMMDD-HHmmss.sql.gz    业务库逻辑备份。mysqldump 与 gzip 都在 mysql
#                                   容器内执行（--single-transaction --triggers
#                                   --routines，不锁表），在容器内落成 .sql.gz 后
#                                   docker cp 取回——Windows 宿主无 gzip，pwsh 的
#                                   二进制安全管道又需 7.4+，容器内收口则无版本要求。
#   uploads-YYYYMMDD-HHmmss.tar.gz  上传资料目录（client-ops-app:/app/data/uploads）
#                                   docker cp 到临时目录后用 Windows 内置 tar.exe
#                                   （Win10 1803+ 自带）打包，包内顶层为 uploads/
#                                   目录（与 sh 版同格式）。
#
# 密码与库名：root 密码与库名都在 mysql 容器内读环境变量（compose 已注入
# MYSQL_ROOT_PASSWORD / MYSQL_DATABASE，deploy/.env 覆盖值同样生效），本脚本
# 不在宿主机保存、拼接或回显密码，mysqldump 的报错文案也不含密码。容器内命令
# 的密码以 -p"${...}" 引号形态展开：自定义密码含 shell 元字符时不拆词。引号
# 经 pwsh 原生参数传递——7.3+ 完整透传，5.1/7.2- 可能被剥离而退化为无引号
# 形态；无论哪种形态，mysqldump 失败都由管道前缀 set -o pipefail 兜底中止。
# 提示：deploy/.env 自定义密码时，须与部署配置文件 DSN 的密码保持一致
# （docker-compose.yml 头部注释有同步说明）；建议沿用十六进制等不含特殊
# 字符的值（与部署配置文件 DSN 的既有限制一致）。
#
# 失败语义：mysqldump 失败（set -o pipefail 下管道退出码非 0，mysqldump 的
# 失败不会被末位的 gzip 成功掩盖；或容器内产物缺失/为空）立即中止，清理容器内
# 临时文件、不继续打包 uploads；app 容器不可达同样中止（已生成的 mysql 备份
# 保留）；/app/data/uploads 尚不存在（部署后还没有任何上传）时跳过 uploads
# 打包并提示。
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

[CmdletBinding()]
param(
  # 保留策略：mysql-*/uploads-* 两类别各保留最近 N 份。
  # 声明为字符串、脚本内显式校验（见 param 块之后）：[int] 约束或
  # [ValidateRange] 触发的参数绑定异常由 pwsh 运行时以退出码 1 结束，
  # 无法与 sh 版参数校验的退出码 2 对齐。
  [string]$Keep = '14',
  # 只打印将执行的命令序列与产物路径，不执行任何 docker 命令。
  [switch]$DryRun
)

# 参数校验（与 sh 版对齐：非法值打印中文提示并以退出码 2 结束）。
# TryParse + NumberStyles.None 只接受纯数字（负号/空白/十六进制一律拒绝），
# 溢出返回 false 而非抛异常；范围下界 1 与 sh 版 [ "$KEEP" -ge 1 ] 一致。
$KeepValue = 0
if (-not [int]::TryParse($Keep, [System.Globalization.NumberStyles]::None, $null, [ref]$KeepValue) -or $KeepValue -lt 1) {
  Write-Host "错误：-Keep 必须是 >= 1 的整数：$Keep（sh 版同场景退出码 2）" -ForegroundColor Red
  exit 2
}
$Keep = $KeepValue

# 在 deploy/ 目录下执行（backups/ 与 .env 均相对本脚本目录解析）。
Set-Location -LiteralPath $PSScriptRoot

$ErrorActionPreference = 'Stop'

# ---------- 常量（容器名与 docker-compose.yml 的 container_name 一致） ----------
$MYSQL_CONTAINER = 'client-ops-mysql'
$APP_CONTAINER   = 'client-ops-app'
$UPLOADS_PATH    = '/app/data/uploads'
# mysql 容器内的临时产物路径（取回后即删）。
$DUMP_TMP        = '/tmp/client-ops-backup-mysql.sql.gz'

# 容器内执行的 dump 命令（单引号字面量，$ 变量留给容器内 sh 展开）：
# 前缀 set -o pipefail——mysqldump 失败（如密码失配）时管道退出码不被末位
# gzip 的成功掩盖（官方 mysql 镜像 /bin/sh 为 bash，sh 模式支持该选项）；
# 密码 -p"${...}" 加引号防容器内拆词；库名沿用无引号形态（合法库名不含
# 元字符）；管道在容器内直接落成 .sql.gz，避开 pwsh 二进制管道。
$DumpSh = 'set -o pipefail; mysqldump -uroot -p"$MYSQL_ROOT_PASSWORD" --single-transaction --triggers --routines $MYSQL_DATABASE | gzip > ' + $DUMP_TMP

$Ts        = Get-Date -Format 'yyyyMMdd-HHmmss'
$BackupDir = Join-Path $PSScriptRoot 'backups'
$SqlGz     = "mysql-$Ts.sql.gz"
$TarGz     = "uploads-$Ts.tar.gz"
$SqlPath   = Join-Path $BackupDir $SqlGz
$TarPath   = Join-Path $BackupDir $TarGz

# mysqldump 失败即中止：清理容器内临时文件、删除半截产物、不继续 uploads 打包，退出码 1。
function Fail-Dump([string]$Message) {
  # try/catch 而非 2>$null：PS 5.1 在 EAP=Stop 下重定向原生命令 stderr
  # 可能升级为终止错误；容器已停（dump 失败的常见原因）时清理失败无所谓。
  try { docker exec $MYSQL_CONTAINER rm -f $DUMP_TMP | Out-Null } catch { }
  if (Test-Path -LiteralPath $SqlPath) { Remove-Item -LiteralPath $SqlPath -Force }
  Write-Host "错误：$Message（容器 $MYSQL_CONTAINER），已中止，不继续打包 uploads（临时文件与半截产物已清理）" -ForegroundColor Red
  exit 1
}

# ---------- dry-run：只打印命令序列与产物路径 ----------
if ($DryRun) {
  Write-Host "== dry-run：以下为将执行的命令序列，未执行任何命令 =="
  Write-Host "工作目录：deploy/（脚本已自动切换到自身所在目录）"
  Write-Host "[1] New-Item -ItemType Directory -Force $BackupDir"
  Write-Host "[2] docker exec $MYSQL_CONTAINER sh -c '$DumpSh'"
  Write-Host "    docker exec $MYSQL_CONTAINER sh -c 'test -s $DUMP_TMP'   # 产物存在且非空校验"
  Write-Host "    docker cp ${MYSQL_CONTAINER}:$DUMP_TMP $SqlPath"
  Write-Host "    docker exec $MYSQL_CONTAINER rm -f $DUMP_TMP   # 容器内临时文件清理"
  Write-Host "[3] docker exec $APP_CONTAINER test -d $UPLOADS_PATH   # 上传目录存在性探测"
  Write-Host "[4] docker cp ${APP_CONTAINER}:$UPLOADS_PATH `$tmp\uploads"
  Write-Host "[5] tar.exe -czf $TarPath -C `$tmp uploads"
  Write-Host "[6] Remove-Item `$tmp -Recurse -Force   # 临时目录清理"
  Write-Host "[7] 保留策略：mysql-*.sql.gz 与 uploads-*.tar.gz 各保留最近 $Keep 份，超出删最旧"
  Write-Host "[8] 打印产物清单与字节数：$SqlPath / $TarPath"
  Write-Host "== dry-run 结束 =="
  exit 0
}

$EnvNote = '使用 compose 默认密码/库名'
if (Test-Path -LiteralPath (Join-Path $PSScriptRoot '.env')) {
  $EnvNote = '检测到 deploy/.env：密码/库名以容器内已注入的环境变量为准（含 .env 覆盖值）'
}
Write-Host "一键备份开始（$Ts）$EnvNote"

# ① 输出目录（不存在则创建）
New-Item -ItemType Directory -Force -Path $BackupDir | Out-Null

# ② MySQL 逻辑备份（mysqldump+gzip 都在 mysql 容器内完成，docker cp 取回）
Write-Host "MySQL 逻辑备份 → $SqlPath"
docker exec $MYSQL_CONTAINER sh -c $DumpSh
if ($LASTEXITCODE -ne 0) { Fail-Dump "mysqldump 管道退出码 $LASTEXITCODE（set -o pipefail）" }
# 产物存在且非空校验（pipefail 之外的第二道网：gzip 成功而 dump 空转的场景）。
docker exec $MYSQL_CONTAINER sh -c "test -s $DUMP_TMP"
if ($LASTEXITCODE -ne 0) { Fail-Dump '容器内备份产物缺失或为空（test -s 失败）' }
docker cp "${MYSQL_CONTAINER}:$DUMP_TMP" $SqlPath
if ($LASTEXITCODE -ne 0) { Fail-Dump "docker cp 取回失败（退出码 $LASTEXITCODE）" }
docker exec $MYSQL_CONTAINER rm -f $DUMP_TMP

# ③ 上传目录打包（docker cp 到临时目录 → tar.exe；⑥ 临时目录清理由 finally 兜底）
Write-Host "上传目录打包 → $TarPath"
docker exec $APP_CONTAINER test -d $UPLOADS_PATH
if ($LASTEXITCODE -eq 0) {
  $tmp = Join-Path ([System.IO.Path]::GetTempPath()) "client-ops-backup-$Ts"
  New-Item -ItemType Directory -Force -Path $tmp | Out-Null
  try {
    docker cp "${APP_CONTAINER}:$UPLOADS_PATH" (Join-Path $tmp 'uploads')
    if ($LASTEXITCODE -ne 0) {
      Write-Host "错误：docker cp 取回上传目录失败（退出码 $LASTEXITCODE），已中止" -ForegroundColor Red
      exit 1
    }
    tar.exe -czf $TarPath -C $tmp uploads
    if ($LASTEXITCODE -ne 0) {
      Write-Host "错误：tar.exe 打包失败（退出码 $LASTEXITCODE），已中止" -ForegroundColor Red
      exit 1
    }
  } finally {
    Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
  }
} else {
  # 区分「目录不存在」与「容器不可达」：后者属于异常，中止（mysql 备份已生成，保留）。
  docker exec $APP_CONTAINER true | Out-Null
  if ($LASTEXITCODE -ne 0) {
    Write-Host "错误：容器 $APP_CONTAINER 不可达，uploads 未打包（MySQL 备份已保留：$SqlPath）" -ForegroundColor Red
    exit 1
  }
  Write-Host "提示：$UPLOADS_PATH 尚不存在（部署后还没有任何上传），本次跳过 uploads 打包"
}

# ⑤ 保留策略：两类别各自保留最近 $Keep 份，超出删最旧
Write-Host "保留策略：mysql-*/uploads-* 各保留最近 $Keep 份"
foreach ($pattern in @('mysql-*.sql.gz', 'uploads-*.tar.gz')) {
  $all = @(Get-ChildItem -LiteralPath $BackupDir -Filter $pattern -File | Sort-Object Name)
  if ($all.Count -gt $Keep) {
    $all | Select-Object -First ($all.Count - $Keep) | ForEach-Object {
      Remove-Item -LiteralPath $_.FullName -Force
      Write-Host "  删除最旧：$($_.Name)"
    }
  }
}

# ⑥ 产物清单与字节数
Write-Host '备份完成，产物：'
foreach ($name in @($SqlGz, $TarGz)) {
  $p = Join-Path $BackupDir $name
  if (Test-Path -LiteralPath $p) {
    Write-Host ('  {0}  {1} 字节' -f $p, (Get-Item -LiteralPath $p).Length)
  }
}
