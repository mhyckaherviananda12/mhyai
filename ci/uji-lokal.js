// Alur pengguna di Chrome dengan jembatan Android tiruan.
// Isi chat contoh. Semua nama dan nomornya karangan.
const chatMock = window => {
  const now = Math.floor(Date.now() / 1000), E1 = '12036@g.us', SARI = '628222@s.whatsapp.net', RAKA = '628333@s.whatsapp.net';
  let version = 1, n = 0;
  const thumb = document.createElement('canvas'); thumb.width = 32; thumb.height = 24;
  const g = thumb.getContext('2d'); g.fillStyle = '#C96'; g.fillRect(0, 0, 32, 24); g.fillStyle = '#357'; g.fillRect(4, 10, 14, 12);
  const kecil = thumb.toDataURL('image/jpeg').split(',')[1];
  const m = (ago, o) => Object.assign({ n: ++n, id: 'M' + n, sender: SARI, who: 'Sari Dewi', at: now - ago * 60, kind: 'teks' }, o);
  const kamu = { mine: true, who: 'Kamu', sender: '628111@s.whatsapp.net', state: 3 }, bot = { mine: true, byBot: true, who: 'Kamu', sender: '628111@s.whatsapp.net', state: 2 };
  const rooms = {
    [E1]: [
      m(1500, { text: 'Besok kumpul jam berapa ya?' }), m(1495, { sender: RAKA, who: 'Raka Pratama', text: 'Jam 9 aja di *lab mekatronika*, bawa laporan _yang kemarin_' }),
      m(40, { sender: RAKA, who: 'Raka Pratama', cmd: 'ai', text: '!ai apa itu relay' }),
      m(39, Object.assign({}, bot, { quote: 'M3', quoteWho: 'Raka Pratama', quoteText: '!ai apa itu relay', text: 'Relay itu sakelar yang digerakkan listrik. Arus kecil di kumparan menarik kontak, jadi bisa menyalakan beban besar seperti motor.\n\nContohnya `relay 5V` di Arduino. Baca https://id.wikipedia.org/wiki/Relai.', reacts: [{ e: '👍', who: 'Raka Pratama' }, { e: '🙏', who: 'Sari Dewi' }] })),
      m(30, { kind: 'foto', w: 1200, h: 900, size: 1450000, mime: 'image/jpeg', thumb: kecil, text: 'Rangkaiannya begini' }),
      m(29, Object.assign({}, kamu, { cmd: 'stiker', text: '!s', quote: 'M5', quoteWho: 'Sari Dewi', quoteText: 'Foto, Rangkaiannya begini' })),
      m(28, Object.assign({}, bot, { kind: 'stiker', size: 48000, mime: 'image/webp' })),
      m(20, { kind: 'suara', secs: 14, size: 32000, mime: 'audio/ogg', wave: btoa(Array.from({ length: 64 }, (x, i) => String.fromCharCode(Math.round(Math.abs(Math.sin(i * .9) * Math.sin(i * .17 + .4)) * 92) + 4)).join('')) }), m(18, { kind: 'berkas', name: 'Laporan Praktikum RSM 4.pdf', size: 820000, mime: 'application/pdf' }),
      m(12, { text: '<img src=x onerror="window.__jebol=1"><b>halo</b>' }), m(11, { sender: RAKA, who: 'Raka Pratama', del: 1, text: 'Eh salah kirim, abaikan ya' }), m(10, { kind: 'sekali', name: 'Foto' }), m(9, { kind: 'lokasi', name: 'Fakultas Teknik UNY', text: 'https://maps.google.com/?q=-7.77,110.38' }),
      m(8, { kind: 'polling', text: 'Kumpul kapan\n• Senin\n• Selasa' }), m(5, { text: 'Langkah pengerjaan. '.repeat(70) }), m(4, Object.assign({}, kamu, { kind: 'sekali', name: 'Foto' })), m(3, { kind: 'info', text: 'Raka Pratama jadi admin' }), m(2, Object.assign({}, kamu, { text: 'Oke, aku yang bawa alatnya', edited: true }))],
    [SARI]: [m(72, { kind: 'panggilan', text: 'Panggilan suara' }), m(70, { text: 'Kak, tugasnya sudah?' }), m(66, Object.assign({}, kamu, { text: 'Sudah, tinggal dicetak' })), m(65, { text: '🔥🔥' }), m(64, { text: 'Jangan lupa ya' })],
    [RAKA]: [m(9000, Object.assign({}, kamu, { text: 'Makasih bro' }))]
  };
  const LAMA = '12099@g.us';
  const names = { [E1]: 'Kelas Mekatronika E1', [SARI]: 'Sari Dewi', [RAKA]: 'Raka Pratama', [LAMA]: 'Alumni SMA' }, unread = { [SARI]: 2 };
  const people = [{ who: 'Sari Dewi', chat: SARI, at: now - 3000, fresh: 2, items: [
    m(55, { kind: 'teks', text: 'Akhirnya libur juga', bg: 0xFF7A3E9D }), m(50, { kind: 'foto', w: 900, h: 1600, size: 900000, thumb: kecil, text: 'Pantai pagi ini' })] },
    { who: 'Raka Pratama', chat: RAKA, at: now - 9000, fresh: 0, items: [m(150, { sender: RAKA, who: 'Raka Pratama', kind: 'foto', w: 1200, h: 900, size: 700000, thumb: kecil, seen: true })] }];
  const label = { foto: 'Foto', stiker: 'Stiker', suara: 'Pesan suara', berkas: 'Berkas' };
  const done = (id, err, out) => setTimeout(() => window.onChatCall(id, err, JSON.stringify(out === undefined ? null : out)), 60);
  const find = a => (a.chat === 'status' ? people.flatMap(p => p.items) : rooms[a.chat]).find(x => x.id === a.id);
  const muka = {}, SENYUM = { [SARI]: '#D98E73', [E1]: '#5E8FB0' };
  const lukis = warna => { const c = document.createElement('canvas'); c.width = c.height = 96; const x = c.getContext('2d'); x.fillStyle = warna; x.fillRect(0, 0, 96, 96); x.fillStyle = '#F3E2D0'; x.beginPath(); x.arc(48, 40, 18, 0, 7); x.arc(48, 96, 34, 0, 7); x.fill(); return c.toDataURL(); };
  const jawab = {
    face: a => { muka[a.chat] = SENYUM[a.chat] ? lukis(SENYUM[a.chat]) : ''; return { file: muka[a.chat] }; },
    photo: a => { if (!SENYUM[a.chat]) throw new Error('Tidak ada foto profil, atau disembunyikan pemiliknya.'); return { file: 'logo.jpg' }; },
    list: () => ({ version, status: people[0].fresh, faces: Object.assign({}, muka), chats: Object.keys(rooms).map(id => {
      const l = rooms[id][rooms[id].length - 1];
      return { id, name: names[id], group: id.endsWith('g.us'), at: l.at, unread: unread[id] || 0, bot: rooms[id].some(x => x.cmd) ? now : 0, pinned: id === E1, last: l.text || label[l.kind] || '', kind: l.kind, who: l.who, mine: l.mine, byBot: l.byBot, state: l.state };
    }).sort((a, b) => b.at - a.at).concat(rooms[LAMA] ? [] : [{ id: LAMA, name: names[LAMA], group: true, at: 0, last: '' }]) }),
    messages: a => a.version === version ? { same: true, version } : { version, msgs: rooms[a.chat] || [], more: false },
    statuses: () => ({ people }), contacts: () => ({ people: Object.keys(names).map(id => ({ id, name: names[id], group: id === E1, last: '' })) }),
    open: a => { if (unread[a.chat]) { unread[a.chat] = 0; version++; } return true; },
    seen: a => { const x = find(a); if (x && !x.seen) { x.seen = true; people[0].fresh--; version++; } return true; },
    send: a => { if (a.text === 'gagal') throw new Error('Pesannya gagal terkirim.'); (rooms[a.chat] = rooms[a.chat] || []).push(m(0, Object.assign({}, kamu, { state: 1, text: a.text, quote: a.quote, quoteWho: a.quote ? 'Sari Dewi' : '', quoteText: a.quote ? 'kutipan' : '' }))); version++; return { id: 'M' + n }; },
    sendFile: a => { rooms[a.chat].push(m(0, Object.assign({}, kamu, { kind: 'berkas', name: a.name, size: 5000, text: a.text }))); version++; return {}; },
    download: a => { const x = find(a); x.file = x.kind === 'berkas' ? 'a.pdf' : 'logo.jpg'; version++; return { file: x.file }; },
    removeFile: a => { delete find(a).file; version++; return true; },
    react: a => { find(a).reacts = a.emoji ? [{ e: a.emoji, who: 'Kamu' }] : []; version++; return true; },
    revoke: a => { find(a).del = 1; version++; return true; }, older: a => { if (!rooms[a.chat]) setTimeout(() => { rooms[a.chat] = [m(9100, { text: 'Reuni bulan depan ya' }), m(9090, { sender: RAKA, who: 'Raka Pratama', text: 'Gas' })]; version++; }, 500); return true; },
    usage: () => ({ media: 3400000, files: 4, text: 220000, messages: n }), clearMedia: () => { version++; return {}; }, wipe: () => { Object.keys(rooms).forEach(k => delete rooms[k]); version++; return {}; }
  };
  Object.assign(window.Android, {
    chatVersion: () => version, mediaBase: () => '', attachBase: () => '', faceBase: () => '',
    chatCall: (id, method, args) => { window.__calls.push('chat ' + method + ' ' + args); try { done(id, '', jawab[method](JSON.parse(args))); } catch (e) { done(id, e.message); } },
    pickAttach: () => setTimeout(() => window.onAttach('', { file: 'logo.jpg', name: 'foto.jpg', mime: 'image/jpeg', size: 240000 }), 80),
    openMedia: (f, name) => window.__calls.push('buka ' + name), saveMedia: (f, name) => window.__calls.push('simpan ' + name), openUrl: u => window.__calls.push('tautan ' + u)
  });
  window.__masuk = (chat, text) => { rooms[chat].push(m(0, { text })); if (chat !== E1) unread[chat] = (unread[chat] || 0) + 1; version++; };
};
const mock = () => {
  const s = { running: false, paired: false, connected: false, number: '', problem: '', handled: 0, logs: [], qr: '', qrState: '' };
  // Gambar kotak-kotak sebagai pengganti QR
  const kotak = () => {
    let r = '';
    for (let y = 0; y < 25; y++) for (let x = 0; x < 25; x++) if ((x * 7 + y * 13 + x * y) % 3 === 0) r += `<rect x="${x}" y="${y}" width="1" height="1"/>`;
    return 'data:image/svg+xml;utf8,' + encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="-1 -1 27 27">${r}</svg>`);
  };
  let enabled = false, cfg = localStorage.getItem('cfg') || '{}';
  window.__calls = [];
  window.Android = {
    version: () => '1.0', toast: m => window.__calls.push('toast ' + m), copyText: t => window.__calls.push('copy ' + t),
    vibrate: () => {}, takeIncoming: () => null,
    status: () => JSON.stringify(s),
    info: () => JSON.stringify({ enabled, battery: false, samsung: true }),
    getConfig: () => cfg,
    saveConfig: j => { cfg = j; localStorage.setItem('cfg', j); return true; },
    startBot: () => { enabled = true; s.running = true; s.logs = ['28/12 19.00  Bot menyala, belum tertaut ke WhatsApp']; },
    stopBot: () => { enabled = false; s.running = false; },
    pair: p => { window.__calls.push('pair ' + p); setTimeout(() => window.onPair(true, 'ABCD-1234'), 100); },
    logout: () => { s.paired = false; window.onLogout(''); },
    menuImage: () => 'menu.jpg', pickMenuImage: () => window.__calls.push('pick'), resetMenuImage: () => {},
    showQr: () => { enabled = true; s.running = true; s.qrState = 'loading'; setTimeout(() => { s.qrState = 'show'; s.qr = kotak(); window.onQr(''); }, 300); },
    hideQr: () => { s.qrState = ''; s.qr = ''; },
    voices: () => localStorage.getItem('suara') || '[]',
    pickVoice: () => setTimeout(() => window.onVoiceFile(true, true, 'contoh.m4a', 14), 100),
    voiceReady: () => false,
    twinState: () => JSON.stringify(window.__twin || { bisa: true, siap: false, sisa: 1115, persen: -1 }),
    voiceSentence: () => 'Aku setuju suaraku ditiru. Kakakku membawa lima payung biru di pasar hari Rabu.' + (window.__kal = (window.__kal || 0) + 1),
    recordStart: () => { window.__calls.push('rekam'); window.onRecord('izin'); setTimeout(() => window.onRecord(''), 50); },
    recordCancel: () => window.__calls.push('rekam batal'),
    recordStop: (n, kal) => { window.__calls.push('cek ' + n + ' ' + kal); setTimeout(() => { if (window.__orang) { const l = JSON.parse(localStorage.getItem('suara')); l[0].twin = 'izin'; localStorage.setItem('suara', JSON.stringify(l)); window.onProof('', n); } else window.onProof('Suara yang membaca tidak cocok dengan rekamannya', n); }, 50); },
    twinDownload: () => { window.__calls.push('unduh mirip'); window.__twin = { bisa: true, siap: false, sisa: 600, persen: 46 }; },
    addVoice: (name, learn) => { window.__calls.push('suara ' + name + (learn ? ' pelajari' : '')); setTimeout(() => { localStorage.setItem('suara', JSON.stringify([{ n: 1, name: name || 'suara 1', call: (name || 'vn1').toLowerCase(), twin: 'kunci' }])); window.onVoiceAdded('', 1); }, 200); },
    renameVoice: (n, name) => { localStorage.setItem('suara', JSON.stringify([{ n, name, nick: name.replace(/^vn/, ''), call: name.replace(/^vn/, '') }])); return ''; },
    setVoiceStyle: (n, note) => { const l = JSON.parse(localStorage.getItem('suara')); l[0].style = note; localStorage.setItem('suara', JSON.stringify(l)); return ''; },
    suggestStyle: (n, note) => setTimeout(() => window.onVoiceStyle('', n, note + ', ceria dan penuh sapaan'), 150),
    pickExtra: (n, kind) => { window.__calls.push('ekspresi ' + kind); setTimeout(() => { const l = JSON.parse(localStorage.getItem('suara')); l[0].extra = [kind]; localStorage.setItem('suara', JSON.stringify(l)); window.onVoiceExtra(''); }, 100); },
    removeExtra: (n, kind) => { const l = JSON.parse(localStorage.getItem('suara')); delete l[0].extra; localStorage.setItem('suara', JSON.stringify(l)); },
    removeVoice: n => { window.__calls.push('hapus suara ' + n); localStorage.setItem('suara', '[]'); window.onVoiceRemoved(''); },
    askBattery: () => window.__calls.push('battery'), openSamsungBattery: () => window.__calls.push('samsung'),
  };
  window.__set = o => Object.assign(s, o);
  chatMock(window);
};

module.exports = async (page, catat, out) => {
  const wait = ms => new Promise(r => setTimeout(r, ms));
  const cek = (nama, ok) => catat(!!ok, nama);
  const text = sel => page.$eval(sel, e => e.textContent);
  // Ditaruh di tengah layar dulu, supaya ketukan tidak mengenai bilah bawah
  const tekan = async sel => { await page.$eval(sel, e => e.scrollIntoView({ block: 'center' })); await page.click(sel); };
  await page.evaluateOnNewDocument('window.chatMock = ' + chatMock.toString());
  await page.evaluateOnNewDocument(mock);
  await page.reload({ waitUntil: 'networkidle0' });
  for (const [label, w, h] of [['hp', 412, 915], ['tablet', 1280, 800]]) {
    await page.setViewport({ width: w, height: h });
    await wait(300);
    await page.screenshot({ path: `${out}/${label}-awal.png`, fullPage: true });
  }
  await page.setViewport({ width: 412, height: 915 });
  cek('awal mati', await text('#stateText') === 'Mati');
  await tekan('#power'); await wait(600);
  const nyala = () => page.$eval('#power', e => e.getAttribute('aria-checked') === 'true');
  cek('menyala belum tertaut', await text('#stateText') === 'Belum tertaut' && await nyala());
  const sembunyi = sel => page.$eval(sel, e => e.hidden || e.offsetParent === null);
  cek('pengingat kunci kosong', !(await sembunyi('#noKeys')));
  await page.screenshot({ path: `${out}/hp-beranda.png` });
  await tekan('#goLink'); await wait(200);
  cek('mode QR jadi pilihan awal', !(await sembunyi('#paneQr')) && await sembunyi('#paneCode'));
  await tekan('#showQr'); await wait(100);
  cek('QR memuat', !(await sembunyi('#qrWait')));
  await wait(900);
  cek('QR tampil', !(await sembunyi('#qrImg')) && await page.$eval('#qrImg', e => e.naturalWidth > 0));
  await page.screenshot({ path: `${out}/hp-qr.png`, fullPage: true });
  await page.evaluate(() => window.__set({ qr: '', qrState: 'expired' })); await wait(1700);
  cek('QR kedaluwarsa bisa diulang', await text('#showQr') === 'Tampilkan QR lagi' && !(await sembunyi('#showQr')));
  await tekan('#showQr'); await wait(700);
  await tekan('#hideQr'); await wait(600);
  cek('tutup QR', await sembunyi('#qrBox') && !(await sembunyi('#showQr')));
  await tekan('#modeCode'); await wait(200);
  cek('pindah ke mode kode', !(await sembunyi('#paneCode')) && await sembunyi('#paneQr'));
  await page.type('#phone', '081234567890');
  await tekan('#pair'); await wait(600);
  cek('kode tampil', await text('#code') === 'ABCD-1234');
  await tekan('#copyCode');
  cek('salin kode tanpa strip', await page.evaluate(() => window.__calls.includes('copy ABCD1234')));
  await tekan('#navBot'); await wait(200);
  await tekan('#navVoice'); await wait(300);
  cek('halaman suara terbuka, daftar masih kosong', !(await sembunyi('#tabVoice')) && await sembunyi('#voiceGroup'));
  const mati = () => page.$eval('#addVoice', e => e.disabled);
  await page.screenshot({ path: `${out}/hp-suara-awal.png`, fullPage: true });
  cek('tambah suara terkunci sebelum ada rekaman', await mati());
  await tekan('#pickSample'); await wait(300);
  cek('satu rekaman membuka tombol tambah', !(await mati()) && (await text('#pickSample')).includes('14 detik'));
  await page.type('#voiceName', 'Aku');
  await page.screenshot({ path: `${out}/hp-suara.png`, fullPage: true });
  await tekan('#addVoice'); await wait(500);
  cek('nama suara ikut terkirim', await page.evaluate(() => window.__calls.includes('suara Aku')));
  cek('suara masuk daftar', (await text('#voiceList')).startsWith('!aku') && !(await sembunyi('#voiceGroup')));
  cek('pilihan kembali kosong', await mati() && await text('#pickSample') === 'Pilih file suara');
  await tekan('.twin button'); await wait(100);
  cek('kalimat izin tampil', (await text('.twin .sentence')).startsWith('Aku setuju suaraku ditiru.'));
  await page.screenshot({ path: `${out}/hp-suara-izin.png`, fullPage: true });
  const kal = await text('.twin .sentence');
  await tekan('.twin .row button:last-child'); await wait(150);
  cek('merekam', await text('.twin .row button:last-child') === 'Selesai membaca');
  await tekan('.twin .row button:last-child'); await wait(200);
  cek('orang lain ditolak dan kalimatnya diganti', (await text('.twin')).includes('tidak cocok') && await text('.twin .sentence') !== kal);
  await page.evaluate(() => { window.__orang = true; });
  await tekan('.twin .row button:last-child'); await wait(150);
  await tekan('.twin .row button:last-child'); await wait(200);
  cek('sesudah cocok ditawari mengunduh', (await text('.twin button')).includes('1,1 GB'));
  await tekan('.twin button'); await wait(150);
  cek('kemajuan unduhan tampil', (await text('.twin button')).includes('46%'));
  await page.screenshot({ path: `${out}/hp-suara-unduh.png`, fullPage: true });
  await page.evaluate(() => { window.__twin = { bisa: true, siap: true, sisa: 0, persen: -1 }; window.onTwin(''); }); await wait(100);
  cek('suara sangat mirip aktif', (await text('.twin')) === 'Sangat mirip aktif');
  await tekan('#voiceList .note-link'); await wait(100);
  await page.type('#style1', 'kayak penyiar radio');
  await tekan('[data-ask="1"]'); await wait(350);
  cek('AI mengisi catatan gaya bicara', (await page.$eval('#style1', e => e.value)).includes('penuh sapaan'));
  await page.screenshot({ path: `${out}/hp-suara-gaya.png`, fullPage: true });
  await page.$eval('.style:not(.twin) .row button:last-child', e => e.click()); await wait(150);
  cek('catatan gaya bicara tersimpan', (await text('#voiceList')).includes('Gaya bicara. kayak penyiar radio, ceria'));
  await tekan('#voiceList .chip'); await wait(300);
  cek('contoh nada ditambahkan', (await page.evaluate(() => window.__calls.includes('ekspresi marah'))) && await text('#voiceList .chip.on') === 'Marah');
  await page.screenshot({ path: `${out}/hp-suara-ekspresi.png`, fullPage: true });
  await tekan('#voiceList .chip.on'); await wait(100);
  cek('hapus contoh perlu dua ketukan', await text('#voiceList .chip.on') === 'Marah');
  await tekan('#voiceList .chip.on'); await wait(100);
  cek('contoh nada terhapus', !(await page.$('#voiceList .chip.on')));
  await tekan('#voiceList span'); await wait(100);
  await page.$eval('#voiceList input', e => { e.value = 'vnspesial'; });
  await tekan('#voiceList button'); await wait(100);
  cek('nama suara bisa diganti', (await text('#voiceList')).startsWith('!spesial'));
  await page.screenshot({ path: `${out}/hp-suara-jadi.png`, fullPage: true });
  await tekan('#voiceList button'); await wait(100);
  cek('hapus suara perlu dua ketukan', !(await page.evaluate(() => window.__calls.includes('hapus suara 1'))));
  await tekan('#voiceList button'); await wait(300);
  cek('suara terhapus', await sembunyi('#voiceGroup'));
  await tekan('#navBot'); await wait(200);
  await tekan('#noKeys'); await wait(200);
  cek('tombol isi kunci membuka tab Kunci', !(await sembunyi('#tabKey')) && await sembunyi('#tabBot'));
  await page.type('#groqKey', 'kunci-groq');
  await tekan('#save'); await wait(200);
  await page.screenshot({ path: `${out}/hp-kunci.png`, fullPage: true });
  await tekan('#navBot'); await wait(200);
  await tekan('#navSet'); await wait(300);
  await page.screenshot({ path: `${out}/hp-atur.png`, fullPage: true });
  cek('mode awal publik, daftar nomor tetap bisa diisi', !(await sembunyi('#ownerBox')) && (await text('#modeNote')).startsWith('Semua orang'));
  const pilihan = () => page.evaluate(() => JSON.parse(window.Android.getConfig()));
  cek('obrolan sekitar menyala dari awal', await page.$eval('#useContext', e => e.checked));
  cek('reaksi bawaannya sekali saja', await text('#reaction .chip.on') === 'Sekali' && (await text('#reactionNote')).includes('satu emoji'));
  await tekan('#reaction .chip:last-child'); await wait(150);
  cek('reaksi bisa dimatikan', (await pilihan()).reaction === 'mati' && await text('#reaction .chip.on') === 'Mati');
  await tekan('#reaction .chip:first-child'); await wait(150);
  cek('reaksi bisa dikembalikan', (await pilihan()).reaction === '');
  cek('jawaban panjang bawaannya PDF', await text('#longAnswer .chip.on') === 'PDF' && (await text('#longNote')).includes('PDF'));
  await tekan('#longAnswer .chip:nth-child(2)'); await wait(150);
  cek('jawaban panjang bisa jadi Word', (await pilihan()).longAnswer === 'word' && await text('#longAnswer .chip.on') === 'Word');
  await tekan('#longAnswer .chip:first-child'); await wait(150);
  cek('jawaban panjang bisa dikembalikan', (await pilihan()).longAnswer === '');
  await tekan('#useContext'); await wait(150);
  cek('obrolan sekitar bisa dimatikan', (await pilihan()).noContext === true && !(await page.$eval('#useContext', e => e.checked)));
  await tekan('#useContext'); await wait(150);
  cek('obrolan sekitar bisa dinyalakan lagi', (await pilihan()).noContext === false);
  cek('batas harian bawaannya 20', await text('#dailyLimit .chip.on') === '20');
  await tekan('#dailyLimit .chip:last-child'); await wait(150);
  cek('batas harian bisa dibebaskan', (await pilihan()).dailyLimit === 0 && await text('#dailyLimit .chip.on') === 'Bebas');
  await tekan('#dailyLimit .chip:nth-child(2)'); await wait(150);
  cek('batas harian bisa dipasang lagi', (await pilihan()).dailyLimit === 20);
  await page.screenshot({ path: `${out}/hp-batas.png`, fullPage: true });
  await tekan('#modePrivate'); await wait(200);
  cek('mode privat tersimpan', !(await sembunyi('#ownerBox')) && await page.evaluate(() => JSON.parse(window.Android.getConfig()).private === true));
  const owner = () => page.evaluate(() => JSON.parse(window.Android.getConfig()).owner || '');
  for (const n of ['081234567890', '0813 1111 2222', '0857 3333 4444', '62812 3456 7890', '0821 5555 6666', '0878 7777 8888']) {
    await page.type('#owner', n);
    await tekan('#saveOwner'); await wait(120);
  }
  cek('lima nomor tersimpan tanpa ganda', (await owner()).split(',').length === 5 && await page.$$eval('#ownerList li', l => l.length) === 5);
  await tekan('#ownerList li:nth-child(2) button'); await wait(150);
  cek('hapus satu nomor', !(await owner()).includes('1111') && await page.$$eval('#ownerList li', l => l.length) === 4);
  await page.type('#owner', '123');
  await tekan('#saveOwner'); await wait(120);
  cek('nomor pendek ditolak', (await owner()).split(',').length === 4);
  cek('kunci tidak ikut terhapus', await page.evaluate(() => JSON.parse(window.Android.getConfig()).groqKey === 'kunci-groq'));
  await page.$eval('#owner', e => { e.value = ''; });
  await page.screenshot({ path: `${out}/hp-privat.png`, fullPage: true });
  cek('tombol kembali pulang ke Bot', await page.evaluate(() => window.onAndroidBack()) && !(await sembunyi('#tabBot')));
  cek('kembali di Bot tidak ditahan', !(await page.evaluate(() => window.onAndroidBack())));
  cek('pengingat kunci hilang', await sembunyi('#noKeys'));
  await page.screenshot({ path: `${out}/hp-kode.png`, fullPage: true });
  await page.evaluate(() => window.__set({ paired: true, connected: true, number: '6281234567890', handled: 3 }));
  await wait(1800);
  cek('online', await text('#stateText') === 'Online' && await text('#number') === '+6281234567890');
  await page.screenshot({ path: `${out}/hp-online.png`, fullPage: true });
  await tekan('#navSet'); await wait(300);
  await tekan('#logout'); await wait(100);
  cek('putus perlu dua ketukan', !(await page.$eval('#linked', e => e.hidden)));
  await tekan('#logout'); await wait(300);
  cek('putus tautan', await page.$eval('#linked', e => e.hidden));
  await tekan('#navBot'); await wait(200);
  await tekan('#power'); await wait(500);
  cek('stop', await text('#stateText') === 'Mati');
  await page.reload({ waitUntil: 'networkidle0' });
  cek('mode privat bertahan setelah muat ulang', await page.$$eval('#ownerList li', l => l.length) === 4 && await page.$eval('#modePrivate', e => e.classList.contains('on')));
  cek('kunci tersimpan', await page.$eval('#groqKey', e => e.value) === 'kunci-groq');
  const lebar = await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth);
  cek('tidak meluber ke samping', lebar);
  const titikDua = await page.evaluate(() => document.querySelector('#app').innerText.replace(/\d\d[.:]\d\d/g, '').includes(':'));
  cek('tidak ada titik dua di layar', !titikDua);
  await require('./uji-chat.js')(page, cek, out);
};
