// Tampilan Chat. Semua tulisan orang ditaruh sebagai teks biasa, tidak pernah sebagai HTML.
(function () {
  'use strict';
  var A = window.Android;
  var $ = function (id) { return document.getElementById(id); };
  var ICONS = {
    chats: 'M9.7 4.2c4.1 0 7.2 2.5 7.2 5.9s-3.1 5.9-7.2 5.9c-.9 0-1.7-.1-2.5-.3L3.3 17.2l1.1-3.2A5.4 5.4 0 012.5 10.1c0-3.4 3.1-5.9 7.2-5.9z', chats2: 'M19 9.3c1.6.9 2.6 2.4 2.6 4.2 0 1.3-.5 2.4-1.4 3.3l.9 2.9-3.4-1.2c-.7.2-1.3.3-2.1.3-1.9 0-3.6-.7-4.7-1.8', archive: 'M4 4.5h16v4H4zM5.5 8.5h13v11h-13zM9.5 12.5h5', camf: 'M8.6 4.5h6.8l1.4 2.2H19a2.5 2.5 0 012.5 2.5v8.3A2.5 2.5 0 0119 20H5a2.5 2.5 0 01-2.5-2.5V9.2A2.5 2.5 0 015 6.7h2.2zM12 8.6a4.6 4.6 0 100 9.2 4.6 4.6 0 000-9.2zM12 10.4a2.8 2.8 0 110 5.6 2.8 2.8 0 010-5.6z', mic: 'M12 3.5a2.8 2.8 0 00-2.8 2.8v5a2.8 2.8 0 005.6 0v-5A2.8 2.8 0 0012 3.5zM6 11.2a6 6 0 0012 0M12 17.2v3.3', sticker: 'M12.8 20H8.5A4.5 4.5 0 014 15.5v-7A4.5 4.5 0 018.5 4h7A4.5 4.5 0 0120 8.5v4.3zM12.8 20v-3.4a3.8 3.8 0 013.8-3.8H20', doc: 'M7 3.5h7l4.5 4.5v12.5H7zM14 3.5V8h4.5', callin: 'M5.5 5h2.6l1.3 3.4-1.7 1.3a9.5 9.5 0 004.8 4.8l1.3-1.7 3.4 1.3v2.6c0 .9-.7 1.5-1.6 1.4C9 17.5 4.5 13 3.9 6.6 3.8 5.7 4.6 5 5.5 5zM14 5.5V10h4.5M20 4l-6 6', callout: 'M5.5 5h2.6l1.3 3.4-1.7 1.3a9.5 9.5 0 004.8 4.8l1.3-1.7 3.4 1.3v2.6c0 .9-.7 1.5-1.6 1.4C9 17.5 4.5 13 3.9 6.6 3.8 5.7 4.6 5 5.5 5zM15 4h5v5M20 4l-6 6',
    chat: 'M20.5 11.5a8 7.5 0 01-8.5 7.5 9.5 9.5 0 01-2.9-.45L4.5 20l1.3-3.7A7.2 7.2 0 013.5 11.5 8 7.5 0 0112 4a8 7.5 0 018.5 7.5z', bot: 'M7 8.5h10a2.5 2.5 0 012.5 2.5v5.5A2.5 2.5 0 0117 19H7a2.5 2.5 0 01-2.5-2.5V11A2.5 2.5 0 017 8.5zM12 8.5V5M9.2 13v1.3M14.8 13v1.3', story: 'M12 8.3a3.7 3.7 0 100 7.4 3.7 3.7 0 000-7.4M8.5 4.2a8.6 8.6 0 000 15.6M15.5 4.2a8.6 8.6 0 010 15.6', sift: 'M4.5 7.5h15M7.5 12h9M10.5 16.5h3',
    back: 'M15.5 4L7.5 12l8 8', plus: 'M12 5v14M5 12h14', more: 'M5.5 12v.01M12 12v.01M18.5 12v.01', one: 'M5 12.5l4.5 4.5L19 7.5', two: 'M2.5 12.5L7 17l9-9.5M11.5 16.5l.5.5 9.5-9.5', team: 'M12 11a3.2 3.2 0 100-6.4 3.2 3.2 0 000 6.4zM5 12.5a2.3 2.3 0 100-4.6 2.3 2.3 0 000 4.6zM19 12.5a2.3 2.3 0 100-4.6 2.3 2.3 0 000 4.6zM6 19.5c0-3.3 2.7-5.5 6-5.5s6 2.2 6 5.5zM1.5 18.5c0-2 1.3-3.5 3.5-3.5M22.5 18.5c0-2-1.3-3.5-3.5-3.5', close: 'M6 6l12 12M18 6L6 18', send: 'M3.6 11.2L19.4 4.3a.7.7 0 01.9.9l-6.9 15.8a.7.7 0 01-1.3 0L9.7 14.3 3.6 12.5a.7.7 0 010-1.3zM9.7 14.3L20 4.5',
    down: 'M12 4v12M6.5 11.5L12 17l5.5-5.5M5 20.5h14', low: 'M6 9l6 6 6-6',
    wait: 'M12 7v5l3 2M21 12a9 9 0 11-18 0 9 9 0 0118 0z', reply: 'M10 6l-6 6 6 6M4 12h9a7 7 0 017 7',
    copy: 'M9 9h10v11H9zM5 15V4h10', trash: 'M5 7h14M10 7V4.5h4V7M7 7l1 13h8l1-13', save: 'M12 4v11M7 11l5 5 5-5M5 20h14', open: 'M14 4h6v6M20 4l-9 9M18 14v6H4V6h6',
    group: 'M8.3 11.5a3.4 3.4 0 100-6.8 3.4 3.4 0 000 6.8zM8.3 13.2c-3.9 0-6.8 2-6.8 4.7 0 .8.5 1.2 1.3 1.2h11c.8 0 1.3-.4 1.3-1.2 0-2.7-2.9-4.7-6.8-4.7zM16.8 11.5a2.9 2.9 0 100-5.8 2.9 2.9 0 000 5.8zM15.7 13.3c1.3 1 2.1 2.5 2.1 4.2 0 .6-.1 1.1-.3 1.6h3.9c.7 0 1.2-.4 1.2-1.1 0-2.7-2.9-4.9-6.9-4.7z',
    pin: 'M9 4h6l-1 6 3 3H7l3-3zM12 13v7', mute: 'M5 10v4h3l4 4V6L8 10zM16 10l4 4M20 10l-4 4', play: 'M8 5.5v13l11-6.5z', pause: 'M7 5.5h3.6v13H7zM13.4 5.5H17v13h-3.6z', find: 'M11 4.5a6.5 6.5 0 110 13 6.5 6.5 0 010-13zM15.8 15.8L20 20', person: 'M12 11.6a4 4 0 100-8 4 4 0 000 8zM12 13.5c-4.6 0-8 2.5-8 5.7 0 .9.6 1.3 1.5 1.3h13c.9 0 1.5-.4 1.5-1.3 0-3.2-3.4-5.7-8-5.7z',
    call: 'M6.5 4h3l1.5 4-2 1.5a11 11 0 005.5 5.5l1.5-2 4 1.5v3c0 1-.8 1.7-1.8 1.6C10.6 18.5 5.5 13.4 4.9 5.8 4.8 4.8 5.5 4 6.5 4z', film: 'M4 6h11v12H4zM15 10.5l5-3v9l-5-3', phone: 'M8 3h8v18H8zM11 18h2'
  };
  // Pasangan warna tiap orang, gelap untuk lingkarannya dan terang untuk nama dan gambarnya.
  var COLORS = [['#072C3D', '#53BDEB'], ['#34231C', '#FC9775'], ['#36192B', '#FF72A1'], ['#242446', '#A791FF'], ['#0A2B2F', '#42C7B8'], ['#332A12', '#FFD279'], ['#13321F', '#5BD996'], ['#381C1F', '#FF8F8F']];
  var MONTHS = ['Januari', 'Februari', 'Maret', 'April', 'Mei', 'Juni', 'Juli', 'Agustus', 'September', 'Oktober', 'November', 'Desember'];
  var DAYS = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu'];
  var COMMANDS = { ai: 'AI', bantuan: 'bantuan', suara: 'suara' };

  var shown = false, isOnline = false, isEnabled = false, ready = !!(A && A.chatCall);
  var version = -1, listBusy = false, chats = [], people = [], statuses = [];
  var filter = 'all', chip = 'semua', sub = null, picking = false, finding = false, Gerak = window.Gerak;
  var room = null, roomVersion = 0, limit = 50, hasMore = false, msgs = [], thread = null, open = {}, pending = [], asking = 0, asked = {};
  var replying = null, attached = null, loading = {}, view = null, drafts = {};

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = text;
    return n;
  }
  function icon(name) {
    var s = document.createElementNS('http://www.w3.org/2000/svg', 'svg'), p = document.createElementNS('http://www.w3.org/2000/svg', 'path');
    s.setAttribute('viewBox', '0 0 24 24'); s.setAttribute('aria-hidden', 'true'); p.setAttribute('d', ICONS[name]);
    s.appendChild(p);
    return s;
  }
  function shape(d) { var p = document.createElementNS('http://www.w3.org/2000/svg', 'path'); p.setAttribute('d', d); return p; }
  function put(id, name) { $(id).textContent = ''; $(id).appendChild(icon(name)); }
  function toast(t) { window.Native.toast(t); }

  /* ---------- Permintaan ke mesin ---------- */

  var calls = {}, lastCall = 0;
  window.onChatCall = function (id, err, json) {
    var c = calls[id];
    delete calls[id];
    if (!c) return;
    if (err) c.no(new Error(err)); else c.ok(JSON.parse(json));
  };
  function call(method, args) {
    return new Promise(function (ok, no) {
      if (!ready) return no(new Error('Tidak tersedia'));
      var id = ++lastCall;
      calls[id] = { ok: ok, no: no };
      A.chatCall(id, method, JSON.stringify(args || {}));
    });
  }
  function fail(e) { toast(e.message || 'Gagal, coba lagi'); }

  /* ---------- Waktu, nama, dan tulisan ---------- */

  function two(n) { return (n < 10 ? '0' : '') + n; }
  function clock(at) { var d = new Date(at * 1000); return two(d.getHours()) + '.' + two(d.getMinutes()); }
  function dayGap(at) {
    var d = new Date(at * 1000), n = new Date();
    return Math.round((new Date(n.getFullYear(), n.getMonth(), n.getDate()) - new Date(d.getFullYear(), d.getMonth(), d.getDate())) / 864e5);
  }
  function dayName(at) {
    var g = dayGap(at), d = new Date(at * 1000);
    if (g <= 0) return 'Hari ini';
    if (g === 1) return 'Kemarin';
    if (g < 7) return DAYS[d.getDay()];
    return d.getDate() + ' ' + MONTHS[d.getMonth()] + ' ' + d.getFullYear();
  }
  function when(at) {
    var g = dayGap(at), d = new Date(at * 1000);
    return g <= 0 ? clock(at) : g < 7 ? dayName(at) : two(d.getDate()) + '/' + two(d.getMonth() + 1) + '/' + String(d.getFullYear()).slice(2);
  }
  function size(n) {
    if (!n) return '';
    if (n < 1048576) return Math.max(1, Math.round(n / 1024)) + ' KB';
    return (n / 1048576).toFixed(n < 10485760 ? 1 : 0).replace('.', ',') + ' MB';
  }
  function span(s) { s = Math.max(0, Math.round(s || 0)); return Math.floor(s / 60) + '.' + two(s % 60); }
  function hue(key) {
    var h = 0;
    for (var i = 0; i < key.length; i++) h = (h * 31 + key.charCodeAt(i)) >>> 0;
    return COLORS[h % COLORS.length];
  }
  // Foto profil baru diambil saat namanya terlihat di layar. Sebelum itu, atau kalau tidak ada, gambar orang atau grup yang tampil.
  var faces = {}, known = {}, tried = {};
  var watcher = new IntersectionObserver(function (list) {
    list.forEach(function (e) {
      if (!e.isIntersecting) return;
      watcher.unobserve(e.target);
      askFace(e.target.dataset.face);
    });
  }, { rootMargin: '80px' });
  function askFace(id) {
    if (!isOnline || id in known || Date.now() - (tried[id] || 0) < 60000) return;
    tried[id] = Date.now();
    call('face', { chat: id }).then(function (r) {
      if (faces[id] === r.file) return;
      faces[id] = r.file;
      document.querySelectorAll('[data-face]').forEach(function (f) { if (f.dataset.face === id) dress(f); });
    }, function () {});
  }
  function dress(f) {
    var old = f.querySelector('img'), file = faces[f.dataset.face];
    if (old) f.removeChild(old);
    if (!file) return;
    var i = el('img');
    i.alt = '';
    i.onerror = function () { if (i.parentNode) i.parentNode.removeChild(i); };
    i.src = A.faceBase() + file;
    f.appendChild(i);
  }
  function face(id, name, isGroup) {
    var f = el('span', 'wa-face');
    var c = hue(id), i = icon(isGroup ? 'group' : 'person');
    i.classList.add('full');
    f.style.background = c[0];
    f.style.color = c[1];
    f.appendChild(i);
    f.dataset.face = id;
    dress(f);
    if (!(id in known)) watcher.observe(f);
    return f;
  }

  // Menyusun ulang isi kotak tanpa membuat ulang yang tidak berubah, supaya foto tidak berkedip dan suara tidak terputus.
  // keep menyimpan juga yang sedang tidak tampil, supaya pindah tab tidak menyusun ratusan baris dari awal.
  function shelf(keep) {
    var nodes = {};
    return {
      nodes: nodes,
      make: function (id, sig, build) {
        if (!nodes[id] || nodes[id].sig !== sig) nodes[id] = { sig: sig, el: build() };
        nodes[id].used = true;
        return nodes[id].el;
      },
      fill: function (box, want) {
        var ids = Object.keys(nodes), full = !keep || ids.length > want.length + 900;
        ids.forEach(function (id) { if (nodes[id].used) nodes[id].used = false; else if (full) delete nodes[id]; });
        var at = box.firstChild;
        want.forEach(function (n) { if (n === at) at = at.nextSibling; else box.insertBefore(n, at); });
        while (at) { var next = at.nextSibling; box.removeChild(at); at = next; }
      }
    };
  }

  var MARKS = { '*': 'strong', '_': 'em', '~': 's', '`': 'code' };
  var reMark = /(^|[\s([{"'.,;!?*_~\-])([*_~`])(?=[^\s*_~`])([^\n]*?[^\s])\2(?=$|[\s)\]}"'.,;:!?*_~\-])/;
  var reLink = /https?:\/\/[^\s<>"']+[^\s<>"'.,;:!?)\]]/;
  // Tebal, miring, coret, kode, dan tautan seperti di WhatsApp, disusun dari simpul teks.
  function write(to, text) {
    var blocks = text.split('```');
    blocks.forEach(function (part, i) {
      if (i % 2 && i < blocks.length - 1) to.appendChild(el('code', 'block', part.replace(/^\n|\n$/g, '')));
      else inline(to, i % 2 ? '```' + part : part, 0);
    });
  }
  function inline(to, text, depth) {
    while (text) {
      var m = depth < 4 ? reMark.exec(text) : null, l = reLink.exec(text);
      if (l && (!m || l.index <= m.index)) {
        to.appendChild(document.createTextNode(text.slice(0, l.index)));
        var a = el('a', '', l[0]);
        a.href = l[0];
        to.appendChild(a);
        text = text.slice(l.index + l[0].length);
      } else if (m) {
        to.appendChild(document.createTextNode(text.slice(0, m.index) + m[1]));
        var n = el(MARKS[m[2]]);
        if (m[2] === '`') n.textContent = m[3]; else inline(n, m[3], depth + 1);
        to.appendChild(n);
        text = text.slice(m.index + m[0].length);
      } else {
        to.appendChild(document.createTextNode(text));
        return;
      }
    }
  }

  var reEmoji = /^(?:(?:\p{RI}\p{RI}|\p{Extended_Pictographic}[\u{FE0F}\u{1F3FB}-\u{1F3FF}]*(?:\u200D\p{Extended_Pictographic}[\u{FE0F}\u{1F3FB}-\u{1F3FF}]*)*)\s*){1,3}$/u;

  /* ---------- Daftar chat ---------- */

  function stateName(m) { return m.wait ? 'Mengirim' : m.state >= 3 ? 'Dibaca' : m.state === 2 ? 'Sampai' : 'Terkirim'; }
  function tick(state) {
    var t = el('span', state >= 3 ? 'tick read' : 'tick');
    t.appendChild(icon(state >= 2 ? 'two' : 'one'));
    return t;
  }
  function authorOf(m) { return m.byBot ? 'MhyAi' : m.mine ? 'Kamu' : m.who; }

  // Lingkaran di sekeliling foto, satu potong untuk tiap status. Hijau berarti baru, abu berarti sudah dilihat.
  function ringOn(f, items) {
    var NS = 'http://www.w3.org/2000/svg', s = document.createElementNS(NS, 'svg'), part = 100 / items.length, gap = items.length > 1 ? Math.min(4, part * .3) : 0;
    s.setAttribute('viewBox', '0 0 100 100'); s.setAttribute('class', 'segs'); s.setAttribute('aria-hidden', 'true');
    items.forEach(function (m, i) {
      var c = document.createElementNS(NS, 'circle');
      c.setAttribute('cx', 50); c.setAttribute('cy', 50); c.setAttribute('r', 47.8); c.setAttribute('pathLength', 100);
      c.setAttribute('stroke-dasharray', (part - gap) + ' ' + (100 - part + gap));
      c.setAttribute('stroke-dashoffset', -(i * part + gap / 2));
      c.setAttribute('class', m.del ? 'gone' : m.seen || m.mine ? 'seen' : 'fresh');
      s.appendChild(c);
    });
    f.appendChild(s);
  }
  function storySig(p) { return p ? p.items.map(function (m) { return m.del ? 'x' : m.seen || m.mine ? 's' : 'b'; }).join('') : ''; }
  function storyOf(id) { return statuses.filter(function (p) { return p.chat === id && !p.mine; })[0]; }

  function chatRow(c) {
    var b = el('button', 'wa-row' + (c.unread ? ' new' : '') + (room && room.id === c.id ? ' on' : ''));
    b.dataset.id = c.id;
    var f = face(c.id, c.name, c.group), story = !picking && storyOf(c.id);
    if (story) { f.classList.add('ring', story.fresh ? 'fresh' : 'seen'); ringOn(f, story.items); }
    b.appendChild(f);
    var t = el('div', 'wa-txt'), top = el('div'), low = el('div'), p = el('p');
    top.appendChild(el('strong', '', c.name));
    if (c.at) top.appendChild(el('time', '', when(c.at)));
    if (c.kind) {
      if (c.mine && !c.del && c.kind !== 'info' && c.kind !== 'panggilan') p.appendChild(tick(c.state));
      if (c.byBot) p.appendChild(el('b', 'is-bot', 'MhyAi: '));
      else if (c.kind !== 'info' && c.kind !== 'panggilan' && c.group) p.appendChild(el('b', '', (c.mine ? 'Kamu' : c.who) + ': '));
      if (c.del) p.appendChild(el('b', 'wa-gone', 'Dihapus '));
      if (SIGNS[c.kind]) p.appendChild(signOf(c.kind === 'panggilan' ? c.mine ? 'callout' : 'callin' : SIGNS[c.kind]));
      p.appendChild(document.createTextNode(c.last));
    } else if (!picking) p.textContent = 'Ketuk untuk memuat pesan lama';
    else if (c.group) p.textContent = 'Grup';
    low.appendChild(p);
    if (c.muted) low.appendChild(icon('mute'));
    if (c.pinned && !picking) { var stuck = icon('pin'); stuck.classList.add('pin'); low.appendChild(stuck); }
    if (c.unread) low.appendChild(el('span', 'wa-badge', c.unread > 99 ? '99+' : c.unread));
    t.appendChild(top); t.appendChild(low);
    b.appendChild(t);
    b.onclick = function (e) { if (story && e.target.closest('.ring')) showStatus(c.id); else enter(c); };
    return b;
  }
  var SIGNS = { foto: 'camf', video: 'film', gif: 'film', suara: 'mic', stiker: 'sticker', berkas: 'doc', panggilan: 'call' };
  function signOf(name) { var i = icon(name); i.classList.add('sign'); if (name === 'camf') i.classList.add('full'); return i; }
  function archiveRow(n) {
    var b = el('button', 'wa-archive'), i = el('i');
    i.appendChild(icon('archive'));
    b.appendChild(i); b.appendChild(el('strong', '', 'Diarsipkan')); b.appendChild(el('span', '', n));
    b.onclick = function () { openSub({ kind: 'arsip', title: 'Diarsipkan' }); };
    return b;
  }

  function empty(title, text) {
    var d = el('div', 'wa-empty');
    d.appendChild(el('strong', '', title));
    d.appendChild(document.createTextNode(text));
    return d;
  }

  function digits(s) { return s.replace(/\D/g, '').replace(/^0/, '62'); }
  function matches(c, q) {
    return !q || c.name.toLowerCase().indexOf(q) >= 0 || (digits(q).length > 3 && c.id.indexOf(digits(q)) >= 0);
  }

  // Tab di bawah. Yang terakhir membuka pengaturan, jadi tidak pernah terpilih.
  var TABS = [['status', 'Pembaruan', 'story'], ['bot', 'Bot', 'bot'], ['group', 'Grup', 'team'], ['all', 'Chat', 'chats'], ['', 'MhyAi']];
  function makeTabs() {
    var box = $('chatFilter');
    box.appendChild(el('i'));
    TABS.forEach(function (t) {
      var b = el('button');
      if (t[2]) b.appendChild(icon(t[2]));
      else { var i = el('img'); i.alt = ''; i.src = 'logo.jpg'; b.appendChild(i); b.id = 'chatMenu'; }
      if (/chats|team/.test(t[2])) b.firstChild.classList.add('isi');
      if (t[2] === 'chats') b.firstChild.appendChild(shape(ICONS.chats2));
      if (t[2] === 'story') { var dot = shape('M12 8.300a3.700 3.700 0 100 7.400 3.700 3.700 0 000-7.400z'); dot.setAttribute('class', 'isi'); b.firstChild.appendChild(dot); }
      b.appendChild(el('span', '', t[1]));
      b.setAttribute('aria-label', t[0] ? t[1] : 'Pengaturan Chat');
      b.onclick = !t[0] ? settings : function () {
        if (filter === t[0] && !sub) $('chatScroll').scrollTo({ top: 0, behavior: 'smooth' }); else go(t[0]);
      };
      box.appendChild(b);
    });
  }
  function go(name) {
    var same = filter === name, from = same && sub ? subTop : 0, way = same ? sub ? -1 : 0 : spot(name) - spot(filter);
    filter = name;
    sub = null;
    drawTabs(); drawList();
    $('chatScroll').scrollTop = from;
    if (way) swap(way > 0 ? 1 : -1, same ? 54 : 30);
  }
  // Halaman di dalam daftar, dipakai untuk arsip.
  function openSub(o) {
    subTop = $('chatScroll').scrollTop;
    sub = o;
    drawTabs(); drawList();
    $('chatScroll').scrollTop = 0;
    swap(1, 54);
  }
  function spot(name) { return TABS.map(function (t) { return t[0]; }).indexOf(name); }

  // Isi yang baru masuk dari arah tujuannya. Bilah dan tabnya diam di tempat.
  var swapping = null, subTop = 0, pillAt = -1;
  function swap(way, far) {
    if (!shown) return;
    if (swapping) swapping.stop();
    swapping = Gerak.play($('chatScroll'), [{ opacity: 0, transform: 'translateX(' + way * far + 'px)' }, { opacity: 1, offset: .55 }, { opacity: 1, transform: 'none' }], 320, { done: function () { swapping = null; } });
  }
  // Kaca penanda tab meluncur ke tab yang dipilih, sedikit membesar di tengah jalan seperti tetesan.
  function slidePill(i) {
    if (i === pillAt) return;
    var p = $('chatFilter').firstChild, from = pillAt;
    pillAt = i;
    p.style.transform = 'translateX(' + i * 100 + '%)';
    if (from < 0 || !shown) return;
    Gerak.play(p, [{ transform: 'translateX(' + from * 100 + '%) scale(1, 1)' }, { offset: .42, transform: 'translateX(' + (from + (i - from) * .78) * 100 + '%) scale(1.22, 1.13)' }, { offset: .74, transform: 'translateX(' + (i * 100 + (i > from ? 3 : -3)) + '%) scale(.97, .98)' }, { transform: 'translateX(' + i * 100 + '%) scale(1, 1)' }], 460, { ease: 'linear' });
  }
  function drawTabs() {
    var unread = chats.filter(function (c) { return c.unread && !c.muted && !c.archived; }).length, fresh = statuses.some(function (p) { return p.fresh; });
    TABS.forEach(function (t, i) {
      var b = $('chatFilter').children[i + 1], on = filter === t[0], old = b.querySelector('em');
      if (old) b.removeChild(old);
      if (t[0] === 'all' && unread) b.appendChild(el('em', '', unread > 99 ? '99+' : unread));
      if (t[0] === 'status' && fresh) b.appendChild(el('em'));
      if (!t[0]) return;
      b.classList.toggle('on', on);
      b.setAttribute('aria-pressed', String(on));
      if (on) slidePill(i);
      if (on && !picking) $('chatTitle').textContent = $('chatSmall').textContent = finding ? 'Cari' : sub ? sub.title : t[1];
    });
    $('chatSeek').hidden = (filter === 'status' || !!sub) && !picking;
    $('chips').hidden = filter !== 'all' || !!sub || picking || finding;
    [['semua', 'Semua', 0], ['baru', 'Belum dibaca', unread], ['orang', 'Pribadi', 0], ['grup', 'Grup', 0]].forEach(function (c, i) {
      var b = $('chips').children[i] || $('chips').appendChild(el('button'));
      b.textContent = c[1] + (c[2] ? ' ' + (c[2] > 99 ? '99+' : c[2]) : '');
      b.className = c[0] === chip ? 'on' : '';
      b.setAttribute('aria-pressed', String(c[0] === chip));
      b.onclick = function () {
        if (chip === c[0]) return;
        chip = c[0]; $('chatScroll').scrollTop = 0; drawTabs(); drawList();
        Gerak.play($('chatList'), [{ opacity: .15 }, { opacity: 1 }], 220);
      };
    });
    $('chatNew').hidden = filter === 'status' && !picking || !!sub;
  }

  var rows = shelf(true);
  function drawList() {
    var q = $('chatFind').value.trim().toLowerCase(), want = [], plain = !picking && !finding;
    function row(c) { return rows.make((picking ? 'pilih ' : '') + c.id, JSON.stringify(c) + storySig(storyOf(c.id)) + !!(room && room.id === c.id) + (c.at ? when(c.at) : ''), function () { return chatRow(c); }); }
    function note(id, make) { want.push(rows.make('catatan ' + id, '', make)); }
    var status = filter === 'status' && plain;
    if (sub && plain) {
      want = chats.filter(function (c) { return c.archived; }).map(row);
      if (!want.length) note('arsip', function () { return empty('Arsipnya kosong', 'Chat yang kamu arsipkan di WhatsApp HP akan tampil di sini.'); });
    } else if (status) {
      if (!statuses.length) note('status', function () { return empty('Belum ada pembaruan', 'Status kontakmu dari 24 jam terakhir akan tampil di sini.'); });
    } else if (picking) {
      var found = people.filter(function (c) { return matches(c, q); }).slice(0, 300);
      want = found.map(row);
      if (!found.length) note('kontak', function () { return empty('Tidak ditemukan', 'Kontak diambil dari WhatsApp yang tertaut.'); });
    } else {
      var all = chats.filter(function (c) { return matches(c, q); }), list = all, quiet = false;
      if (!finding) {
        list = all.filter(function (c) {
          if (filter === 'bot') return c.bot;
          if (c.archived) return false;
          return filter === 'group' ? c.group : chip === 'semua' || chip === 'baru' && c.unread || chip === 'orang' && !c.group || chip === 'grup' && c.group;
        });
        var kept = chats.filter(function (c) { return c.archived; }).length;
        if (filter === 'all' && chip === 'semua' && kept) want.push(rows.make('diarsipkan', String(kept), function () { return archiveRow(kept); }));
      }
      list.forEach(function (c) {
        if (!c.at && !c.pinned && !quiet) { quiet = true; note('sepi', function () { return el('h4', '', 'Belum ada pesan baru'); }); }
        want.push(row(c));
      });
      if (!list.length) {
        if (finding && q) note('kosong', function () { return empty('Tidak ada yang cocok', 'Coba kata lain.'); });
        else if (filter === 'bot') note('bot', function () { return empty('Bot belum dipakai', 'Chat yang memakai perintah bot akan terkumpul di sini.'); });
        else if (filter === 'group' || chip === 'grup') note('grup', function () { return empty('Belum ada grup', 'Grup yang kamu ikuti akan terkumpul di sini.'); });
        else if (chip === 'baru') note('dibaca', function () { return empty('Semua sudah dibaca', 'Pesan baru akan muncul di sini.'); });
        else if (!want.length) note('baru', function () { return empty('Belum ada chat', 'Pesan yang masuk sejak sekarang akan tampil di sini. Untuk mulai duluan, ketuk tombol tambah di kanan atas.'); });
      }
    }
    rows.fill($('chatList'), want);
    $('stories').hidden = !status || !statuses.length;
  }

  function ago(at) {
    var s = Math.max(0, Date.now() / 1000 - at);
    return s < 60 ? 'Baru saja' : s < 3600 ? Math.floor(s / 60) + 'm lalu' : s < 86400 ? Math.floor(s / 3600) + 'j lalu' : dayName(at);
  }
  function glimpse(m, p) {
    if (!m || m.kind !== 'teks' && !m.thumb && !(m.kind === 'foto' && m.file)) return face(p.chat, p.who, false);
    var f = el('span', 'wa-face');
    if (m.kind === 'teks') {
      f.style.background = paper(m);
      f.appendChild(el('b', 'say', m.text.slice(0, 60)));
    } else {
      var i = el('img');
      i.alt = '';
      i.src = m.kind === 'foto' && m.file ? url(m) : 'data:image/jpeg;base64,' + m.thumb;
      f.appendChild(i);
      if (m.kind === 'video') { var v = el('i', 'vid'); v.appendChild(icon('play')); f.appendChild(v); }
    }
    return f;
  }
  function storyRow(p) {
    var m = p.items[p.items.length - 1], b = el('button', 'wa-story' + (p.fresh ? ' fresh' : '')), f = glimpse(m, p), t = el('span', 'wa-name');
    b.setAttribute('aria-label', 'Status ' + (p.mine ? 'kamu' : p.who));
    f.classList.add('ring');
    ringOn(f, p.items);
    b.appendChild(f);
    t.appendChild(el('strong', '', p.mine ? 'Status saya' : p.who));
    t.appendChild(el('small', '', ago(m.at)));
    b.appendChild(t);
    b.onclick = function () { showStatus(p.chat); };
    return b;
  }
  var ring = shelf();
  function drawStories() {
    var want = [];
    function add(id, title, part) {
      if (!part.length) return;
      if (title) want.push(ring.make('judul ' + id, title, function () { return el('h4', '', title); }));
      part.forEach(function (p) { var m = p.items[p.items.length - 1]; want.push(ring.make(p.chat, [p.who, storySig(p), m.id, m.file, ago(m.at)].join(), function () { return storyRow(p); })); });
    }
    want.push(ring.make('status', '', function () { return el('h3', '', 'Status'); }));
    add('punyaku', '', statuses.filter(function (p) { return p.mine; }));
    add('baru', 'Pembaruan terkini', statuses.filter(function (p) { return !p.mine && p.fresh; }));
    add('lama', 'Sudah dilihat', statuses.filter(function (p) { return !p.mine && !p.fresh; }));
    ring.fill($('stories'), want);
    drawTabs();
  }
  function paper(m) { return m.bg ? '#' + ('000000' + (m.bg % 16777216).toString(16)).slice(-6) : '#23303F'; }
  function showStatus(chat) {
    var p = statuses.filter(function (s) { return s.chat === chat; })[0], first = 0;
    if (!p) return;
    p.items.some(function (m, i) { if (!m.seen && !m.mine) { first = i; return true; } });
    stopSound();
    view = { person: p.chat, items: p.items, at: first, who: p.who, mine: p.mine };
    drawView();
  }

  function drawBadges() {
    var n = chats.reduce(function (s, c) { return s + (c.unread && !c.muted && !c.archived ? 1 : 0); }, 0);
    $('goChatNew').textContent = n ? n + ' chat baru' : 'Buka';
    drawTabs();
  }

  function drawNote() {
    var t = '';
    if (!isEnabled) t = 'Bot sedang mati. Chat lama masih bisa dibaca, tapi pesan baru tidak masuk dan belum bisa membalas.';
    else if (!isOnline) t = 'Belum tersambung ke WhatsApp. Pesan baru menunggu sampai tersambung.';
    $('chatNote').hidden = !t;
    $('chatNote').textContent = t;
  }

  function loadList() {
    if (listBusy) return;
    listBusy = true;
    call('list').then(function (r) {
      listBusy = false;
      chats = r.chats;
      known = r.faces || {};
      Object.keys(known).forEach(function (id) { faces[id] = known[id]; });
      if (room) {
        var now = chats.filter(function (c) { return c.id === room.id; })[0];
        if (now) { room = now; drawHead(); if (now.unread && shown && !document.hidden) call('open', { chat: room.id }); }
      }
      if (shown && !picking) drawList();
      drawBadges();
    }, function () { listBusy = false; });
  }

  /* ---------- Isi obrolan ---------- */

  var headOf = '';
  function phone(n) { return /^62\d{9,}$/.test(n) ? '+62 ' + n.slice(2, 5) + '-' + n.slice(5, 9) + '-' + n.slice(9) : '+' + n; }
  // Orang yang belakangan menulis di grup ini, yang terbaru lebih dulu.
  function voices() {
    var seen = {}, names = [];
    for (var i = msgs.length - 1; i >= 0 && names.length < 8; i--) {
      var m = msgs[i];
      if (m.mine || m.kind === 'info' || !m.who || seen[m.who]) continue;
      seen[m.who] = 1;
      names.push(m.who);
    }
    return names.join(', ');
  }
  function drawHead() {
    $('roomName').textContent = room.name;
    var number = /^(\d+)@s\.whatsapp\.net$/.exec(room.id);
    $('roomSub').textContent = room.group ? voices() || 'Grup' : number && room.name.indexOf(number[1]) < 0 ? phone(number[1]) : 'Chat pribadi';
    if (headOf === room.id + room.name + faces[room.id]) return;
    headOf = room.id + room.name + faces[room.id];
    $('roomFace').textContent = '';
    $('roomFace').appendChild(face(room.id, room.name, room.group));
  }

  function enter(c) {
    if (sliding) sliding.stop();
    if (room) drafts[room.id] = $('chatText').value;
    stopSound();
    room = c; roomVersion = 0; limit = 50; msgs = []; thread = shelf(); open = {}; pending = []; asking = 0;
    $('msgList').textContent = '';
    $('moreMsgs').hidden = true;
    $('toEnd').hidden = true;
    $('roomBlank').hidden = true;
    $('roomBox').hidden = false;
    push();
    $('chatText').value = drafts[c.id] || '';
    quote(null); attach(null); fit($('chatText')); settle();
    drawHead();
    if (picking) pick(false); else drawList();
    call('open', { chat: c.id });
    loadRoom(true);
  }

  function leave() {
    if (room) drafts[room.id] = $('chatText').value;
    stopSound();
    room = null;
    drawList();
    pop();
  }

  // Di HP, chat didorong masuk dari kanan di atas daftarnya. Isinya disusun dulu di luar layar, baru bergerak.
  var sliding = null;
  function phoneSize() { return !window.matchMedia('(min-width: 760px)').matches; }
  function push() {
    var wa = $('tabChat'), main = $('chatRoom'), back = null, timer = 0, run = null;
    var was = wa.classList.contains('in-room');
    wa.classList.add('in-room');
    if (!phoneSize()) {
      var me = sliding = { ready: function () { if (sliding !== me) return; sliding = null; Gerak.play($('msgs'), [{ opacity: 0 }, { opacity: 1 }], 220); }, stop: function () { sliding = null; } };
      setTimeout(me.ready, 180);
      return;
    }
    if (was) return;
    wa.classList.add('sliding');
    main.style.transform = 'translateX(100%)';
    function end() {
      clearTimeout(timer);
      if (back) back.stop();
      main.style.transform = '';
      wa.classList.remove('sliding');
      sliding = null;
    }
    function begin() {
      clearTimeout(timer);
      if (run || !sliding) return;
      run = { stop: end };
      Gerak.soon(function () {
        if (!sliding) return;
        back = Gerak.play($('chatSide'), [{ transform: 'none', opacity: 1 }, { transform: 'translateX(-26%)', opacity: .4 }], 400);
        run = Gerak.play(main, [{ transform: 'translateX(100%)' }, { transform: 'none' }], 400, { heavy: true, done: end });
      });
    }
    sliding = { ready: begin, stop: function () { if (run) run.stop(); else end(); } };
    timer = setTimeout(begin, 180);
  }
  function pop() {
    var wa = $('tabChat'), back = null, run = null;
    if (sliding) sliding.stop();
    wa.classList.remove('in-room');
    function end() {
      if (back) back.stop();
      wa.classList.remove('sliding');
      $('roomBox').hidden = true;
      $('roomBlank').hidden = false;
      sliding = null;
    }
    if (!phoneSize()) return end();
    wa.classList.add('sliding');
    sliding = { ready: function () {}, stop: function () { if (run) run.stop(); } };
    back = Gerak.play($('chatSide'), [{ transform: 'translateX(-26%)', opacity: .4 }, { transform: 'none', opacity: 1 }], 360);
    run = Gerak.play($('chatRoom'), [{ transform: 'none' }, { transform: 'translateX(100%)' }], 360, { heavy: true, done: end });
  }

  function atEnd() { var m = $('msgs'); return m.scrollHeight - m.scrollTop - m.clientHeight < 90; }
  function toEnd() { var m = $('msgs'); m.scrollTop = m.scrollHeight; $('toEnd').hidden = true; }

  function loadRoom(jump, keep) {
    var id = room.id;
    call('messages', { chat: id, limit: limit, version: jump || keep ? 0 : roomVersion }).then(function (r) {
      if (!room || room.id !== id || r.same) return;
      var box = $('msgs'), end = jump || atEnd(), tall = box.scrollHeight, top = box.scrollTop, last = msgs.length ? msgs[msgs.length - 1].id : '';
      if (asking && r.msgs.length && (!msgs.length || r.msgs[0].at < msgs[0].at)) asking = 0;
      roomVersion = r.version; msgs = r.msgs; hasMore = r.more;
      drawRoom(!keep && last !== '');
      if (room.group) drawHead();
      settle();
      if (end) toEnd();
      else if (keep) box.scrollTop = top + box.scrollHeight - tall;
      else if (msgs.length && msgs[msgs.length - 1].id !== last) $('toEnd').hidden = false;
      // Chat yang isinya masih sedikit langsung dimintakan pesan lamanya, sekali saja.
      if (msgs.length < 20 && !hasMore && isOnline && !asked[id]) older(true);
      if (sliding) sliding.ready();
    }, function (e) { if (sliding) sliding.ready(); fail(e); });
  }

  // Pesan lama datang belakangan dari HP utama. auto berarti diminta sendiri saat chatnya dibuka.
  function older(auto) {
    var id = room.id, mark = asking = Date.now();
    asked[id] = 1;
    limit += 50;
    drawRoom();
    function stop(text) {
      if (asking !== mark || !room || room.id !== id) return;
      asking = 0;
      drawRoom();
      if (text) toast(text);
    }
    call('older', { chat: id }).then(function () {
      setTimeout(function () { stop('HP utama belum mengirim pesan lama. Buka WhatsApp di HP itu, lalu coba lagi.'); }, 25000);
    }, function (e) { stop(auto ? '' : e.message); });
  }

  // pop berarti pesan yang belum pernah tampil muncul dengan gerakan kecil.
  function drawRoom(pop) {
    var want = [], day = '', all = msgs.concat(pending), latest = all.length ? all[all.length - 1] : null;
    function side(m) { return !m || m.kind === 'info' ? '' : dayName(m.at) + (m.byBot ? 'bot' : m.mine ? 'aku' : m.sender); }
    all.forEach(function (m, i) {
      var d = dayName(m.at);
      if (d !== day) { want.push(thread.make('hari ' + d, d, function () { return el('div', 'wa-day', d); })); day = d; }
      if (m.kind === 'info') { want.push(thread.make(m.id, m.text, function () { return el('div', 'wa-info', m.text); })); return; }
      var first = side(m) !== side(all[i - 1]), last = side(m) !== side(all[i + 1]);
      want.push(thread.make(m.id, JSON.stringify(m) + first + last + !!loading[m.id] + !!open[m.id], function () {
        var b = bubble(m, first, last);
        if (pop && m === latest && !thread.nodes[m.id] && (m.wait || !m.mine || m.byBot)) b.classList.add('baru');
        return b;
      }));
    });
    thread.fill($('msgList'), want);
    var more = $('moreMsgs');
    more.hidden = false;
    more.disabled = asking > 0;
    more.textContent = hasMore ? 'Tampilkan pesan sebelumnya' : asking ? 'Mengambil pesan lama dari HP utama' : 'Ambil pesan lama dari HP utama';
  }

  function bubble(m, first, last) {
    var row = el('div', 'm ' + (m.mine ? 'out' : 'in') + (m.byBot ? ' bot' : '') + (m.del ? ' del' : '') + (first ? ' first' : '') + (last ? ' last' : ''));
    row.dataset.id = m.id;
    var b = el('div', 'wa-bub'), col = el('div', 'wa-col'), big = m.kind === 'teks' && reEmoji.test(m.text || ''), bare = (m.kind === 'stiker' || big || /^(foto|video|gif)$/.test(m.kind) && !m.text) && !m.quote && !m.del;
    // Wajahnya cuma di pesan terakhir dari serangkaian pesan orang yang sama.
    if (room.group && !m.mine) {
      var spot = el('div', 'wa-spot');
      if (last) spot.appendChild(face(m.sender, m.who, false));
      row.appendChild(spot);
    }
    if (first && (m.byBot || room.group && !m.mine) || m.cmd || m.del) {
      var by = el('div', 'wa-by'), name = el('span', m.byBot ? 'is-bot' : '', authorOf(m));
      if (!m.byBot) name.style.color = m.mine ? '#8BE0B1' : hue(m.sender)[1];
      by.appendChild(name);
      if (m.cmd) by.appendChild(el('span', 'wa-tag', 'Perintah ' + (COMMANDS[m.cmd] || m.cmd)));
      if (m.del) by.appendChild(el('span', 'wa-tag gone', m.del === 2 ? 'Dihapus admin' : m.mine ? 'Sudah ditarik' : 'Dihapus pengirim'));
      b.appendChild(by);
    }
    var plain = false;
    if (m.del && !m.text && !m.thumb && !m.size && !m.name) {
      b.appendChild(el('div', 'wa-dim', 'Isinya tidak sempat tersimpan.'));
    } else {
      if (m.quote) b.appendChild(quoted(m));
      media(b, m);
      if (m.text && OWN_TEXT.indexOf(m.kind) < 0) {
        var t = el('div', 'wa-body' + (big ? ' big' : ''));
        write(t, m.text);
        b.appendChild(t);
        if ((m.text.length > 900 || m.text.split('\n').length > 18) && !open[m.id]) {
          t.classList.add('cut');
          var all = el('button', 'wa-all', 'Baca selengkapnya');
          all.onclick = function () { open[m.id] = 1; drawRoom(); };
          b.appendChild(all);
        } else if (!big) {
          // Ruang kosong selebar jamnya, supaya jam duduk di baris terakhir tanpa menindih tulisan.
          plain = true;
          var gap = el('i', 'wa-gap');
          gap.style.width = (42 + (m.mine && !m.del ? 22 : 0) + (m.edited ? 44 : 0)) + 'px';
          t.appendChild(gap);
        }
      }
    }
    var meta = el('div', 'wa-meta' + (plain ? ' in' : /^(foto|video|gif)$/.test(m.kind) && !m.text ? ' over' : ''));
    if (m.edited) meta.appendChild(el('span', '', 'diubah'));
    meta.appendChild(el('span', '', clock(m.at)));
    if (m.wait) { var w = el('span', 'tick'); w.appendChild(icon('wait')); meta.appendChild(w); }
    else if (m.mine && !m.del) meta.appendChild(tick(m.state));
    b.appendChild(meta);
    if (bare) b.classList.add('bare');
    col.appendChild(b);
    if (m.reacts) {
      var seen = {};
      m.reacts.forEach(function (r) { seen[r.e] = 1; });
      col.appendChild(el('div', 'wa-re', Object.keys(seen).join('') + (m.reacts.length > 1 ? ' ' + m.reacts.length : '')));
    }
    row.appendChild(col);
    if (!m.wait) gestures(row, m);
    return row;
  }

  function quoted(m) {
    var q = el('button', 'wa-q');
    var from = msgs.filter(function (x) { return x.id === m.quote; })[0];
    if (from) q.style.setProperty('--who', from.byBot ? '#6CC4F2' : from.mine ? '#8BE0B1' : hue(from.sender)[1]);
    q.appendChild(el('strong', '', m.quoteWho || 'Pesan'));
    q.appendChild(el('span', '', m.quoteText || 'Pesan'));
    q.onclick = function () {
      var from = thread.nodes[m.quote];
      if (!from) return toast('Pesan aslinya belum ditampilkan');
      from.el.scrollIntoView({ block: 'center' });
      from.el.classList.add('here');
      setTimeout(function () { from.el.classList.remove('here'); }, 1200);
    };
    return q;
  }

  /* ---------- Media ---------- */

  function url(m) { return A.mediaBase() + m.file; }

  function fetchMedia(m, where, done) {
    if (loading[m.id]) return;
    loading[m.id] = 1;
    done();
    call('download', { chat: where, id: m.id }).then(function (r) {
      delete loading[m.id];
      m.file = r.file;
      msgs.forEach(function (x) { if (x.id === m.id && where !== 'status') x.file = r.file; }); // daftarnya mungkin sudah dimuat ulang
      done();
    }, function (e) { delete loading[m.id]; done(); fail(e); });
  }
  function get(m) { fetchMedia(m, room.id, function () { if (room) { drawRoom(); if (atEnd()) toEnd(); } }); }

  function getButton(m, label) {
    var g = el('span', 'wa-get');
    if (loading[m.id]) { g.appendChild(el('i', 'wa-spin')); g.appendChild(document.createTextNode('Mengunduh')); }
    else { g.appendChild(icon('down')); g.appendChild(document.createTextNode([label, size(m.size)].filter(Boolean).join(' '))); }
    return g;
  }
  function blur(m) { var i = el('img', 'blur'); i.alt = ''; i.src = 'data:image/jpeg;base64,' + m.thumb; return i; }

  function media(b, m) {
    var k = m.kind;
    if (k === 'foto' || k === 'video' || k === 'gif' || k === 'stiker') {
      var w = m.w || 4, h = m.h || 3, wide = k === 'stiker' ? 140 : 264, p = el('button', 'wa-pic' + (k === 'stiker' ? m.file ? ' st has' : ' st' : ''));
      if (k === 'stiker') { w = 1; h = 1; }
      var ratio = Math.min(1.35, Math.max(.45, h / w));
      p.style.width = wide + 'px';
      p.style.height = Math.round(wide * ratio) + 'px';
      if (!m.file) {
        if (m.thumb) p.appendChild(blur(m));
        p.appendChild(getButton(m, { foto: 'Foto', video: 'Video ' + (m.secs ? span(m.secs) : ''), gif: 'GIF', stiker: 'Stiker' }[k].trim()));
        p.setAttribute('aria-label', 'Unduh ' + k);
        p.onclick = function () { get(m); };
      } else if (k === 'video' || k === 'gif') {
        if (m.thumb) p.appendChild(blur(m));
        var s = el('span', 'wa-play'); s.appendChild(icon('play')); p.appendChild(s);
        p.setAttribute('aria-label', 'Putar video');
        p.onclick = function () { look(m); };
      } else {
        var i = el('img'); i.alt = k === 'stiker' ? 'Stiker' : 'Foto'; i.src = url(m); p.appendChild(i);
        p.onclick = function () { if (k === 'foto') look(m); };
      }
      b.appendChild(p);
    } else if (k === 'suara' || k === 'audio') {
      b.appendChild(voice(m));
    } else if (k === 'berkas') {
      var d = el('button', 'wa-doc'), ext = /\.([a-z0-9]{1,5})$/i.exec(m.name || ''), t = el('span', '', m.name);
      d.appendChild(el('b', '', ext ? ext[1] : 'file'));
      t.appendChild(el('small', '', loading[m.id] ? 'Mengunduh' : [size(m.size), m.file ? 'ketuk untuk membuka' : 'ketuk untuk mengunduh'].filter(Boolean).join(', ')));
      d.appendChild(t);
      if (!m.file) d.appendChild(loading[m.id] ? el('i', 'wa-spin') : icon('down'));
      d.onclick = function () { if (m.file) A.openMedia(m.file, m.name, m.mime || ''); else get(m); };
      b.appendChild(d);
    } else if (k === 'lokasi') {
      var o = el('button', 'wa-doc'), s2 = el('span', '', m.name || 'Lokasi');
      o.appendChild(el('b', '', 'peta')); s2.appendChild(el('small', '', 'Ketuk untuk membuka peta')); o.appendChild(s2);
      o.onclick = function () { if (/^https:\/\//.test(m.text)) window.Native.openUrl(m.text); };
      b.appendChild(o);
    } else if (k === 'kontak') {
      m.text.split('\n').forEach(function (l, i) { b.appendChild(/^\+?\d[\d ()-]+$/.test(l) ? el('div', 'wa-sub', l) : card('person', l, 'Kontak')); });
    } else if (k === 'polling') {
      var poll = m.text.split('\n');
      b.appendChild(el('div', 'wa-ask', poll[0]));
      poll.slice(1).forEach(function (o) { b.appendChild(el('div', 'wa-opt', o.replace(/^• /, ''))); });
      b.appendChild(el('div', 'wa-sub', 'Memilihnya lewat WhatsApp di HP'));
    } else if (k === 'sekali') {
      b.appendChild(card('1', (m.name || 'Media') + ' sekali lihat', m.mine ? 'Isinya tidak dikirim ke sini' : 'Buka lewat WhatsApp di HP'));
    } else if (k === 'tunggu') {
      b.appendChild(card('wait', 'Pesan belum bisa dibuka', 'Menunggu dikirim ulang WhatsApp'));
    } else if (k === 'panggilan') {
      b.appendChild(card(/video/.test(m.text) ? 'film' : 'call', m.text, 'Masuk ke nomor ini'));
    } else if (k === 'lain') {
      b.appendChild(card('phone', 'Pesan jenis khusus', 'Buka lewat WhatsApp di HP'));
    }
  }
  var OWN_TEXT = ['lokasi', 'kontak', 'polling', 'panggilan'];
  function card(sign, title, sub) {
    var c = el('div', 'wa-card'), i = el('i'), t = el('span', '', title);
    if (sign === '1') { i.className = 'once'; i.textContent = '1'; } else i.appendChild(icon(sign));
    t.appendChild(el('small', '', sub));
    c.appendChild(i); c.appendChild(t);
    return c;
  }

  // Satu pemutar untuk semua pesan suara, jadi yang lama berhenti saat yang lain diputar.
  var sound = null, soundOf = '';
  function stopSound() { if (sound) { sound.pause(); sound = null; soundOf = ''; } }
  // Tinggi rendah suaranya menurut WhatsApp, diringkas jadi 36 batang. Kalau tidak dikirim, batangnya rata.
  function waves(m) {
    var raw = m.wave ? atob(m.wave) : '', d = '';
    for (var i = 0; i < 36; i++) {
      var from = Math.floor(i * raw.length / 36), to = Math.max(from + 1, Math.floor((i + 1) * raw.length / 36)), top = 0;
      for (var j = from; j < to && j < raw.length; j++) top = Math.max(top, raw.charCodeAt(j));
      var h = Math.max(1, Math.min(100, top) * .29);
      d += 'M' + (3 + i * 4) + ' ' + (17 - h / 2).toFixed(1) + 'v' + h.toFixed(1);
    }
    var s = icon('play');
    s.setAttribute('viewBox', '0 0 146 34');
    s.firstChild.setAttribute('d', d);
    return s;
  }
  function voice(m) {
    var v = el('div', 'wa-voice'), play = el('button'), bar = el('div', 'wa-wave'), lit = el('i'), t = el('span', '', span(m.secs)), at = 0;
    bar.appendChild(waves(m)); lit.appendChild(waves(m)); bar.appendChild(lit);
    function sign(name) { play.textContent = ''; play.appendChild(icon(name)); }
    function show(part) {
      at = Math.min(1, Math.max(0, part));
      lit.style.width = at * 100 + '%';
      bar.setAttribute('aria-valuenow', Math.round(at * 100));
    }
    if (!m.file) {
      play.className = 'get';
      play.setAttribute('aria-label', 'Unduh suara');
      if (loading[m.id]) play.appendChild(el('i', 'wa-spin')); else sign('down');
      play.onclick = function () { get(m); };
    } else {
      play.setAttribute('aria-label', 'Putar suara');
      sign('play');
      play.onclick = function () {
        if (soundOf === m.id && sound) { if (sound.paused) sound.play(); else sound.pause(); return; }
        stopSound();
        var a = new Audio(url(m)), from = at;
        sound = a; soundOf = m.id;
        a.onplay = function () { sign('pause'); };
        a.onpause = function () { sign('play'); };
        a.ontimeupdate = function () { if (a.duration) show(a.currentTime / a.duration); t.textContent = span(a.currentTime); };
        a.onended = function () { show(0); t.textContent = span(m.secs || a.duration); soundOf = ''; };
        a.onerror = function () { toast('Suaranya tidak bisa diputar'); };
        if (from) a.onloadedmetadata = function () { a.currentTime = from * a.duration; };
        a.play().catch(function () {});
      };
      var seek = function (part) { show(part); if (soundOf === m.id && sound && sound.duration) sound.currentTime = at * sound.duration; };
      bar.tabIndex = 0;
      bar.setAttribute('role', 'slider');
      bar.setAttribute('aria-label', 'Posisi suara');
      show(0);
      // Menggeser gelombang memindah posisi putar, bukan menggeser pesannya.
      var drag = function (e) { var r = bar.getBoundingClientRect(); seek((e.clientX - r.left) / r.width); };
      bar.onpointerdown = function (e) { e.stopPropagation(); if (bar.setPointerCapture) try { bar.setPointerCapture(e.pointerId); } catch (x) { /* sudah dilepas */ } drag(e); };
      bar.onpointermove = function (e) { if (e.buttons || e.pressure) drag(e); };
      bar.onkeydown = function (e) { if (e.key === 'ArrowRight') seek(at + .05); else if (e.key === 'ArrowLeft') seek(at - .05); };
    }
    v.appendChild(play); v.appendChild(bar); v.appendChild(t);
    return v;
  }

  /* ---------- Sentuhan pada pesan ---------- */

  function gestures(row, m) {
    var timer = 0, x = 0, y = 0, moved = 0, held = false;
    row.addEventListener('pointerdown', function (e) {
      x = e.clientX; y = e.clientY; moved = 0; held = false;
      timer = setTimeout(function () { held = true; window.Native.vibrate(15); menu(m); }, 480);
    });
    row.addEventListener('pointermove', function (e) {
      if (!timer) return;
      var dx = e.clientX - x, dy = e.clientY - y;
      if (Math.abs(dx) + Math.abs(dy) > 12) { clearTimeout(timer); }
      if (e.pointerType === 'mouse') return;
      if (dx > 14 && Math.abs(dy) < 40 && !m.del) { moved = Math.min(76, dx); row.style.transform = 'translateX(' + moved + 'px)'; }
    });
    function end(e) {
      clearTimeout(timer); timer = 0;
      row.style.transform = '';
      if (moved >= 60 && e.type === 'pointerup') { window.Native.vibrate(12); quote(m); }
    }
    row.addEventListener('pointerup', end);
    row.addEventListener('pointercancel', end);
    row.addEventListener('contextmenu', function (e) { e.preventDefault(); if (!held) menu(m); });
    // Ketukan sesudah ditahan atau digeser tidak ikut membuka fotonya.
    row.addEventListener('click', function (e) { if (held || moved > 14) { e.stopPropagation(); e.preventDefault(); } }, true);
  }

  function sheet(build, cls) {
    var box = $('sheetBox');
    clearTimeout(sheetTimer);
    $('sheet').classList.remove('bye');
    box.className = 'wa-sheet ' + (cls || 'plain');
    box.textContent = '';
    build(box);
    $('sheet').hidden = false;
    sheetOn = true;
    cover();
  }
  var sheetOn = false, sheetTimer = 0;
  function closeSheet() {
    if (!sheetOn) return;
    sheetOn = false;
    $('sheet').classList.add('bye');
    sheetTimer = setTimeout(function () { $('sheet').hidden = true; $('sheet').classList.remove('bye'); cover(); }, 230);
  }
  // Kaca yang sedang tertutup lembar pilihan atau foto tidak perlu ikut dihitung.
  function cover() { $('tabChat').classList.toggle('covered', sheetOn || !!view); }
  function item(box, name, text, run, cls) {
    var b = el('button', cls || '');
    b.appendChild(icon(name)); b.appendChild(el('span', '', text));
    b.onclick = function () { run(b); };
    box.appendChild(b);
    return b;
  }

  function menu(m) {
    sheet(function (top) {
      var own = (m.reacts || []).filter(function (r) { return r.who === 'Kamu'; })[0], from = thread.nodes[m.id], box = el('div', 'wa-acts');
      if (!m.del) {
        var row = el('div', 'wa-emoji');
        ['👍', '❤️', '😂', '😮', '😢', '🙏'].forEach(function (e) {
          var on = own && own.e === e, b = el('button', on ? 'on' : '', e);
          b.onclick = function () { closeSheet(); call('react', { chat: room.id, id: m.id, emoji: on ? '' : e }).catch(fail); };
          row.appendChild(b);
        });
        top.appendChild(row);
      }
      if (from) {
        var copy = el('div', 'wa-copy'), twin = from.el.cloneNode(true);
        twin.removeAttribute('data-id'); twin.style.transform = '';
        copy.setAttribute('aria-hidden', 'true');
        copy.appendChild(twin); top.appendChild(copy);
      }
      top.appendChild(box);
      box.appendChild(el('p', '', [authorOf(m), dayName(m.at) + ' ' + clock(m.at)].concat(m.mine && !m.del ? stateName(m) : []).join(', ')));
      if (!m.del) item(box, 'reply', 'Balas', function () { closeSheet(); quote(m); });
      if (m.text) item(box, 'copy', 'Salin teks', function () { closeSheet(); window.Native.copy(m.text); toast('Disalin'); });
      if (m.file) {
        item(box, 'open', 'Buka di aplikasi lain', function () { closeSheet(); A.openMedia(m.file, fileName(m), m.mime || ''); });
        item(box, 'save', 'Simpan ke HP', function () { closeSheet(); A.saveMedia(m.file, fileName(m), m.mime || ''); });
        item(box, 'close', 'Hapus unduhan ini', function () { closeSheet(); call('removeFile', { chat: room.id, id: m.id }).catch(fail); });
      }
      if (m.mine && !m.del) {
        twice(item(box, 'trash', 'Tarik untuk semua', function () {}, 'danger'), 'Ketuk lagi untuk menarik', function () {
          closeSheet();
          call('revoke', { chat: room.id, id: m.id }).then(function () { toast('Pesan ditarik'); }, fail);
        });
      }
    }, 'lift ' + (m.mine ? 'out' : 'in'));
  }
  // Tindakan yang tidak bisa dibatalkan perlu dua ketukan.
  function twice(button, ask, run) {
    var armed = false, label = button.lastChild;
    button.onclick = function () {
      if (armed) return run();
      armed = true;
      label.textContent = ask;
    };
  }

  function fileName(m) {
    if (m.name && m.kind === 'berkas') return m.name;
    var d = new Date(m.at * 1000);
    return 'MhyAi ' + d.getFullYear() + '-' + two(d.getMonth() + 1) + '-' + two(d.getDate()) + ' ' + clock(m.at) + '.' + String(m.file).split('.').pop();
  }

  /* ---------- Menulis ---------- */

  // Baris tambahan di atas kolom ketik tidak boleh menutupi pesan terakhir.
  function stay(change) { var end = atEnd(); change(); settle(); if (end) toEnd(); }
  function settle() { $('roomBox').style.setProperty('--low', $('roomWrite').offsetHeight + 'px'); }

  function quote(m) {
    replying = m;
    stay(function () { $('replyBar').hidden = !m; });
    if (!m) return;
    $('replyWho').textContent = 'Balas ' + authorOf(m);
    $('replyText').textContent = m.text || { foto: 'Foto', video: 'Video', gif: 'GIF', suara: 'Pesan suara', audio: 'Audio', stiker: 'Stiker', sekali: 'Media sekali lihat' }[m.kind] || m.name || 'Pesan';
    $('chatText').focus();
  }

  function attach(f) {
    attached = f;
    stay(function () { $('attachBar').hidden = !f; });
    if (!f) { canSend(); return; }
    var pic = /^image\/(jpeg|png|webp|gif)$/.test(f.mime);
    $('attachImg').hidden = !pic;
    if (pic) $('attachImg').src = A.attachBase() + f.file; else $('attachImg').removeAttribute('src');
    $('attachName').textContent = f.name;
    $('attachSize').textContent = size(f.size) + ', bisa ditambah keterangan';
    canSend();
  }
  window.onAttach = function (err, f) {
    if (err) return toast(err);
    if (!f) return toast('Menyiapkan berkas');
    if (room) attach(f);
  };

  function fit(t) { t.style.height = 'auto'; t.style.height = Math.min(132, Math.max(46, t.scrollHeight)) + 'px'; }
  function canSend() { $('chatSend').disabled = !attached && !$('chatText').value.trim(); }

  function send() {
    var text = $('chatText').value.trim(), to = room.id, file = attached, reply = replying;
    if (!text && !file) return;
    if (!isOnline) return toast('Bot belum tersambung ke WhatsApp');
    var p = { id: 'kirim ' + (++lastCall), mine: true, who: 'Kamu', kind: 'teks', wait: true, text: file ? 'Mengirim ' + file.name : text, at: Date.now() / 1000 };
    pending.push(p);
    $('chatText').value = ''; fit($('chatText')); settle();
    quote(null); attach(null);
    drawRoom(true); toEnd();
    var args = { chat: to, text: text, quote: reply ? reply.id : '' };
    if (file) { args.file = file.file; args.name = file.name; args.mime = file.mime; }
    function done() { pending = pending.filter(function (o) { return o !== p; }); if (room && room.id === to) loadRoom(true); }
    call(file ? 'sendFile' : 'send', args).then(done, function (e) {
      done(); fail(e);
      if (room && room.id === to && !$('chatText').value) { $('chatText').value = text; fit($('chatText')); canSend(); }
    });
  }

  /* ---------- Status dan penampil ---------- */

  function loadStatus() {
    call('statuses').then(function (r) { statuses = r.people; drawStories(); drawList(); if (view && view.person) refreshView(); }, function () {});
  }
  function refreshView() {
    var p = statuses.filter(function (s) { return s.chat === view.person; })[0];
    if (!p) return closeView();
    var now = view.items[view.at] && view.items[view.at].id;
    view.items = p.items;
    p.items.forEach(function (m, i) { if (m.id === now) view.at = i; });
    view.at = Math.min(view.at, p.items.length - 1);
  }

  function look(m) { stopSound(); view = { items: [m], at: 0, who: authorOf(m) }; drawView(); }
  // Foto profil ukuran penuh, baru diunduh saat diketuk.
  function lookFace() {
    var c = room;
    if (!isOnline) return toast('Bot belum tersambung ke WhatsApp');
    toast('Mengambil foto profil');
    call('photo', { chat: c.id }).then(function (r) {
      if (room !== c && (!room || room.id !== c.id)) return;
      view = { items: [{ kind: 'foto', id: 'profil', file: r.file, at: Date.now() / 1000, mime: 'image/jpeg' }], at: 0, who: c.name, note: 'Foto profil' };
      drawView();
    }, fail);
  }

  function roomOptions() {
    var c = room, number = /^(\d+)@s\.whatsapp\.net$/.exec(c.id);
    sheet(function (box) {
      box.appendChild(el('h4', '', c.name));
      box.appendChild(el('p', '', c.group ? 'Grup' : number ? '+' + number[1] : 'Chat pribadi'));
      item(box, 'person', 'Lihat foto profil', function () { closeSheet(); lookFace(); });
      item(box, 'wait', 'Ambil pesan lama', function () { closeSheet(); $('msgs').scrollTop = 0; older(false); });
      if (number) item(box, 'copy', 'Salin nomor', function () { closeSheet(); window.Native.copy('+' + number[1]); toast('Disalin'); });
    });
  }

  function closeView() {
    var v = $('viewStage').querySelector('video,audio');
    if (v) v.pause();
    var status = view && view.person, was = view;
    view = null;
    if (!was) return;
    leaving = Gerak.play($('viewer'), [{ opacity: 1, transform: 'none' }, { opacity: 1, offset: .3 }, { opacity: 0, transform: 'scale(.72)' }], 260, { heavy: true, done: function () {
      leaving = null;
      $('viewStage').textContent = '';
      $('viewer').hidden = true;
      cover();
    } });
    if (status) loadStatus();
  }
  var leaving = null;

  function drawView() {
    var m = view.items[view.at], stage = $('viewStage'), status = !!view.person;
    if (leaving) leaving.stop();
    if ($('viewer').hidden) {
      $('viewer').hidden = false;
      $('viewer').style.transformOrigin = Gerak.touch(); // membesar dari titik yang diketuk
      cover();
      Gerak.play($('viewer'), [{ opacity: 0, transform: 'scale(.3)' }, { opacity: 1, offset: .45 }, { opacity: 1, transform: 'none' }], 380, { heavy: true });
    }
    $('viewName').textContent = view.who;
    $('viewTime').textContent = view.note || dayName(m.at) + ' ' + clock(m.at);
    $('viewFace').textContent = '';
    if (status) $('viewFace').appendChild(face(view.person, view.who, false));
    $('viewBits').textContent = '';
    if (status) view.items.forEach(function (x, i) { $('viewBits').appendChild(el('i', i <= view.at ? 'on' : '')); });
    $('viewReply').hidden = !status || view.mine;
    $('viewSave').hidden = !m.file;
    $('viewCap').textContent = m.kind === 'teks' ? '' : m.text || '';
    stage.textContent = '';
    stage.style.background = '';
    if (m.kind === 'teks') {
      var say = el('div', 'say' + (m.text.length > 180 ? ' long' : ''));
      write(say, m.text);
      stage.style.background = paper(m);
      stage.appendChild(say);
    } else if (['foto', 'video', 'gif', 'suara', 'audio'].indexOf(m.kind) < 0) {
      stage.appendChild(el('p', 'wa-dim', 'Status ini cuma bisa dibuka di WhatsApp HP.'));
    } else if (!m.file) {
      if (m.thumb) stage.appendChild(blur(m));
    } else if (m.kind === 'video' || m.kind === 'gif') {
      var v = el('video'); v.controls = m.kind === 'video'; v.autoplay = true; v.loop = m.kind === 'gif'; v.playsInline = true; v.src = url(m);
      v.onerror = function () { toast('Videonya tidak bisa diputar di sini. Buka dengan aplikasi lain.'); };
      stage.appendChild(v);
    } else if (m.kind === 'suara' || m.kind === 'audio') {
      var a = el('audio'); a.controls = true; a.autoplay = true; a.src = url(m); stage.appendChild(a);
    } else {
      var i = el('img'); i.alt = 'Foto'; i.src = url(m); stage.appendChild(i);
    }
    if (status) {
      [['l', -1, 'Status sebelumnya'], ['r', 1, 'Status berikutnya']].forEach(function (s) {
        var b = el('button', 'wa-side-tap ' + s[0]);
        b.setAttribute('aria-label', s[2]);
        b.onclick = function () { step(s[1]); };
        stage.appendChild(b);
      });
      if (!m.seen && !m.mine) { m.seen = true; call('seen', { chat: 'status', id: m.id }).catch(function () {}); }
    }
    if (!m.file && ['foto', 'video', 'gif', 'suara', 'audio'].indexOf(m.kind) >= 0) {
      var b = el('button', 'wa-get');
      var g = getButton(m, { foto: 'Unduh foto', video: 'Unduh video', gif: 'Unduh GIF' }[m.kind] || 'Unduh suara');
      while (g.firstChild) b.appendChild(g.firstChild);
      b.onclick = function () { var now = view; fetchMedia(m, 'status', function () { if (view === now && view.items[view.at].id === m.id) { view.items[view.at] = m; drawView(); } }); };
      stage.appendChild(b);
    }
  }
  function step(n) {
    var to = view.at + n;
    if (to < 0) return;
    if (to >= view.items.length) {
      // Lanjut ke status orang berikutnya yang belum dilihat.
      var at = statuses.map(function (s) { return s.chat; }).indexOf(view.person);
      var next = statuses.slice(at + 1).filter(function (s) { return s.items.some(function (x) { return !x.seen && !x.mine; }); })[0];
      return next ? showStatus(next.chat) : closeView();
    }
    view.at = to;
    $('viewText').value = ''; $('viewSend').disabled = true;
    drawView();
  }

  function replyStatus() {
    var text = $('viewText').value.trim(), m = view.items[view.at];
    if (!text) return;
    $('viewText').value = ''; $('viewSend').disabled = true;
    call('send', { chat: view.person, text: text, quote: m.id, quoteIn: 'status' }).then(function () { toast('Balasan terkirim'); }, function (e) { fail(e); $('viewText').value = text; });
  }

  /* ---------- Menu dan perpindahan ---------- */

  function pick(on) {
    picking = on;
    $('chatSide').classList.toggle('picks', on);
    find(false);
    if (on) $('chatTitle').textContent = $('chatSmall').textContent = 'Chat baru'; else drawTabs();
    if (on) call('contacts').then(function (r) { people = r.people; drawList(); }, fail);
    drawList();
    $('chatScroll').scrollTop = 0;
    if (!sliding) swap(on ? 1 : -1, 54);
  }

  function find(on) {
    finding = on;
    if (!on) { $('chatFind').value = ''; $('chatFind').blur(); }
    $('chatSide').classList.toggle('finding', on);
    drawTabs();
    drawList();
  }

  function settings() {
    call('usage').then(function (u) {
      sheet(function (box) {
        box.appendChild(el('h4', '', 'Tampilan Chat'));
        box.appendChild(el('p', '', u.files ? 'Unduhan memakai ' + (size(u.media) || '0 KB') + ' dari ' + u.files + ' berkas. Tulisan dan foto profil memakai ' + (size(u.text) || '0 KB') + '.' : 'Belum ada media yang diunduh. Tulisan dan foto profil memakai ' + (size(u.text) || '0 KB') + '.'));
        function option(id, title, text, on, change) {
          var label = el('label', 'option'), check = el('input'), t = el('span');
          check.type = 'checkbox'; check.id = id; check.checked = on;
          t.appendChild(el('strong', '', title));
          t.appendChild(document.createTextNode(text));
          check.onchange = function () { change(check.checked); };
          label.appendChild(check); label.appendChild(t);
          box.appendChild(label);
        }
        option('chatRead', 'Kirim tanda sudah dibaca', 'Kalau mati, orangnya tidak tahu kamu membuka chat atau statusnya dari sini, dan di HP utama tetap belum dibaca.', !!JSON.parse(A.getConfig() || '{}').chatRead, function (on) {
          var n = JSON.parse(A.getConfig() || '{}');
          n.chatRead = on;
          toast(A.saveConfig(JSON.stringify(n)) ? (on ? 'Tanda dibaca dikirim' : 'Tanda dibaca tidak dikirim') : 'Pilihan gagal disimpan');
        });
        option('chatGlass', 'Efek kaca', 'Matikan kalau menggulirnya terasa berat di HP ini.', glassy, function (on) {
          glass(on);
          try { localStorage.setItem('chatKaca', on ? '1' : '0'); } catch (e) { /* cuma berlaku sampai ditutup */ }
        });
        if (u.files) item(box, 'trash', 'Hapus semua unduhan', function () { closeSheet(); call('clearMedia').then(function () { toast('Unduhan dihapus'); }, fail); });
        twice(item(box, 'close', 'Kosongkan tampilan Chat', function () {}, 'danger'), 'Ketuk sekali lagi untuk mengosongkan', function () {
          closeSheet();
          if (room) leave();
          call('wipe').then(function () { toast('Sudah dikosongkan'); }, fail);
        });
        box.appendChild(el('p', '', 'Mau semua riwayat sekaligus? Putuskan tautan di Pengaturan lalu tautkan lagi. WhatsApp akan mengirim daftar chat beserta pesan beberapa bulan terakhir. Suara, kunci, dan pengaturanmu tidak hilang.'));
        box.appendChild(el('p', '', 'Yang dikosongkan cuma salinan di MhyAi. WhatsApp di HP-mu tidak berubah.'));
      });
    }, fail);
  }

  var glassy = true;
  function glass(on) { glassy = on; $('tabChat').classList.toggle('solid', !on); window.Glass.light(!on); }

  window.ChatView = {
    show: function (on) {
      if (on === shown) return;
      shown = on;
      window.Ukuran(on);
      if (!on) { stopSound(); if (view) closeView(); return; }
      version = -1;
      drawNote(); drawList(); poll();
      if (ready) loadStatus();
    },
    online: function (connected, enabled) {
      if (connected === isOnline && enabled === isEnabled) return;
      isOnline = connected; isEnabled = enabled;
      drawNote();
      if (shown && connected) document.querySelectorAll('#tabChat [data-face]').forEach(function (f) { watcher.unobserve(f); watcher.observe(f); });
    },
    // Tombol kembali menutup yang paling atas dulu.
    back: function () {
      if (sheetOn) { closeSheet(); return true; }
      if (view) { closeView(); return true; }
      if (room) { leave(); return true; }
      if (picking) { pick(false); return true; }
      if (finding) { find(false); return true; }
      if (sub) { go(filter); return true; }
      return false;
    }
  };

  // Hanya memuat ulang kalau memang ada yang berubah.
  function poll() {
    if (!ready || document.hidden) return;
    var v = A.chatVersion();
    if (v === version || !v && !shown) return;
    version = v;
    loadList();
    if (!shown) return;
    if (room) loadRoom(false);
    loadStatus();
  }

  put('chatHome', 'back'); $('chatSeek').insertBefore(icon('find'), $('chatFind')); put('chatNew', 'plus'); put('roomMenu', 'more'); put('roomBack', 'back'); put('replyOff', 'close'); put('attachOff', 'close');
  put('attach', 'plus'); put('chatSend', 'send'); put('toEnd', 'low'); put('viewBack', 'back'); put('viewSave', 'save'); put('viewSend', 'send');
  // Huruf dimuat sejak awal, supaya tulisan tidak kosong sekejap saat Chat pertama dibuka.
  if (document.fonts) document.fonts.load('16px Inter').catch(function () {});
  makeTabs(); drawTabs();
  ['chatHome', 'chatFilter', 'roomBack', 'roomHead', 'roomMenu', 'attach', 'roomInput', 'toEnd', 'viewBack', 'viewSave', 'viewInput'].forEach(function (id) { window.Glass.add($(id)); });
  try { if (localStorage.getItem('chatKaca') === '0') glass(false); } catch (e) { /* memakai bawaan */ }

  $('chatHome').onclick = function () { if (!window.ChatView.back()) window.goHome(); };
  $('chatNew').onclick = function () { pick(true); };
  $('roomMenu').onclick = roomOptions;
  $('chatScroll').onscroll = function () { $('chatSide').classList.toggle('rolled', this.scrollTop > 30); };
  $('chatFind').oninput = drawList;
  $('chatFind').onfocus = function () { if (!finding && !picking) find(true); };
  // Ditunda sebentar, supaya daftar tidak bergeser saat jari sedang mengetuk sebuah chat.
  $('chatFind').onblur = function () { setTimeout(function () { if (finding && !$('chatFind').value && document.activeElement !== $('chatFind')) find(false); }, 300); };
  $('roomHead').onclick = lookFace;
  $('roomBack').onclick = leave;
  $('toEnd').onclick = toEnd;
  $('msgs').onscroll = function () { if (atEnd()) $('toEnd').hidden = true; };
  $('moreMsgs').onclick = function () {
    if (hasMore) { limit += 50; loadRoom(false, true); } else older(false);
  };
  $('replyOff').onclick = function () { quote(null); };
  $('attachOff').onclick = function () { attach(null); };
  $('attach').onclick = function () { if (isOnline) A.pickAttach(); else toast('Bot belum tersambung ke WhatsApp'); };
  $('chatText').oninput = function () { var t = this; stay(function () { fit(t); }); canSend(); };
  $('chatText').onfocus = function () { setTimeout(function () { if (room) toEnd(); }, 250); };
  $('chatSend').onclick = send;
  $('chatSend').onpointerdown = function (e) { e.preventDefault(); }; // papan ketik tetap terbuka
  $('viewBack').onclick = closeView;
  $('viewSave').onclick = function () { var m = view.items[view.at]; A.saveMedia(m.file, fileName(m), m.mime || ''); };
  $('viewText').oninput = function () { fit(this); $('viewSend').disabled = !this.value.trim(); };
  $('viewSend').onclick = replyStatus;
  $('sheet').onclick = function (e) { if (!e.target.closest('button, .wa-acts, .wa-sheet.plain')) closeSheet(); };
  setInterval(poll, 900);
  document.addEventListener('visibilitychange', poll);
})();
