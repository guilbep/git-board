// Sets the look before the first paint, so that a dark page never flashes
// white: the new design's theme (gb-look: src/design/looks.ts), or with
// gb-design "before" the light or dark of the one before (gb-theme), and
// <html data-fonts=epfl> when EPFL's fonts are chosen (gb-fonts). The page
// keeps them in step afterwards (src/theme.ts, src/design/looks.ts).
(function () {
  function kept(key) {
    try {
      return localStorage.getItem(key) || '';
    } catch (e) {
      return '';
    }
  }
  var set = document.documentElement.dataset;
  var night = window.matchMedia('(prefers-color-scheme: dark)').matches;
  // home's page from before (/home/old/) has that design alone
  set.design = location.pathname.indexOf('/home') === 0 || kept('gb-design') === 'before' ? 'before' : 'new';
  if (set.design === 'before') {
    var pref = kept('gb-theme') || 'system';
    set.theme = pref === 'dark' || (pref === 'system' && night) ? 'dark' : 'light';
  } else {
    var look = kept('gb-look'), made = null;
    if (look === 'own' || look === 'omarchy') {
      try {
        made = JSON.parse(kept('gb-look-made') || 'null'); // a theme from a file
      } catch (e) {}
    }
    if (made) {
      look = made.dark ? 'lake-night' : 'lake';
      for (var k in made.vars) document.documentElement.style.setProperty(k, made.vars[k]);
    }
    set.theme = /^(lake|lake-night|brick|embers|fir|chalk)$/.test(look) ? look : night ? 'lake-night' : 'lake';
    if (/^(lake-night|embers|fir)$/.test(set.theme)) set.dark = '';
  }
  if (kept('gb-fonts') === 'epfl') set.fonts = 'epfl';
})();
