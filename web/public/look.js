// Sets the look of the Library before its first paint (src/library/looks.ts).
(function () {
  var look = '';
  try {
    look = localStorage.getItem('gb-look') || '';
  } catch (e) {}
  if (!/^(lake|lake-night|brick|embers|fir|chalk)$/.test(look)) look = window.matchMedia('(prefers-color-scheme: dark)').matches ? 'lake-night' : 'lake';
  document.documentElement.dataset.theme = look;
  document.documentElement.dataset.design = 'new';
})();
