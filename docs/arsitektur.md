# Arsitektur Sigap (tahap 1)

## Diagram

```
 PC Windows (agen .exe)         Render (gratis)                      Neon (gratis)
 +-------------------+  HTTPS  +-------------------------------+   +------------+
 | kumpulkan metrik  | ------> | Go: REST API + WebSocket      |-->| PostgreSQL |
 | kirim heartbeat   |         | + dashboard React (embed)     |   +------------+
 +-------------------+         | + simulator PC demo           |
                               +-------------------------------+
                                       ^  HTTPS + WebSocket
                                Browser teknisi / karyawan / admin
```

## Komponen

| Lokasi | Isi |
|---|---|
| `cmd/server` | Menyatukan konfigurasi, database, router, hub, dan pekerjaan latar |
| `internal/auth` | Sandi argon2id, sesi cookie, CSRF, peran, batas laju |
| `internal/tickets` | Tiket, komentar, riwayat |
| `internal/devices` | Perangkat, metrik, status, penyapu offline |
| `internal/agentapi` | Token pendaftaran, pendaftaran agen, heartbeat |
| `internal/realtime` | Hub WebSocket; setiap event punya daftar penerima |
| `internal/demo` | Seed, simulator, reset malam |
| `internal/activity` | Menentukan apakah aplikasi sedang dipakai |
| `internal/audit` | Catatan audit |
| `internal/db` | Pool `pgx` dan migrasi `goose` |
| `cmd/agent`, `agent/` | Agen: kumpulkan data, saring privasi, kirim |
| `web/` | Dashboard React, di-embed lewat `go:embed` |

## Protokol agen

Agen hanya membuat koneksi keluar. Tidak ada port yang dibuka di PC.

1. **Pendaftaran:** `POST /agent/enroll` berisi `token`, `hostnameAlias`,
   `division`. Jawabannya `201` dengan `deviceId` dan `agentKey`. Server hanya
   menyimpan hash kunci. Satu token mendaftarkan satu PC: token langsung
   ditandai terpakai, dan admin bisa mencabut token yang belum dipakai di
   `/admin/token`.
2. **Heartbeat:** `POST /agent/heartbeat` setiap 60 detik dengan header
   `Authorization: Bearer <agentKey>`. Isinya `osVersion`, `ipLocal`, `cpuPct`,
   `ramPct`, `ramTotalMb`, `disks`, `uptimeS`, `startupCount`, `services`.
   Jawabannya `204`.

Batasan: isi permintaan maksimal 64 KB, data tidak masuk akal ditolak dengan
`400` tanpa disimpan, dan jumlah permintaan per menit dibatasi. Kalau gagal,
agen mundur bertahap sampai 5 menit.

Status perangkat: `offline` kalau heartbeat terakhir lebih dari 3 menit,
`peringatan` kalau RAM atau salah satu drive 90% ke atas, selain itu `online`.

Tahap 1 tidak punya aksi jarak jauh. Server tidak bisa menyuruh agen menjalankan apa pun.

## Aturan isolasi demo

- Akun demo (`is_demo`) hanya melihat ringkasan (nama dan status) perangkat
  asli, tanpa detail atau metrik.
- Akun demo hanya melihat dan mengubah tiket demo.
- Akun demo tidak bisa membuat, melihat, atau mencabut token pendaftaran.
- Akun asli hanya melihat perangkat yang bukan simulasi, dan tidak menerima
  event demo yang bukan haknya.
- Aturan yang sama berlaku untuk event WebSocket.
- Reset jam 03:00 WIB membangun ulang data demo dalam satu transaksi. Data asli
  dan log audit tidak disentuh.

Semua aturan dicek di server dan punya tes.

## Pilihan karena paket gratis

- **Render** tidur setelah 15 menit tanpa permintaan. GitHub Actions memanggil
  `/livez` setiap 10 menit. Paket gratis Render memberi 750 jam instance per
  bulan per akun; satu layanan yang selalu bangun memakai sekitar 720-744 jam,
  jadi jangan jalankan layanan gratis lain di akun yang sama.
- GitHub mematikan workflow terjadwal (keep-alive) kalau repo tidak ada
  aktivitas selama 60 hari. Setelah itu Render kembali tidur sampai ada
  pengunjung; aktifkan lagi di tab **Actions**.
- **Neon** menidurkan komputasinya kalau tidak ada query. Karena itu `/livez`
  (dipakai health check Render dan keep-alive) tidak menyentuh database.
  `/healthz` tetap mengecek database untuk diagnosis manual.
- **Simulator dan penyapu offline** hanya bekerja saat ada browser tersambung
  atau ada permintaan dari pengguna yang sudah masuk dalam 15 menit terakhir.
  Permintaan anonim, `/livez`, dan agen tidak dihitung. WebSocket ditutup
  server setelah 30 menit lalu tersambung ulang (sesi diperiksa lagi), setiap
  akun paling banyak 5 socket, dan tab yang tersembunyi lebih dari 5 menit
  melepas socket-nya. Saat bangun, semua PC
  simulasi yang menyala langsung mengirim heartbeat lagi.
- Agen asli tetap mengirim heartbeat setiap menit, jadi selama laptop asli
  menyala Neon tidak pernah tidur dan jatah komputasinya terus terpakai. Cek
  pemakaian di dashboard Neon setiap minggu setelah peluncuran; kalau mendekati
  batas, matikan layanan agen saat tidak perlu.
- Koneksi database didaur ulang dan diperiksa, karena Neon memutus koneksi yang menganggur.

## Penyimpanan data

| Data | Disimpan |
|---|---|
| Metrik perangkat | 7 hari |
| Sesi login | sampai kedaluwarsa (7 hari) |
| Data demo | dibangun ulang setiap malam |
| Log audit akun demo (termasuk tiket simulasi) | 7 hari |
| Tiket, komentar, pengguna, perangkat asli, log audit akun asli | tidak dihapus otomatis |

Pembersihan berjalan saat server mulai dan setiap hari pukul 03:30 WIB. Kalau
server sedang tidur pada pukul 03:00, reset demo dikerjakan saat server menyala
lagi (bila data demo sudah lebih dari 24 jam).

## Build dan deploy

`Dockerfile` bertahap: Node membangun dashboard, Go membangun server dengan
dashboard di dalamnya, lalu hasilnya ditaruh di image distroless tanpa root.
CI menjalankan tes Go (dengan PostgreSQL), tes web, Playwright, dan cross-build
agen Windows. Tag `v*` merilis agen beserta SHA-256.
