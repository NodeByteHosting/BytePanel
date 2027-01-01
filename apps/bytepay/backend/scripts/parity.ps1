param(
    [string]$Billing = (Resolve-Path "$PSScriptRoot\..\..\..\nodebyte-billing").Path,
    [switch]$KeepRunning,
    [switch]$EventsInGo,
    [string]$Dump = ''
)

$ErrorActionPreference = 'Continue'
$root = Resolve-Path "$PSScriptRoot\.."
$work = Join-Path $env:TEMP 'nodebyte-parity'
New-Item -ItemType Directory -Force $work | Out-Null

$env:APP_KEY = (Get-Content "$root\internal\laravel\testdata\laravel.json" -Raw | ConvertFrom-Json).app_key
$env:APP_URL = 'https://core.nodebyte.test'
$env:APP_ENV = 'local'
$env:APP_DEBUG = 'false'
$env:PANEL_API_KEY = 'parity-panel-key'
$env:PANEL_URL = 'https://billing.nodebyte.test'
$env:STRIPE_API_BASE = 'http://127.0.0.1:8097'
$env:PAYPAL_API_BASE = 'http://127.0.0.1:8098'
$env:BRIDGE_KEY = 'parity-bridge-key'
$env:SETTINGS_TTL = '0'
$env:DB_HOST = '127.0.0.1'
$env:DB_PORT = '33061'
$env:DB_DATABASE = 'paymenter_test'
$env:DB_USERNAME = 'root'
$env:DB_PASSWORD = 'testpass'
$env:CACHE_STORE = 'redis'
$env:REDIS_CLIENT = 'predis'
$env:REDIS_HOST = '127.0.0.1'
$env:REDIS_PORT = '63792'
$env:REDIS_PASSWORD = ''
$env:REDIS_PREFIX = 'parity_database_'
$env:CACHE_PREFIX = 'parity_cache_'
$env:REDIS_DB = '0'
$env:REDIS_CACHE_DB = '1'
$env:QUEUE_CONNECTION = 'sync'
$env:MAIL_MAILER = 'array'
$env:SESSION_LOTTERY = '0'

if (-not (docker ps --filter name=bp-test-db --format '{{.Names}}')) {
    docker run -d --rm --name bp-test-db -e MARIADB_ROOT_PASSWORD=testpass -e MARIADB_DATABASE=paymenter_test -p 127.0.0.1:33061:3306 --tmpfs /var/lib/mysql mariadb:10.11 | Out-Null
    for ($i = 0; $i -lt 60; $i++) {
        cmd /c "docker exec bp-test-db mariadb -uroot -ptestpass -e ""select 1"" >NUL 2>&1"
        if ($LASTEXITCODE -eq 0) { break }
        Start-Sleep -Seconds 1
    }
}

if (-not (docker ps --filter name=bp-test-redis --format '{{.Names}}')) {
    docker run -d --rm --name bp-test-redis -p 127.0.0.1:63792:6379 redis:7-alpine | Out-Null
    for ($i = 0; $i -lt 30; $i++) {
        cmd /c "docker exec bp-test-redis redis-cli ping >NUL 2>&1"
        if ($LASTEXITCODE -eq 0) { break }
        Start-Sleep -Seconds 1
    }
}
cmd /c "docker exec bp-test-redis redis-cli flushall >NUL 2>&1"

Push-Location $Billing
try {
    php artisan migrate:fresh --force *> $null
    if ($LASTEXITCODE -ne 0) { throw 'migrate:fresh failed' }
    foreach ($seed in 'catalog.php', 'seed.php', 'billing.php', 'store.php', 'account.php', 'content.php', 'cart.php', 'upgrade.php', 'admin.php', 'api.php') {
        $path = (Join-Path $root "testdata\parity\$seed") -replace '\\', '/'
        $output = php artisan tinker --execute="require '$path';" | Out-String
        Write-Host $output.Trim()
        if ($output -notmatch '(?m)^seeded') { throw "seed $seed failed" }
    }
} finally {
    Pop-Location
}

cmd /c "docker exec bp-test-db sh -c ""mariadb -uroot -ptestpass -e 'DROP DATABASE IF EXISTS paymenter_go; CREATE DATABASE paymenter_go' && mariadb-dump -uroot -ptestpass paymenter_test | mariadb -uroot -ptestpass paymenter_go"""
if ($LASTEXITCODE -ne 0) { throw 'cloning the test database failed' }

Push-Location $root
go build -o "$work\billing.exe" ./cmd/billing
go build -o "$work\parity.exe" ./cmd/parity
Pop-Location

$laravel = Start-Process php -ArgumentList 'artisan', 'serve', '--host=127.0.0.1', '--port=18001' -WorkingDirectory $Billing -PassThru -WindowStyle Hidden -RedirectStandardOutput "$work\laravel.out" -RedirectStandardError "$work\laravel.err"
$env:DB_DATABASE = 'paymenter_go'
$env:REDIS_DB = '2'
$env:REDIS_CACHE_DB = '3'
$env:GO_MAILER_URL = 'http://127.0.0.1:18080'
$upstream = Start-Process php -ArgumentList 'artisan', 'serve', '--host=127.0.0.1', '--port=18002' -WorkingDirectory $Billing -PassThru -WindowStyle Hidden -RedirectStandardOutput "$work\upstream.out" -RedirectStandardError "$work\upstream.err"
Remove-Item Env:GO_MAILER_URL
$env:LARAVEL_UPSTREAM = 'http://127.0.0.1:18002'
$env:ROUTE_MODES = '*:go'
$env:JOBS_SYNC = 'true'
$env:ADDR = '127.0.0.1:18080'
if ($EventsInGo) { $env:EVENTS_IN_GO = 'true' } else { Remove-Item Env:EVENTS_IN_GO -ErrorAction SilentlyContinue }
$env:PASSPORT_KEY_PATH = Join-Path $Billing 'storage'
$env:STORAGE_PATH = Join-Path $work 'storage\app\public'
New-Item -ItemType Directory -Force $env:STORAGE_PATH | Out-Null
$go = Start-Process "$work\billing.exe" -ArgumentList '-env', 'none' -PassThru -WindowStyle Hidden -RedirectStandardOutput "$work\go.out" -RedirectStandardError "$work\go.err"

try {
    foreach ($port in 18001, 18002, 18080) {
        for ($i = 0; $i -lt 30; $i++) {
            try { Invoke-WebRequest "http://127.0.0.1:$port/" -UseBasicParsing -TimeoutSec 2 | Out-Null; break } catch {
                if ($_.Exception.Response) { break }
                Start-Sleep -Milliseconds 500
            }
        }
    }
    $extra = @()
    if ($Dump) { $extra = @('-dump', $Dump) }
    $extra += @('-writes', "$root\testdata\parity\writes.txt", '-dsn-laravel', 'root:testpass@tcp(127.0.0.1:33061)/paymenter_test', '-dsn-go', 'root:testpass@tcp(127.0.0.1:33061)/paymenter_go')
    $extra += @('-redis', '127.0.0.1:63792')
    $extra += @('-cron-laravel', $Billing, '-cron-go', "$work\billing.exe", '-cron-laravel-env', 'DB_DATABASE=paymenter_test,REDIS_DB=0,REDIS_CACHE_DB=1')
    & "$work\parity.exe" -laravel http://127.0.0.1:18001 -go http://127.0.0.1:18080 -key $env:PANEL_API_KEY -checks "$root\testdata\parity\checks.txt" @extra
    $code = $LASTEXITCODE
} finally {
    if (-not $KeepRunning) {
        if ($go) { Stop-Process -Id $go.Id -Force -ErrorAction SilentlyContinue }
        Get-CimInstance Win32_Process -Filter "Name='php.exe'" | Where-Object { $_.CommandLine -match 'artisan serve|server.php' } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
    }
}

if ($code -ne 0) {
    Write-Host "Go log: $work\go.out"
}
exit $code

