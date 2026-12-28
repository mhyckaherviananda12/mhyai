# MhyAi

Aplikasi Android yang menjalankan bot WhatsApp pribadi berisi AI. Bot hanya menjawab saat dipanggil, yaitu lewat perintah berawalan tanda seru, atau pesan berawalan MhyAi. Tag ke nomornya saja tidak dianggap memanggil.

Di Pengaturan ada dua mode. Publik menjawab semua orang. Privat hanya menjawab pemiliknya, yaitu akun yang ditautkan atau nomor pemilik yang diisi.

Susunan folder

- `go/engine` berisi mesin bot (pustaka whatsmeow) beserta ujinya
- `app` berisi aplikasi Android
- `ci` berisi uji layar dan uji emulator

Kunci Groq, Gemini, dan Cloudflare diisi di dalam aplikasi. Jangan pernah menaruhnya di repo ini.

Sambungan ke WhatsApp memakai jalur tidak resmi, jadi nomor yang dipakai bisa diblokir.
