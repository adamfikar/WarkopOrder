# Panduan Deploy ke Internet & Keamanan Production — WarkopOrder

Panduan langkah demi langkah (*step-by-step*) untuk pemula yang baru pertama kali men-deploy aplikasi web (**Go + PostgreSQL + React PWA**) ke internet secara aman dari bot, hacker, dan DDoS.

---

## 1. Gambaran Arsitektur Production

```mermaid
flowchart LR
    U["HP Pelanggan / Kasir / Dapur"] -->|HTTPS| CF["Cloudflare (Gratis)\nWAF + Anti-Bot + DDoS"]
    CF -->|HTTPS Terenkripsi| VPS["VPS Ubuntu + Firewall UFW\n(Hanya port 80, 443, SSH)"]
    VPS --> WEB["Container: web (Nginx)\nReact PWA + Reverse Proxy"]
    WEB -->|/api & SSE| API["Container: api (Go)\nREST API + Expiry Worker"]
    API -->|Internal Network Only| DB["Container: postgres\n(Port 5432 TIDAK publik)"]
    DK["Server Duitku Production"] -->|Callback HTTPS| CF
```

Kenapa arsitektur ini aman dan hemat biaya?
- **IP VPS tersembunyi** di balik Cloudflare sehingga tidak mudah diserang DDoS langsung.
- **Database PostgreSQL tertutup total** dari internet (hanya bisa diakses oleh container `api` di dalam Docker).
- **Semua layanan berjalan di 1 VPS kecil** (~Rp 80rb–120rb/bulan) dengan Docker Compose.

---

## 2. Persiapan Awal (Yang Perlu Disiapkan)

| Komponen | Rekomendasi | Perkiraan Biaya |
| :--- | :--- | :--- |
| **Domain** | Beli domain `.com` / `.id` (mis. `order.warkopkamu.com`) di DomaiNesia / Niagahoster / Cloudflare Registrar | ~Rp 150rb–250rb / tahun |
| **VPS Linux** | **Ubuntu 24.04 LTS**, min. **1 vCPU, 2 GB RAM, 25–40 GB SSD**, pilih lokasi **Singapore** atau **Jakarta** (DigitalOcean, Vultr, Biznet Gio, atau IDCloudHost) | ~Rp 80rb–120rb / bulan |
| **Cloudflare** | Akun **Cloudflare Free** (https://dash.cloudflare.com) | **Gratis** |
| **Duitku Production** | Lengkapi formulir aktivasi merchant di dashboard Duitku agar bisa pindah dari Sandbox ke **Production** | Biaya per transaksi QRIS |

---

## 3. Step 1 — Pasang Cloudflare (DNS, HTTPS & Anti-Bot)

1. Daftar & login di **https://dash.cloudflare.com**, lalu klik **Add a site** → masukkan domain kamu → pilih paket **Free**.
2. Cloudflare akan memberikan **2 Nameserver** (contoh: `ada.ns.cloudflare.com` & `bob.ns.cloudflare.com`).
   - Masuk ke tempat kamu membeli domain → ganti **Nameserver** domain menjadi 2 Nameserver dari Cloudflare tersebut. Tunggu 10–60 menit hingga status di Cloudflare menjadi **Active**.
3. Masuk ke menu **DNS → Records** di Cloudflare, tambahkan record:
   - **Type**: `A`
   - **Name**: `@` (atau `order` jika ingin pakai `order.domainkamu.com`)
   - **IPv4 address**: masukkan **IP Publik VPS** kamu
   - **Proxy status**: **Proxied (ikon awan ORANYE menyala)** — wajib oranye agar WAF & Anti-Bot aktif!
4. Masuk ke menu **SSL/TLS → Overview**:
   - Pilih mode **Full (Strict)**.
   - Di **Edge Certificates**, aktifkan **Always Use HTTPS** dan **Automatic HTTPS Rewrites**.
5. Masuk ke menu **Security → Bots**:
   - Aktifkan **Bot Fight Mode** (otomatis memblokir bot spam & scanner berbahaya).
6. *(Opsional tapi sangat disarankan)* Di menu **SSL/TLS → Origin Server**:
   - Klik **Create Certificate** (biarkan default 15 tahun) → simpan **Origin Certificate** (`origin.pem`) dan **Private Key** (`origin.key`) untuk dipasang di VPS agar koneksi Cloudflare ↔ VPS terenkripsi penuh (*Full Strict*).

---

## 4. Step 2 — Setup & Mengamankan VPS Ubuntu

Buka terminal Windows PowerShell, lalu masuk ke VPS kamu:
```powershell
ssh root@IP_VPS_KAMU
```

### 4.1 Update Sistem & Pasang Firewall (UFW)
Jalankan perintah berikut satu per satu di VPS:
```bash
apt update && apt upgrade -y
apt install -y ufw git curl fail2ban

# Tutup semua port masuk secara default, hanya buka SSH, HTTP, HTTPS
ufw default deny incoming
ufw default allow outgoing
ufw allow OpenSSH
ufw allow 80/tcp
ufw allow 443/tcp
ufw enable
ufw status
```
> **Penting**: Jangan pernah menjalankan `ufw allow 5432`! Port PostgreSQL tidak boleh terbuka ke internet.

### 4.2 Aktifkan Fail2ban (Blokir Otomatis Penyerang SSH)
```bash
systemctl enable --now fail2ban
```

### 4.3 Instal Docker & Docker Compose
```bash
curl -fsSL https://get.docker.com | sh
docker --version
docker compose version
```

---

## 5. Step 3 — Deploy WarkopOrder di VPS

### 5.1 Ambil Kode Proyek ke VPS
Pastikan proyek kamu sudah di-push ke repository GitHub **Private** (file `.env` sudah masuk `.gitignore` agar rahasia tidak ikut ter-upload). Lalu di VPS:
```bash
mkdir -p /opt/warkoporder
cd /opt/warkoporder
git clone https://github.com/USERNAME_KAMU/WarkopOrder.git .
```

### 5.2 Buat File `.env` Production di Root `/opt/warkoporder/.env`
```bash
nano /opt/warkoporder/.env
```
Isi dengan data production kamu (ganti semua nilai contoh!):
```env
# Database (buat password acak panjang minimal 20 karakter)
POSTGRES_USER=warkop_prod
POSTGRES_PASSWORD=GANTI_DENGAN_PASSWORD_ACAK_YANG_SANGAT_KUAT_2026
POSTGRES_DB=warkoporder

# Domain Production (WAJIB HTTPS, tanpa garis miring di akhir)
CORS_ALLOWED_ORIGINS=https://order.warkopkamu.com
PUBLIC_BASE_URL=https://order.warkopkamu.com
FRONTEND_BASE_URL=https://order.warkopkamu.com

# Duitku Production (isi dengan kode & API key Production setelah disetujui)
DUITKU_ENV=production
DUITKU_MERCHANT_CODE=Dxxxxx
DUITKU_API_KEY=ISI_API_KEY_PRODUCTION_DUITKU
DUITKU_PAYMENT_METHOD=SP
```
Simpan file: tekan `Ctrl + O` → `Enter` → `Ctrl + X`.
Kunci izin file `.env` agar hanya bisa dibaca root/owner:
```bash
chmod 600 /opt/warkoporder/.env
```

### 5.3 Jalankan Container Production
```bash
cd /opt/warkoporder
docker compose -f docker-compose.prod.yml up -d --build
```
Tunggu hingga build selesai (sekitar 1–3 menit pada build pertama). Cek status container:
```bash
docker compose -f docker-compose.prod.yml ps
```
Pastikan `postgres`, `api`, dan `web` semuanya berstatus **`Up` / `healthy`**.

### 5.4 Jalankan Migrasi Database & Seed Awal
```bash
docker compose -f docker-compose.prod.yml exec api /app/migrate seed
```

### 5.5 Verifikasi Kesehatan Server
```bash
curl http://localhost/healthz
curl http://localhost/readyz
```
Harus mengembalikan `"status":"ok"` dan `"database":"connected"`.

*(Jika memakai mode SSL Cloudflare **Flexible** sementara, `http://` di port 80 VPS sudah langsung bisa diakses via `https://order.warkopkamu.com`. Untuk keamanan penuh **Full Strict**, pasang Caddy di VPS sebagai reverse proxy port `443` ke `web:80` — Caddy otomatis mengurus sertifikat HTTPS Let's Encrypt tanpa ribet.)*

---

## 6. Step 4 — Konfigurasi Duitku Production & Kunci Akun

1. **Daftarkan Callback URL di Duitku Production**:
   - Masuk ke dashboard **Duitku Production** → **Proyek Saya** → isi **URL Callback Proyek**:
     `https://order.warkopkamu.com/api/v1/webhooks/duitku`
   - Pastikan metode pembayaran **QRIS (`SP`)** aktif.
2. **Segera Ganti Semua Password Default**:
   - Buka `https://order.warkopkamu.com/login` → masuk dengan akun awal `dev` / `dev12345`.
   - Di **Dev Console → Akun Staf**, segera **Reset Password** untuk:
     - `dev` (password superadmin yang sangat kuat!)
     - `owner`
     - `kasir`
     - `dapur`
3. **Cetak QR Meja Asli**:
   - Di **Dev Console → Meja & QR**, klik **Rotasi QR** pada tiap meja (T01–T08) agar seluruh token QR development lama mati dan diganti token acak baru yang mengarah ke `https://order.warkopkamu.com/order/...`.
   - Klik **Unduh PNG QR** untuk dicetak dan ditempel di meja warkop.

---

## 7. Step 5 — Backup Otomatis Harian & Cara Update Aplikasi

### 7.1 Backup PostgreSQL Otomatis Setiap Hari (Jam 03:00 WIB)
Buat folder backup dan skrip backup di VPS:
```bash
mkdir -p /opt/warkoporder/backups
cat << 'EOF' > /opt/warkoporder/backup-daily.sh
#!/bin/bash
set -e
source /opt/warkoporder/.env
DATE=$(date +%Y%m%d_%H%M%S)
FILE="/opt/warkoporder/backups/warkoporder_${DATE}.sql.gz"
docker compose -f /opt/warkoporder/docker-compose.prod.yml exec -T postgres \
  pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --no-owner --no-privileges | gzip > "$FILE"
# Hapus backup lokal yang lebih tua dari 14 hari
find /opt/warkoporder/backups -name "*.sql.gz" -mtime +14 -delete
EOF
chmod +x /opt/warkoporder/backup-daily.sh
```
Tes jalankan sekali:
```bash
/opt/warkoporder/backup-daily.sh
ls -lh /opt/warkoporder/backups
```
Jadwalkan otomatis tiap jam 03:00 pagi lewat `crontab -e` (tambahkan baris di paling bawah):
```cron
0 3 * * * /opt/warkoporder/backup-daily.sh >> /var/log/warkop-backup.log 2>&1
```
> **Tips Ekstra Aman**: Instal `rclone` di VPS untuk menyalin isi `/opt/warkoporder/backups/` ke Google Drive atau Cloudflare R2 tiap pagi, sehingga jika VPS rusak total, datamu tetap aman di luar VPS.

### 7.2 Cara Update Aplikasi di Masa Depan (Saat Ada Fitur Baru)
Setiap kali kamu update kode di laptop lalu `git push`:
```bash
cd /opt/warkoporder
git pull origin main
docker compose -f docker-compose.prod.yml up -d --build
docker compose -f docker-compose.prod.yml exec api /app/migrate
```
*(Perintah `/app/migrate` aman dijalankan berulang kali karena otomatis melewati migrasi lama.)*

### 7.3 Cara Memantau Log Jika Ada Kendala
```bash
# Lihat log API Go secara realtime
docker compose -f /opt/warkoporder/docker-compose.prod.yml logs -f --tail=100 api

# Lihat penggunaan RAM & CPU
docker stats --no-stream
```

---

## 8. Checklist Keamanan Final Sebelum Buka untuk Pelanggan

- [ ] Domain sudah memakai **HTTPS** dan status awan Cloudflare **Oranye (Proxied)**.
- [ ] **Bot Fight Mode** di Cloudflare aktif.
- [ ] Firewall **UFW** aktif di VPS dan port `5432` **TIDAK** terbuka ke internet.
- [ ] File `.env` berisi `DUITKU_ENV=production`, `COOKIE_SECURE=true`, dan password PostgreSQL acak kuat.
- [ ] Semua password default (`dev`, `owner`, `kasir`, `dapur`) sudah diganti.
- [ ] Seluruh QR meja sudah di-**Rotasi** agar token development lama hangus.
- [ ] Backup harian sudah dicoba jalan dan file `.sql.gz` terbentuk.
- [ ] Tes 1 transaksi QRIS asli nominal kecil (mis. Rp 1.000 / menu termurah) sampai status **Lunas** & masuk **KDS Dapur**.
