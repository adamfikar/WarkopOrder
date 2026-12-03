# Backup PostgreSQL WarkopOrder (AC-19)
# Penggunaan: .\scripts\backup-db.ps1 -DatabaseUrl "postgres://postgres:123@localhost:5432/warkoporder?sslmode=disable"

param(
    [string]$DatabaseUrl = $env:DATABASE_URL,
    [string]$OutputDir = ".\backups"
)

if (-not $DatabaseUrl) {
    Write-Error "DATABASE_URL belum disetel. Kirim via parameter -DatabaseUrl atau environment variable."
    exit 1
}

$pgDump = Get-Command pg_dump -ErrorAction SilentlyContinue
if (-not $pgDump) {
    $candidate = "C:\Program Files\PostgreSQL\19\bin\pg_dump.exe"
    if (Test-Path $candidate) { $pgDump = $candidate }
    else {
        Write-Error "pg_dump tidak ditemukan di PATH maupun PostgreSQL 19."
        exit 1
    }
}

New-Item -ItemType Directory -Force -Path $OutputDir | Out-Null
$timestamp = Get-Date -Format "yyyyMMdd_HHmmss"
$outFile = Join-Path $OutputDir "warkoporder_$timestamp.sql"

Write-Host "Membuat backup ke $outFile ..." -ForegroundColor Cyan
& $pgDump --no-owner --no-privileges -f $outFile $DatabaseUrl
if ($LASTEXITCODE -ne 0) {
    Write-Error "Backup gagal (exit code $LASTEXITCODE)."
    exit $LASTEXITCODE
}

Write-Host "Backup berhasil: $outFile" -ForegroundColor Green
