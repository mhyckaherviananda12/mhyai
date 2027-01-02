// Lembar Obrolan baru dan grup baru, susunannya mengikuti MhyWa.
(function () {
  'use strict';
  var Chat = window.ChatView, K = Chat.kit, Gerak = window.Gerak;
  var $ = function (id) { return document.getElementById(id); }, el = K.el, icon = K.icon, call = K.call;
  var ABC = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ#'.split('');
  var mode = '', people = [], often = [], me = '', picked = [], moving = null, spots = {}, asked = 0, busy = false;

  /* ---------- Membuka dan menutup ---------- */

  function open() {
    if (mode) return;
    var turn = ++asked, there = false;
    mode = 'chat'; picked = [];
    $('freshFind').value = '';
    // Daftarnya disiapkan dulu sebentar, supaya lembarnya naik dengan isi yang sudah lengkap.
    var got = call('contacts').then(function (r) { people = r.people || []; often = r.often || []; me = r.me || ''; there = true; }, K.fail);
    Promise.race([got, new Promise(function (ok) { setTimeout(ok, 170); })]).then(function () {
      if (mode !== 'chat' || turn !== asked) return;
      if (moving) moving.stop(); // penutupan sebelumnya diselesaikan dulu, karena ikut mengosongkan daftarnya
      draw();
      $('fresh').hidden = false;
      Chat.covered();
      $('freshDim').style.opacity = '';
      Gerak.play($('freshDim'), [{ opacity: 0 }, { opacity: 1 }], 300);
      moving = Gerak.play($('freshLeaf'), [{ transform: 'translateY(100%)' }, { transform: 'none' }], 420, { heavy: true, done: function () { moving = null; if (!there) got.then(function () { if (mode === 'chat') draw(); }); } });
    });
  }
  function close() {
    if (!mode) return;
    mode = ''; asked++;
    if ($('fresh').contains(document.activeElement)) document.activeElement.blur();
    $('freshFind').blur();
    if (moving) moving.stop();
    Gerak.play($('freshDim'), [{ opacity: 1 }, { opacity: 0 }], 260);
    moving = Gerak.play($('freshLeaf'), [{ transform: 'none' }, { transform: 'translateY(100%)' }], 300, { heavy: true, ease: 'cubic-bezier(.4, 0, .8, .6)', done: function () {
      moving = null;
      $('fresh').hidden = true;
      $('freshList').textContent = '';
      Chat.covered();
    } });
  }
  function go(to) {
    var back = to === 'chat' || to === 'group' && mode === 'name';
    mode = to;
    $('freshFind').value = '';
    draw();
    $('freshList').scrollTop = 0;
    Gerak.play($('freshList'), [{ opacity: 0, transform: 'translateX(' + (back ? -40 : 40) + 'px)' }, { opacity: 1, transform: 'none' }], 300);
  }

  /* ---------- Isi lembar ---------- */

  var TITLES = { chat: 'Obrolan baru', group: 'Tambah anggota', name: 'Grup baru' };

  function row(c, sub, pick) {
    var b = el('button', 'wa-pal' + (pick && isPicked(c) ? ' on' : '')), t = el('span', 'wa-name');
    b.appendChild(K.face(c.id, c.name, c.group));
    t.appendChild(el('strong', '', c.name));
    if (sub) t.appendChild(el('small', '', sub));
    b.appendChild(t);
    if (pick) b.appendChild(el('i', 'wa-tick'));
    b.onclick = function () {
      if (!pick) return choose(c);
      if (isPicked(c)) picked = picked.filter(function (p) { return p.id !== c.id; }); else picked.push(c);
      document.querySelectorAll('#freshList .wa-pal').forEach(function (o) { if (o.dataset.id === c.id) o.classList.toggle('on', isPicked(c)); });
      drawTop();
    };
    b.dataset.id = c.id;
    return b;
  }
  function isPicked(c) { return picked.some(function (p) { return p.id === c.id; }); }
  // Kartunya disediakan dulu setinggi isinya, barisnya baru dibuat saat hampir terlihat. Ratusan kontak jadi tetap ringan.
  var ROW = 60, near = new IntersectionObserver(function (list) {
    list.forEach(function (e) { if (e.isIntersecting) fill(e.target); });
  }, { root: $('freshList'), rootMargin: '700px' });
  function fill(s) {
    near.unobserve(s);
    if (!s.rows) return;
    s.rows.forEach(function (r) { s.lastChild.appendChild(r()); });
    s.rows = null;
    s.lastChild.style.height = '';
  }
  function card(title, rows, now) {
    var s = el('section'), box = el('div', 'pals');
    if (title) s.appendChild(el('h4', '', title));
    box.style.height = rows.length * ROW + 'px';
    s.appendChild(box);
    s.rows = rows;
    if (now) fill(s); else near.observe(s);
    return s;
  }
  function rowsOf(list, sub, pick) { return list.map(function (c) { return function () { return row(c, typeof sub === 'function' ? sub(c) : sub, pick); }; }); }
  function act(name, title, sub, run) { return function () { return action(name, title, sub, run); }; }
  function action(name, title, sub, run) {
    var b = el('button', 'wa-pal act-row'), t = el('span', 'wa-name');
    b.appendChild(icon(name));
    t.appendChild(el('strong', '', title));
    if (sub) t.appendChild(el('small', '', sub));
    b.appendChild(t);
    b.onclick = run;
    return b;
  }
  function letter(name) { var c = name.trim().charAt(0).toUpperCase().normalize('NFD').charAt(0); return ABC.indexOf(c) >= 0 ? c : '#'; }

  function drawTop() {
    $('freshTitle').textContent = TITLES[mode];
    $('freshBack').hidden = mode === 'chat';
    $('freshOff').hidden = mode !== 'chat';
    $('freshNext').hidden = mode === 'chat';
    $('freshNext').textContent = mode === 'group' ? 'Lanjut' : busy ? 'Membuat' : 'Buat';
    $('freshNext').disabled = mode === 'group' ? !picked.length : busy || !$('freshName') || !$('freshName').value.trim();
    $('freshSeek').hidden = mode === 'name';
    var bar = $('freshPicked');
    bar.hidden = mode !== 'group' || !picked.length;
    bar.textContent = '';
    picked.forEach(function (c) {
      var b = el('button'), cross = el('i');
      b.setAttribute('aria-label', 'Keluarkan ' + c.name);
      b.appendChild(K.face(c.id, c.name, false));
      cross.appendChild(icon('close'));
      b.appendChild(cross);
      b.appendChild(el('small', '', c.name.split(' ')[0]));
      b.onclick = function () { picked = picked.filter(function (p) { return p.id !== c.id; }); draw(); };
      bar.appendChild(b);
    });
  }

  function draw() {
    var box = $('freshList'), q = $('freshFind').value.trim().toLowerCase(), pick = mode === 'group', frag = document.createDocumentFragment();
    drawTop();
    spots = {};
    box.textContent = '';
    $('freshIndex').hidden = !!q || mode === 'name';
    if (mode === 'name') { drawName(box); drawTop(); return; }
    var alone = people.filter(function (c) { return !c.group && c.id !== me; });
    if (q) {
      var found = alone.concat(pick ? [] : people.filter(function (c) { return c.group; })).filter(function (c) { return K.matches(c, q); }).slice(0, 120);
      if (found.length) frag.appendChild(card('', rowsOf(found, function (c) { return c.group ? 'Grup' : ''; }, pick), true));
      else if (q.replace(/\D/g, '').length > 7 && !/[a-z]/.test(q)) {
        var n = q.replace(/[^\d+]/g, '').replace(/^0/, '+62').replace(/^(?!\+)/, '+');
        frag.appendChild(card('Nomor yang belum disimpan', [act('chat', n, 'Ketuk untuk mengecek lalu membuka chatnya', function () { dial(q, this); })], true));
      } else frag.appendChild(K.empty('Tidak ditemukan', 'Coba nama lain, atau tulis nomornya lengkap.'));
      box.appendChild(frag);
      return;
    }
    if (!pick) frag.appendChild(card('', [act('pair', 'Grup baru', '', function () { go('group'); })], true));
    var top = often.map(function (id) { return people.filter(function (c) { return c.id === id; })[0]; }).filter(function (c) { return c && c.id !== me && !(pick && c.group); });
    if (top.length) frag.appendChild(card('Sering dihubungi', rowsOf(top, '', pick), true));
    if (!pick && me) frag.appendChild(card('Kontak di WhatsApp', rowsOf([{ id: me, name: 'Nomor saya (Kamu)' }], 'Catatan saya'), true));
    var by = {};
    alone.forEach(function (c) { var l = letter(c.name); (by[l] = by[l] || []).push(c); });
    // Nomor yang belum disimpan ditaruh paling bawah, sesudah semua nama.
    if (by['#']) by['#'].sort(function (a, b) { return (a.name.charAt(0) === '+') - (b.name.charAt(0) === '+'); });
    ABC.forEach(function (l) {
      if (!by[l]) return;
      spots[l] = card(l, rowsOf(by[l], '', pick));
      frag.appendChild(spots[l]);
    });
    if (!alone.length) frag.appendChild(K.empty('Belum ada kontak', 'Kontak datang dari WhatsApp di HP utama sesudah ditautkan.'));
    box.appendChild(frag);
  }

  function drawName(box) {
    var i = el('input'), c = el('div', 'pals name-row');
    i.id = 'freshName'; i.maxLength = 100; i.type = 'text'; i.autocomplete = 'off';
    i.placeholder = 'Nama grup';
    i.setAttribute('aria-label', 'Nama grup');
    i.oninput = drawTop;
    c.appendChild(i);
    box.appendChild(c);
    box.appendChild(el('p', 'fact', picked.length + ' anggota akan langsung ditambahkan.'));
    box.appendChild(card('Anggota', picked.map(function (p) { return function () { var b = row(p, ''); b.disabled = true; return b; }; }), true));
    setTimeout(function () { if (i.isConnected) i.focus(); }, 320);
  }

  function choose(c) {
    close();
    K.enter(K.chat(c.id) || { id: c.id, name: c.id === me ? 'Kamu (pesan ke diri sendiri)' : c.name, group: c.group });
  }
  function dial(q, b) {
    if (!K.online()) return K.toast('Bot belum tersambung ke WhatsApp');
    b.disabled = true;
    call('lookup', { text: q }).then(function (c) { b.disabled = false; if (mode) choose(c); }, function (e) { b.disabled = false; K.fail(e); });
  }
  function create() {
    if (!K.online()) return K.toast('Bot belum tersambung ke WhatsApp');
    busy = true; drawTop();
    call('createGroup', { name: $('freshName').value.trim(), members: picked.map(function (p) { return p.id; }) }).then(function (g) {
      busy = false;
      K.toast('Grup dibuat');
      if (mode) { close(); K.enter(g); }
    }, function (e) { busy = false; if (mode) drawTop(); K.fail(e); });
  }

  /* ---------- Huruf di samping ---------- */

  ABC.forEach(function (l) { $('freshIndex').appendChild(el('span', '', l)); });
  var lastLetter = '';
  function slide(e) {
    var r = this.getBoundingClientRect(), i = Math.max(0, Math.min(ABC.length - 1, Math.floor((e.clientY - r.top) / r.height * ABC.length)));
    if (ABC[i] === lastLetter) return;
    lastLetter = ABC[i];
    while (i < ABC.length && !spots[ABC[i]]) i++;
    if (i === ABC.length) for (i = ABC.length - 1; i >= 0 && !spots[ABC[i]]; i--) { /* mundur ke huruf terakhir yang ada */ }
    if (i < 0) return;
    $('freshList').scrollTop = spots[ABC[i]].offsetTop - 4;
    window.Native.vibrate(5);
  }
  $('freshIndex').addEventListener('pointerdown', function (e) { lastLetter = ''; try { this.setPointerCapture(e.pointerId); } catch (x) { /* tidak apa */ } slide.call(this, e); });
  $('freshIndex').addEventListener('pointermove', function (e) { if (e.buttons || e.pressure) slide.call(this, e); });

  $('freshFind').oninput = function () { draw(); $('freshList').scrollTop = 0; };
  $('freshOff').onclick = function () { close(); };
  $('freshDim').onclick = function () { close(); };
  $('freshBack').onclick = back;
  $('freshNext').onclick = function () { if (mode === 'group') go('name'); else create(); };
  K.put('freshOff', 'close'); K.put('freshBack', 'back');
  $('freshSeek').insertBefore(icon('find'), $('freshFind'));

  function back() {
    if (!mode) return false;
    if (mode === 'name') go('group'); else if (mode === 'group') { picked = []; go('chat'); } else close();
    return true;
  }

  window.Baru = { open: open, back: back, on: function () { return !!mode; } };
})();
