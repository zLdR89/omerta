// Applies the persisted or system theme before first paint (no flash). No cookies, localStorage only.
(function () {
  document.documentElement.classList.add('js');
  try {
    var saved = localStorage.getItem('omerta.site.theme');
    var prefersLight = window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches;
    var theme = saved === 'light' || saved === 'dark' ? saved : prefersLight ? 'light' : 'dark';
    var root = document.documentElement;
    root.classList.toggle('dark', theme === 'dark');
    root.style.colorScheme = theme;
    var meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.setAttribute('content', theme === 'dark' ? '#0b0e19' : '#f8fafc');
  } catch (e) {
    /* Storage unavailable: keep the Vault Brass dark default. */
  }
})();
