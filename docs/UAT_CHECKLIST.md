# WarkopOrder — Checklist UAT & Go-Live (AC-01 s/d AC-20)

Gunakan daftar ini untuk validasi akhir bersama Owner sebelum operasional penuh.

| ID | Kriteria Penerimaan | Cara Uji | Status |
| :--- | :--- | :--- | :--- |
| **AC-01** | QR valid membuka menu meja benar; token invalid/revoked ditolak | Scan QR Meja 01; buka `/order/token-palsu` → ditolak 404 | [ ] |
| **AC-02** | Customer dapat membuat `DINE_IN` dan `TAKEAWAY` | Checkout kedua mode dari `/order/:token` | [ ] |
| **AC-03** | Repeat order masuk ke `table_session` aktif tanpa sesi ganda | Buat 2 order berturut-turut di Meja 01 → `table_session_id` sama | [ ] |
| **AC-04** | Kasir dapat membuat walk-in order | Klik **+ Walk-in Order** di `/cashier` | [ ] |
| **AC-05** | Harga, pajak/service charge, & total dihitung server | Ubah pajak di `/admin/dashboard` → buat order baru → total otomatis terhitung server | [ ] |
| **AC-06** | Order item punya snapshot nama, harga, modifier & resep | Ubah harga menu setelah order → histori order lama tidak berubah | [ ] |
| **AC-07** | KDS memproses status per item sampai `SERVED` | Dapur: `Masak → Siap`; Kasir: `Sajikan` → header order `SERVED` | [ ] |
| **AC-08** | Callback QRIS diverifikasi signature & idempotent | Uji webhook Duitku valid vs signature salah | [ ] |
| **AC-09** | Webhook duplikat tidak menggandakan payment/stok | Kirim callback yang sama 2x → respons `DUPLICATE`, payment tetap 1 | [ ] |
| **AC-10** | Late payment tidak mengaktifkan order/meja otomatis | Uji **Test Late Payment** → masuk `/cashier/payments`, QRIS baru terkunci | [ ] |
| **AC-11** | Split payment tidak membuat order `PAID` sebelum cukup | Bayar sebagian tunai → `PARTIALLY_PAID`, lunasi sisanya → `PAID` | [ ] |
| **AC-12** | Reservasi stok mencegah stok negatif jika dilarang | Pesan melebihi `available_qty` saat `allow_negative_stock=false` → ditolak `409` | [ ] |
| **AC-13** | Cancel sebelum masak melepas reservasi; mulai masak → `SALE` | Cek `reserved_qty` & `stock_logs` saat cancel vs `COOKING` | [ ] |
| **AC-14** | Stock opname simpan system, physical, variance, alasan & approval | Input opname selisih besar sebagai Kitchen → approve sebagai Owner | [ ] |
| **AC-15** | Shift closing menghitung `ExpectedCash` & `Variance` benar | Buka shift, terima tunai, catat expense, tutup shift → cocokkan rumus | [ ] |
| **AC-16** | Transaksi & mutasi stok tidak dapat dihapus role operasional | Tidak ada endpoint `DELETE` transaksi/ledger | [ ] |
| **AC-17** | API/halaman ditolak jika role/permission tidak sesuai | Login Kasir buka `/kitchen` atau `/admin/dashboard` → `403` | [ ] |
| **AC-18** | Gangguan realtime menampilkan status koneksi & polling fallback | Matikan server sebentar → indikator berubah `POLLING` / banner offline | [ ] |
| **AC-19** | Backup & prosedur restore diuji sebelum go-live | Jalankan `.\scripts\backup-db.ps1` & `.\scripts\restore-db.ps1` ke DB uji | [ ] |
| **AC-20** | Owner menyetujui hasil UAT | Tanda tangan / persetujuan Owner | [ ] |

## Checklist Sebelum Deploy Production
1. Ganti password semua akun seed (`owner`, `kasir`, `dapur`) atau buat akun staf asli baru.
2. Setel `APP_ENV=production`, `COOKIE_SECURE=true`, `DUITKU_ENV=production`, `DUITKU_MOCK_MODE=false`, dan `CORS_ALLOWED_ORIGINS` ke domain HTTPS outlet.
3. Jadwalkan backup harian otomatis menggunakan `scripts/backup-db.ps1`.
4. Pasang reverse proxy HTTPS (Caddy / Nginx + Let's Encrypt) di depan `docker-compose.prod.yml`.
