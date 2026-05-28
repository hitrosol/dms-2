package main

import "encoding/json"

func demoDocs() []demoDoc {
	return []demoDoc{
		// ---- SOP: Proses Klaim Asuransi (draft, mermaid claim flow) ----
		{
			Title: "Proses Klaim Asuransi", Type: "sop",
			Creator: "rina.kusuma", TargetStatus: "draft",
			Body: doc(
				heading(1, "SOP Proses Klaim Asuransi"),
				heading(2, "Tujuan"),
				paraText("Memastikan setiap pengajuan klaim nasabah diproses secara akurat, adil, dan tepat waktu sesuai ketentuan polis."),
				heading(2, "Ruang Lingkup"),
				paraText("Berlaku untuk seluruh klaim produk asuransi jiwa dan kesehatan yang diajukan melalui kantor cabang maupun aplikasi agen."),
				heading(2, "Definisi"),
				bulletList(
					"Klaim: tuntutan resmi nasabah atas manfaat yang dijamin polis.",
					"Tertanggung: pihak yang atas dirinya pertanggungan diberikan.",
					"Surveyor: petugas yang melakukan investigasi atas klaim tertentu.",
				),
				heading(2, "Prosedur"),
				mermaid("demo-claim-flow", mermaidClaimFlow),
				orderedList(
					"Nasabah mengajukan klaim beserta dokumen pendukung.",
					"Petugas klaim memverifikasi kelengkapan dokumen dalam 1x24 jam.",
					"Bila dokumen kurang, petugas meminta kelengkapan kepada nasabah.",
					"Tim penilai melakukan investigasi dan penilaian klaim.",
					"Klaim yang valid diteruskan untuk persetujuan pembayaran.",
					"Dana manfaat ditransfer ke rekening nasabah maksimal 14 hari kerja.",
				),
				heading(2, "Dokumen Terkait"),
				bulletList(
					"Formulir Pengajuan Klaim",
					"Juknis Verifikasi Dokumen Klaim",
					"Kebijakan Anti-Fraud Klaim",
				),
			),
		},

		// ---- Kebijakan: Perlindungan Data Nasabah (approved) ----
		{
			Title: "Perlindungan Data Nasabah", Type: "kebijakan",
			Creator: "lina.marlina", TargetStatus: "approved",
			Body: doc(
				heading(1, "Kebijakan Perlindungan Data Nasabah"),
				heading(2, "Dasar Kebijakan"),
				paraText("Kebijakan ini disusun berdasarkan peraturan perlindungan data pribadi yang berlaku dan komitmen perusahaan menjaga kerahasiaan nasabah."),
				heading(2, "Ruang Lingkup"),
				paraText("Mencakup seluruh data pribadi nasabah yang dikumpulkan, disimpan, dan diproses oleh seluruh unit kerja."),
				heading(2, "Pernyataan Kebijakan"),
				bulletList(
					"Data nasabah hanya digunakan untuk tujuan yang sah dan telah disetujui.",
					"Akses data dibatasi berdasarkan prinsip kebutuhan (need-to-know).",
					"Setiap kebocoran data wajib dilaporkan dalam 1x24 jam.",
				),
				heading(2, "Tanggung Jawab"),
				paraText("Seluruh karyawan dan agen bertanggung jawab menjaga keamanan data nasabah yang mereka akses."),
				heading(2, "Sanksi"),
				paraText("Pelanggaran terhadap kebijakan ini dikenakan sanksi sesuai peraturan kepegawaian hingga proses hukum."),
			),
		},

		// ---- SOP: Akuisisi Nasabah Baru (maya.putri, approved, mermaid sales funnel) ----
		{
			Title: "Akuisisi Nasabah Baru", Type: "sop",
			Creator: "maya.putri", TargetStatus: "approved",
			Body: doc(
				heading(1, "SOP Akuisisi Nasabah Baru"),
				heading(2, "Tujuan"),
				paraText("Menetapkan prosedur standar bagi agen dalam melakukan pendekatan, kualifikasi, dan konversi prospek menjadi nasabah aktif guna mencapai target pertumbuhan portofolio polis."),
				heading(2, "Ruang Lingkup"),
				paraText("Berlaku untuk seluruh agen pemasaran dan staf kantor cabang yang menjalankan aktivitas prospekting serta penawaran produk asuransi jiwa dan kesehatan kepada calon nasabah."),
				heading(2, "Definisi"),
				bulletList(
					"Prospek: calon nasabah yang telah menunjukkan ketertarikan awal terhadap produk asuransi.",
					"SPAJ: Surat Permintaan Asuransi Jiwa, formulir permohonan pembukaan polis baru.",
					"Underwriting: proses evaluasi risiko calon tertanggung sebelum polis diterbitkan.",
					"Polis: dokumen kontrak antara perusahaan asuransi dan nasabah yang memuat hak dan kewajiban kedua pihak.",
				),
				heading(2, "Prosedur"),
				mermaid("demo-sales-funnel", mermaidSalesFunnel),
				orderedList(
					"Agen mengidentifikasi prospek dari referensi, media sosial, atau kegiatan pameran.",
					"Agen melakukan kualifikasi kebutuhan melalui percakapan awal dan analisis profil finansial calon nasabah.",
					"Agen menyiapkan dan mempresentasikan penawaran produk yang sesuai dengan profil risiko dan kemampuan bayar prospek.",
					"Jika prospek tertarik, agen mendampingi pengisian Formulir SPAJ dan mengumpulkan dokumen pendukung (KTP, KK, rekening koran).",
					"Berkas SPAJ beserta dokumen pendukung diserahkan kepada tim Underwriting untuk evaluasi.",
					"Setelah persetujuan Underwriting, polis diterbitkan dan diserahkan kepada nasabah disertai penjelasan manfaat.",
					"Agen mencatat data nasabah baru ke dalam sistem CRM dan menjadwalkan kunjungan lanjutan dalam 30 hari.",
				),
				heading(2, "Dokumen Terkait"),
				bulletList(
					"Formulir SPAJ",
					"Juknis Pengisian Form SPAJ",
					"SOP Follow-up Prospek",
					"Kebijakan Komisi Agen",
				),
			),
		},

		// ---- SOP: Follow-up Prospek (eko.prasetyo, pending_approval) ----
		{
			Title: "Follow-up Prospek", Type: "sop",
			Creator: "eko.prasetyo", TargetStatus: "pending_approval",
			Body: doc(
				heading(1, "SOP Follow-up Prospek"),
				heading(2, "Tujuan"),
				paraText("Memastikan setiap prospek yang belum mengambil keputusan ditindaklanjuti secara terstruktur dan konsisten sehingga peluang konversi menjadi nasabah aktif dapat dimaksimalkan."),
				heading(2, "Ruang Lingkup"),
				paraText("Berlaku untuk seluruh agen pemasaran yang menangani prospek dengan status belum memutuskan (undecided) dalam sistem manajemen prospek perusahaan."),
				heading(2, "Definisi"),
				bulletList(
					"Prospek Hangat: calon nasabah yang telah menerima penawaran dan menunjukkan minat tetapi belum mengisi SPAJ.",
					"Nurturing: serangkaian komunikasi terencana untuk menjaga keterlibatan prospek.",
					"Pipeline: daftar prospek aktif beserta tahapan proses yang sedang berjalan.",
				),
				heading(2, "Prosedur"),
				orderedList(
					"Agen mengidentifikasi prospek yang tidak merespons penawaran awal dalam waktu 3 hari kerja.",
					"Agen menghubungi prospek melalui telepon atau pesan singkat untuk menanyakan hambatan dan keberatan.",
					"Jika prospek membutuhkan informasi tambahan, agen mempersiapkan materi perbandingan produk yang relevan.",
					"Agen menjadwalkan pertemuan lanjutan (tatap muka atau daring) dan mencatat janji di sistem CRM.",
					"Pada pertemuan lanjutan, agen menanggapi keberatan secara spesifik dan menawarkan ilustrasi manfaat yang disesuaikan.",
					"Jika prospek masih belum memutuskan setelah tiga kali kontak, agen menetapkan status 'nurturing jangka panjang' dan mengirimkan konten edukasi berkala.",
					"Setiap interaksi dicatat dalam sistem CRM disertai catatan ringkas dan rencana tindak lanjut berikutnya.",
				),
				heading(2, "Dokumen Terkait"),
				bulletList(
					"SOP Akuisisi Nasabah Baru",
					"Formulir Catatan Kunjungan Agen",
					"Template Materi Nurturing",
				),
			),
		},

		// ---- SOP: Underwriting Polis (fajar.nugroho, draft) ----
		{
			Title: "Underwriting Polis", Type: "sop",
			Creator: "fajar.nugroho", TargetStatus: "draft",
			Body: doc(
				heading(1, "SOP Underwriting Polis"),
				heading(2, "Tujuan"),
				paraText("Menetapkan prosedur evaluasi risiko calon tertanggung secara konsisten, objektif, dan sesuai panduan teknis underwriting, guna memastikan polis yang diterbitkan menguntungkan bagi nasabah dan berkelanjutan bagi perusahaan."),
				heading(2, "Ruang Lingkup"),
				paraText("Berlaku untuk seluruh proses evaluasi permohonan asuransi jiwa individu yang masuk melalui jalur agen maupun kantor cabang, termasuk permohonan dengan uang pertanggungan di atas batas standar yang memerlukan pemeriksaan medis tambahan."),
				heading(2, "Definisi"),
				bulletList(
					"Uang Pertanggungan (UP): nilai nominal manfaat kematian yang dijamin polis.",
					"Risiko Standar: profil calon tertanggung yang memenuhi kriteria akseptasi tanpa pengecualian.",
					"Risiko Substandar: profil yang masih dapat diasuransikan namun memerlukan premi lebih tinggi atau pengecualian manfaat tertentu.",
					"Declination: penolakan permohonan karena risiko dinilai tidak dapat diasuransikan.",
					"Pemeriksaan Medis: serangkaian tes kesehatan yang dipersyaratkan berdasarkan usia dan UP.",
				),
				heading(2, "Prosedur"),
				orderedList(
					"Underwriter menerima berkas SPAJ beserta dokumen pendukung dari agen atau staf cabang.",
					"Underwriter memverifikasi kelengkapan dokumen dalam 1 hari kerja; berkas tidak lengkap dikembalikan dengan catatan.",
					"Underwriter menilai profil kesehatan, riwayat medis, pekerjaan, hobi, dan kebiasaan hidup calon tertanggung.",
					"Jika UP melebihi batas otomatis, underwriter mewajibkan pemeriksaan medis dan memilih klinik rekanan terdekat.",
					"Berdasarkan hasil evaluasi, underwriter menentukan klasifikasi risiko: standar, substandar (dengan loading premi atau pengecualian), atau declination.",
					"Keputusan underwriting didokumentasikan dalam sistem dan dikomunikasikan kepada agen dalam 5 hari kerja.",
					"Polis dengan status disetujui diterbitkan oleh bagian administrasi polis dan dikirimkan kepada nasabah.",
				),
				heading(2, "Dokumen Terkait"),
				bulletList(
					"Panduan Akseptasi Underwriting",
					"Tabel Batas Pemeriksaan Medis",
					"Formulir SPAJ",
					"Kebijakan Retensi Dokumen Polis",
				),
			),
		},

		// ---- Kebijakan: Anti-Fraud Klaim (rina.kusuma, in_review) ----
		{
			Title: "Anti-Fraud Klaim", Type: "kebijakan",
			Creator: "rina.kusuma", TargetStatus: "in_review",
			Body: doc(
				heading(1, "Kebijakan Anti-Fraud Klaim"),
				heading(2, "Dasar Kebijakan"),
				paraText("Kebijakan ini disusun berdasarkan komitmen perusahaan terhadap integritas proses klaim, regulasi OJK mengenai tata kelola perusahaan asuransi, serta standar industri asuransi internasional dalam pencegahan fraud."),
				heading(2, "Ruang Lingkup"),
				paraText("Berlaku untuk semua pengajuan klaim produk asuransi jiwa, kesehatan, dan kecelakaan diri, mencakup seluruh tahapan mulai dari penerimaan dokumen hingga pembayaran manfaat."),
				heading(2, "Pernyataan Kebijakan"),
				bulletList(
					"Setiap klaim wajib diverifikasi keaslian dokumen pendukungnya melalui mekanisme cross-check internal dan eksternal.",
					"Klaim dengan indikasi manipulasi, dokumen palsu, atau penyalahgunaan polis akan dilimpahkan kepada tim investigasi khusus.",
					"Perusahaan berhak menolak klaim dan membatalkan polis apabila terbukti terdapat unsur penipuan.",
					"Seluruh karyawan wajib melaporkan dugaan fraud melalui saluran whistleblowing yang telah disediakan.",
					"Informasi terkait investigasi fraud bersifat rahasia dan hanya dapat diakses oleh pihak yang berwenang.",
				),
				heading(2, "Tanggung Jawab"),
				paraText("Divisi Klaim bertanggung jawab atas deteksi dini indikasi fraud. Unit Kepatuhan dan tim investigasi bertugas melakukan pendalaman dan pelaporan kepada otoritas terkait apabila diperlukan."),
				heading(2, "Sanksi"),
				paraText("Karyawan yang terbukti terlibat dalam fraud klaim akan dikenakan sanksi disiplin berat hingga pemutusan hubungan kerja dan proses hukum pidana. Nasabah yang terbukti melakukan klaim palsu akan masuk daftar hitam dan polis dibatalkan tanpa pengembalian premi."),
			),
		},

		// ---- Kebijakan: Komisi Agen (maya.putri, draft) ----
		{
			Title: "Komisi Agen", Type: "kebijakan",
			Creator: "maya.putri", TargetStatus: "draft",
			Body: doc(
				heading(1, "Kebijakan Komisi Agen"),
				heading(2, "Dasar Kebijakan"),
				paraText("Kebijakan komisi agen disusun untuk menjamin kepastian remunerasi yang adil dan transparan bagi seluruh agen dalam mendistribusikan produk asuransi, selaras dengan ketentuan OJK serta strategi pertumbuhan bisnis perusahaan."),
				heading(2, "Ruang Lingkup"),
				paraText("Berlaku untuk seluruh agen individu dan agen korporat yang telah memiliki perjanjian keagenan resmi dengan perusahaan, mencakup komisi akuisisi, komisi renewal, dan bonus kinerja."),
				heading(2, "Pernyataan Kebijakan"),
				bulletList(
					"Komisi akuisisi dibayarkan kepada agen pada bulan berikutnya setelah premi pertama nasabah diterima dan polis diterbitkan.",
					"Besaran komisi ditentukan berdasarkan jenis produk, besaran premi, dan tier kinerja agen.",
					"Komisi renewal dibayarkan setiap tahun selama nasabah mempertahankan polis aktif, dengan tarif yang menurun sesuai tahun polis.",
					"Agen yang memenuhi target triwulanan berhak atas bonus kinerja sesuai tabel bonus yang berlaku.",
					"Komisi tidak dibayarkan apabila polis dibatalkan dalam masa freiloop (14 hari) atau terjadi klaim fraud.",
				),
				heading(2, "Tanggung Jawab"),
				paraText("Departemen Keuangan bertanggung jawab atas perhitungan dan pencairan komisi tepat waktu. Divisi Pemasaran memastikan bahwa tabel komisi dan target dikomunikasikan kepada agen sebelum awal periode."),
				heading(2, "Sanksi"),
				paraText("Manipulasi data produksi untuk mendapatkan komisi yang tidak semestinya akan mengakibatkan pencabutan lisensi keagenan dan penagihan kembali komisi yang telah dibayarkan."),
			),
		},

		// ---- Kebijakan: Retensi Dokumen Polis (fajar.nugroho, draft) ----
		{
			Title: "Retensi Dokumen Polis", Type: "kebijakan",
			Creator: "fajar.nugroho", TargetStatus: "draft",
			Body: doc(
				heading(1, "Kebijakan Retensi Dokumen Polis"),
				heading(2, "Dasar Kebijakan"),
				paraText("Kebijakan ini mengacu pada regulasi OJK, ketentuan perpajakan, dan kebutuhan operasional perusahaan terkait penyimpanan serta pemusnahan dokumen polis dan berkas klaim."),
				heading(2, "Ruang Lingkup"),
				paraText("Mencakup semua dokumen fisik dan elektronik yang berkaitan dengan polis asuransi, berkas klaim, laporan underwriting, dan korespondensi nasabah di seluruh kantor cabang dan pusat."),
				heading(2, "Pernyataan Kebijakan"),
				bulletList(
					"Dokumen polis aktif disimpan dalam sistem dokumen manajemen selama masa berlaku polis ditambah 10 tahun setelah polis berakhir.",
					"Berkas klaim yang telah diselesaikan disimpan minimal 10 tahun terhitung sejak tanggal pembayaran terakhir.",
					"Dokumen asli (hardcopy) disimpan di ruang arsip bersertifikasi yang terlindung dari bencana kebakaran dan banjir.",
					"Digitalisasi dokumen wajib dilakukan dalam 30 hari setelah dokumen diterima, menggunakan standar resolusi dan format yang ditetapkan.",
					"Pemusnahan dokumen yang telah melampaui masa retensi harus mendapat persetujuan Kepala Divisi dan didokumentasikan dalam berita acara pemusnahan.",
				),
				heading(2, "Tanggung Jawab"),
				paraText("Divisi Administrasi Polis bertanggung jawab atas pengelolaan dan pemantauan masa retensi dokumen. Divisi IT memastikan ketersediaan sistem penyimpanan digital yang aman dan terpulihkan."),
				heading(2, "Sanksi"),
				paraText("Pemusnahan dokumen sebelum batas waktu retensi atau tanpa prosedur yang semestinya dikenakan sanksi administratif dan dapat berimplikasi hukum bagi penanggung jawab dokumen tersebut."),
			),
		},

		// ---- Juknis: Pengisian Form SPAJ (eko.prasetyo, approved) ----
		{
			Title: "Pengisian Form SPAJ", Type: "juknis",
			Creator: "eko.prasetyo", TargetStatus: "approved",
			Body: doc(
				heading(1, "Juknis Pengisian Form SPAJ"),
				heading(2, "Pendahuluan"),
				paraText("Petunjuk teknis ini memberikan panduan langkah demi langkah kepada agen dalam membantu calon nasabah mengisi Surat Permintaan Asuransi Jiwa (SPAJ) secara lengkap, akurat, dan sesuai ketentuan underwriting, sehingga proses permohonan polis dapat berjalan tanpa hambatan."),
				heading(2, "Persiapan"),
				bulletList(
					"Siapkan formulir SPAJ versi terbaru (dapatkan dari portal keagenan atau kantor cabang).",
					"Pastikan calon nasabah membawa dokumen identitas asli: KTP/Paspor, Kartu Keluarga, dan dokumen pendukung lain sesuai produk.",
					"Sediakan kalkulator ilustrasi premi dari aplikasi agen untuk menunjukkan proyeksi manfaat secara real-time.",
					"Pastikan koneksi internet tersedia jika pengisian dilakukan via SPAJ digital (e-SPAJ).",
				),
				heading(2, "Langkah-langkah"),
				orderedList(
					"Buka formulir SPAJ dan bacakan pernyataan persetujuan pengumpulan data kepada calon nasabah sebelum mulai.",
					"Isi bagian A (Data Pemegang Polis): nama lengkap sesuai KTP, nomor identitas, tanggal lahir, alamat lengkap, pekerjaan, dan nomor telepon.",
					"Isi bagian B (Data Tertanggung) jika berbeda dari pemegang polis, termasuk hubungan dengan pemegang polis.",
					"Isi bagian C (Produk dan Manfaat): pilih produk utama, uang pertanggungan, masa pertanggungan, dan rider tambahan yang diinginkan.",
					"Isi bagian D (Riwayat Kesehatan) dengan jujur; ingatkan calon nasabah bahwa penyembunyian kondisi medis dapat berakibat pembatalan klaim di kemudian hari.",
					"Minta calon nasabah membubuhkan tanda tangan di setiap halaman yang disyaratkan dan pada kolom pernyataan di halaman terakhir.",
					"Periksa kembali seluruh isian sebelum menyerahkan berkas; pastikan tidak ada kolom wajib yang kosong.",
					"Serahkan berkas lengkap kepada tim Underwriting beserta salinan dokumen identitas yang telah dilegalisir.",
				),
				heading(2, "Catatan Penting"),
				paraText("Agen tidak diperkenankan mengisi kolom riwayat kesehatan atas nama nasabah tanpa sepengetahuan dan persetujuan tertulis nasabah. Formulir yang tidak lengkap atau memiliki tanda bekas dihapus/dikoreksi tanpa paraf nasabah akan dikembalikan dan memperlambat proses penerbitan polis."),
			),
		},

		// ---- Juknis: Verifikasi Dokumen Klaim (rina.kusuma, pending_approval) ----
		{
			Title: "Verifikasi Dokumen Klaim", Type: "juknis",
			Creator: "rina.kusuma", TargetStatus: "pending_approval",
			Body: doc(
				heading(1, "Juknis Verifikasi Dokumen Klaim"),
				heading(2, "Pendahuluan"),
				paraText("Petunjuk teknis ini menjelaskan tata cara pemeriksaan dokumen klaim yang diterima dari nasabah, mencakup pemeriksaan keaslian, kelengkapan, dan konsistensi dokumen sebelum klaim diteruskan ke tahap penilai klaim."),
				heading(2, "Persiapan"),
				bulletList(
					"Pastikan akses ke sistem administrasi polis untuk verifikasi data nasabah dan status polis.",
					"Sediakan daftar dokumen minimum yang disyaratkan untuk masing-masing jenis klaim (kematian, rawat inap, kecelakaan).",
					"Gunakan sinar ultraviolet dan kaca pembesar untuk memeriksa keaslian dokumen medis dan surat keterangan resmi.",
					"Siapkan formulir Laporan Hasil Verifikasi Dokumen.",
				),
				heading(2, "Langkah-langkah"),
				orderedList(
					"Terima berkas klaim dan stempel tanggal penerimaan pada halaman pertama berkas.",
					"Cocokkan identitas pemohon dengan data pemegang polis di sistem; pastikan nomor polis, nama, dan tanggal lahir sesuai.",
					"Periksa masa berlaku polis pada tanggal kejadian yang diklaim; polis yang lewat jatuh tempo atau dalam masa tunggu tidak dapat diproses.",
					"Verifikasi dokumen medis (surat keterangan dokter, rekam medis, hasil laboratorium) dengan memanggil fasilitas kesehatan terkait jika diperlukan.",
					"Periksa sertifikat kematian (untuk klaim jiwa) atau laporan kepolisian (untuk klaim kecelakaan) melalui saluran resmi.",
					"Catat hasil verifikasi setiap dokumen dalam formulir Laporan Hasil Verifikasi: lengkap/tidak lengkap, asli/duplikat, konsisten/tidak konsisten.",
					"Jika dokumen lengkap dan valid, teruskan berkas ke penilai klaim dengan tanda tangan verifikator.",
					"Jika ada kekurangan, kirimkan surat permintaan kelengkapan kepada nasabah dengan batas waktu 14 hari.",
				),
				heading(2, "Catatan Penting"),
				paraText("Verifikator tidak berwenang memutuskan diterima atau ditolaknya klaim; tugas verifikator hanya memastikan kelengkapan dan keaslian dokumen. Seluruh berkas asli disimpan di ruang arsip klaim dan tidak boleh difotokopi tanpa izin manajer klaim."),
			),
		},

		// ---- Juknis: Penggunaan Aplikasi Agen (maya.putri, draft) ----
		{
			Title: "Penggunaan Aplikasi Agen", Type: "juknis",
			Creator: "maya.putri", TargetStatus: "draft",
			Body: doc(
				heading(1, "Juknis Penggunaan Aplikasi Agen"),
				heading(2, "Pendahuluan"),
				paraText("Aplikasi Agen adalah platform mobile dan web yang memungkinkan agen mengelola prospek, membuat ilustrasi premi, mengajukan SPAJ secara digital, memantau status polis nasabah, dan mengakses laporan komisi secara real-time. Petunjuk teknis ini menjelaskan cara penggunaan fitur-fitur utama aplikasi."),
				heading(2, "Persiapan"),
				bulletList(
					"Unduh Aplikasi Agen dari Google Play Store atau Apple App Store, atau akses melalui browser di portal.asuransinusantara.id.",
					"Login menggunakan nomor agen dan kata sandi yang diberikan saat orientasi keagenan.",
					"Aktifkan notifikasi push untuk menerima pemberitahuan status polis dan pembayaran komisi.",
					"Pastikan perangkat menggunakan sistem operasi Android 10+ atau iOS 14+ untuk performa optimal.",
				),
				heading(2, "Langkah-langkah"),
				orderedList(
					"Login dan navigasi ke menu Prospek untuk menambahkan calon nasabah baru; isi nama, nomor telepon, dan sumber kontak.",
					"Gunakan fitur Kalkulator Ilustrasi untuk mensimulasikan manfaat dan premi berdasarkan usia, UP, dan jenis produk yang dipilih.",
					"Untuk mengajukan SPAJ digital, pilih prospek dari daftar, klik 'Ajukan SPAJ', dan isi formulir sesuai panduan di Juknis Pengisian Form SPAJ.",
					"Lampirkan foto dokumen identitas dan dokumen pendukung langsung dari kamera perangkat atau galeri foto.",
					"Pantau status pengajuan polis melalui menu Aktivitas; notifikasi otomatis dikirimkan pada setiap perubahan status.",
					"Akses menu Laporan untuk melihat ringkasan produksi bulanan, estimasi komisi, dan perbandingan kinerja terhadap target.",
					"Untuk keluhan atau gangguan teknis, hubungi helpdesk keagenan melalui menu Bantuan di aplikasi.",
				),
				heading(2, "Catatan Penting"),
				paraText("Akses aplikasi menggunakan perangkat pribadi yang aman dan tidak berbagi kata sandi dengan pihak lain. Data nasabah yang ditampilkan di aplikasi bersifat rahasia dan tidak boleh di-screenshot untuk disebarluaskan. Agen wajib memperbarui aplikasi ke versi terbaru setiap kali ada pembaruan yang dirilis."),
			),
		},

		// ---- Juknis: Perhitungan Premi (lina.marlina, draft, mermaid premium calc + table) ----
		{
			Title: "Perhitungan Premi", Type: "juknis",
			Creator: "lina.marlina", TargetStatus: "draft",
			Body: doc(
				heading(1, "Juknis Perhitungan Premi"),
				heading(2, "Pendahuluan"),
				paraText("Petunjuk teknis ini menjelaskan metode dan komponen yang digunakan untuk menghitung premi asuransi jiwa individu, termasuk penerapan faktor risiko, faktor usia, masa pertanggungan, dan biaya-biaya polis. Pemahaman atas mekanisme ini penting bagi underwriter dan agen agar dapat menjelaskan komponen biaya kepada nasabah secara transparan."),
				heading(2, "Persiapan"),
				bulletList(
					"Siapkan data tertanggung: tanggal lahir, jenis kelamin, kondisi kesehatan, pekerjaan, dan hobi berisiko tinggi.",
					"Tentukan produk asuransi yang dimohon beserta uang pertanggungan dan masa pertanggungan.",
					"Akses tabel tarif premi terbaru dari portal underwriting internal (berlaku per tahun takwim).",
					"Siapkan kalkulator premi di sistem administrasi polis atau gunakan template spreadsheet resmi.",
				),
				heading(2, "Langkah-langkah"),
				mermaid("demo-premium-calc", mermaidPremiumCalc),
				orderedList(
					"Tentukan kelas risiko tertanggung berdasarkan profil kesehatan dan pekerjaan: Rendah, Sedang, atau Tinggi.",
					"Ambil tarif dasar per tahun sesuai kelas risiko dari tabel tarif yang berlaku.",
					"Terapkan faktor usia: kalikan tarif dasar dengan faktor usia yang sesuai pada rentang usia tertanggung.",
					"Terapkan faktor masa pertanggungan: premi tahunan dikalikan faktor diskon/surcharge sesuai durasi polis.",
					"Jumlahkan biaya polis (biaya administrasi, biaya akuisisi awal) ke premi murni untuk mendapatkan premi final.",
					"Dokumentasikan rincian perhitungan dalam formulir Lembar Kalkulasi Premi dan lampirkan dalam berkas underwriting.",
				),
				heading(2, "Catatan Penting"),
				para(
					boldText("Tabel Tarif Dasar dan Faktor Usia (Referensi Cepat):"),
				),
				table(
					tableRow(tableHeaderCell("Kelas Risiko"), tableHeaderCell("Tarif Dasar / Tahun"), tableHeaderCell("Faktor Usia 18-35"), tableHeaderCell("Faktor Usia 36-50"), tableHeaderCell("Faktor Usia 51-60")),
					tableRow(tableCell("Rendah"), tableCell("Rp 1.200.000"), tableCell("1,0"), tableCell("1,3"), tableCell("1,7")),
					tableRow(tableCell("Sedang"), tableCell("Rp 1.800.000"), tableCell("1,0"), tableCell("1,4"), tableCell("1,9")),
					tableRow(tableCell("Tinggi"), tableCell("Rp 2.500.000"), tableCell("1,0"), tableCell("1,5"), tableCell("2,2")),
				),
				paraText("Tarif di atas berlaku untuk uang pertanggungan Rp 500.000.000. Untuk UP di atas batas tersebut, terapkan faktor multipler sesuai panduan akseptasi underwriting. Perhitungan premi final yang telah divalidasi oleh underwriter bersifat mengikat dan tidak dapat diubah tanpa persetujuan Kepala Divisi Underwriting."),
			),
		},
	}
}

// demoDoc defines a single document to seed.
type demoDoc struct {
	Title        string
	Type         string          // "sop" | "kebijakan" | "juknis"
	Creator      string          // drafter username (created_by + draft->in_review actor)
	TargetStatus string          // "draft" | "in_review" | "pending_approval" | "approved"
	Body         json.RawMessage // built via tiptap.go helpers
}
