// Light or dark, before the page is drawn: the look the owner picked (the
// server writes it on <html>), or the system's own.
const bright = matchMedia('(prefers-color-scheme: light)');
function wear() {
  const r = document.documentElement;
  r.dataset.theme = r.dataset.look || (bright.matches ? 'light' : 'dark');
}
wear();
