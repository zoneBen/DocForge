param(
    [Parameter(Mandatory = $true)][string]$AppDir,
    [string]$Version = '0.0.0'
)

$ErrorActionPreference = 'Stop'
$AppDir = (Resolve-Path $AppDir).Path
$BinDir = Join-Path $AppDir 'bin'
$EtcDir = Join-Path $AppDir 'etc'
$DataDir = Join-Path $AppDir 'data'
$LogDir = Join-Path $AppDir 'logs'
$MysqlDir = Join-Path $AppDir 'mysql'
$MysqlData = Join-Path $DataDir 'mysql'
$MysqlIni = Join-Path $EtcDir 'my.ini'
$ConfigPath = Join-Path $EtcDir 'config.yaml'
$Nssm = Join-Path $AppDir 'tools\nssm.exe'
$Mysqld = Join-Path $MysqlDir 'bin\mysqld.exe'
$Mysql = Join-Path $MysqlDir 'bin\mysql.exe'
$MysqlAdmin = Join-Path $MysqlDir 'bin\mysqladmin.exe'
$ServerExe = Join-Path $BinDir 'docforge-server.exe'
$InstallLog = Join-Path $LogDir 'install.log'
$Utf8NoBom = New-Object System.Text.UTF8Encoding($false)
# 与 StockForge 错开端口，便于同机共存
$MysqlPort = 3310
$ApiPort = 8090
$ServicePrefix = 'DocForge'
$MysqlService = 'DocForgeMySQL'
$ServerService = 'DocForgeServer'

function Write-Step([string]$Message) {
    Write-Host "[docforge] $Message"
    try {
        Add-Content -Path $InstallLog -Value ("[{0}] {1}" -f (Get-Date -Format s), $Message) -ErrorAction SilentlyContinue
    } catch { }
}

trap {
    try {
        Add-Content -Path $InstallLog -Value ("[{0}] ERROR: {1}" -f (Get-Date -Format s), $_.Exception.Message) -ErrorAction SilentlyContinue
    } catch { }
    throw
}

function Invoke-Native {
    param(
        [Parameter(Mandatory = $true)][string]$FilePath,
        [string[]]$Arguments = @(),
        [switch]$AllowFailure
    )
    $previous = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        & $FilePath @Arguments 2>&1 | ForEach-Object { Write-Verbose ([string]$_) }
        $code = $LASTEXITCODE
    } finally {
        $ErrorActionPreference = $previous
    }
    if (-not $AllowFailure -and $code -ne 0) {
        throw "$FilePath failed with exit code $code"
    }
    return $code
}

function Test-PortInUse([int]$Port) {
    try {
        return [System.Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners() |
            Where-Object { $_.Port -eq $Port } | Select-Object -First 1
    } catch {
        return $null
    }
}

function New-Secret([int]$Length) {
    $chars = 'abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789'
    $bytes = New-Object byte[] $Length
    [System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
    -join ($bytes | ForEach-Object { $chars[$_ % $chars.Length] })
}

function Remove-ServiceIfExists([string]$Name) {
    $service = Get-Service -Name $Name -ErrorAction SilentlyContinue
    if ($null -ne $service) {
        Write-Step "停止并移除旧服务 $Name"
        Invoke-Native -FilePath $Nssm -Arguments @('stop', $Name) -AllowFailure | Out-Null
        Start-Sleep -Seconds 2
        Invoke-Native -FilePath $Nssm -Arguments @('remove', $Name, 'confirm') -AllowFailure | Out-Null
        Start-Sleep -Seconds 1
    }
}

function Install-NssmService {
    param(
        [string]$Name,
        [string]$Executable,
        [string[]]$Arguments,
        [string]$WorkingDirectory
    )
    Remove-ServiceIfExists $Name
    Invoke-Native -FilePath $Nssm -Arguments (@('install', $Name, $Executable) + $Arguments) | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'AppDirectory', $WorkingDirectory) | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'Start', 'SERVICE_AUTO_START') | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'AppExit', 'Default', 'Restart') | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'AppRestartDelay', '3000') | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'AppStdout', (Join-Path $LogDir "$Name.out.log")) | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'AppStderr', (Join-Path $LogDir "$Name.err.log")) | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'AppRotateFiles', '1') | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'AppRotateOnline', '1') | Out-Null
}

New-Item -ItemType Directory -Force -Path $EtcDir, $DataDir, $LogDir, $MysqlData, `
    (Join-Path $DataDir 'files'), (Join-Path $DataDir 'pdf-cache'), `
    (Join-Path $DataDir 'archive'), (Join-Path $DataDir 'backups') | Out-Null
Write-Step 'Starting DocForge Windows service installation'

if (-not (Test-Path $Nssm)) { throw "缺少 $Nssm" }
if (-not (Test-Path $Mysqld)) { throw "缺少内嵌 MySQL: $Mysqld" }
if (-not (Test-Path $ServerExe)) { throw "缺少 $ServerExe" }

$upgrade = Test-Path $ConfigPath

# ---------------------------------------------------------------------------
# MySQL configuration
# ---------------------------------------------------------------------------
$mysqlBase = $MysqlDir.Replace('\', '/')
$mysqlDataPath = $MysqlData.Replace('\', '/')
$mysqlIniText = @"
[mysqld]
basedir=$mysqlBase
datadir=$mysqlDataPath
port=$MysqlPort
bind-address=127.0.0.1
character-set-server=utf8mb4
collation-server=utf8mb4_0900_ai_ci
default-time-zone=+00:00
max_connections=200
log-error=$($LogDir.Replace('\', '/'))/mysql-error.log
"@
[System.IO.File]::WriteAllText($MysqlIni, $mysqlIniText, $Utf8NoBom)

$dataInitialized = Test-Path (Join-Path $MysqlData 'mysql')
if (-not $dataInitialized) {
    Write-Step '初始化内嵌 MySQL 数据目录（首次安装）'
    $initCode = Invoke-Native -FilePath $Mysqld -Arguments @("--defaults-file=$MysqlIni", '--initialize-insecure', '--console') -AllowFailure
    if ($initCode -ne 0) { throw "MySQL 初始化失败（exit $initCode）" }
}

Write-Step '安装 MySQL 服务 DocForgeMySQL'
Remove-ServiceIfExists $MysqlService
$mysqlConflict = Test-PortInUse $MysqlPort
if ($null -ne $mysqlConflict) {
    throw "端口 $MysqlPort 已被占用（$($mysqlConflict.Address):$MysqlPort）。请先停止其他 MySQL 实例或 DocForge 旧服务，再重新运行安装。"
}
Install-NssmService -Name $MysqlService -Executable $Mysqld `
    -Arguments @('--defaults-file=../etc/my.ini') -WorkingDirectory $MysqlDir
Invoke-Native -FilePath $Nssm -Arguments @('start', $MysqlService) -AllowFailure | Out-Null

$mysqlReady = $false
for ($i = 0; $i -lt 60; $i++) {
    $pingCode = Invoke-Native -FilePath $MysqlAdmin -Arguments @('-h', '127.0.0.1', '-P', "$MysqlPort", '-u', 'root', 'ping') -AllowFailure
    if ($pingCode -eq 0) { $mysqlReady = $true; break }
    Start-Sleep -Seconds 2
}
if (-not $mysqlReady) { throw 'MySQL 未能在 120 秒内启动，请查看 logs/mysql-error.log' }

if ($upgrade) {
    Write-Step '检测到现有配置，保留数据库账号与 JWT 密钥'
    $dbPassword = $null
    $jwtSecret = $null
    $configText = Get-Content -Path $ConfigPath -Raw
    if ($configText -match 'docforge:([^@]+)@tcp') { $dbPassword = $Matches[1] }
    if ($configText -match 'jwt_secret:\s*"([^"]+)"') { $jwtSecret = $Matches[1] }
} else {
    $dbPassword = New-Secret 28
    $jwtSecret = New-Secret 64
    Write-Step '创建业务数据库与账号'
    $sql = @"
CREATE DATABASE IF NOT EXISTS docforge CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
CREATE USER IF NOT EXISTS 'docforge'@'127.0.0.1' IDENTIFIED BY '$dbPassword';
CREATE USER IF NOT EXISTS 'docforge'@'localhost' IDENTIFIED BY '$dbPassword';
ALTER USER 'docforge'@'127.0.0.1' IDENTIFIED BY '$dbPassword';
ALTER USER 'docforge'@'localhost' IDENTIFIED BY '$dbPassword';
GRANT ALL PRIVILEGES ON docforge.* TO 'docforge'@'127.0.0.1';
GRANT ALL PRIVILEGES ON docforge.* TO 'docforge'@'localhost';
FLUSH PRIVILEGES;
"@
    $sqlCode = Invoke-Native -FilePath $Mysql -Arguments @('-h', '127.0.0.1', '-P', "$MysqlPort", '-u', 'root', '--default-character-set=utf8mb4', '-e', $sql) -AllowFailure
    if ($sqlCode -ne 0) { throw "创建数据库失败（exit $sqlCode）" }
}

if (-not $upgrade -or -not $jwtSecret -or -not $dbPassword -or -not $dataInitialized) {
    if (-not $jwtSecret) { $jwtSecret = New-Secret 64 }
    if (-not $dbPassword) { $dbPassword = New-Secret 28 }
    $dataRoot = $DataDir.Replace('\', '/')
    $mysqlBin = (Join-Path $MysqlDir 'bin').Replace('\', '/')
    $configText = @"
# DocForge 单据坊 Windows 单机配置（安装程序生成）
# 敏感信息请限制为 SYSTEM/Administrators 可读。
server:
  bind: 0.0.0.0:$ApiPort
  public_url: ""
  allowed_origins:
    - http://localhost:1420
    - http://127.0.0.1:1420
    - http://tauri.localhost
    - tauri://localhost
  read_timeout_seconds: 30
  write_timeout_seconds: 60
  idle_timeout_seconds: 120
  shutdown_timeout_seconds: 15
database:
  dsn: "docforge:$dbPassword@tcp(127.0.0.1:$MysqlPort)/docforge?parseTime=true&loc=UTC&charset=utf8mb4"
  max_open: 20
  max_idle: 5
  conn_max_lifetime: 30m
auth:
  jwt_secret: "$jwtSecret"
  issuer: docforge
  access_ttl_minutes: 15
  refresh_ttl_days: 7
log:
  level: info
  format: json
storage:
  dir: $dataRoot/files
  max_upload_mb: 6
print:
  enabled: true
  browser_path: ""
  browser_url: ""
  cache_dir: $dataRoot/pdf-cache
  archive_dir: $dataRoot/archive
  timeout_seconds: 15
  concurrency: 2
  max_cache_mb: 1024
  no_sandbox: false
backup:
  enabled: true
  dir: $dataRoot/backups
  interval_hours: 24
  retention_days: 30
  mysqldump_path: "$mysqlBin/mysqldump.exe"
  mysql_path: "$mysqlBin/mysql.exe"
app:
  server_version: "$Version"
"@
    [System.IO.File]::WriteAllText($ConfigPath, $configText, $Utf8NoBom)
}

# 配置仅 SYSTEM/Administrators 可读
Invoke-Native -FilePath 'icacls.exe' -Arguments @($ConfigPath, '/inheritance:r', '/grant:r', '*S-1-5-18:(R)', '*S-1-5-32-544:(R)') | Out-Null

Write-Step '安装 DocForge 服务'
Remove-ServiceIfExists $ServerService
$apiConflict = Test-PortInUse $ApiPort
if ($null -ne $apiConflict) {
    throw "端口 $ApiPort 已被占用（$($apiConflict.Address):$ApiPort）。请先停止占用进程，再重新运行安装。"
}
Install-NssmService -Name $ServerService -Executable $ServerExe `
    -Arguments @('--config', 'etc/config.yaml') -WorkingDirectory $AppDir
Invoke-Native -FilePath $Nssm -Arguments @('set', $ServerService, 'DependOnService', $MysqlService) | Out-Null
Invoke-Native -FilePath $Nssm -Arguments @('start', $ServerService) -AllowFailure | Out-Null

$healthy = $false
for ($i = 0; $i -lt 45; $i++) {
    try {
        $response = Invoke-WebRequest -UseBasicParsing -Uri "http://127.0.0.1:$ApiPort/healthz" -TimeoutSec 2
        if ($response.StatusCode -eq 200) { $healthy = $true; break }
    } catch { }
    Start-Sleep -Seconds 2
}
if (-not $healthy) {
    Write-Warning '服务已安装但健康检查未通过，请查看 logs/DocForgeServer.err.log'
}

Write-Step '配置 Windows 防火墙（仅域/专用网络）'
$ruleName = "DocForge API (TCP $ApiPort)"
Invoke-Native -FilePath 'netsh.exe' -Arguments @('advfirewall', 'firewall', 'delete', 'rule', "name=$ruleName") -AllowFailure | Out-Null
Invoke-Native -FilePath 'netsh.exe' -Arguments @('advfirewall', 'firewall', 'add', 'rule', "name=$ruleName", 'dir=in', 'action=allow', 'protocol=TCP', "localport=$ApiPort", 'profile=domain,private') -AllowFailure | Out-Null

Write-Step "安装完成：MySQL=$MysqlService，API=$ServerService（开机自启），端口 $ApiPort"
Write-Step "配置：$ConfigPath"
Write-Step "数据：$DataDir；日志：$LogDir"
Write-Step '默认管理员：admin / Admin@12345（首次登录后必须修改密码）'
