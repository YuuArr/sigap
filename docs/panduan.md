# Panduan: dari nol sampai online

Panduan ini untuk pemilik proyek. Semua layanan yang dipakai gratis. Ikuti
urutannya, karena setiap langkah memakai hasil langkah sebelumnya.

Siapkan dulu:

- Akun GitHub, dengan kode proyek ini sudah ada di repo `sigap` (branch `main`).
- Laptop Windows (untuk memasang agen).
- Tempat menyimpan catatan rahasia, misalnya pengelola kata sandi. **Jangan
  pernah menaruh nilai rahasia di dalam repo.**

## 1. Buat database di Neon

1. Buka https://neon.com lalu daftar (bisa pakai akun GitHub). Tidak perlu kartu.
2. Buat project baru. Nama: `sigap`. Versi PostgreSQL: 16. Region: Singapore.
3. Klik tombol **Connect**. Matikan pilihan **Connection pooling**.
4. Salin **connection string**. Bentuknya seperti
   `postgresql://pengguna:sandi@ep-xxxx.ap-southeast-1.aws.neon.tech/neondb?sslmode=require`.
5. Simpan di catatan rahasia. Ini nilai `DATABASE_URL`.

Tabel tidak perlu dibuat manual. Server membuatnya sendiri saat pertama jalan.

## 2. Buat layanan web di Render

### Siapkan nilai rahasia

`SESSION_KEY` adalah teks acak panjang. Buat dengan salah satu cara ini.

Git Bash, Linux, atau macOS:

```sh
openssl rand -base64 48
```

PowerShell:

```powershell
$b = New-Object byte[] 48
[Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b)
[Convert]::ToBase64String($b)
```

Siapkan juga akun admin milik kamu sendiri: `ADMIN_EMAIL` (email kamu) dan
`ADMIN_PASSWORD` (minimal 12 karakter, jangan sama dengan sandi lain). Akun ini
diperlukan untuk mendaftarkan laptop. Akun demo tidak bisa melakukannya.

### Pasang lewat Blueprint

1. Buka https://render.com lalu daftar dengan GitHub.
2. Klik **New** lalu **Blueprint**, pilih repo `sigap`. Render membaca
   berkas `render.yaml`.
3. Isi nilai yang diminta:

   | Nama | Isi |
   |---|---|
   | `DATABASE_URL` | connection string dari Neon |
   | `SESSION_KEY` | teks acak tadi |
   | `BASE_URL` | `https://sigap.onrender.com` |
   | `ADMIN_EMAIL` | email kamu |
   | `ADMIN_PASSWORD` | sandi admin kamu |

4. Klik **Apply**. Build pertama bisa beberapa menit.
5. Setelah statusnya **Live**, lihat alamat di bagian atas halaman layanan. Kalau
   berbeda dari isian `BASE_URL` (misalnya ada tambahan huruf acak), ubah
   `BASE_URL` di menu **Environment** lalu simpan. Jangan pakai garis miring di ujung.
6. Cek di browser:
   - `ALAMAT/healthz` menampilkan `{"ok":true,"db":"up"}`.
   - `ALAMAT/masuk` menampilkan halaman masuk dengan tiga tombol demo.
7. Cek alamat klien (perlu `TRUST_PROXY=true`): setelah membuka situs, buka
   **Logs** dan cari baris `X-Forwarded-For has N entries`. Baris ini muncul
   sekali setiap server menyala dan tidak memuat alamat IP. Isi variabel
   `PROXY_HOPS` dengan angka N itu (Render biasanya 1, Back4app 2), lalu
   deploy ulang. Kalau angkanya salah, semua pengunjung dianggap satu alamat
   dan batas laju login demo cepat habis untuk semua orang.

Paket yang dipakai harus **Free**. Kalau Render meminta kartu saat memakai
Blueprint, batalkan, lalu buat manual: **New** > **Web Service**, pilih repo,
Language **Docker**, Instance type **Free**, Region **Singapore**, Health Check
Path `/livez`. Isi variabel di tabel atas, ditambah `DEMO_ENABLED=true`,
`TRUST_PROXY=true`, dan `COOKIE_SECURE=true`.

Render hanya men-deploy commit yang lolos CI (tab **Actions** di GitHub).

Setelah akun admin berhasil dibuat, `ADMIN_PASSWORD` boleh dihapus bersama
`ADMIN_EMAIL` (hapus keduanya sekaligus). Akunnya tetap ada. Mengubah nilai
`ADMIN_PASSWORD` tidak mengubah sandi akun yang sudah dibuat.

## 3. Aktifkan keep-alive

Layanan gratis Render tidur setelah 15 menit tanpa pengunjung.

1. Di GitHub, buka repo > **Settings** > **Secrets and variables** > **Actions**
   > tab **Variables** > **New repository variable**.
2. Name: `BASE_URL`. Value: alamat layanan, misalnya `https://sigap.onrender.com`.
3. Buka tab **Actions** > **Keep alive** > **Run workflow** untuk mengetes.
   Hasilnya harus hijau.

Catatan:

- Jadwal GitHub sering terlambat, jadi sesekali situs tetap tidur dan butuh
  sekitar satu menit untuk bangun.
- GitHub mematikan jadwal kalau repo tidak ada aktivitas 60 hari.
  Aktifkan lagi di tab **Actions**.
- Paket gratis Render memberi 750 jam instance per bulan per akun. Satu layanan
  yang selalu bangun memakai hampir semuanya, jadi jangan pakai akun yang sama
  untuk layanan gratis lain.
- Selama laptop dengan agen menyala, heartbeat-nya setiap menit membuat
  database Neon tidak pernah tidur. Setelah peluncuran, buka dashboard Neon
  **seminggu sekali** dan cek pemakaian komputasi (compute hours) masih jauh
  dari batas paket gratis.
- Sebelum menunjukkan demo ke orang lain, buka dulu situsnya sekali.

## 4. Rilis agen (v0.1.0)

Lewat browser, tanpa Git:

1. Buka tab **Actions** di repo, pilih **Release agent** di kiri.
2. Klik **Run workflow**, biarkan branch `main`, isi versi `v0.1.0`, lalu klik
   tombol hijau **Run workflow**.

Atau, di komputer yang punya Git: `git tag v0.1.0` lalu `git push origin v0.1.0`.

Tunggu **Release agent** hijau. Di halaman **Releases**
akan ada `sigap-agent.exe` dan `sigap-agent.exe.sha256`.

## 5. Pasang agen di laptop Windows

1. Unduh kedua berkas dari halaman **Releases**.
2. Cek keutuhan berkas di PowerShell (dari folder Downloads):

   ```powershell
   Get-FileHash .\sigap-agent.exe -Algorithm SHA256
   Get-Content .\sigap-agent.exe.sha256
   ```

   Kedua deretan huruf dan angka harus sama (huruf besar/kecil tidak masalah).
3. Buka PowerShell **sebagai Administrator** (klik kanan tombol Start >
   **Terminal (Admin)**).
4. Masuk ke folder Downloads dan buka blokir berkasnya:

   ```powershell
   cd "$HOME\Downloads"
   Unblock-File .\sigap-agent.exe
   ```

   Tidak perlu menyalin program sendiri. Langkah 7 (`install-service`) menyalinnya
   ke `C:\Program Files\Sigap\sigap-agent.exe` dan mendaftarkan layanan
   dari sana. Layanan berjalan dengan hak tertinggi, jadi programnya harus ada di
   folder yang tidak bisa diubah pengguna biasa, bukan di Downloads.
5. Buat token: buka `ALAMAT/masuk`, masuk dengan **email dan sandi admin kamu**
   (bukan tombol demo), lalu buka `ALAMAT/admin/token`. Isi keterangan, buat
   token, dan salin. Token hanya tampil sekali.
6. Daftarkan laptop. **Pakai nama samaran, bukan nama asli**, karena nama ini
   terlihat di demo publik:

   ```powershell
   .\sigap-agent.exe enroll --server https://ALAMAT_SIGAP --token TOKEN_KAMU --division Operasional --alias "Laptop Admin"
   ```

   Ganti `ALAMAT_SIGAP` dengan alamat layanan tanpa `https://`, misalnya
   `sigap-production-8bff7ad5.up.railway.app`.

7. Pasang sebagai layanan agar jalan otomatis saat laptop menyala:

   ```powershell
   .\sigap-agent.exe install-service
   ```

   Program disalin ke `C:\Program Files\Sigap\`. Setelah itu berkas di
   Downloads boleh dihapus. Untuk memperbarui agen, jalankan dulu
   `uninstall-service` (lihat bagian 6), lalu `install-service` dari berkas baru.

8. Verifikasi: tunggu satu menit, lalu buka menu **Perangkat**. Laptop kamu
   tampil dengan label **PC asli** dan status **Online** (atau **Peringatan**
   kalau RAM atau disk 90% ke atas). Lewat tombol demo, orang lain hanya melihat
   nama samaran dan statusnya.

Jalankan `enroll` satu kali saja. Setiap `enroll` membuat perangkat baru, dan
yang lama akan tetap terdaftar sebagai Offline.

## 6. Mencopot agen

PowerShell sebagai Administrator:

```powershell
cd "C:\Program Files\Sigap"
.\sigap-agent.exe uninstall-service
cd \
Remove-Item -Recurse -Force "C:\Program Files\Sigap"
Remove-Item -Recurse -Force "$env:ProgramData\Sigap"
```

Baris terakhir menghapus kunci agen. Perangkatnya masih tercatat di server
sebagai Offline (tahap 1 belum punya tombol hapus perangkat).

## Kalau ada masalah

| Gejala | Penyebab dan solusi |
|---|---|
| Log Render: `DATABASE_URL is required` | Variabel belum diisi di menu **Environment**. |
| Log Render: `SESSION_KEY must be at least 32 bytes` | Isi teks acak yang lebih panjang. |
| Log Render: `ADMIN_PASSWORD must be at least 12 characters` atau `must be set together` | Perbaiki sandi, atau isi/hapus `ADMIN_EMAIL` dan `ADMIN_PASSWORD` sekaligus. |
| Log Render: `database: ...` lalu berhenti | `DATABASE_URL` salah salin, atau project Neon terhapus. Salin ulang. |
| `/healthz` menampilkan `"db":"down"` | Cek project Neon masih ada dan jatah bulanannya belum habis. |
| Halaman "Frontend belum dibangun" | Image dibuat tanpa dashboard. Deploy ulang dengan `Dockerfile` dari repo. |
| Halaman lambat sekali saat pertama dibuka | Layanan sedang bangun dari tidur. Tunggu sekitar satu menit, lalu cek keep-alive. |
| Tombol demo: "Akun demo belum tersedia" | Pembuatan data demo gagal. Cari `demo: seed` di log Render, lalu restart layanan. |
| "Terlalu banyak percobaan masuk" | Tunggu 15 menit. |
| Halaman token: tombol tidak bisa diklik | Kamu masuk sebagai akun demo. Masuk dengan email admin kamu. |
| `Gagal: Token pendaftaran tidak valid, sudah dipakai, atau kedaluwarsa` | Satu token hanya untuk satu PC. Buat token baru, salin utuh. |
| `Gagal: ... (jalankan sebagai Administrator)` | Buka Terminal (Admin). |
| `Gagal: PC ini belum terdaftar` | Jalankan `enroll` dulu. |
| `Gagal: argumen tidak dikenal: "false"` | Tulis `--privacy=false` (pakai tanda sama dengan). |
| Laptop tampil **Offline** | Cek layanan: `Get-Service SigapAgent`. Kalau berhenti: `Start-Service SigapAgent`. Lihat pesan di **Event Viewer** > **Windows Logs** > **Application**, sumber `SigapAgent`. |
| Windows SmartScreen atau antivirus menahan program | Programnya belum ditandatangani. Pastikan hash cocok, lalu izinkan. |
| Workflow **Keep alive** dilewati (skipped) | Variabel repo `BASE_URL` belum dibuat. |
| Workflow **Release agent** gagal | Tag harus berbentuk `v1.2.3` dan belum pernah dirilis. |
