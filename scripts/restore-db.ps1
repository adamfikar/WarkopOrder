# Uji Restore PostgreSQL WarkopOrder (AC-19)
# Penggunaan: .\scripts\restore-db.ps1 -BackupFile ".\backups\warkoporder_xxx.sql" -TargetDatabaseUrl "postgres://postgres:123@localhost:5432/warkoporder_restore_test?sslmode=disable"

param(
    [Parameter(Mandatory = $true)][string]$BackupFile,
    [Parameter(Mandatory = $true)][string]$TargetDatabaseUrl
)

if (-not (Test-Path $BackupFile)) {
    Write-Error "File backup tidak ditemukan: $BackupFile"
    exit 1
}

$psql = Get-Command psql -ErrorAction SilentlyContinue
if (-not $psql) {
    $candidate = "C:\Program Files\PostgreSQL\19\bin\psql.exe"
    if (Test-Path $candidate) { $psql = $candidate }
    else {
        Write-Error "psql tidak ditemukan di PATH maupun PostgreSQL 19."
        exit 1
    }
}

Write-Host "Menjalankan restore dari $BackupFile ..." -ForegroundColor Yellow
& $psql -v ON_ERROR_STOP=1 -f $BackupFile $TargetDatabaseUrl
if ($LASTEXITCODE -ne 0) {
    Write-Error "Restore gagal (exit code $LASTEXITCODE)."
    exit $LASTEXITCODE
}

Write-Host "Restore selesai tanpa error!" -ForegroundColor Green
