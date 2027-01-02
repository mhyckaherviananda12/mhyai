// Kaca bening. Tepinya membiaskan apa yang ada di belakangnya, seperti lensa. Kalau WebView tidak sanggup, tinggal buram biasa.
(function () {
  'use strict';
  var NS = 'http://www.w3.org/2000/svg', count = 0, light = false, all = [], made = {};
  var able = !!(window.CSS && CSS.supports && CSS.supports('backdrop-filter', 'url(#a) blur(1px)'));
  var defs = document.createElementNS(NS, 'svg');
  defs.setAttribute('width', 0); defs.setAttribute('height', 0); defs.setAttribute('aria-hidden', 'true');
  defs.style.position = 'absolute';
  document.body.appendChild(defs);

  function node(to, name, set) {
    var n = document.createElementNS(NS, name);
    Object.keys(set).forEach(function (k) { n.setAttribute(k, set[k]); });
    to.appendChild(n);
    return n;
  }

  // Peta arah pembiasan. Merah untuk mendatar, hijau untuk tegak, 128 berarti lurus. Makin dekat ke tepi makin melengkung.
  function lens(w, h, r, rim) {
    var c = document.createElement('canvas'), x = c.getContext('2d', { willReadFrequently: true });
    c.width = w; c.height = h;
    var img = x.createImageData(w, h), d = img.data;
    for (var py = 0; py < h; py++) for (var px = 0; px < w; px++) {
      var cx = px + .5 - w / 2, cy = py + .5 - h / 2, qx = Math.abs(cx) - (w / 2 - r), qy = Math.abs(cy) - (h / 2 - r);
      var ox = Math.max(qx, 0), oy = Math.max(qy, 0), len = Math.hypot(ox, oy), deep = r - len - Math.min(Math.max(qx, qy), 0);
      var nx = 0, ny = 0, t = Math.min(1, Math.max(0, deep / rim)), bend = 1 - Math.sqrt(1 - (1 - t) * (1 - t));
      if (len > 0) { nx = ox / len; ny = oy / len; } else if (qx > qy) nx = 1; else ny = 1;
      var i = (py * w + px) * 4;
      d[i] = 128 - 127 * bend * nx * Math.sign(cx); d[i + 1] = 128 - 127 * bend * ny * Math.sign(cy); d[i + 2] = 128; d[i + 3] = 255;
    }
    x.putImageData(img, 0, 0);
    return c.toDataURL();
  }

  function fit(g) {
    var w = Math.round(g.el.offsetWidth), h = Math.round(g.el.offsetHeight);
    if (!w || !h || w === g.w && h === g.h && !light === g.on) return;
    g.w = w; g.h = h; g.on = !light;
    if (light || !able) { g.el.style.backdropFilter = ''; return; }
    g.el.style.backdropFilter = 'url(#' + lensOf(w, h, Math.min(parseFloat(getComputedStyle(g.el).borderTopLeftRadius) || 0, w / 2, h / 2)) + ')';
  }

  // Kaca yang ukurannya sama memakai lensa yang sama. Petanya dibuat setengah ukuran, halusnya tetap sama di mata.
  function lensOf(w, h, r) {
    var key = [w, h, r].join();
    if (made[key]) return made[key];
    var id = made[key] = 'kaca' + (++count);
    var f = node(defs, 'filter', { id: id, x: 0, y: 0, width: w, height: h, filterUnits: 'userSpaceOnUse', primitiveUnits: 'userSpaceOnUse', 'color-interpolation-filters': 'sRGB' });
    node(f, 'feGaussianBlur', { 'in': 'SourceGraphic', stdDeviation: 2.6, result: 'halus' });
    node(f, 'feImage', { href: lens(Math.ceil(w / 2), Math.ceil(h / 2), r / 2, Math.min(20, h * .42) / 2), x: 0, y: 0, width: w, height: h, preserveAspectRatio: 'none', result: 'arah' });
    node(f, 'feDisplacementMap', { 'in': 'halus', in2: 'arah', scale: Math.min(76, h * 1.5), xChannelSelector: 'R', yChannelSelector: 'G', result: 'bias' });
    node(f, 'feColorMatrix', { 'in': 'bias', type: 'saturate', values: 1.3 });
    return id;
  }

  var sizes = new ResizeObserver(function (list) {
    list.forEach(function (e) {
      var g = all.filter(function (x) { return x.el === e.target; })[0];
      clearTimeout(g.timer);
      // Selama ukurannya masih bergerak dipakai buram biasa.
      if (g.w && (g.w !== Math.round(g.el.offsetWidth) || g.h !== Math.round(g.el.offsetHeight))) g.el.style.backdropFilter = '';
      g.timer = setTimeout(function later() { if (window.Gerak.busy()) g.timer = setTimeout(later, 120); else fit(g); }, g.w ? 90 : 20);
    });
  });

  window.Glass = {
    add: function (el) { el.classList.add('glass'); var g = { el: el, w: 0, h: 0 }; all.push(g); sizes.observe(el); },
    // Kaca ringan memakai warna rata tanpa buram, untuk HP yang terasa berat.
    light: function (on) { light = on; all.forEach(fit); }
  };
})();
