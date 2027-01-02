// Perpindahan halaman. Yang digerakkan hanya posisi dan ketembusan, supaya dikerjakan kartu grafis dan tidak tersendat.
// Selama layar penuh bergeser, kacanya memakai warna rata dulu karena membiaskan tiap bingkai itu berat.
(function () {
  'use strict';
  var wa = document.getElementById('tabChat'), system = window.matchMedia('(prefers-reduced-motion: reduce)'), choice = null, heavy = 0;
  var SOFT = 'cubic-bezier(.22, .9, .24, 1)';

  // Kalau animasi HP dimatikan, di sini ikut mati, kecuali pernah dinyalakan sendiri.
  try { choice = localStorage.getItem('animasi'); } catch (e) { /* ikut HP */ }
  function calm() { return choice === null ? system.matches : choice === '0'; }
  function mark() { document.documentElement.classList.toggle('calm', calm()); }
  mark();
  system.addEventListener('change', mark);

  function load(n) { heavy += n; wa.classList.toggle('moving', heavy > 0); }

  // stop menyelesaikan gerakannya saat itu juga, jadi ketukan berikutnya tidak perlu menunggu.
  function play(el, frames, ms, set) {
    set = set || {};
    var over = false, timer = 0, a = null;
    function end() {
      if (over) return;
      over = true;
      clearTimeout(timer);
      if (set.heavy) load(-1);
      if (set.done) set.done();
      if (a) a.cancel();
    }
    if (set.heavy) load(1);
    if (calm() || !el.animate || document.hidden) end();
    else {
      a = el.animate(frames, { duration: ms, easing: set.ease || SOFT, fill: 'both' });
      a.onfinish = end;
      timer = setTimeout(end, ms + 160); // saat aplikasinya ditinggal, kabar selesainya bisa tidak datang
    }
    return { stop: end };
  }

  // Dua bingkai memberi waktu isi yang baru digambar dulu sebelum mulai bergerak.
  function soon(run) { requestAnimationFrame(function () { requestAnimationFrame(run); }); }

  /* ---------- Kilau di titik yang disentuh ---------- */

  var SHINE = '.glass:not(.wa-tabs), .wa-ic, .wa-row, .wa-archive, .wa-story, .wa-tabs button, .wa-chips button, .wa-sheet button, .wa-get, .wa-more';
  var last = { x: 0, y: 0 };
  document.addEventListener('pointerdown', function (e) {
    last = { x: e.clientX, y: e.clientY };
    var t = e.target.closest && e.target.closest(SHINE);
    if (!t || t.disabled || calm() || !wa.contains(t)) return;
    var box = t.getBoundingClientRect(), s = document.createElement('i'), wide = Math.max(70, Math.min(190, box.width * .8));
    s.className = 'kilau';
    s.style.background = 'radial-gradient(circle ' + Math.round(wide) + 'px at ' + Math.round(e.clientX - box.left) + 'px ' + Math.round(e.clientY - box.top) + 'px, rgba(255, 255, 255, .26), rgba(255, 255, 255, .06) 70%)';
    t.insertBefore(s, t.firstChild); // di depan, karena beberapa tombol mencari tulisannya di akhir
    s.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 110, easing: 'ease-out', fill: 'forwards' });
    function fade() {
      ['pointerup', 'pointercancel'].forEach(function (n) { window.removeEventListener(n, fade, true); });
      clearTimeout(timer);
      var a = s.animate([{ opacity: 1 }, { opacity: 0 }], { duration: 380, easing: 'ease-out', fill: 'forwards' });
      a.onfinish = function () { s.remove(); };
      setTimeout(function () { s.remove(); }, 600);
    }
    var timer = setTimeout(fade, 1500);
    ['pointerup', 'pointercancel'].forEach(function (n) { window.addEventListener(n, fade, true); });
  }, { capture: true, passive: true });

  window.Gerak = {
    play: play, soon: soon,
    busy: function () { return heavy > 0; },
    on: function (yes) {
      if (yes === undefined) return !calm();
      choice = yes ? '1' : '0';
      try { localStorage.setItem('animasi', choice); } catch (e) { /* cuma berlaku sampai ditutup */ }
      mark();
    },
    touch: function () { return last.x + 'px ' + last.y + 'px'; }
  };
})();
