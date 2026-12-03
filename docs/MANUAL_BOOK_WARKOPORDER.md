# Buku Panduan Operasional — WarkopOrder

Panduan resmi penggunaan harian aplikasi **WarkopOrder (POS, Pemesanan QR Meja, KDS Dapur & Inventory)** untuk **Pelanggan, Kasir, Staf Dapur, dan Pemilik Outlet (Owner)**.

---

## 1. Gambaran Umum & Alur Operasional

WarkopOrder menghubungkan pemesanan pelanggan dari meja, meja kasir, layar dapur (KDS), kontrol bahan baku, hingga laporan keuangan harian dalam satu sistem yang saling terhubung secara *realtime*.

```mermaid
flowchart LR
    A["1. Kasir Buka Shift"] --> B["2. Pelanggan Scan QR Meja"]
    B --> C["3. Pilih Menu & Kirim Pesanan"]
    C --> D["4. Pembayaran Lunas (QRIS / Tunai)"]
    D --> E["5. Dapur Proses di KDS (Masak -> Siap)"]
    E --> F["6. Kasir Sajikan & Cetak Struk"]
    F --> G["7. Tutup Sesi Meja & Bersihkan"]
    G --> H["8. Tutup Shift & Laporan Owner"]
```

### Hak Akses per Peran
| Peran | Halaman yang Dapat Diakses | Tugas Utama |
| :--- | :--- | :--- |
| **Pelanggan** | Halaman Menu QR & Pelacakan Pesanan | Scan QR, pilih menu, bayar, pantau status |
| **Kasir / Waiter** | Kasir POS, Meja, Shift & Kas, Review | Buka/tutup shift, terima bayar tunai, walk-in, cetak struk, kelola meja, sajikan pesanan |
| **Staf Dapur** | KDS Dapur, Inventory | Memasak pesanan per item, pantau & catat mutasi stok bahan, input stock opname |
| **Owner / Pemilik** | Seluruh halaman operasional + Panel Owner | Laporan penjualan, riwayat transaksi, ubah harga/ketersediaan menu, pengaturan toko, persetujuan (approval) & audit |

> **Catatan Keamanan Sesi**: Gunakan 1 akun per perangkat (misalnya tablet Kasir untuk akun Kasir, tablet Dapur untuk akun Dapur, dan HP/laptop Owner untuk akun Owner). Jangan membagikan password akun kepada pihak lain.

---

## 2. Panduan Pelanggan (Pemesanan via QR Meja)

1. **Pindai Kode QR Meja**
   - Arahkan kamera HP ke kode QR yang tertempel di meja.
   - Halaman menu outlet akan langsung terbuka lengkap dengan nomor meja Anda.
   - *(Jika outlet belum buka / shift kasir belum dibuka, layar akan menampilkan informasi **"Outlet Sedang Tutup"**.)*
2. **Pilih Menu & Kustomisasi**
   - Gunakan kotak pencarian atau tab kategori di bagian atas.
   - Ketuk menu yang diinginkan → pilih opsi wajib/tambahan (misalnya *Panas/Es*, *Tingkat Gula*, *Level Pedas*, *Topping*) dan tambahkan **Catatan Dapur** jika perlu (contoh: *"tanpa bawang goreng"*).
   - Ketuk **Tambah** untuk memasukkan ke keranjang.
3. **Periksa Keranjang & Pilih Metode Bayar**
   - Ketuk tombol **Lihat Keranjang** di bagian bawah layar.
   - Pilih **Makan di Tempat** atau **Bungkus (Takeaway)**, isi nama pemesan (opsional), lalu pilih metode pembayaran:
     - **QRIS Dinamis**: Kode QR pembayaran akan langsung tampil di layar HP dengan batas waktu (default 10 menit). Scan dan bayar menggunakan aplikasi m-banking atau e-wallet.
     - **Tunai di Kasir**: Sebutkan **Nomor Pesanan** ke kasir dan bayar langsung di meja kasir.
4. **Pantau Status & Riwayat Pesanan**
   - Setelah pesanan dibuat, halaman pelacakan menampilkan progres secara otomatis: **Bayar → Antrean → Dimasak → Siap → Disajikan**.
   - Pesanan baru masuk ke antrean dapur setelah pembayaran dinyatakan **Lunas**.
   - **Jika halaman browser tidak sengaja tertutup**: Cukup scan ulang QR meja → ketuk tombol **"Riwayat Meja ... di HP Ini"** di bagian atas halaman menu untuk membuka kembali status dan struk pesanan Anda.
   - **Pesan Tambahan (Repeat Order)**: Pelanggan di meja yang sama cukup scan QR yang sama untuk memesan tambahan tanpa membuat sesi meja baru.

---

## 3. Panduan Kasir / Waiter (SOP Harian)

Masuk melalui halaman **`/login`** menggunakan akun Kasir yang diberikan.

### A. Membuka Shift (Wajib Saat Outlet Buka)
1. Buka menu **Shift & Kas** di bilah atas.
2. Masukkan **Modal Awal** uang tunai di laci kas (misal `200000`) dan catatan singkat jika perlu.
3. Klik **Buka Shift Sekarang**.
4. Setelah shift terbuka, QR meja otomatis aktif menerima pesanan pelanggan.

### B. Mengelola Pesanan di Kasir POS
- **Notifikasi Pesanan Baru**: Pastikan ikon **speaker** di pojok kanan atas aktif (klik sekali untuk mengaktifkan & mengetes bunyi bel). Pastikan juga indikator di kanan atas bertuliskan **LIVE** (hijau).
- **Filter & Tanggal**: Secara default layar menampilkan pesanan **hari ini** dengan pembagian halaman (*pagination* 8 order per halaman). Gunakan tab **Belum Lunas**, **Di Dapur**, **Siap Saji**, atau **Selesai / Batal** untuk menyaring cepat.
- **Konfirmasi Pembayaran Tunai**:
  1. Klik pesanan yang berstatus *Belum Dibayar*.
  2. Di panel kanan, pilih tab **Tunai**.
  3. Masukkan nominal uang yang diterima (atau klik tombol cepat **Pas**, **20rb**, **50rb**, **100rb**). Sistem otomatis menghitung kembalian.
  4. Klik **Konfirmasi Tunai**. Pesanan langsung berstatus **Lunas**, tercatat ke penjualan tunai shift, dan masuk ke layar **KDS Dapur**.
- **Pembayaran Patungan (*Split Bill*)**:
  - Isi kolom **Nominal Dibayar Sekarang** dengan sebagian tagihan (misal setengahnya tunai, sisanya QRIS). Status order menjadi *Dibayar Sebagian* hingga seluruh sisa tagihan lunas.
- **Pesanan Walk-in (Pelanggan Tanpa HP)**:
  - Klik tombol **+ Walk-in Order**, pilih menu, pilih *Dine-in* (pilih meja) atau *Takeaway*, lalu konfirmasi pembayaran tunai langsung jika pelanggan langsung membayar.
- **Menyajikan Pesanan**:
  - Ketika dapur menandai item sudah **Siap**, tombol hijau **Sajikan** muncul di sebelah item tersebut pada panel kanan. Klik **Sajikan** saat hidangan sudah diantar ke meja pelanggan.
- **Cetak Struk Thermal (58mm / 80mm)**:
  - Klik tombol **Struk 58mm** atau **80mm** di pojok kanan atas detail pesanan, lalu pilih printer thermal Anda pada dialog cetak. *(Tips: matikan opsi "Headers and footers" di pengaturan print browser agar hasil cetak bersih.)*
- **Pembatalan Pesanan**:
  - Pesanan yang belum dimasak dapat dibatalkan dengan mengisi **Alasan Pembatalan**.
  - Pesanan yang sedang dimasak memerlukan persetujuan **Owner**.
  - Pesanan yang sudah **Siap / Disajikan** tidak dapat dibatalkan biasa — gunakan fitur **Ajukan Refund**.

### C. Manajemen Meja
Buka menu **Meja** untuk memantau kondisi fisik seluruh meja (*Kosong*, *Terisi*, *Perlu Dibersihkan*, *Dalam Perbaikan*):
1. Klik meja berstatus **Terisi** untuk melihat **Riwayat Pesanan Sesi Ini** beserta total belanjanya.
2. **Pindah Meja**: Pilih meja tujuan yang berstatus *Kosong*, lalu klik **Pindahkan Sesi ke Meja Ini**. Seluruh pesanan otomatis berpindah dan meja lama ditandai *Perlu Dibersihkan*.
3. **Tutup Sesi Meja**: Setelah pelanggan selesai makan, semua item sudah **Disajikan**, dan tagihan **Lunas**, klik **Tutup Sesi Meja**. Status meja berubah menjadi *Perlu Dibersihkan*.
4. **Tandai Sudah Bersih**: Setelah meja dibersihkan, klik meja tersebut lalu tekan **Tandai Sudah Bersih (Siap Dipakai)** agar kembali *Kosong*.

### D. Review Pembayaran & Refund
Buka menu **Review** jika ada notifikasi anomali:
- **Bayar Terlambat (*Late Payment*) / Selisih Nominal**: Jika pelanggan membayar QRIS melewati batas waktu 10 menit, sistem menahan transaksi agar tidak terjadi dobel order/bayar. Kasir/Owner dapat memilih **Terima & Proses** atau **Tandai Refund** dengan catatan wajib.
- **Ajukan Refund**: Dari detail order lunas di Kasir POS, klik **Ajukan Refund**, pilih metode (*Tunai* / *QRIS*), nominal, dan alasan. Refund di atas batas nominal tertentu akan masuk antrean persetujuan **Owner**.

### E. Arus Kas, Pengeluaran & Tutup Shift (Daily Closing)
Di menu **Shift & Kas**:
- **Kas Masuk / Kas Keluar**: Catat penambahan uang kembalian (*Kas Masuk*) atau pengambilan uang non-penjualan (*Kas Keluar*) beserta keterangan wajib.
- **Catat Pengeluaran**: Catat belanja operasional harian (gas, es batu, bahan dadakan). Centang **"Ambil dari laci kas"** jika dibayar dari uang laci kasir agar otomatis mengurangi *Kas Seharusnya*.
- **Tutup Shift (Akhir Hari / Ganti Shift)**:
  1. Hitung seluruh uang tunai fisik di laci kas.
  2. Pada kotak **Tutup Shift (Hitung Laci Kas)**, masukkan total uang fisik (atau klik **Sesuai Kas** jika jumlahnya pas dengan *Kas Seharusnya*).
  3. Jika ada selisih (kurang/lebih), wajib isi **Catatan Selisih**.
  4. Klik **Tutup Shift Sekarang**. Data closing tersimpan permanen dan tidak dapat diubah diam-diam.

---

## 4. Panduan Staf Dapur & Inventory

Masuk melalui halaman **`/login`** menggunakan akun Dapur.

### A. Kitchen Display System (KDS Dapur)
- Layar KDS menggunakan **tampilan gelap kontras tinggi** agar nyaman dipantau dari jauh selama operasional.
- **Urutan Tiket**: Pesanan terlama selalu berada di posisi paling kiri/atas. Hanya pesanan yang sudah **Lunas** yang tampil di KDS.
- **Timer & Estimasi**: Setiap tiket menampilkan waktu berjalan (`MM:SS`). Jika melewati estimasi masak, bingkai tiket berubah **merah** dengan penanda **LEWAT**.
- **Alur Tombol per Item**:
  1. Perhatikan jumlah, pilihan kustomisasi, dan kotak kuning **Note** (catatan khusus pelanggan).
  2. Klik **Masak** (oranye) saat mulai membuat item → stok bahan baku otomatis terpotong sesuai resep.
  3. Klik **Siap** (hijau) setelah item selesai dibuat agar kasir/waiter segera mengantarnya ke meja.

### B. Inventory & Stock Opname
Buka menu **Inventory** untuk menjaga ketersediaan bahan baku:
- **Tab Stok & Mutasi**:
  - Memantau kolom **On Hand** (stok fisik tercatat), **Reserved** (sedang dipesan pelanggan), **Available** (stok siap jual), dan status **AMAN / MENIPIS**.
  - Di panel kanan, catat **Stok Masuk** (belanja bahan — mendukung konversi satuan otomatis seperti `kg → gram`, `liter → ml`, `dus/tray → pcs`), **Rusak** (bahan basi/tumpah), atau **Koreksi** dengan alasan wajib.
- **Tab Stock Opname**:
  - Pilih bahan baku, masukkan jumlah hasil hitung fisik gudang, dan isi alasan jika ada selisih.
  - Selisih kecil langsung diposting; selisih di atas batas otomatis berstatus **Menunggu Persetujuan** Owner.
- **Tab Ledger Mutasi**:
  - Menampilkan seluruh riwayat keluar-masuk stok per halaman (15 baris/halaman), lengkap dengan **Nomor Transaksi & Nama Menu** untuk setiap pemakaian order.

---

## 5. Panduan Owner / Pemilik Outlet

Masuk melalui halaman **`/login`** menggunakan akun Owner. Owner dapat memantau seluruh halaman operasional (Kasir, Meja, Shift, Review, KDS, Inventory) serta mengelola menu **Owner**:

1. **Tab Laporan**
   - Pilih periode **24 Jam**, **7 Hari**, atau **30 Hari**.
   - Pantau **Penjualan Kotor (Lunas)**, jumlah order & item terjual, **Rata-rata Order**, perbandingan **Tunai vs QRIS**, total **Refund**, **Pengeluaran**, daftar **Menu Terlaris**, serta peringatan stok menipis & opname tertunda.
2. **Tab Riwayat Transaksi**
   - Telusuri seluruh transaksi berdasarkan rentang **Dari Tanggal** dan **Sampai Tanggal** serta filter status, lengkap dengan pagination.
3. **Tab Menu & Harga**
   - Ubah **Harga Dasar** menu kapan saja (perubahan otomatis tercatat di histori harga tanpa mengubah nominal transaksi lama).
   - Klik tombol status **Tersedia / Habis** untuk menonaktifkan sementara menu yang bahannya sedang kosong agar tidak bisa dipesan pelanggan.
4. **Tab Pengaturan Toko**
   - Kelola identitas outlet (**Nama**, **Tagline**).
   - Atur **Pajak (%)**, **Service Charge (%)**, dan **Biaya Kemasan Takeaway (Rp)** secara dinamis (default `0%`, dapat diaktifkan kapan saja).
   - Atur **Batas Waktu QRIS (menit)** (default 10 menit).
   - Atur kebijakan anti-pesanan palsu: **Maksimal Order Menunggu Bayar per Meja** (default `2`, isi `0` untuk tanpa batas) dan **Wajib Shift Kasir Terbuka untuk Order QR**.
   - Atur kebijakan produksi & stok: **Wajib lunas sebelum masuk KDS** dan **Izinkan stok negatif**.
5. **Tab Audit Log & Persetujuan**
   - Pantau seluruh catatan aktivitas penting (perubahan harga, pembatalan, refund, penutupan shift, force close meja, dan stock opname).
   - Berikan persetujuan **Refund** di menu **Review**, persetujuan **Stock Opname** di menu **Inventory**, atau **Force Close Meja** (dengan alasan wajib) di menu **Meja**.

---

## 6. FAQ & Penanganan Kendala Umum

| Kendala | Penyebab & Solusi |
| :--- | :--- |
| **Pelanggan scan QR tapi muncul "Outlet Sedang Tutup"** | Shift kasir belum dibuka. Masuk ke **Shift & Kas** lalu klik **Buka Shift Sekarang**. |
| **Suara bel pesanan baru tidak berbunyi** | Browser memblokir suara sebelum ada klik pertama di halaman. Klik ikon **speaker** di pojok kanan atas untuk mengaktifkan sekaligus mengetes bunyi bel. |
| **Indikator di navbar berubah dari LIVE menjadi POLLING** | Koneksi realtime sementara terputus. Sistem otomatis beralih ke mode pengecekan berkala (*polling*) dan akan kembali **LIVE** saat internet stabil. |
| **Pelanggan tidak bisa membuat pesanan lagi di meja yang sama** | Meja sudah mencapai batas pesanan *Belum Dibayar* (anti-spam). Minta pelanggan melunasi pesanan sebelumnya atau batalkan pesanan yang tidak jadi di Kasir POS. |
| **Butuh menambah menu baru, kategori, meja/QR baru, atau akun staf baru** | Hubungi **Tim Support / Pengelola Aplikasi** untuk penambahan master data, pembuatan akun staf, reset password, atau cetak ulang QR meja baru. |
