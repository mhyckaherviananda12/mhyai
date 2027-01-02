(function () {
  'use strict';
  var A = window.Android;
  var $ = function (id) { return document.getElementById(id); };
  var FIELDS = ['groqKey', 'geminiKey', 'cfAccount', 'cfToken'];
  var last = { running: false, paired: false };
  var enabled = false;
  var tab = 'Bot';

  function parse(text, fallback) {
    try { return JSON.parse(text) || fallback; } catch (e) { return fallback; }
  }

  function setState(cls, title, sub) {
    $('status').className = cls ? 'status ' + cls : 'status';
    $('stateText').textContent = title;
    $('stateSub').textContent = sub;
  }

  function showTab(name) {
    tab = name;
    ['Bot', 'Link', 'Voice', 'Key', 'Set', 'Chat'].forEach(function (n) { $('tab' + n).hidden = n !== name; });
    $('navBot').hidden = name === 'Bot' || name === 'Chat';
    window.ChatView.show(name === 'Chat');
    window.scrollTo(0, 0);
  }

  function showMode(qr) {
    $('modeQr').classList.toggle('on', qr);
    $('modeCode').classList.toggle('on', !qr);
    $('modeQr').setAttribute('aria-selected', String(qr));
    $('modeCode').setAttribute('aria-selected', String(!qr));
    $('paneQr').hidden = !qr;
    $('paneCode').hidden = qr;
  }

  function showQr(state, image) {
    var open = state === 'loading' || state === 'show';
    $('qrIdle').hidden = open;
    $('qrBox').hidden = !open;
    $('qrImg').hidden = state !== 'show';
    $('qrWait').hidden = state === 'show';
    if (image && $('qrImg').getAttribute('src') !== image) $('qrImg').src = image;
    $('showQr').textContent = state === 'expired' ? 'Tampilkan QR lagi' : 'Tampilkan QR';
    if (state === 'expired') $('qrNote').textContent = 'QR sudah kedaluwarsa. Tampilkan lagi lalu pindai dalam satu menit.';
  }

  function missingKeys() {
    var c = parse(A.getConfig(), {});
    $('noKeys').hidden = !!(c.groqKey || c.geminiKey);
  }

  function refresh() {
    if (!A) return;
    var s = parse(A.status(), {});
    var info = parse(A.info(), {});
    last = s;
    enabled = !!info.enabled;

    if (!enabled) setState('', 'Mati', 'Nyalakan sakelar untuk mulai.');
    else if (s.problem) setState('bad', 'Perlu dicek', s.problem);
    else if (!s.running) setState('wait', 'Menyalakan', 'Tunggu sebentar.');
    else if (!s.paired) setState('wait', 'Belum tertaut', 'Tautkan WhatsApp supaya bot bisa dipakai.');
    else if (!s.connected) setState('wait', 'Menyambung', 'Menunggu internet dan WhatsApp.');
    else setState('on', 'Online', 'Aktif di +' + s.number + '. Panggil dengan !menu.');

    $('power').setAttribute('aria-checked', String(enabled));
    window.ChatView.online(!!s.connected, enabled);
    $('goLink').hidden = !enabled || !s.running || !!s.paired;
    if (s.paired && tab === 'Link') { showTab('Bot'); Native.toast('WhatsApp tertaut'); }
    showQr(s.qrState || '', s.qr || '');
    $('unlinked').hidden = !!s.paired;
    $('linked').hidden = !s.paired;
    if (s.paired) {
      $('number').textContent = '+' + s.number;
      $('handled').textContent = s.handled || 0;
      $('codeBox').hidden = true;
    }
    $('rowBattery').classList.toggle('ok', !!info.battery);
    $('battery').hidden = !!info.battery;
    $('rowSamsung').hidden = info.samsung === false;

    var log = (s.logs || []).slice(-60).join('\n') || 'Belum ada catatan.';
    var el = $('log');
    if (el.textContent !== log) {
      var atEnd = el.scrollHeight - el.scrollTop - el.clientHeight < 30;
      el.textContent = log;
      if (atEnd) el.scrollTop = el.scrollHeight;
    }
  }

  function loadConfig() {
    var c = parse(A ? A.getConfig() : '{}', {});
    FIELDS.forEach(function (f) { $(f).value = c[f] || ''; });
  }

  function saveConfig() {
    var c = parse(A.getConfig(), {});
    FIELDS.forEach(function (f) { c[f] = $(f).value.trim(); });
    var ok = A.saveConfig(JSON.stringify(c));
    Native.toast(ok ? 'Kunci tersimpan' : 'Kunci gagal disimpan');
    missingKeys();
  }

  function owners(c) {
    return String(c.owner || '').split(/[,;\n]+/).map(function (n) { return n.trim(); }).filter(Boolean);
  }

  // 0812 dan 62812 dianggap nomor yang sama
  function phoneKey(n) {
    var d = n.replace(/\D/g, '');
    return d.charAt(0) === '0' ? '62' + d.slice(1) : d;
  }

  function showOwners(list) {
    var box = $('ownerList');
    box.textContent = '';
    list.forEach(function (n) {
      var item = document.createElement('li');
      var label = document.createElement('span');
      var remove = document.createElement('button');
      label.textContent = n;
      remove.className = 'soft';
      remove.textContent = 'Hapus';
      remove.onclick = function () {
        if (!A) return;
        saveAccess(function (c) {
          c.owner = owners(c).filter(function (o) { return phoneKey(o) !== phoneKey(n); }).join(',');
        }, 'Nomor dihapus');
      };
      item.appendChild(label);
      item.appendChild(remove);
      box.appendChild(item);
    });
  }

  function showAccess() {
    var config = parse(A ? A.getConfig() : '{}', {});
    var priv = !!config.private;
    showOwners(owners(config));
    $('modePublic').classList.toggle('on', !priv);
    $('modePrivate').classList.toggle('on', priv);
    $('modePublic').setAttribute('aria-selected', String(!priv));
    $('modePrivate').setAttribute('aria-selected', String(priv));
    $('modeNote').textContent = priv ? 'Cuma kamu dan nomor di daftar yang dijawab. Yang lain diabaikan.' : 'Semua orang yang mengirim perintah akan dijawab. Suara buatanmu tetap khusus kamu dan nomor di daftar.';
  }

  function showOptions() {
    var c = parse(A ? A.getConfig() : '{}', {});
    $('useContext').checked = !c.noContext;
    var limit = typeof c.dailyLimit === 'number' ? c.dailyLimit : 20, reaction = REACTIONS[c.reaction] ? c.reaction : '',
      long = LONG[c.longAnswer] ? c.longAnswer : '';
    chips('dailyLimit', [10, 20, 50, 0], limit, function (n) { return n ? String(n) : 'Bebas'; }, function (n) {
      return n ? 'Batasnya ' + n + ' permintaan sehari' : 'Tanpa batas harian';
    });
    chips('reaction', ['', 'gerak', 'mati'], reaction, function (k) { return REACTIONS[k][0]; }, function (k) { return REACTIONS[k][1]; });
    $('reactionNote').textContent = REACTIONS[reaction][2];
    chips('longAnswer', ['', 'word', 'teks'], long, function (k) { return LONG[k][0]; }, function (k) { return LONG[k][1]; });
    $('longNote').textContent = LONG[long][2];
  }

  // Nama, pesan setelah dipilih, dan keterangan tiap pilihan reaksi.
  var REACTIONS = {
    '': ['Sekali', 'Reaksi paling banyak sekali', 'Paling banyak satu emoji untuk satu permintaan, dan hanya kalau pengerjaannya lebih dari 3 detik. Jadi notifikasi tidak berisik.'],
    gerak: ['Bergerak', 'Reaksi bergerak menyala', 'Emojinya tetap ganti, tapi pelan. Muncul setelah 3 detik, ganti sekitar 9 detik kemudian, lalu makin jarang. Paling banyak empat kali untuk satu permintaan.'],
    mati: ['Mati', 'Reaksi dimatikan', 'Tidak ada emoji sama sekali, langsung jawabannya saja.']
  };

  // Bentuk jawaban panjang, dengan susunan yang sama.
  var LONG = {
    '': ['PDF', 'Jawaban panjang dikirim sebagai PDF', 'Tugas kuliah dan jawaban panjang lain otomatis jadi PDF yang rapi. Balas filenya dengan jadikan word kalau mau versi Word.'],
    word: ['Word', 'Jawaban panjang dikirim sebagai Word', 'Tugas kuliah dan jawaban panjang lain otomatis jadi Word yang bisa diedit, termasuk rumusnya.'],
    teks: ['Teks', 'Jawaban panjang tetap di chat', 'Semua dijawab di chat. PDF dan Word hanya dibuat kalau diminta.']
  };

  // Deretan pilihan yang langsung tersimpan saat ditekan.
  function chips(key, list, now, name, done) {
    var box = $(key);
    box.textContent = '';
    list.forEach(function (value) {
      var chip = document.createElement('button');
      chip.className = value === now ? 'chip on' : 'chip';
      chip.textContent = name(value);
      chip.setAttribute('aria-pressed', String(value === now));
      chip.onclick = function () {
        if (!A) return;
        var c = parse(A.getConfig(), {});
        c[key] = value;
        Native.toast(A.saveConfig(JSON.stringify(c)) ? done(value) : 'Pilihan gagal disimpan');
        showOptions();
      };
      box.appendChild(chip);
    });
  }

  function saveOption(id, key, on, off) {
    $(id).onchange = function () {
      if (!A) return;
      var c = parse(A.getConfig(), {});
      c[key] = !$(id).checked;
      Native.toast(A.saveConfig(JSON.stringify(c)) ? ($(id).checked ? on : off) : 'Pilihan gagal disimpan');
      showOptions();
    };
  }

  function saveAccess(change, message) {
    var c = parse(A.getConfig(), {});
    change(c);
    Native.toast(A.saveConfig(JSON.stringify(c)) ? message : 'Pilihan gagal disimpan');
    showAccess();
  }

  function showImage() {
    var src = A ? A.menuImage() : 'menu.jpg';
    if (src) $('menuImg').src = src;
  }

  window.onMenuImage = showImage;

  var picked = { sample: false };
  var busy = false;
  var removeArmed = { n: 0, at: 0 };

  function voiceButtons() {
    $('addVoice').disabled = busy || !picked.sample;
  }

  function resetPicks() {
    picked.sample = false;
    $('pickSample').textContent = 'Pilih file suara';
    voiceButtons();
  }

  function showVoices() {
    var list = parse(A ? A.voices() : '[]', []);
    var box = $('voiceList');
    box.textContent = '';
    $('voiceGroup').hidden = !list.length;
    list.forEach(function (v) {
      var item = document.createElement('li');
      var label = document.createElement('span');
      var remove = document.createElement('button');
      label.textContent = '!' + (v.call || 'vn' + v.n) + '\nKetuk untuk ganti nama';
      remove.className = 'soft';
      remove.textContent = 'Hapus';
      remove.onclick = function () {
        if (removeArmed.n !== v.n || Date.now() - removeArmed.at > 4000) {
          removeArmed = { n: v.n, at: Date.now() };
          Native.toast('Ketuk sekali lagi untuk menghapus suara ini');
          return;
        }
        remove.disabled = true;
        A.removeVoice(v.n);
      };
      // Ketuk namanya untuk mengganti. Nama itu sekaligus jadi perintah, misalnya !spesial.
      label.onclick = function () {
        var input = document.createElement('input');
        var save = document.createElement('button');
        input.type = 'text';
        input.maxLength = 16;
        input.value = v.name;
        input.setAttribute('aria-label', 'Nama suara');
        save.className = 'soft';
        save.textContent = 'Simpan';
        save.onclick = function () {
          var err = A.renameVoice(v.n, input.value.trim());
          Native.toast(err || 'Nama diganti');
          if (!err) showVoices();
        };
        item.replaceChild(input, label);
        item.replaceChild(save, remove);
        input.focus();
      };
      item.appendChild(label);
      item.appendChild(remove);
      item.appendChild(twinRow(v));
      item.appendChild(styleNote(v));
      item.appendChild(moodRow(v));
      box.appendChild(item);
    });
  }

  // Mesin yang sangat mirip. Terbuka sesudah pemilik suaranya membaca satu kalimat acak langsung di HP ini.
  var proving = { n: 0, sentence: '', state: '', msg: '' }, twinTimer = 0;

  function make(tag, cls, text) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text) e.textContent = text;
    return e;
  }

  function size(mb) { return mb >= 950 ? (mb / 1000).toFixed(1).replace('.', ',') + ' GB' : mb + ' MB'; }

  function twinRow(v) {
    var wrap = make('div', 'style twin'), t = parse(A && A.twinState ? A.twinState() : '{}', {});
    if (!t.bisa) { wrap.hidden = true; return wrap; }
    if (v.twin === 'lama') {
      wrap.appendChild(make('p', 'hint', 'Mau jauh lebih mirip? Hapus suara ini, lalu tambahkan lagi rekamannya.'));
      return wrap;
    }
    if (v.twin === 'izin') {
      if (t.siap) { wrap.appendChild(make('p', 'twin-on', 'Sangat mirip aktif')); return wrap; }
      var get = make('button', 'soft wide', t.persen >= 0 ? 'Mengunduh mesin ' + t.persen + '%' : 'Unduh mesin suaranya, ' + size(t.sisa));
      get.disabled = t.persen >= 0;
      get.dataset.twin = '1';
      get.onclick = function () { A.twinDownload(); watchTwin(); showVoices(); };
      wrap.appendChild(get);
      wrap.appendChild(make('p', 'hint', 'Cukup sekali, sebaiknya pakai Wi-Fi. Sebelum selesai, suaranya masih memakai mesin biasa.'));
      if (t.persen >= 0) watchTwin();
      return wrap;
    }
    if (proving.n !== v.n) {
      var open = make('button', 'soft wide', 'Buat jauh lebih mirip');
      open.onclick = function () { proving = { n: v.n, sentence: A.voiceSentence(), state: '', msg: '' }; showVoices(); };
      wrap.appendChild(open);
      return wrap;
    }
    wrap.appendChild(make('p', 'hint', 'Pemilik suaranya perlu membaca kalimat ini langsung di HP ini, tanda dia setuju suaranya ditiru. Suara orang yang tidak ada di sini tidak bisa dibuka.'));
    wrap.appendChild(make('p', 'sentence', proving.sentence));
    var row = make('div', 'row'), on = proving.state === 'rekam', wait = proving.state === 'cek';
    var go = make('button', on ? 'primary' : 'soft', wait ? 'Mencocokkan' : on ? 'Selesai membaca' : 'Mulai rekam'), no = make('button', 'soft', 'Batal');
    go.disabled = wait;
    go.onclick = function () {
      proving.msg = '';
      if (on) { proving.state = 'cek'; A.recordStop(v.n, proving.sentence); showVoices(); } else A.recordStart();
    };
    no.disabled = wait;
    no.onclick = function () { A.recordCancel(); proving = { n: 0, sentence: '', state: '', msg: '' }; showVoices(); };
    row.appendChild(no);
    row.appendChild(go);
    wrap.appendChild(row);
    var msg = make('p', 'hint', on ? 'Merekam. Baca dengan suara biasa, lalu ketuk Selesai membaca.' : proving.msg);
    msg.setAttribute('role', 'status');
    wrap.appendChild(msg);
    return wrap;
  }

  // 'izin' berarti Android sedang menanyakan izin mikrofon.
  window.onRecord = function (err) {
    if (err === 'izin' || !proving.n) return;
    proving.state = err ? '' : 'rekam';
    proving.msg = err;
    showVoices();
  };

  window.onProof = function (err, n) {
    if (err) {
      // Kalimatnya diganti tiap percobaan.
      proving = { n: n, sentence: A.voiceSentence(), state: '', msg: err };
    } else {
      proving = { n: 0, sentence: '', state: '', msg: '' };
      Native.toast(parse(A.twinState(), {}).siap ? 'Cocok. Sekarang suaranya jauh lebih mirip' : 'Cocok. Tinggal unduh mesin suaranya');
    }
    showVoices();
  };

  function watchTwin() {
    clearInterval(twinTimer);
    twinTimer = setInterval(function () {
      var t = parse(A.twinState(), {}), b = document.querySelectorAll('[data-twin]');
      if (t.persen < 0) return;
      for (var i = 0; i < b.length; i++) { b[i].disabled = true; b[i].textContent = t.persen > 99 ? 'Memeriksa unduhan' : 'Mengunduh mesin ' + t.persen + '%'; }
    }, 1000);
  }

  window.onTwin = function (err) {
    clearInterval(twinTimer);
    Native.toast(err || 'Mesin suaranya siap. Suaramu sekarang jauh lebih mirip');
    showVoices();
  };

  // Catatan gaya bicara di bawah tiap suara. Ketuk untuk mengubah.
  function styleNote(v) {
    var wrap = document.createElement('div');
    var show = document.createElement('button');
    wrap.className = 'style';
    show.className = 'note-link';
    show.textContent = v.style ? 'Gaya bicara. ' + v.style : 'Tambah catatan gaya bicara';
    show.onclick = function () {
      var area = document.createElement('textarea');
      var row = document.createElement('div');
      var ask = document.createElement('button');
      var save = document.createElement('button');
      area.rows = 5;
      area.maxLength = 600;
      area.value = v.style || '';
      area.id = 'style' + v.n;
      area.placeholder = 'Misalnya santai, suka manggil bro, sering bilang gas, kalimatnya pendek. Atau tulis singkat, kayak penyiar radio, lalu ketuk Carikan pakai AI.';
      area.setAttribute('aria-label', 'Catatan gaya bicara');
      row.className = 'row';
      ask.className = 'soft';
      ask.textContent = 'Carikan pakai AI';
      ask.dataset.ask = v.n;
      ask.onclick = function () {
        if (!area.value.trim()) { Native.toast('Tulis dulu gayanya, misalnya kayak penyiar radio'); return; }
        ask.disabled = true;
        ask.textContent = 'Mencari';
        A.suggestStyle(v.n, area.value.trim());
      };
      save.className = 'soft';
      save.textContent = 'Simpan';
      save.onclick = function () {
        var note = area.value.trim();
        var err = A.setVoiceStyle(v.n, note);
        Native.toast(err || (note ? 'Gaya bicara disimpan' : 'Catatan dihapus'));
        if (!err) showVoices();
      };
      row.appendChild(ask);
      row.appendChild(save);
      wrap.textContent = '';
      wrap.appendChild(area);
      wrap.appendChild(row);
      area.focus();
    };
    wrap.appendChild(show);
    return wrap;
  }

  // Contoh nada asli tiap suara. Ketuk untuk menambah, ketuk dua kali pada yang sudah ada untuk menghapus.
  var MOODS = [['marah', 'Marah'], ['senang', 'Senang'], ['sedih', 'Sedih'], ['lembut', 'Lembut']];
  var extraArmed = { key: '', at: 0 };

  function moodRow(v) {
    var wrap = document.createElement('div');
    var title = document.createElement('p');
    var row = document.createElement('div');
    wrap.className = 'style moods';
    title.className = 'hint';
    title.textContent = 'Contoh nada, boleh dikosongkan';
    row.className = 'chips';
    MOODS.forEach(function (m) {
      var has = (v.extra || []).indexOf(m[0]) >= 0;
      var chip = document.createElement('button');
      chip.className = has ? 'chip on' : 'chip';
      chip.textContent = m[1];
      chip.setAttribute('aria-pressed', has ? 'true' : 'false');
      chip.onclick = function () {
        if (!has) {
          Native.toast('Pilih rekaman orangnya saat ' + m[0] + ', minimal 4 detik');
          A.pickExtra(v.n, m[0]);
          return;
        }
        var key = v.n + m[0];
        if (extraArmed.key !== key || Date.now() - extraArmed.at > 4000) {
          extraArmed = { key: key, at: Date.now() };
          Native.toast('Ketuk sekali lagi untuk menghapus contoh ini');
          return;
        }
        A.removeExtra(v.n, m[0]);
        showVoices();
      };
      row.appendChild(chip);
    });
    wrap.appendChild(title);
    wrap.appendChild(row);
    return wrap;
  }

  // null berarti rekamannya sedang diolah.
  window.onVoiceExtra = function (err) {
    if (err === null) { Native.toast('Mengolah rekaman'); return; }
    Native.toast(err || 'Contoh nada ditambahkan');
    showVoices();
  };

  window.onVoiceStyle = function (err, n, text) {
    var ask = document.querySelector('[data-ask="' + n + '"]');
    if (ask) {
      ask.disabled = false;
      ask.textContent = 'Carikan pakai AI';
    }
    var area = $('style' + n);
    if (err) Native.toast(err);
    else if (area) {
      area.value = text;
      Native.toast('Cek dulu, lalu ketuk Simpan');
    }
  };

  window.onVoiceReading = function () {
    $('pickSample').textContent = 'Membaca rekaman';
    picked.sample = false;
    voiceButtons();
  };

  window.onVoiceFile = function (_sample, ok, text, seconds) {
    picked.sample = ok;
    $('pickSample').textContent = ok ? text + ', ' + seconds + ' detik' : 'Pilih file suara';
    $('voiceMsg').textContent = ok ? '' : text;
    voiceButtons();
  };

  window.onVoiceAdded = function (err, n, note) {
    busy = false;
    $('addVoice').textContent = 'Tambah suara';
    var made = parse(A ? A.voices() : '[]', []).filter(function (v) { return v.n === n; })[0];
    $('voiceMsg').textContent = err || 'Suara jadi. Coba !' + (made && made.call || 'vn' + n) + ' di WhatsApp.' + (note ? ' Cara bicaranya belum tercatat. ' + note : '');
    if (!err) {
      $('voiceName').value = '';
      resetPicks();
      showVoices();
    }
    voiceButtons();
  };

  window.onVoiceRemoved = function (err) {
    Native.toast(err || 'Suara dihapus');
    showVoices();
  };

  $('pickSample').onclick = function () { if (A) A.pickVoice(true); };
  $('addVoice').onclick = function () {
    if (!A) return;
    busy = true;
    voiceButtons();
    this.textContent = 'Membuat suara';
    $('voiceMsg').textContent = A.voiceReady() ? 'Tunggu sebentar.' : 'Mengunduh mesin suara sekitar 190 MB. Ini cuma sekali.';
    A.addVoice($('voiceName').value.trim(), $('learnStyle').checked);
  };

  window.onPair = function (ok, text) {
    $('pair').disabled = false;
    $('pair').textContent = 'Minta kode';
    if (!ok) { $('codeBox').hidden = true; Native.toast(text); return; }
    $('code').textContent = text;
    $('codeBox').hidden = false;
    refresh();
  };

  window.onLogout = function (err) {
    if (err) Native.toast(err);
    refresh();
  };

  $('power').onclick = function () {
    if (!A) return;
    if (enabled) A.stopBot(); else A.startBot();
    Native.vibrate(20);
    setTimeout(refresh, 250);
  };
  $('pair').onclick = function () {
    var phone = $('phone').value.trim();
    if (phone.replace(/\D/g, '').length < 9) { Native.toast('Isi dulu nomor WhatsApp untuk bot'); return; }
    this.disabled = true;
    this.textContent = 'Meminta kode';
    $('codeBox').hidden = true;
    A.pair(phone);
  };
  $('copyCode').onclick = function () {
    Native.copy($('code').textContent.replace('-', ''));
    Native.toast('Kode disalin');
  };
  var logoutArmed = 0;
  $('logout').onclick = function () {
    if (Date.now() - logoutArmed > 4000) {
      logoutArmed = Date.now();
      Native.toast('Ketuk sekali lagi untuk memutus tautan');
      return;
    }
    A.logout();
  };
  $('battery').onclick = function () { A.askBattery(); };
  ['Bot', 'Voice', 'Key', 'Set'].forEach(function (n) { $('nav' + n).onclick = function () { showTab(n); }; });
  $('noKeys').onclick = function () { showTab('Key'); };
  $('goLink').onclick = function () { showTab('Link'); };
  $('modeQr').onclick = function () { showMode(true); };
  $('modeCode').onclick = function () {
    showMode(false);
    if (A) A.hideQr();
  };
  $('showQr').onclick = function () {
    if (!A) return;
    $('codeBox').hidden = true;
    showQr('loading', '');
    $('qrImg').removeAttribute('src');
    A.showQr();
  };
  $('hideQr').onclick = function () { if (A) A.hideQr(); setTimeout(refresh, 300); };
  window.onQr = function (err) {
    if (err) Native.toast(err);
    setTimeout(refresh, 200);
  };
  // Tombol kembali Android pulang ke beranda dulu.
  window.onAndroidBack = function () {
    if (tab === 'Bot') return false;
    if (tab === 'Chat' && window.ChatView.back()) return true;
    showTab('Bot');
    return true;
  };
  $('goChat').onclick = function () { showTab('Chat'); };
  window.goHome = function () { showTab('Bot'); };
  $('samsung').onclick = function () { A.openSamsungBattery(); };
  $('save').onclick = saveConfig;
  $('modePublic').onclick = function () {
    if (A) saveAccess(function (c) { c.private = false; }, 'Mode publik');
  };
  $('modePrivate').onclick = function () {
    if (A) saveAccess(function (c) { c.private = true; }, 'Mode privat');
  };
  $('saveOwner').onclick = function () {
    if (!A) return;
    var added = owners({ owner: $('owner').value });
    if (!added.length || added.some(function (n) { return phoneKey(n).length < 9; })) {
      Native.toast('Nomor belum lengkap');
      return;
    }
    saveAccess(function (c) {
      var list = owners(c);
      added.forEach(function (n) {
        if (!list.some(function (o) { return phoneKey(o) === phoneKey(n); })) list.push(n);
      });
      c.owner = list.join(',');
    }, 'Nomor ditambahkan');
    $('owner').value = '';
  };
  $('showKeys').onchange = function () {
    var type = this.checked ? 'text' : 'password';
    FIELDS.forEach(function (f) { $(f).type = type; });
  };
  $('pickImg').onclick = function () { A.pickMenuImage(); };
  $('resetImg').onclick = function () { A.resetMenuImage(); };

  saveOption('useContext', 'noContext', 'Bot memahami obrolan sekitar', 'Dimatikan, catatannya dihapus');

  loadConfig();
  showOptions();
  showAccess();
  if (A) missingKeys();
  showImage();
  showVoices();
  refresh();
  setInterval(function () { if (!document.hidden) refresh(); }, 1500);
  document.addEventListener('visibilitychange', refresh);
})();
