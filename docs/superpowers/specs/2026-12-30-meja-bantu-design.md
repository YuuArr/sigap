# Meja Bantu: desain

Tanggal: 30 Desember 2026
Status: menunggu persetujuan

## 1. Maksud dan alasan

Meja Bantu adalah tool IT Support yang meniru tool sungguhan di perusahaan. Isinya helpdesk (tiket) digabung dengan pemantauan dan pengelolaan PC jarak jauh lewat agen kecil di setiap PC Windows.

Tujuannya portofolio. Proyek ini ditujukan untuk lowongan Technical Support, IT Support, dan Application Support (misalnya Infokes, Valuestream, Onsite Support Engineer), dan juga menunjukkan kemampuan backend. Pemiliknya sudah kuat di frontend, Android, dan desktop. Yang belum terlihat di portofolionya adalah backend, database, server Linux, dan troubleshooting. Proyek ini menutup keempatnya.

Ukuran keberhasilan: seorang rekruter membuka satu link, login dengan akun demo, lalu dalam 2 menit melihat sesuatu yang terasa seperti tool kerja sungguhan. Yang dilihatnya: daftar PC yang hidup, tiket yang bergerak, dan perbaikan jarak jauh yang tercatat.

## 2. Tujuan, bukan tujuan, dan anti-tujuan

**Tujuan**
- Helpdesk: tiket dengan status, prioritas, penanggung jawab, komentar, dan riwayat.
- Agen Windows: satu file `.exe` Go yang mendaftar ke server dan melaporkan kondisi PC secara berkala.
- Dashboard teknisi: status PC real-time, PC bermasalah ditonjolkan, dan tiket terhubung ke PC.
- Perbaikan jarak jauh dari daftar aksi tetap, semuanya tercatat di audit log.
- Demo publik yang selalu siap: perusahaan fiktif dengan PC simulasi dan akun demo per peran.
- Dikerjakan bertahap. Setiap tahap bisa ditunjukkan sendiri.

**Bukan tujuan**
- Bukan produk komersial atau multi-tenant untuk banyak perusahaan.
- Tidak ada remote desktop (layar jarak jauh) dan tidak ada terminal bebas ke PC.
- Tidak ada agen macOS. Agen Linux hanya sebagai tambahan di tahap akhir.
- Tidak ada aplikasi mobile terpisah. Dashboard cukup responsif di HP.

**Anti-tujuan** (tetap dianggap gagal walaupun secara teknis berjalan)
- Akun demo publik bisa menjalankan aksi di laptop asli pemilik. Akun demo hanya boleh beraksi pada PC simulasi.
- Data pribadi dari laptop asli tampil publik, misalnya nama pengguna Windows, path file pribadi, atau daftar dokumen. Laptop asli tampil dengan nama samaran dan data yang disaring.
- Agen bisa diperintah menjalankan perintah bebas. Hanya aksi dari daftar tetap yang diizinkan.
- Ada biaya, sekecil apa pun, atau ada layanan yang meminta kartu.
- Situs demo mati atau lambat terbuka saat rekruter membukanya.
- Proyek terlalu besar sampai tidak ada versi yang selesai. Tahap 1 harus selesai dan live lebih dulu.

## 3. Batasan

- Biaya Rp0 dan tanpa kartu kredit/debit.
- Tanpa hardware tambahan. Satu-satunya PC asli adalah laptop Windows pemilik.
- Ini repo Go pertama pemilik, jadi kode harus mudah dibaca dan dijelaskan saat wawancara.
- Antarmuka dalam Bahasa Indonesia. README dalam Bahasa Inggris, dengan panduan berbahasa Indonesia di `docs/`.
- Tahap 1 sebaiknya live dalam sekitar 2 minggu, karena ada lamaran yang sedang berjalan.

## 4. Pendekatan yang dipertimbangkan

| | Pendekatan | Kelebihan | Kekurangan | Keputusan |
|---|---|---|---|---|
| A | Go + React di VM Linux sendiri (Oracle Cloud Always Free) | Cerita administrasi Linux paling kuat; situs selalu menyala | Pendaftaran Oracle meminta kartu | Ditolak: melanggar batasan tanpa kartu |
| B | Go + React di Render (gratis) + Neon PostgreSQL (gratis), ditambah skrip instalasi Ubuntu yang diuji di CI | Rp0 tanpa kartu; kode sama dengan A; cerita Linux tetap ada lewat skrip dan runbook | Render tidur setelah 15 menit tanpa pengunjung | **Dipilih** |
| C | Cloudflare Workers + D1 (TypeScript) | Gratis, cepat, sudah pernah dipakai | Tidak ada Go, PostgreSQL, maupun Linux, padahal itu gap yang ingin ditutup | Ditolak |

Untuk masalah server tidur di B: workflow GitHub Actions terjadwal membuka endpoint `/livez` setiap 10 menit (gratis di repo publik). `/livez` tidak menyentuh database supaya Neon tetap bisa tidur; `/healthz` tetap memeriksa database untuk diagnosis. Jatah gratis Render, sekitar 750 jam per bulan, cukup untuk satu layanan menyala penuh. Pemilik menyerahkan pilihan teknis ke Claude dan meminta solusi yang gratis, lalu B dipilih.

## 5. Arsitektur

```
 PC Windows (agen .exe)          Render (gratis)                    Neon (gratis)
 ┌───────────────────┐  HTTPS   ┌──────────────────────────────┐   ┌────────────┐
 │ kumpulkan metrik  │ ───────► │ Go: API + WebSocket          │ ─►│ PostgreSQL │
 │ tarik aksi (poll) │ ◄─────── │ + dashboard React (embed)    │   └────────────┘
 └───────────────────┘          │ + simulator PC demo          │
                                └──────────────────────────────┘
                                        ▲  WebSocket
                                 Browser teknisi / karyawan / admin
```

- **Satu program Go** berisi API REST, WebSocket untuk pembaruan real-time, dashboard React yang di-embed dengan `go:embed`, dan simulator PC demo.
- **Agen hanya membuat koneksi keluar.** Agen mengirim heartbeat dan mengambil aksi lewat HTTPS long-poll. Tidak perlu membuka port di PC, sehingga tetap jalan di belakang NAT atau WiFi kantor, sama seperti tool sungguhan.
- **Simulator** menjalankan puluhan PC virtual memakai protokol yang sama persis dengan agen asli, jadi demo juga menguji jalur yang sama.

### Teknologi (keputusan Claude)
- Backend: Go 1.23+, router `chi`, `pgx` untuk PostgreSQL, migrasi dengan `goose`, query SQL ditulis tangan (tanpa ORM) agar SQL-nya terlihat.
- Frontend: React + Vite + TypeScript, mengikuti stack yang sudah dikuasai pemilik.
- Agen: Go, dikompilasi ke `meja-bantu-agent.exe` untuk Windows, metrik lewat `gopsutil`.
- Tes: `go test` (unit + integrasi dengan PostgreSQL di CI), Vitest, Playwright untuk alur utama.
- CI/CD: GitHub Actions untuk tes, build image Docker, deploy ke Render, rilis `.exe` agen ke GitHub Releases, ping keep-alive, dan uji skrip instalasi Ubuntu.

## 6. Peran dan alur utama

| Peran | Bisa |
|---|---|
| Karyawan | Membuat tiket, melihat tiketnya sendiri, membalas komentar, melihat kondisi PC miliknya |
| Teknisi | Semua tiket dan PC; mengambil, mengubah status, dan menutup tiket; menjalankan aksi jarak jauh |
| Admin | Semua kemampuan teknisi, ditambah kelola pengguna, token pendaftaran agen, kategori, dan aturan SLA; melihat audit log |

Alur yang harus mulus untuk demo:
1. Karyawan melapor "laptop lemot" lalu tiket terbentuk dan otomatis terhubung ke PC miliknya.
2. Teknisi melihat tiket. Di halaman PC tersebut, RAM 92% dan disk hampir penuh terlihat jelas.
3. Teknisi menjalankan aksi "Bersihkan file sementara". Agen (simulasi) menjalankannya, hasilnya ("1,8 GB dibebaskan") muncul real-time dan tercatat di tiket serta audit log.
4. Teknisi menutup tiket, dan karyawan melihat solusinya.

## 7. Agen

- **Pendaftaran:** admin membuat token pendaftaran. Agen dijalankan dengan token itu, lalu menerima kunci agen unik. Server hanya menyimpan hash kunci tersebut.
- **Heartbeat setiap 60 detik:** CPU, RAM, disk per drive, uptime, versi Windows, IP lokal, jumlah aplikasi startup, dan status layanan penting (misalnya Print Spooler dan Windows Update).
- **Inventaris** (tahap 3), dikirim harian: daftar software terpasang, spesifikasi hardware, sisa baterai.
- **Status PC di dashboard:** Online, Peringatan (melewati ambang), Offline (tidak ada heartbeat lebih dari 3 menit).
- **Aksi jarak jauh** (tahap 2), daftar tetap yang dikodekan di agen:
  - Bersihkan file sementara (Temp, cache Windows Update)
  - Kosongkan Recycle Bin
  - Flush DNS
  - Restart layanan Print Spooler
  - Matikan atau nyalakan satu aplikasi startup
  - Kumpulkan paket diagnosis (ipconfig, daftar proses teratas, event error terbaru), lalu lampirkan ke tiket
  - Tes jaringan: ping gateway, DNS, dan internet (tahap 3)

  Agen menolak aksi yang tidak ada di daftar. Logika pembersihan mengikuti skrip PembersihAplikasi lama: lewati file yang sedang dipakai dan jangan mengikuti symlink.
- **Mode laptop asli:** opsi `--privacy` aktif secara default. Nama pengguna dan path pribadi disaring sebelum dikirim, dan hostname diganti dengan alias.

## 8. Data (garis besar)

`users`, `sessions`, `devices`, `device_metrics` (riwayat ringkas; data detail dibuang setelah 7 hari agar muat di jatah gratis Neon), `device_inventory`, `enroll_tokens`, `tickets`, `ticket_comments`, `ticket_events`, `actions` (antrean dan hasil), `audit_log`, `sla_policies`, `kb_articles` (tahap 4).

Setiap perubahan penting (status tiket, aksi, login admin, token dibuat) masuk `audit_log` dengan pelaku, waktu, dan detailnya.

## 9. Keamanan

- Password di-hash dengan argon2id. Login memakai sesi cookie `HttpOnly`, `Secure`, `SameSite=Lax`, ditambah token CSRF untuk semua aksi yang mengubah data.
- Batas laju (rate limit) pada login dan endpoint agen.
- Otorisasi dicek di server untuk setiap endpoint berdasarkan peran. Frontend hanya menyembunyikan tombol.
- **Akun demo ditandai `is_demo`.** Akun demo tidak bisa melihat detail laptop asli (hanya ringkasan) dan tidak bisa mengirim aksi ke perangkat yang bukan simulasi. Ada tes otomatis khusus untuk aturan ini.
- Secret (URL database, kunci sesi) hanya disimpan di environment variable Render dan GitHub Secrets, tidak pernah di repo.

## 10. Demo publik

- Perusahaan fiktif "PT Sinar Nusantara" dengan 40 PC simulasi di 4 divisi. Sebagian PC sengaja bermasalah (RAM penuh, disk hampir habis, offline), dan ada tiket campuran berbagai status.
- Halaman login menampilkan tiga tombol: "Masuk sebagai Karyawan", "Teknisi", dan "Admin".
- Data demo di-reset otomatis setiap malam supaya selalu rapi.
- Laptop pemilik tampil sebagai satu PC "asli", dengan label yang membedakannya dari PC simulasi.

## 11. Linux dan dokumentasi (bahan wawancara)

- `deploy/install-ubuntu.sh`: memasang Meja Bantu di Ubuntu Server dengan PostgreSQL, user sistem khusus, unit systemd, Nginx reverse proxy, firewall `ufw`, dan cron backup harian. Diuji di runner Ubuntu GitHub Actions.
- `docs/runbook.md`: langkah troubleshooting untuk kasus umum (agen offline, disk server penuh, database tidak terhubung, sertifikat kedaluwarsa).
- `docs/arsitektur.md`: diagram dan keputusan desain.
- README: GIF demo, link demo, akun demo, dan cara memasang agen.

## 12. Tahapan

| Tahap | Isi | Target |
|---|---|---|
| 1 | Login dan peran, tiket lengkap, agen (pendaftaran + heartbeat), dashboard PC real-time, simulator, demo live, CI/CD, keep-alive | ±2 minggu, dirilis lebih dulu |
| 2 | Aksi jarak jauh + audit log + paket diagnosis ke tiket | +1 minggu |
| 3 | Inventaris software/hardware, tes jaringan, notifikasi Telegram, ambang peringatan yang bisa diatur | +1 minggu |
| 4 | SLA dan eskalasi, basis pengetahuan, laporan bulanan (PDF/CSV), skrip instalasi Ubuntu + runbook lengkap | +1 minggu |

Setiap tahap ditutup dengan rilis (tag versi), demo diperbarui, dan entri di situs portofolio yuuarr.github.io/CV.

## 13. Diserahkan ke pembangun

- Struktur folder repo, nama endpoint, dan skema tabel yang rinci.
- Desain visual dashboard, dengan arah: rapi, padat informasi, dan terasa seperti tool kerja, bukan landing page.
- Perilaku simulator (seberapa sering PC "bermasalah"), selama demo terasa hidup.
- Nama repo: usulan `meja-bantu` di akun GitHub pemilik. Repo dibuat oleh pemilik.

## 14. Keputusan yang diambil Claude (silakan dicek)

- Hosting Render + Neon + keep-alive GitHub Actions, menggantikan VM sendiri.
- Go dengan `chi` + `pgx` + SQL manual, dan React untuk dashboard.
- Agen memakai koneksi keluar + long-poll, bukan server yang menghubungi PC.
- Akun demo dibatasi hanya untuk PC simulasi, dan laptop asli memakai mode privasi.
- Nama perusahaan fiktif "PT Sinar Nusantara" dengan 40 PC.
- Bahasa: antarmuka Indonesia, README Inggris.
