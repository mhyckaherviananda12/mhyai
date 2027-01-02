# MhyAi

Aplikasi Android yang menjalankan bot WhatsApp pribadi berisi AI. Bot hanya menjawab saat dipanggil, yaitu lewat perintah berawalan tanda seru, atau pesan berawalan MhyAi. Tag ke nomornya saja tidak dianggap memanggil.

Sesudah `!ai`, orang yang sama di obrolan yang sama bisa lanjut tanpa `!ai`, termasuk dengan VN yang dibalas VN. Sesinya tutup sendiri setelah 3 menit diam, atau lewat `!stop`. Di grup, pesan yang membalas atau menandai orang lain tidak ikut dijawab.

Kemampuan lain

- `!cari` dan pertanyaan tentang hal terbaru dijawab memakai umpan berita Bing dan Wikipedia, lengkap dengan tautan sumber
- `!cari foto` atau kalimat biasa seperti "cari 3 foto candi borobudur" dan "kirim logo UNY" mengirim foto asli dari Wikipedia dan Wikimedia Commons, paling banyak 5 sekaligus
- Obrolan diingat per orang di tiap obrolan, tersimpan di HP, dan dihapus dengan `!lupa`
- Membaca PDF, Word, Excel, PowerPoint, dan berkas teks
- Menonton video yang dikirim atau dibalas dengan `!ai jelasin video ini`, gambar beserta suaranya, paling besar 50 MB. Tautan YouTube publik juga bisa. Hasilnya bisa langsung diminta sebagai dokumen
- Tampilan Chat di dalam aplikasi untuk memantau. Balasan bot, ketikan sendiri, dan pesan perintah diberi nama berbeda. Bisa membalas, mengirim berkas, menarik pesan bot, dan melihat status. Tulisan chat disimpan di HP itu saja, sedangkan media baru diunduh saat diketuk. Pesan yang ditarik pengirimnya tetap terbaca di sini dengan tanda merah, tapi tidak dipakai bot sebagai ingatan. Foto profil diambil versi kecilnya, hanya untuk nama yang terlihat di layar. Media sekali lihat tidak dikirim WhatsApp ke perangkat tertaut, jadi yang tampil hanya tandanya
- Tugas dan jawaban panjang otomatis dikirim sebagai PDF. Di Pengaturan bisa diganti Word atau tetap teks, dan `di chat aja` berlaku untuk satu pertanyaan
- Rumus ditulis sebagai simbol di chat, digambar utuh di PDF, dan menjadi persamaan yang bisa diedit di Word
- Video dengan `!s` atau `!sgif` menjadi stiker bersuara, atau tanpa suara lewat `!s bisu`
- `!berkas`, `!surat`, atau kalimat seperti `!ai buatkan surat izin` menghasilkan PDF, sedangkan `!word` atau kalimat yang menyebut Word menghasilkan `.docx` yang bisa diedit dengan gaya judul, daftar, tabel, dan daftar isi bawaan Word. Sesudah dokumennya jadi, `jadikan word` atau `kirim pdfnya` mengganti bentuknya tanpa memakai AI. Foto yang dikirim di chat, gambar dari Wikimedia Commons beserta sumbernya, dan ilustrasi AI bisa dimasukkan ke dokumennya, misalnya `!word laporan praktikum, masukin foto tadi di bagian hasil`. Letaknya dipilih AI atau disebut penanya, dan gambarnya disimpan di HP paling lama 6 jam selama dokumennya masih bisa diubah. Gaya, kertas, huruf, spasi, margin, kolom, warna, sampul, daftar isi, dan nomor halaman mengikuti permintaan
- Berkas yang sudah ada bisa diubah jenisnya dengan membalasnya dan menulis "jadikan pdf", "jadikan word", atau "convert dokumen ini" (perintahnya `!ubah`). Word ke PDF dan PDF ke Word dikerjakan di HP tanpa AI, jadi isi, tabel, gambar, grafik, kepala dan kaki halamannya ikut dan tidak memakai jatah. Excel, CSV, berkas teks, dan foto juga bisa dijadikan PDF. PDF hasil scan dibaca ulang oleh AI, dan slide PowerPoint disusun ulang sebagai dokumen.
- Obrolan orang lain di tempat yang sama dipahami bila ditanya, dan `!rangkum` tanpa lampiran meringkas obrolan itu. Catatannya paling banyak 80 pesan selama 3 hari, disimpan di HP, dan bisa dimatikan di Pengaturan
- Reaksi loading paling banyak satu emoji untuk satu permintaan, hanya bila pengerjaannya lebih dari 3 detik. Di Pengaturan bisa dibuat bergerak pelan, paling banyak empat kali, atau dimatikan

Halaman Suara membuat suara tiruan yang diolah di HP dan dipanggil dengan namanya, misalnya `!budi halo`. Bentuk `!vn1` tetap bisa. Setiap suara cukup memakai satu berkas rekaman contoh minimal 10 detik. Perintahnya hanya bisa dipakai dari nomor bot sendiri dan nomor di daftar privat. Laju bicaranya mengikuti rekaman contoh tiap orang, lalu sedikit menyesuaikan isi kalimat. Tiap suara bisa diberi catatan gaya bicara yang diikuti AI saat menyusun isi pesan suara.

Nadanya mengikuti isi kalimat. AI memberi penanda `[marah]`, `[senang]`, `[kaget]`, `[sedih]`, `[lembut]`, atau `[biasa]`, yang juga bisa ditulis sendiri di pesannya. Suara biasa orangnya selalu jadi dasar, dan geserannya dikurangi sendiri bila suaranya mulai tidak mirip. Tiap frasa di antara dua tanda baca diucapkan sendiri lalu disambung dengan jeda yang mengikuti tanda baca, emosi, dan kebiasaan jeda orangnya. Contoh nada tiap emosi bisa ditambahkan di halaman Suara.

Suara bisa dibuat jauh lebih mirip sesudah pemiliknya membaca satu kalimat acak langsung di HP ini. Bacaannya dicek isinya oleh AI dan suaranya dicocokkan di HP, jadi suara orang yang tidak hadir tidak bisa dibuka. Mesinnya ZONOS3-Mini dari Zyphra (kode MIT, model Apache 2.0), diunduh sekali sekitar 1,1 GB, perlu HP 64 bit dengan RAM 6 GB ke atas, dan berjalan di proses terpisah. Bila gagal, pesannya dibuat mesin biasa. Contoh nada yang ditambahkan juga harus dari orang yang sama.

Mesin biasanya diunduh aplikasi saat pertama dipakai, yaitu Pocket TTS Indonesia dari anak10thn yang dibangun di atas Kyutai Pocket TTS (CC BY 4.0), dan WeSpeaker ResNet34-LM (CC BY 4.0).

Di Pengaturan ada dua mode. Publik menjawab semua orang. Privat hanya menjawab akun yang ditautkan dan nomor yang didaftarkan, jumlahnya bebas.

Susunan folder

- `go/engine` berisi mesin bot (pustaka whatsmeow) beserta ujinya
- `go/engine/huruf` berisi huruf untuk PDF, yaitu potongan Liberation Serif, Liberation Sans, Liberation Mono, dan Carlito, serta STIX Two untuk rumus, yang diganti namanya (SIL OFL 1.1)
- `app` berisi aplikasi Android
- `ci` berisi uji layar dan uji emulator

Model AI dipilih otomatis di `go/engine/models.go`. Sapaan pendek dijawab Groq, pertanyaan biasa dan isi pesan suara oleh Gemini Flash-Lite, dan soal susah dioper sendiri oleh Flash-Lite ke Gemini Flash. Model yang jatahnya habis diistirahatkan sampai terisi lagi. Batas permintaan tiap orang dalam sehari diatur di aplikasi.

Kunci Groq, Gemini, dan Cloudflare diisi di dalam aplikasi. Jangan pernah menaruhnya di repo ini.

Sambungan ke WhatsApp memakai jalur tidak resmi, jadi nomor yang dipakai bisa diblokir.
