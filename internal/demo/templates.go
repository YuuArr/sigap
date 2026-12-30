package demo

import "github.com/YuuArr/meja-bantu/internal/tickets"

// templates are the problems demo employees report.
var templates = []tickets.NewTicket{
	{Title: "Laptop lemot sejak pagi", Body: "Membuka aplikasi apa pun lama sekali sejak dinyalakan tadi pagi.", Priority: "sedang", Category: "Perangkat keras"},
	{Title: "Tidak bisa print ke printer lantai 2", Body: "Dokumen masuk antrean tetapi tidak pernah keluar.", Priority: "sedang", Category: "Printer"},
	{Title: "WiFi kantor sering putus", Body: "Koneksi terputus beberapa menit sekali, terutama saat rapat daring.", Priority: "tinggi", Category: "Jaringan"},
	{Title: "Lupa kata sandi email kantor", Body: "Mohon bantu atur ulang kata sandi email saya.", Priority: "sedang", Category: "Akun"},
	{Title: "Drive C hampir penuh", Body: "Muncul peringatan penyimpanan hampir habis.", Priority: "tinggi", Category: "Perangkat keras"},
	{Title: "Excel menutup sendiri", Body: "Saat membuka berkas laporan bulanan, Excel langsung tertutup.", Priority: "tinggi", Category: "Aplikasi"},
	{Title: "Monitor kedua tidak terdeteksi", Body: "Layar tambahan tetap hitam walaupun kabel sudah dipasang ulang.", Priority: "rendah", Category: "Perangkat keras"},
	{Title: "Komputer restart sendiri", Body: "Sudah dua kali hari ini tiba-tiba mulai ulang saat bekerja.", Priority: "kritis", Category: "Perangkat keras"},
	{Title: "Tidak bisa masuk VPN", Body: "Muncul pesan gagal autentikasi saat bekerja dari rumah.", Priority: "tinggi", Category: "Jaringan"},
	{Title: "Suara tidak keluar saat rapat", Body: "Peserta rapat bisa mendengar saya, tetapi saya tidak mendengar mereka.", Priority: "sedang", Category: "Perangkat keras"},
	{Title: "Minta dipasang aplikasi desain", Body: "Saya perlu aplikasi desain untuk menyiapkan materi promosi.", Priority: "rendah", Category: "Aplikasi"},
	{Title: "Keyboard ada tombol yang macet", Body: "Tombol spasi dan huruf A sering tidak merespons.", Priority: "rendah", Category: "Perangkat keras"},
	{Title: "Folder bersama tidak bisa dibuka", Body: "Muncul pesan akses ditolak pada folder bersama divisi.", Priority: "tinggi", Category: "Jaringan"},
	{Title: "Email tidak bisa mengirim lampiran", Body: "Setiap mengirim berkas, email tertahan di kotak keluar.", Priority: "sedang", Category: "Aplikasi"},
	{Title: "Layar berkedip-kedip", Body: "Layar laptop berkedip terutama saat baterai dipakai.", Priority: "sedang", Category: "Perangkat keras"},
	{Title: "Peringatan antivirus terus muncul", Body: "Ada pemberitahuan berkas mencurigakan setiap komputer dinyalakan.", Priority: "kritis", Category: "Keamanan"},
	{Title: "Pembaruan Windows gagal", Body: "Pembaruan berhenti di tengah jalan lalu mengulang dari awal.", Priority: "rendah", Category: "Aplikasi"},
	{Title: "Baterai laptop cepat habis", Body: "Baterai penuh hanya bertahan sekitar satu jam.", Priority: "rendah", Category: "Perangkat keras"},
	{Title: "Scanner tidak terbaca", Body: "Hasil pindaian tidak muncul di komputer.", Priority: "sedang", Category: "Printer"},
	{Title: "Aplikasi absensi tidak bisa dibuka", Body: "Layar hanya putih setelah aplikasi absensi dijalankan.", Priority: "kritis", Category: "Aplikasi"},
}

// staffReplies is the comment on a seeded ticket, by status.
var staffReplies = map[string]string{
	"dikerjakan": "Sedang saya periksa. Mohon komputernya tetap menyala.",
	"menunggu":   "Saya perlu info tambahan: sejak kapan masalah ini muncul?",
	"selesai":    "Sudah diperbaiki. Silakan dicoba kembali.",
}
