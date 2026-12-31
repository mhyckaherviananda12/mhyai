// Tampilan Chat. Semua tulisan orang ditaruh sebagai teks biasa, tidak pernah sebagai HTML.
(function () {
  'use strict';
  var A = window.Android;
  var $ = function (id) { return document.getElementById(id); };
  var ICONS = {
    back: 'M15 5l-7 7 7 7', plus: 'M12 5v14M5 12h14', more: 'M12 5.5v.01M12 12v.01M12 18.5v.01', close: 'M6 6l12 12M18 6L6 18', send: 'M4 12l16-7-6 15-3-6-7-2z',
    clip: 'M20 11.5l-8.2 8.1a5.2 5.2 0 01-7.4-7.4l8.6-8.5a3.5 3.5 0 015 5l-8.6 8.4a1.7 1.7 0 01-2.5-2.4l7.7-7.6', down: 'M12 4v12M6.5 11.5L12 17l5.5-5.5M5 20.5h14', low: 'M6 9l6 6 6-6',
    one: 'M5 12.5l4.5 4.5L19 7.5', two: 'M2.5 12.5L7 17l9-9.5M11 16l1 1 9.5-9.5', wait: 'M12 7v5l3 2M21 12a9 9 0 11-18 0 9 9 0 0118 0z', reply: 'M10 6l-6 6 6 6M4 12h9a7 7 0 017 7',
    copy: 'M9 9h10v11H9zM5 15V4h10', trash: 'M5 7h14M10 7V4.5h4V7M7 7l1 13h8l1-13', save: 'M12 4v11M7 11l5 5 5-5M5 20h14', open: 'M14 4h6v6M20 4l-9 9M18 14v6H4V6h6',
    chat: 'M4 5h16v11H10l-5 4v-4H4z', ring: 'M12 3a9 9 0 11-9 9M12 8a4 4 0 110 8 4 4 0 010-8M4.5 7A9 9 0 017.5 4.2', group: 'M9 11a3.2 3.2 0 100-6.4A3.2 3.2 0 009 11zM3 19.5c0-3 2.6-5 6-5s6 2 6 5M16 11a2.7 2.7 0 100-5.4M17 14.6c2.4.4 4 2.2 4 4.9',
    pin: 'M9 4h6l-1 6 3 3H7l3-3zM12 13v7', mute: 'M5 10v4h3l4 4V6L8 10zM16 10l4 4M20 10l-4 4', play: 'M8 5.5v13l11-6.5z', pause: 'M7 5.5h3.6v13H7zM13.4 5.5H17v13h-3.6z', bot: 'M5 9h14v10H5zM12 5v4M9.5 13.5v1M14.5 13.5v1'
  };
  var COLORS = ['#F2A65A', '#8DBDFF', '#7FE0A6', '#E59BE8', '#F4D35E', '#7ADDE0', '#FF9B9B', '#B7B0FF'];
  var MONTHS = ['Januari', 'Februari', 'Maret', 'April', 'Mei', 'Juni', 'Juli', 'Agustus', 'September', 'Oktober', 'November', 'Desember'];
  var DAYS = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu'];
  var COMMANDS = { ai: 'AI', bantuan: 'bantuan', suara: 'suara' };

  var shown = false, isOnline = false, isEnabled = false, ready = !!(A && A.chatCall);
  var version = -1, listBusy = false, chats = [], people = [], statuses = [], fresh = 0;
  var tab = 'chats', filter = 'all', picking = false;
  var room = null, roomVersion = 0, limit = 50, hasMore = false, msgs = [], nodes = {}, open = {}, pending = [], asking = 0, asked = {};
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
  function face(id, name, isGroup) {
    var f = el('span', 'wa-face');
    f.style.background = hue(id);
    var letters = String(name || '').replace(/[^\p{L}\p{N} ]/gu, ' ').trim().split(/\s+/).slice(0, 2).map(function (w) { return Array.from(w)[0] || ''; }).join('').toUpperCase();
    if (isGroup || !letters || /^\+?\d/.test(name)) f.appendChild(icon(isGroup ? 'group' : 'chat')); else f.textContent = letters;
    return f;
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

  /* ---------- Daftar chat ---------- */

  function tick(state) {
    var t = el('span', state >= 3 ? 'tick read' : 'tick');
    t.appendChild(icon(state >= 2 ? 'two' : 'one'));
    return t;
  }
  function authorOf(m) { return m.byBot ? 'MhyAi' : m.mine ? 'Kamu' : m.who; }

  function chatRow(c) {
    var b = el('button', 'wa-row' + (c.unread ? ' new' : '') + (room && room.id === c.id ? ' on' : ''));
    b.dataset.id = c.id;
    b.appendChild(face(c.id, c.name, c.group));
    var t = el('div', 'wa-txt'), top = el('div'), low = el('div');
    top.appendChild(el('strong', '', c.name));
    if (c.at) top.appendChild(el('time', '', when(c.at)));
    if (c.mine && c.kind && !c.del) low.appendChild(tick(c.state));
    if (c.del) low.appendChild(el('b', 'wa-gone', 'Dihapus'));
    var p = el('p');
    if (c.kind) {
      if (c.byBot || c.mine) p.appendChild(el('b', c.byBot ? 'is-bot' : 'is-own', authorOf(c)));
      else if (c.group) p.appendChild(el('b', '', c.who.split(' ')[0]));
      if (p.firstChild) p.appendChild(document.createTextNode('  '));
      p.appendChild(document.createTextNode(c.last));
    } else if (!picking) p.textContent = 'Ketuk untuk memuat pesan lama';
    low.appendChild(p);
    if (c.muted) low.appendChild(icon('mute'));
    if (c.pinned) low.appendChild(icon('pin'));
    if (c.unread) low.appendChild(el('span', 'wa-badge', c.unread > 99 ? '99+' : c.unread));
    t.appendChild(top); t.appendChild(low);
    b.appendChild(t);
    b.onclick = function () { enter(c); };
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

  function drawChips() {
    var box = $('chatFilter');
    box.textContent = '';
    [['all', 'Semua'], ['unread', 'Belum dibaca'], ['bot', 'Pakai bot'], ['group', 'Grup']].forEach(function (f) {
      var b = el('button', filter === f[0] ? 'on' : '', f[1]);
      b.setAttribute('aria-pressed', String(filter === f[0]));
      b.onclick = function () { filter = f[0]; drawChips(); drawList(); $('chatList').scrollTop = 0; };
      box.appendChild(b);
    });
  }

  function drawList() {
    var box = $('chatList'), top = box.scrollTop, q = $('chatFind').value.trim().toLowerCase(), out = document.createDocumentFragment();
    if (picking) {
      var found = people.filter(function (c) { return matches(c, q); }).slice(0, 300);
      found.forEach(function (c) { out.appendChild(chatRow(c)); });
      if (!found.length) out.appendChild(empty('Tidak ditemukan', 'Kontak diambil dari WhatsApp yang tertaut.'));
    } else {
      var list = chats.filter(function (c) {
        return matches(c, q) && (filter === 'all' || filter === 'unread' && c.unread || filter === 'bot' && c.bot || filter === 'group' && c.group);
      });
      var main = list.filter(function (c) { return !c.archived; }), old = list.filter(function (c) { return c.archived; });
      var quiet = false;
      main.forEach(function (c) {
        if (!c.at && !c.pinned && !quiet) { quiet = true; out.appendChild(el('h4', '', 'Belum ada pesan baru')); }
        out.appendChild(chatRow(c));
      });
      if (old.length) out.appendChild(el('h4', '', 'Diarsipkan'));
      old.forEach(function (c) { out.appendChild(chatRow(c)); });
      if (!list.length) {
        if (chats.length) out.appendChild(empty('Tidak ada yang cocok', 'Coba saringan atau kata lain.'));
        else out.appendChild(empty('Belum ada chat', 'Pesan yang masuk sejak sekarang akan tampil di sini. Untuk mulai duluan, ketuk tanda tambah di atas.'));
      }
    }
    box.textContent = '';
    box.appendChild(out);
    box.scrollTop = top;
  }

  function drawBadges() {
    var n = chats.reduce(function (s, c) { return s + (c.unread && !c.muted && !c.archived ? 1 : 0); }, 0);
    $('goChatNew').textContent = n ? n + ' chat baru' : 'Buka';
    $('viewStatus').classList.toggle('dot', fresh > 0);
    $('viewChats').classList.toggle('dot', n > 0 && tab !== 'chats');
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
      fresh = r.status;
      if (room) {
        var now = chats.filter(function (c) { return c.id === room.id; })[0];
        if (now) { room = now; drawHead(); if (now.unread && shown && !document.hidden) call('open', { chat: room.id }); }
      }
      if (shown && !picking) drawList();
      drawBadges();
    }, function () { listBusy = false; });
  }

  /* ---------- Isi obrolan ---------- */

  function drawHead() {
    $('roomName').textContent = room.name;
    var number = /^(\d+)@s\.whatsapp\.net$/.exec(room.id);
    $('roomSub').textContent = room.group ? 'Grup' : number && room.name.indexOf(number[1]) < 0 ? '+' + number[1] : 'WhatsApp';
    $('roomFace').textContent = '';
    $('roomFace').appendChild(face(room.id, room.name, room.group));
  }

  function enter(c) {
    if (room) drafts[room.id] = $('chatText').value;
    stopSound();
    room = c; roomVersion = 0; limit = 50; msgs = []; nodes = {}; open = {}; pending = []; asking = 0;
    $('msgList').textContent = '';
    $('moreMsgs').hidden = true;
    $('toEnd').hidden = true;
    $('roomBlank').hidden = true;
    $('roomBox').hidden = false;
    $('tabChat').classList.add('in-room');
    $('chatText').value = drafts[c.id] || '';
    quote(null); attach(null); fit($('chatText'));
    drawHead();
    if (picking) pick(false); else drawList();
    call('open', { chat: c.id });
    loadRoom(true);
  }

  function leave() {
    if (room) drafts[room.id] = $('chatText').value;
    stopSound();
    room = null;
    $('tabChat').classList.remove('in-room');
    $('roomBox').hidden = true;
    $('roomBlank').hidden = false;
    drawList();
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
      drawRoom();
      if (end) toEnd();
      else if (keep) box.scrollTop = top + box.scrollHeight - tall;
      else if (msgs.length && msgs[msgs.length - 1].id !== last) $('toEnd').hidden = false;
      // Chat yang isinya masih sedikit langsung dimintakan pesan lamanya, sekali saja.
      if (msgs.length < 20 && !hasMore && isOnline && !asked[id]) older(true);
    }, fail);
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

  function drawRoom() {
    var box = $('msgList'), want = [], used = {}, day = '', before = null;
    msgs.forEach(function (m) {
      var d = dayName(m.at);
      if (d !== day) { want.push(keep('hari ' + d, d, function () { return el('div', 'wa-day', d); })); day = d; before = null; }
      var who = m.byBot ? 'bot' : m.mine ? 'aku' : m.sender, first = who !== before;
      before = who;
      want.push(keep(m.id, JSON.stringify(m) + first + !!loading[m.id] + !!open[m.id], function () { return bubble(m, first); }));
    });
    pending.forEach(function (p) {
      want.push(keep(p.id, p.text, function () { return bubble({ id: p.id, mine: true, who: 'Kamu', kind: 'teks', text: p.text, at: p.at, wait: true }, before !== 'aku'); }));
      before = 'aku';
    });
    function keep(id, sig, make) {
      used[id] = 1;
      if (!nodes[id] || nodes[id].sig !== sig) nodes[id] = { sig: sig, el: make() };
      return nodes[id].el;
    }
    Object.keys(nodes).forEach(function (id) { if (!used[id]) delete nodes[id]; });
    // Yang tidak berubah dibiarkan di tempatnya, supaya video dan suara yang diputar tidak terputus.
    var at = box.firstChild;
    want.forEach(function (n) {
      if (n === at) at = at.nextSibling; else box.insertBefore(n, at);
    });
    while (at) { var next = at.nextSibling; box.removeChild(at); at = next; }
    var more = $('moreMsgs');
    more.hidden = false;
    more.disabled = asking > 0;
    more.textContent = hasMore ? 'Tampilkan pesan sebelumnya' : asking ? 'Mengambil pesan lama dari HP utama' : 'Ambil pesan lama dari HP utama';
  }

  function bubble(m, first) {
    var row = el('div', 'm ' + (m.mine ? 'out' : 'in') + (m.byBot ? ' bot' : '') + (m.del ? ' del' : '') + (first ? ' first' : ''));
    row.dataset.id = m.id;
    var b = el('div', 'wa-bub');
    if (first && (m.mine || room.group) || m.cmd || m.del) {
      var by = el('div', 'wa-by');
      var name = el('span', m.byBot ? 'is-bot' : m.mine ? 'is-own' : '', authorOf(m));
      if (!m.mine) name.style.color = hue(m.sender);
      by.appendChild(name);
      if (m.cmd) by.appendChild(el('span', 'wa-tag', 'Perintah ' + (COMMANDS[m.cmd] || m.cmd)));
      if (m.del) by.appendChild(el('span', 'wa-tag gone', m.del === 2 ? 'Dihapus admin' : m.mine ? 'Sudah ditarik' : 'Dihapus pengirim'));
      b.appendChild(by);
    }
    if (m.del && !m.text && !m.thumb && !m.size && !m.name) {
      b.appendChild(el('div', 'wa-dim', 'Isinya tidak sempat tersimpan.'));
    } else {
      if (m.quote) b.appendChild(quoted(m));
      media(b, m);
      if (m.text && m.kind !== 'lokasi') {
        var t = el('div', 'wa-body');
        write(t, m.text);
        b.appendChild(t);
        if ((m.text.length > 900 || m.text.split('\n').length > 18) && !open[m.id]) {
          t.classList.add('cut');
          var all = el('button', 'wa-all', 'Baca selengkapnya');
          all.onclick = function () { open[m.id] = 1; drawRoom(); };
          b.appendChild(all);
        }
      }
    }
    var meta = el('div', 'wa-meta');
    if (m.edited) meta.appendChild(el('span', '', 'diubah'));
    meta.appendChild(el('span', '', clock(m.at)));
    if (m.wait) { var w = el('span', 'tick'); w.appendChild(icon('wait')); meta.appendChild(w); }
    else if (m.mine && !m.del) meta.appendChild(tick(m.state));
    b.appendChild(meta);
    row.appendChild(b);
    if (m.reacts) {
      var seen = {};
      m.reacts.forEach(function (r) { seen[r.e] = 1; });
      row.appendChild(el('div', 'wa-re', Object.keys(seen).join('') + (m.reacts.length > 1 ? ' ' + m.reacts.length : '')));
    }
    if (!m.wait) gestures(row, m);
    return row;
  }

  function quoted(m) {
    var q = el('button', 'wa-q');
    q.appendChild(el('strong', '', m.quoteWho || 'Pesan'));
    q.appendChild(el('span', '', m.quoteText || 'Pesan'));
    q.onclick = function () {
      if (!nodes[m.quote]) return toast('Pesan aslinya belum ditampilkan');
      nodes[m.quote].el.scrollIntoView({ block: 'center' });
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
      var w = m.w || 4, h = m.h || 3, wide = k === 'stiker' ? 150 : 270, p = el('button', 'wa-pic' + (k === 'stiker' ? ' st' : ''));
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
    } else if (k === 'kontak' || k === 'polling') {
      b.appendChild(el('div', 'wa-dim', k === 'kontak' ? 'Kontak' : 'Polling'));
    } else if (k === 'sekali') {
      b.appendChild(el('div', 'wa-dim', 'Media sekali lihat. Buka di WhatsApp HP.'));
    } else if (k === 'lain') {
      b.appendChild(el('div', 'wa-dim', 'Pesan ini cuma bisa dibuka di WhatsApp HP.'));
    }
  }

  // Satu pemutar untuk semua pesan suara, jadi yang lama berhenti saat yang lain diputar.
  var sound = null, soundOf = '';
  function stopSound() { if (sound) { sound.pause(); sound = null; soundOf = ''; } }
  function voice(m) {
    var v = el('div', 'wa-voice'), play = el('button'), bar = el('input'), t = el('span', '', span(m.secs));
    bar.type = 'range'; bar.min = 0; bar.max = 1000; bar.value = 0; bar.setAttribute('aria-label', 'Posisi suara');
    bar.disabled = !m.file;
    function face(name) { play.textContent = ''; play.appendChild(icon(name)); }
    if (!m.file) {
      play.className = 'get';
      play.setAttribute('aria-label', 'Unduh suara');
      if (loading[m.id]) play.appendChild(el('i', 'wa-spin')); else face('down');
      play.onclick = function () { get(m); };
      if (m.size) t.textContent = span(m.secs);
    } else {
      play.setAttribute('aria-label', 'Putar suara');
      face('play');
      play.onclick = function () {
        if (soundOf === m.id && sound) { if (sound.paused) sound.play(); else sound.pause(); return; }
        stopSound();
        var a = new Audio(url(m));
        sound = a; soundOf = m.id;
        a.onplay = function () { face('pause'); };
        a.onpause = function () { face('play'); };
        a.ontimeupdate = function () { if (a.duration) bar.value = a.currentTime / a.duration * 1000; t.textContent = span(a.currentTime); };
        a.onended = function () { bar.value = 0; t.textContent = span(m.secs || a.duration); soundOf = ''; };
        a.onerror = function () { toast('Suaranya tidak bisa diputar'); };
        if (+bar.value) a.onloadedmetadata = function () { a.currentTime = bar.value / 1000 * a.duration; };
        a.play().catch(function () {});
      };
      bar.oninput = function () { if (soundOf === m.id && sound && sound.duration) sound.currentTime = bar.value / 1000 * sound.duration; };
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

  function sheet(build) {
    var box = $('sheetBox');
    box.textContent = '';
    build(box);
    $('sheet').hidden = false;
  }
  function closeSheet() { $('sheet').hidden = true; }
  function item(box, name, text, run, cls) {
    var b = el('button', cls || '');
    b.appendChild(icon(name)); b.appendChild(el('span', '', text));
    b.onclick = function () { run(b); };
    box.appendChild(b);
    return b;
  }

  function menu(m) {
    sheet(function (box) {
      var own = (m.reacts || []).filter(function (r) { return r.who === 'Kamu'; })[0];
      if (!m.del) {
        var row = el('div', 'wa-emoji');
        ['👍', '❤️', '😂', '😮', '😢', '🙏'].forEach(function (e) {
          var on = own && own.e === e, b = el('button', on ? 'on' : '', e);
          b.onclick = function () { closeSheet(); call('react', { chat: room.id, id: m.id, emoji: on ? '' : e }).catch(fail); };
          row.appendChild(b);
        });
        box.appendChild(row);
        item(box, 'reply', 'Balas', function () { closeSheet(); quote(m); });
      }
      if (m.text) item(box, 'copy', 'Salin teks', function () { closeSheet(); window.Native.copy(m.text); toast('Disalin'); });
      if (m.file) {
        item(box, 'open', 'Buka dengan aplikasi lain', function () { closeSheet(); A.openMedia(m.file, fileName(m), m.mime || ''); });
        item(box, 'save', 'Simpan ke HP', function () { closeSheet(); A.saveMedia(m.file, fileName(m), m.mime || ''); });
        item(box, 'close', 'Hapus unduhan ini', function () { closeSheet(); call('removeFile', { chat: room.id, id: m.id }).catch(fail); });
      }
      if (m.mine && !m.del) {
        twice(item(box, 'trash', 'Tarik untuk semua orang', function () {}, 'danger'), 'Ketuk sekali lagi untuk menarik', function () {
          closeSheet();
          call('revoke', { chat: room.id, id: m.id }).then(function () { toast('Pesan ditarik'); }, fail);
        });
      }
      if (!box.firstChild) box.appendChild(el('p', '', 'Tidak ada yang bisa dilakukan untuk pesan ini.'));
    });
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
  function stay(change) { var end = atEnd(); change(); if (end) toEnd(); }

  function quote(m) {
    replying = m;
    stay(function () { $('replyBar').hidden = !m; });
    if (!m) return;
    $('replyWho').textContent = 'Balas ' + authorOf(m);
    $('replyText').textContent = m.text || { foto: 'Foto', video: 'Video', gif: 'GIF', suara: 'Pesan suara', audio: 'Audio', stiker: 'Stiker' }[m.kind] || m.name || 'Pesan';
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
    $('attachSize').textContent = size(f.size) + '. Tulis keterangan kalau perlu.';
    canSend();
  }
  window.onAttach = function (err, f) {
    if (err) return toast(err);
    if (!f) return toast('Menyiapkan berkas');
    if (room) attach(f);
  };

  function fit(t) { t.style.height = 'auto'; t.style.height = Math.min(132, Math.max(48, t.scrollHeight)) + 'px'; }
  function canSend() { $('chatSend').disabled = !attached && !$('chatText').value.trim(); }

  function send() {
    var text = $('chatText').value.trim(), to = room.id, file = attached, reply = replying;
    if (!text && !file) return;
    if (!isOnline) return toast('Bot belum tersambung ke WhatsApp');
    var p = { id: 'kirim ' + (++lastCall), text: file ? 'Mengirim ' + file.name : text, at: Date.now() / 1000 };
    pending.push(p);
    $('chatText').value = ''; fit($('chatText'));
    quote(null); attach(null);
    drawRoom(); toEnd();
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
    call('statuses').then(function (r) { statuses = r.people; if (tab === 'status') drawStatus(); if (view && view.person) refreshView(); }, function () {});
  }
  function drawStatus() {
    var box = $('statusList'), out = document.createDocumentFragment(), group = '';
    statuses.forEach(function (p) {
      var g = p.mine ? 'Status kamu' : p.fresh ? 'Terbaru' : 'Sudah dilihat';
      if (g !== group) { out.appendChild(el('h4', '', g)); group = g; }
      var b = el('button', 'wa-row'), ring = el('span', 'wa-ring' + (p.fresh ? ' fresh' : '')), t = el('div', 'wa-txt'), top = el('div'), low = el('div');
      ring.appendChild(face(p.chat, p.who, false));
      top.appendChild(el('strong', '', p.who));
      low.appendChild(el('p', '', dayName(p.at) + ' ' + clock(p.at) + ', ' + p.items.length + ' status'));
      t.appendChild(top); t.appendChild(low);
      b.appendChild(ring); b.appendChild(t);
      b.onclick = function () {
        var first = 0;
        p.items.some(function (m, i) { if (!m.seen && !m.mine) { first = i; return true; } });
        view = { person: p.chat, items: p.items, at: first, who: p.who, mine: p.mine };
        drawView();
      };
      out.appendChild(b);
    });
    if (!statuses.length) out.appendChild(empty('Belum ada status', 'Status yang dibagikan orang sejak bot tersambung akan tampil di sini selama sehari.'));
    box.textContent = '';
    box.appendChild(out);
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

  function closeView() {
    var v = $('viewStage').querySelector('video,audio');
    if (v) v.pause();
    $('viewStage').textContent = '';
    $('viewer').hidden = true;
    view = null;
    if (tab === 'status') loadStatus();
  }

  function drawView() {
    var m = view.items[view.at], stage = $('viewStage'), status = !!view.person;
    $('viewer').hidden = false;
    $('viewName').textContent = view.who;
    $('viewTime').textContent = dayName(m.at) + ' ' + clock(m.at);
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
      stage.style.background = m.bg ? '#' + ('000000' + (m.bg % 16777216).toString(16)).slice(-6) : '#23303F';
      stage.appendChild(say);
    } else if (m.kind === 'sekali' || m.kind === 'lain') {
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
    if (to >= view.items.length) return closeView();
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
    $('chatTitle').textContent = on ? 'Chat baru' : tab === 'status' ? 'Status' : 'Chat';
    $('chatFind').value = '';
    $('chatFilter').hidden = on || tab === 'status';
    $('chatTabs').hidden = on;
    $('chatNew').hidden = on || tab === 'status';
    $('chatMenu').hidden = on;
    if (on) call('contacts').then(function (r) { people = r.people; drawList(); }, fail);
    drawList();
    $('chatList').scrollTop = 0;
  }

  function go(name) {
    tab = name;
    ['viewChats', 'viewStatus'].forEach(function (id) { $(id).classList.toggle('on', (id === 'viewStatus') === (name === 'status')); });
    $('chatList').hidden = name === 'status';
    $('statusList').hidden = name !== 'status';
    $('chatFindBox').hidden = name === 'status';
    pick(false);
    if (name === 'status') { drawStatus(); loadStatus(); }
    drawBadges();
  }

  function settings() {
    call('usage').then(function (u) {
      sheet(function (box) {
        box.appendChild(el('h4', '', 'Tampilan Chat'));
        box.appendChild(el('p', '', u.files ? 'Unduhan memakai ' + (size(u.media) || '0 KB') + ' dari ' + u.files + ' berkas. Tulisan chat memakai ' + (size(u.text) || '0 KB') + '.' : 'Belum ada media yang diunduh. Tulisan chat memakai ' + (size(u.text) || '0 KB') + '.'));
        var c = JSON.parse(A.getConfig() || '{}'), label = el('label', 'option'), check = el('input'), t = el('span');
        check.type = 'checkbox'; check.id = 'chatRead'; check.checked = !!c.chatRead;
        t.appendChild(el('strong', '', 'Kirim tanda sudah dibaca'));
        t.appendChild(document.createTextNode('Kalau mati, orangnya tidak tahu kamu membuka chat atau statusnya dari sini, dan di HP utama tetap belum dibaca.'));
        check.onchange = function () {
          var n = JSON.parse(A.getConfig() || '{}');
          n.chatRead = check.checked;
          toast(A.saveConfig(JSON.stringify(n)) ? (check.checked ? 'Tanda dibaca dikirim' : 'Tanda dibaca tidak dikirim') : 'Pilihan gagal disimpan');
        };
        label.appendChild(check); label.appendChild(t);
        box.appendChild(label);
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

  window.ChatView = {
    show: function (on) {
      if (on === shown) return;
      shown = on;
      if (!on) { stopSound(); if (view) closeView(); return; }
      version = -1;
      drawNote(); drawList(); poll();
    },
    online: function (connected, enabled) {
      if (connected === isOnline && enabled === isEnabled) return;
      isOnline = connected; isEnabled = enabled;
      drawNote();
    },
    // Tombol kembali menutup yang paling atas dulu.
    back: function () {
      if (!$('sheet').hidden) { closeSheet(); return true; }
      if (view) { closeView(); return true; }
      if (room) { leave(); return true; }
      if (picking) { pick(false); return true; }
      if (tab === 'status') { go('chats'); return true; }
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
    if (tab === 'status' || view && view.person) loadStatus();
  }

  put('chatHome', 'back'); put('chatNew', 'plus'); put('chatMenu', 'more'); put('roomBack', 'back'); put('replyOff', 'close'); put('attachOff', 'close');
  put('attach', 'clip'); put('chatSend', 'send'); put('toEnd', 'low'); put('viewBack', 'back'); put('viewSave', 'save'); put('viewSend', 'send');
  $('viewChats').firstChild.appendChild(icon('chat')); $('viewStatus').firstChild.appendChild(icon('ring'));
  drawChips();

  $('chatHome').onclick = function () { if (!window.ChatView.back()) window.goHome(); };
  $('chatNew').onclick = function () { pick(true); };
  $('chatMenu').onclick = settings;
  $('chatFind').oninput = drawList;
  $('viewChats').onclick = function () { go('chats'); };
  $('viewStatus').onclick = function () { go('status'); };
  $('roomBack').onclick = leave;
  $('toEnd').onclick = toEnd;
  $('msgs').onscroll = function () { if (atEnd()) $('toEnd').hidden = true; };
  $('moreMsgs').onclick = function () {
    if (hasMore) { limit += 50; loadRoom(false, true); } else older(false);
  };
  $('replyOff').onclick = function () { quote(null); };
  $('attachOff').onclick = function () { attach(null); };
  $('attach').onclick = function () { if (isOnline) A.pickAttach(); else toast('Bot belum tersambung ke WhatsApp'); };
  $('chatText').oninput = function () { fit(this); canSend(); };
  $('chatText').onfocus = function () { setTimeout(function () { if (room) toEnd(); }, 250); };
  $('chatSend').onclick = send;
  $('chatSend').onpointerdown = function (e) { e.preventDefault(); }; // papan ketik tetap terbuka
  $('viewBack').onclick = closeView;
  $('viewSave').onclick = function () { var m = view.items[view.at]; A.saveMedia(m.file, fileName(m), m.mime || ''); };
  $('viewText').oninput = function () { fit(this); $('viewSend').disabled = !this.value.trim(); };
  $('viewSend').onclick = replyStatus;
  $('sheet').onclick = function (e) { if (e.target === this) closeSheet(); };
  setInterval(poll, 900);
  document.addEventListener('visibilitychange', poll);
})();
