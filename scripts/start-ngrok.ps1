# Jalankan ngrok tunnel ke WarkopOrder Go API (port 8080) untuk callback Duitku Sandbox.
# Penggunaan:
#   .\scripts\start-ngrok.ps1
# Setelah ngrok berjalan, salin URL HTTPS-nya ke backend\.env -> PUBLIC_BASE_URL

param(
    [int]$Port = 8080
)

$ngrok = Get-Command ngrok -ErrorAction SilentlyContinue
if (-not $ngrok) {
    Write-Host "ngrok belum terpasang di PATH." -ForegroundColor Yellow
    Write-Host "Instal cepat di Windows dengan salah satu perintah berikut:"
    Write-Host "  winget install ngrok.ngrok" -ForegroundColor Cyan
    Write-Host "  choco install ngrok" -ForegroundColor Cyan
    Write-Host "Lalu daftar akun gratis di https://dashboard.ngrok.com dan jalankan:"
    Write-Host "  ngrok config add-authtoken <TOKEN_KAMU>" -ForegroundColor Cyan
    exit 1
}

Write-Host "Membuka tunnel ngrok ke http://localhost:$Port ..." -ForegroundColor Green
Write-Host "Setelah URL HTTPS muncul (mis. https://xxxx.ngrok-free.app):" -ForegroundColor Yellow
Write-Host "  1. Isi PUBLIC_BASE_URL=https://xxxx.ngrok-free.app di backend\.env"
Write-Host "  2. Daftarkan Callback URL di Duitku Sandbox:"
Write-Host "     https://xxxx.ngrok-free.app/api/v1/webhooks/duitku" -ForegroundColor Cyan
Write-Host "  3. Restart backend Go API (go run ./cmd/api)"
Write-Host ""

& $ngrok.Source http $Port
