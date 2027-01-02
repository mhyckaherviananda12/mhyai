// Ukuran tampilan Chat, sama dengan MhyWa. Halamannya diperkecil hanya selama Chat terbuka, halaman lain tetap.
(function () {
  'use strict';
  var on = false, usual = '';
  function apply() {
    var meta = document.querySelector('meta[name=viewport]'), text = usual = usual || meta.content;
    if (on) {
      var wide = Math.min(screen.width, window.outerWidth || screen.width), s = Math.min(.83, wide / 440).toFixed(3);
      text = 'width=device-width, initial-scale=' + s + ', minimum-scale=' + s + ', maximum-scale=' + s + ', viewport-fit=cover, user-scalable=no';
    }
    if (meta.content !== text) meta.content = text;
  }
  window.addEventListener('resize', apply);
  window.Ukuran = function (yes) { on = yes; apply(); };
})();
