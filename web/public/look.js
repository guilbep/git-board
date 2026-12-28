// Sets the look before the first paint, so that a dark page never flashes
// white (src/design/looks.ts).
(function () {
  var look = '', made = null;
  try {
    look = localStorage.getItem('gb-look') || '';
    if (look === 'own' || look === 'omarchy') made = JSON.parse(localStorage.getItem('gb-look-made') || 'null');
  } catch (e) {}
  var root = document.documentElement;
  if (made) {
    look = made.dark ? 'lake-night' : 'lake';
    for (var k in made.vars) root.style.setProperty(k, made.vars[k]);
  }
  if (!/^(lake|lake-night|brick|embers|fir|chalk)$/.test(look)) look = window.matchMedia('(prefers-color-scheme: dark)').matches ? 'lake-night' : 'lake';
  root.dataset.theme = look;
  if (/^(lake-night|embers|fir)$/.test(look)) root.dataset.dark = '';
})();
