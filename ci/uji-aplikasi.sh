# Uji khusus MhyAi, dijalankan di dalam ci/emulator-test.sh.
# Tidak menautkan WhatsApp dan tidak memakai kunci asli.

periksa "judul tampil" "document.querySelector('h1').textContent" "MhyAi"
periksa "awalnya mati" "document.querySelector('#stateText').textContent" "^Mati$"
periksa "gambar menu tampil" "String(document.querySelector('#menuImg').naturalWidth > 500)" "true"

# 1. Pekerjaan gambar, suara, video dan PDF di Android sungguhan
js "Android.selfTest(); 'ok'" >/dev/null
tunggu_js "Android.selfTestResult() !== ''" 1100 >/dev/null
js "Android.selfTestResult()" > "$OUT/selftest.json"
catat "Uji diri $(cat "$OUT/selftest.json")"
nilai() { python3 -c "import json,sys; print(json.load(open('$OUT/selftest.json')).get('$1','tidak ada'))" 2>/dev/null; }
for k in opus stiker bulat teks gerak foto kecil menu pdf suara tiru rasa mirip simpan bunyi dokumen word ubahpdf ubahword; do
  case "$(nilai $k)" in ok*) lulus "uji diri $k" ;; *) gagal "uji diri $k ($(nilai $k))" ;; esac
done
catat "INFO  hapus latar di emulator, $(nilai latar)"
catat "INFO  server WhatsApp, $(nilai server)"
for f in tiru0.pcm tiru1.pcm tiru2.pcm tiru3.pcm rasa10.pcm rasa11.pcm rasa12.pcm rasa13.pcm rasa20.pcm rasa21.pcm rasa22.pcm rasa23.pcm mirip0.pcm mirip1.pcm mirip2.pcm mirip3.pcm mirip4.pcm suara.ogg stiker.webp bulat.webp teks.webp gerak.webp latar.webp foto.png dokumen.pdf rapi.pdf rapi.docx ubah.pdf ubah.docx; do
  adb exec-out run-as $PKG sh -c "cat files/selftest/$f 2>/dev/null" > "$OUT/$f"
  [ -s "$OUT/$f" ] || rm -f "$OUT/$f"
done

# 2. Kunci tersimpan
js "document.querySelector('#groqKey').value='kunci-uji'; document.querySelector('#save').click(); 'ok'" >/dev/null
periksa "kunci tersimpan" "String(JSON.parse(Android.getConfig()).groqKey)" "^kunci-uji$"

# 3. Nyalakan bot
adb shell dumpsys deviceidle whitelist +$PKG >/dev/null
js "document.querySelector('#power').click(); 'ok'" >/dev/null
sleep 8
layanan() { adb shell dumpsys activity services $PKG/.BotService | grep -q "isForeground=true"; }
periksa "mesin menyala" "String(JSON.parse(Android.status()).running)" "^true$"
periksa "status belum tertaut" "document.querySelector('#stateText').textContent" "Belum tertaut"
layanan && lulus "layanan latar depan aktif" || gagal "layanan latar depan aktif"
adb shell dumpsys notification --noredact | grep -E "NotificationRecord.*$PKG" > "$OUT/notifikasi.txt"
[ -s "$OUT/notifikasi.txt" ] && gagal "tidak ada notifikasi ($(head -c 300 "$OUT/notifikasi.txt"))" || lulus "tidak ada notifikasi"
layar 10_menyala

# 3b. QR tautan sungguhan dari server WhatsApp (tidak dipindai, jadi tidak menautkan apa pun)
js "document.querySelector('#goLink').click(); document.querySelector('#showQr').click(); 'ok'" >/dev/null
tunggu_js "JSON.parse(Android.status()).qrState === 'show'" 45 >/dev/null
sleep 3
periksa "QR dari WhatsApp tampil" "String(document.querySelector('#qrImg').naturalWidth)" "^640$"
js "document.querySelector('#linkCard').scrollIntoView(); 'ok'" >/dev/null
sleep 2
layar 10b_qr
js "document.querySelector('#hideQr').click(); document.querySelector('#navBot').click(); 'ok'" >/dev/null
sleep 3
periksa "QR bisa ditutup" "String(JSON.parse(Android.status()).qrState === '')" "true"
js "document.querySelector('#navKey').click(); 'ok'" >/dev/null; sleep 2; layar 10c_kunci
js "document.querySelector('#navBot').click(); document.querySelector('#navVoice').click(); 'ok'" >/dev/null; sleep 2; layar 10c2_suara
# Perekam kalimat izin, lewat tanya izin mikrofon yang sesungguhnya. Emulatornya sunyi, jadi akhirnya memang harus ditolak.
periksa "suara baru menunggu izin pemiliknya" "JSON.parse(Android.voices()).map(function(v){return v.twin}).join()" "^kunci$"
js "document.querySelector('.twin button').click(); 'ok'" >/dev/null; sleep 1
periksa "kalimat izin tampil" "document.querySelector('.twin .sentence').textContent" "^Aku setuju suaraku ditiru"
js "document.querySelector('.twin .row button:last-child').click(); 'ok'" >/dev/null; sleep 4; layar 10c3_tanya_mikrofon
adb shell uiautomator dump /sdcard/ui.xml >/dev/null 2>&1
TITIK=$(adb shell cat /sdcard/ui.xml | tr '>' '\n' | grep permission_allow_foreground_only_button | sed -E 's/.*bounds="\[([0-9]+),([0-9]+)\]\[([0-9]+),([0-9]+)\]".*/\1 \2 \3 \4/' | awk 'NR==1{print int(($1+$3)/2), int(($2+$4)/2)}')
[ -n "$TITIK" ] && { lulus "izin mikrofon ditanyakan"; adb shell input tap $TITIK; } || { gagal "izin mikrofon ditanyakan"; adb shell input keyevent KEYCODE_BACK; adb shell pm grant $PKG android.permission.RECORD_AUDIO; }
sleep 7; layar 10c4_merekam
periksa "sedang merekam" "document.querySelector('.twin .row button:last-child').textContent" "^Selesai membaca$"
js "document.querySelector('.twin .row button:last-child').click(); 'ok'" >/dev/null
tunggu_js "document.querySelector('.twin .row button:last-child').textContent === 'Mulai rekam'" 90 >/dev/null
layar 10c5_ditolak
periksa "rekaman sunyi ditolak dengan alasannya" "document.querySelector('.twin [role=status]').textContent" "diperiksa|terdengar|cocok|pendek|kosong"
periksa "tetap terkunci" "JSON.parse(Android.voices())[0].twin" "^kunci$"
js "Android.removeVoice(1); 'ok'" >/dev/null; sleep 1
js "document.querySelector('#navBot').click(); document.querySelector('#navSet').click(); 'ok'" >/dev/null; sleep 2; layar 10d_atur
periksa "mode privat tersimpan" "document.querySelector('#modePrivate').click(); String(JSON.parse(Android.getConfig()).private)" "true"
sleep 2; layar 10e_privat
periksa "kembali ke mode publik" "document.querySelector('#modePublic').click(); String(JSON.parse(Android.getConfig()).private)" "false"
js "document.querySelector('#navBot').click(); 'ok'" >/dev/null; sleep 1

# 3c. Tampilan Chat di WebView sungguhan. Isinya contoh karangan, karena emulator tidak ditautkan ke WhatsApp.
SUARA=0123456789abcdef0123456789abcdef.ogg
FOTO=fedcba9876543210fedcba9876543210.png
adb push ci/chat.sql /data/local/tmp/chat.sql >/dev/null
adb shell chmod 644 /data/local/tmp/chat.sql
adb shell "cat /data/local/tmp/chat.sql | run-as $PKG sqlite3 files/engine/chat.db" 2>&1 | head -3
adb shell "run-as $PKG sh -c 'mkdir -p files/engine/media && cp files/selftest/suara.ogg files/engine/media/$SUARA && cp files/selftest/foto.png files/engine/media/$FOTO && mkdir -p files/engine/foto && cp files/selftest/foto.png files/engine/foto/00112233445566778899aabbccddeeff.jpg'"
js "document.querySelector('#goChat').click(); 'ok'" >/dev/null; sleep 3
periksa "daftar chat dari mesin" "document.querySelectorAll('#chatList .wa-row').length + ' ' + document.querySelector('#goChatNew').textContent" "^2 1 chat baru$"
periksa "foto profil tampil" "String((document.querySelector('#chatList .wa-row .wa-face img')||{}).naturalWidth > 10)" "true"
layar 10f_chat
js "document.querySelector('#chatList .wa-row[data-id=\"12036@g.us\"]').click(); 'ok'" >/dev/null; sleep 3
periksa "isi chat dari mesin" "String(document.querySelectorAll('#msgList .m').length) + document.querySelector('#msgList .m.bot .wa-by').textContent" "^6MhyAi$"
periksa "media yang sudah diunduh tampil" "String(document.querySelector('#msgList .wa-pic img:not(.blur)').naturalWidth > 10)" "true"
layar 10g_ruang
periksa "gelombang suara digambar" "String(new Set(document.querySelector('#msgList .wa-wave path').getAttribute('d').split('v').slice(1).map(parseFloat)).size > 5)" "true"
js "document.querySelector('#msgList .wa-voice button').click(); 'ok'" >/dev/null; sleep 2
periksa "pesan suara diputar" "String(+document.querySelector('#msgList .wa-wave').getAttribute('aria-valuenow') > 0 || document.querySelector('#msgList .wa-voice span').textContent)" "true|0\\.0[1-9]"
js "window.__r=''; fetch('/media/$SUARA',{headers:{Range:'bytes=4-9'}}).then(function(r){return r.arrayBuffer().then(function(b){window.__r=r.status+' '+b.byteLength+' '+r.headers.get('Content-Range').split('/')[0]})}); 'ok'" >/dev/null; sleep 2
periksa "potongan media dilayani" "window.__r" "^206 6 bytes 4-9$"
js "window.__r=''; Promise.all(['/media/wa.db','/media/..%2Fwa.db','/kirim/../wa.db','/media/'].map(function(u){return fetch(u).then(function(r){return r.status})})).then(function(l){window.__r=l.join(' ')}); 'ok'" >/dev/null; sleep 2
periksa "berkas bot tidak bisa dibaca halaman" "window.__r" "^404 404 404 404$"
js "document.querySelector('#chatText').value='halo'; document.querySelector('#chatText').oninput(); document.querySelector('#chatSend').click(); 'ok'" >/dev/null; sleep 1
periksa "belum tertaut tidak bisa mengirim" "document.querySelector('#chatText').value + ' ' + document.querySelector('#chatNote').textContent.slice(0, 15)" "^halo Belum tersambun"
# Dialog peluncur emulator bisa menelan satu ketukan, jadi tiap langkah dicek dan diulang paling banyak tiga kali.
kembali_sampai() {
  local i
  for i in 1 2 3; do
    ke_aplikasi
    adb shell input keyevent KEYCODE_BACK; sleep 3
    [ "$(js "String($1)")" = "true" ] && return 0
    catat "INFO  tombol kembali diulang, $(adb shell dumpsys window | grep -m1 mCurrentFocus | tr -d '\r')"
  done
}
kembali_sampai "document.querySelector('#roomBox').hidden"
periksa "tombol kembali menutup obrolan dulu" "String(document.querySelector('#roomBox').hidden && !document.querySelector('#tabChat').hidden)" "true"
kembali_sampai "document.querySelector('#tabChat').hidden"
periksa "tombol kembali pulang dari Chat" "String(document.querySelector('#tabChat').hidden && !document.querySelector('#tabBot').hidden)" "true"

# 4. Proses dimatikan paksa, harus menyala sendiri
LAMA=$(adb shell pidof $PKG | tr -d '\r')
adb shell input keyevent KEYCODE_HOME
# Perlu akses root emulator. Lewat run-as, proses aplikasi tidak bisa ditemukan.
adb root >/dev/null 2>&1; sleep 3; adb wait-for-device
adb shell kill -9 $LAMA
BARU=""
for i in $(seq 1 60); do
  sleep 2
  BARU=$(adb shell pidof $PKG | tr -d '\r')
  [ -n "$BARU" ] && [ "$BARU" != "$LAMA" ] && layanan && break
done
if [ -n "$BARU" ] && [ "$BARU" != "$LAMA" ] && layanan; then lulus "menyala sendiri setelah dimatikan paksa"; else gagal "menyala sendiri setelah dimatikan paksa (lama $LAMA baru $BARU)"; fi

# 5. HP dinyalakan ulang, bot harus ikut menyala
adb reboot
sleep 20
adb wait-for-device
for i in $(seq 1 90); do
  [ "$(adb shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = "1" ] && break
  sleep 4
done
HIDUP=0
for i in $(seq 1 45); do
  sleep 4
  layanan && { HIDUP=1; break; }
done
[ $HIDUP = 1 ] && lulus "menyala sendiri setelah HP dinyalakan ulang" || gagal "menyala sendiri setelah HP dinyalakan ulang"
adb shell input keyevent 82
sleep 10
adb shell am start -n $PKG/.MainActivity >/dev/null
sleep 8
ke_aplikasi
layar 11_setelah_reboot

# 6. Stop benar-benar berhenti
js "document.querySelector('#power').click(); 'ok'" >/dev/null
sleep 6
periksa "mesin mati setelah Stop" "String(JSON.parse(Android.status()).running)" "^false$"
layanan && gagal "layanan berhenti setelah Stop" || lulus "layanan berhenti setelah Stop"
layar 12_stop
