# MhyAi

Aplikasi Android yang menjalankan bot WhatsApp pribadi berisi AI. Bot hanya menjawab saat dipanggil, yaitu lewat perintah berawalan tanda seru, atau pesan berawalan MhyAi. Tag ke nomornya saja tidak dianggap memanggil.

Sesudah `!ai`, orang yang sama di obrolan yang sama bisa lanjut tanpa `!ai`, termasuk dengan VN yang dibalas VN. Sesinya tutup sendiri setelah 3 menit diam, atau lewat `!stop`. Di grup, pesan yang membalas atau menandai orang lain tidak ikut dijawab.

Kemampuan lain

- `!cari` dan pertanyaan tentang hal terbaru dijawab memakai umpan berita Bing dan Wikipedia, lengkap dengan tautan sumber
- Obrolan diingat per orang di tiap obrolan, tersimpan di HP, dan dihapus dengan `!lupa`
- Membaca PDF, Word, Excel, PowerPoint, dan berkas teks
- Video dengan `!s` atau `!sgif` menjadi stiker bersuara, atau tanpa suara lewat `!s bisu`
- `!berkas`, `!surat`, atau kalimat seperti `!ai buatkan surat izin` menghasilkan PDF. Gaya, kertas, huruf, spasi, margin, kolom, warna, sampul, daftar isi, dan nomor halaman mengikuti permintaan
- Obrolan orang lain di tempat yang sama dipahami bila ditanya, dan `!rangkum` tanpa lampiran meringkas obrolan itu. Catatannya paling banyak 80 pesan selama 3 hari, disimpan di HP, dan bisa dimatikan di Pengaturan
- Reaksi loading berganti sesuai pekerjaan yang sedang dilakukan

Halaman Suara membuat suara tiruan yang diolah di HP dan dipanggil dengan namanya, misalnya `!budi halo`. Bentuk `!vn1` tetap bisa. Setiap suara cukup memakai satu berkas rekaman contoh minimal 10 detik. Perintahnya hanya bisa dipakai dari nomor bot sendiri dan nomor di daftar privat. Laju bicaranya mengikuti rekaman contoh tiap orang, lalu sedikit menyesuaikan isi kalimat. Tiap suara bisa diberi catatan gaya bicara yang diikuti AI saat menyusun isi pesan suara.

Ucapannya berekspresi mengikuti isi kalimat. AI memberi penanda `[marah]`, `[senang]`, `[kaget]`, `[sedih]`, `[lembut]`, `[biasa]`, serta bunyi `[ketawa]`, `[napas]`, dan `[terkesiap]`, yang juga bisa ditulis sendiri di pesannya. Nadanya diambil dari bagian rekaman yang emosinya paling dekat, lalu digeser secukupnya. Contoh emosi dan ketawa asli tiap orang bisa ditambahkan di halaman Suara. Contoh bunyi umumnya ada di `app/src/main/assets/bunyi`, sumbernya di `SUMBER.txt`.

Model suaranya diunduh aplikasi saat pertama dipakai, yaitu Pocket TTS Indonesia dari anak10thn yang dibangun di atas Kyutai Pocket TTS (CC BY 4.0), dan WeSpeaker ResNet34-LM (CC BY 4.0).

Di Pengaturan ada dua mode. Publik menjawab semua orang. Privat hanya menjawab akun yang ditautkan dan nomor yang didaftarkan, jumlahnya bebas.

Susunan folder

- `go/engine` berisi mesin bot (pustaka whatsmeow) beserta ujinya
- `go/engine/huruf` berisi huruf untuk PDF, yaitu potongan Liberation Serif, Liberation Sans, dan Carlito yang diganti namanya (SIL OFL 1.1)
- `app` berisi aplikasi Android
- `ci` berisi uji layar dan uji emulator

Kunci Groq, Gemini, dan Cloudflare diisi di dalam aplikasi. Jangan pernah menaruhnya di repo ini.

Sambungan ke WhatsApp memakai jalur tidak resmi, jadi nomor yang dipakai bisa diblokir.
