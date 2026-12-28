# MhyAi

Aplikasi Android yang menjalankan bot WhatsApp pribadi berisi AI. Bot hanya menjawab saat dipanggil, yaitu lewat perintah berawalan tanda seru, atau pesan berawalan MhyAi. Tag ke nomornya saja tidak dianggap memanggil.

Sesudah `!ai`, orang yang sama di obrolan yang sama bisa lanjut tanpa `!ai`, termasuk dengan VN yang dibalas VN. Sesinya tutup sendiri setelah 3 menit diam, atau lewat `!stop`. Di grup, pesan yang membalas atau menandai orang lain tidak ikut dijawab.

Kemampuan lain

- `!cari` dan pertanyaan tentang hal terbaru dijawab memakai umpan berita Bing dan Wikipedia, lengkap dengan tautan sumber
- Obrolan diingat per orang di tiap obrolan, tersimpan di HP, dan dihapus dengan `!lupa`
- Membaca PDF, Word, Excel, PowerPoint, dan berkas teks
- `!berkas`, `!surat`, atau kalimat seperti `!ai buatkan surat izin` menghasilkan PDF

Halaman Suara membuat `!vn1`, `!vn2`, dan seterusnya dari suara tiruan yang diolah di HP. Setiap suara perlu dua berkas dari orang yang sama, yaitu contoh suara bebas dan rekaman membaca naskah persetujuan yang berisi kalimat acak. Kata-katanya dicek, lalu pembicara kedua berkas dicocokkan. Perintahnya hanya bisa dipakai dari nomor bot sendiri.

Model suaranya diunduh aplikasi saat pertama dipakai, yaitu Pocket TTS Indonesia dari anak10thn yang dibangun di atas Kyutai Pocket TTS (CC BY 4.0), dan WeSpeaker ResNet34-LM (CC BY 4.0).

Di Pengaturan ada dua mode. Publik menjawab semua orang. Privat hanya menjawab akun yang ditautkan dan nomor yang didaftarkan, jumlahnya bebas.

Susunan folder

- `go/engine` berisi mesin bot (pustaka whatsmeow) beserta ujinya
- `app` berisi aplikasi Android
- `ci` berisi uji layar dan uji emulator

Kunci Groq, Gemini, dan Cloudflare diisi di dalam aplikasi. Jangan pernah menaruhnya di repo ini.

Sambungan ke WhatsApp memakai jalur tidak resmi, jadi nomor yang dipakai bisa diblokir.
