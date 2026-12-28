// Alur pengguna di Chrome dengan jembatan Android tiruan.
const mock = () => {
  const s = { running: false, paired: false, connected: false, number: '', problem: '', handled: 0, logs: [] };
  let enabled = false, cfg = localStorage.getItem('cfg') || '{}';
  window.__calls = [];
  window.Android = {
    version: () => '1.0', toast: m => window.__calls.push('toast ' + m), copyText: t => window.__calls.push('copy ' + t),
    vibrate: () => {}, takeIncoming: () => null,
    status: () => JSON.stringify(s),
    info: () => JSON.stringify({ enabled, battery: false, notif: true, samsung: true }),
    getConfig: () => cfg,
    saveConfig: j => { cfg = j; localStorage.setItem('cfg', j); return true; },
    startBot: () => { enabled = true; s.running = true; s.logs = ['28/12 19.00  Bot menyala, belum tertaut ke WhatsApp']; },
    stopBot: () => { enabled = false; s.running = false; },
    pair: p => { window.__calls.push('pair ' + p); setTimeout(() => window.onPair(true, 'ABCD-1234'), 100); },
    logout: () => { s.paired = false; window.onLogout(''); },
    menuImage: () => 'menu.jpg', pickMenuImage: () => window.__calls.push('pick'), resetMenuImage: () => {},
    askBattery: () => window.__calls.push('battery'), askNotif: () => {}, openSamsungBattery: () => window.__calls.push('samsung'),
  };
  window.__set = o => Object.assign(s, o);
};

module.exports = async (page, catat, out) => {
  const wait = ms => new Promise(r => setTimeout(r, ms));
  const cek = (nama, ok) => catat(!!ok, nama);
  const text = sel => page.$eval(sel, e => e.textContent);
  await page.evaluateOnNewDocument(mock);
  await page.reload({ waitUntil: 'networkidle0' });
  for (const [label, w, h] of [['hp', 412, 915], ['tablet', 1280, 800]]) {
    await page.setViewport({ width: w, height: h });
    await wait(300);
    await page.screenshot({ path: `${out}/${label}-awal.png`, fullPage: true });
  }
  await page.setViewport({ width: 412, height: 915 });
  cek('awal mati', await text('#stateText') === 'Mati');
  await page.click('#power'); await wait(600);
  cek('menyala belum tertaut', await text('#stateText') === 'Belum tertaut' && await text('#power') === 'Stop');
  await page.type('#phone', '081234567890');
  await page.click('#pair'); await wait(600);
  cek('kode tampil', await text('#code') === 'ABCD-1234');
  await page.click('#copyCode');
  cek('salin kode tanpa strip', await page.evaluate(() => window.__calls.includes('copy ABCD1234')));
  await page.type('#groqKey', 'kunci-groq');
  await page.click('#save');
  await page.screenshot({ path: `${out}/hp-kode.png`, fullPage: true });
  await page.evaluate(() => window.__set({ paired: true, connected: true, number: '6281234567890', handled: 3 }));
  await wait(1800);
  cek('online', await text('#stateText') === 'Online' && await text('#number') === '+6281234567890');
  await page.screenshot({ path: `${out}/hp-online.png`, fullPage: true });
  await page.click('#logout'); await wait(100);
  cek('putus perlu dua ketukan', !(await page.$eval('#linked', e => e.hidden)));
  await page.click('#logout'); await wait(300);
  cek('putus tautan', await page.$eval('#linked', e => e.hidden));
  await page.click('#power'); await wait(500);
  cek('stop', await text('#stateText') === 'Mati');
  await page.reload({ waitUntil: 'networkidle0' });
  cek('kunci tersimpan', await page.$eval('#groqKey', e => e.value) === 'kunci-groq');
  const lebar = await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth);
  cek('tidak meluber ke samping', lebar);
  const titikDua = await page.evaluate(() => document.querySelector('#app').innerText.replace(/\d\d[.:]\d\d/g, '').includes(':'));
  cek('tidak ada titik dua di layar', !titikDua);
};
