(function () {
  'use strict';
  var A = window.Android;
  var $ = function (id) { return document.getElementById(id); };
  var FIELDS = ['groqKey', 'geminiKey', 'cfAccount', 'cfToken'];
  var last = { running: false, paired: false };
  var enabled = false;

  function parse(text, fallback) {
    try { return JSON.parse(text) || fallback; } catch (e) { return fallback; }
  }

  function setState(cls, title, sub) {
    $('dot').className = cls;
    $('stateText').textContent = title;
    $('stateSub').textContent = sub;
  }

  function refresh() {
    if (!A) return;
    var s = parse(A.status(), {});
    var info = parse(A.info(), {});
    last = s;
    enabled = !!info.enabled;

    if (!enabled) setState('', 'Mati', 'Tekan Mulai untuk menyalakan bot.');
    else if (s.problem) setState('bad', 'Perlu dicek', s.problem);
    else if (!s.running) setState('wait', 'Menyalakan', 'Tunggu sebentar.');
    else if (!s.paired) setState('wait', 'Belum tertaut', 'Tautkan WhatsApp di bawah.');
    else if (!s.connected) setState('wait', 'Menyambung', 'Menunggu internet dan WhatsApp.');
    else setState('on', 'Online', 'Bot siap dipanggil dengan !menu.');

    $('power').textContent = enabled ? 'Stop' : 'Mulai';
    $('power').classList.toggle('stop', enabled);
    $('unlinked').hidden = !!s.paired;
    $('linked').hidden = !s.paired;
    if (s.paired) {
      $('number').textContent = '+' + s.number;
      $('handled').textContent = s.handled || 0;
      $('codeBox').hidden = true;
    }
    $('rowBattery').classList.toggle('ok', !!info.battery);
    $('rowNotif').classList.toggle('ok', !!info.notif);
    $('battery').hidden = !!info.battery;
    $('notif').hidden = !!info.notif;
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
  }

  function showImage() {
    var src = A ? A.menuImage() : 'menu.jpg';
    if (src) $('menuImg').src = src;
  }

  window.onMenuImage = showImage;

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
  $('notif').onclick = function () { A.askNotif(); };
  $('samsung').onclick = function () { A.openSamsungBattery(); };
  $('save').onclick = saveConfig;
  $('showKeys').onchange = function () {
    var type = this.checked ? 'text' : 'password';
    FIELDS.forEach(function (f) { $(f).type = type; });
  };
  $('pickImg').onclick = function () { A.pickMenuImage(); };
  $('resetImg').onclick = function () { A.resetMenuImage(); };

  loadConfig();
  showImage();
  refresh();
  setInterval(function () { if (!document.hidden) refresh(); }, 1500);
  document.addEventListener('visibilitychange', refresh);
})();
