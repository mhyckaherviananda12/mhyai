// Alur pengguna di Chrome dengan jembatan Android tiruan.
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
    addVoice: (name, learn) => { window.__calls.push('suara ' + name + (learn ? ' pelajari' : '')); setTimeout(() => { localStorage.setItem('suara', JSON.stringify([{ n: 1, name: name || 'suara 1', call: (name || 'vn1').toLowerCase() }])); window.onVoiceAdded('', 1); }, 200); },
    renameVoice: (n, name) => { localStorage.setItem('suara', JSON.stringify([{ n, name, nick: name.replace(/^vn/, ''), call: name.replace(/^vn/, '') }])); return ''; },
    setVoiceStyle: (n, note) => { const l = JSON.parse(localStorage.getItem('suara')); l[0].style = note; localStorage.setItem('suara', JSON.stringify(l)); return ''; },
    suggestStyle: (n, note) => setTimeout(() => window.onVoiceStyle('', n, note + ', ceria dan penuh sapaan'), 150),
    pickExtra: (n, kind) => { window.__calls.push('ekspresi ' + kind); setTimeout(() => { const l = JSON.parse(localStorage.getItem('suara')); l[0].extra = [kind]; localStorage.setItem('suara', JSON.stringify(l)); window.onVoiceExtra(''); }, 100); },
    removeExtra: (n, kind) => { const l = JSON.parse(localStorage.getItem('suara')); delete l[0].extra; localStorage.setItem('suara', JSON.stringify(l)); },
    removeVoice: n => { window.__calls.push('hapus suara ' + n); localStorage.setItem('suara', '[]'); window.onVoiceRemoved(''); },
    askBattery: () => window.__calls.push('battery'), openSamsungBattery: () => window.__calls.push('samsung'),
  };
  window.__set = o => Object.assign(s, o);
};

module.exports = async (page, catat, out) => {
  const wait = ms => new Promise(r => setTimeout(r, ms));
  const cek = (nama, ok) => catat(!!ok, nama);
  const text = sel => page.$eval(sel, e => e.textContent);
  // Ditaruh di tengah layar dulu, supaya ketukan tidak mengenai bilah bawah
  const tekan = async sel => { await page.$eval(sel, e => e.scrollIntoView({ block: 'center' })); await page.click(sel); };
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
  await tekan('#voiceList .note-link'); await wait(100);
  await page.type('#style1', 'kayak penyiar radio');
  await tekan('[data-ask="1"]'); await wait(350);
  cek('AI mengisi catatan gaya bicara', (await page.$eval('#style1', e => e.value)).includes('penuh sapaan'));
  await page.screenshot({ path: `${out}/hp-suara-gaya.png`, fullPage: true });
  await page.$eval('.style .row button:last-child', e => e.click()); await wait(150);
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
};
