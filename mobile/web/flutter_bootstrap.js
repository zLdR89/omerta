{{flutter_js}}
{{flutter_build_config}}

(function () {
  var params = new URLSearchParams(window.location.search);
  var forcedTheme = params.get('theme');
  if (forcedTheme === 'light') {
    document.documentElement.style.setProperty('--splash-bg', '#f8fafc');
    document.documentElement.style.setProperty('--splash-ring', '#1a1d1f');
    document.documentElement.style.setProperty('--splash-inner', '#8a651c');
  } else if (forcedTheme === 'dark') {
    document.documentElement.style.setProperty('--splash-bg', '#0b0e19');
    document.documentElement.style.setProperty('--splash-ring', '#e5e3ed');
    document.documentElement.style.setProperty('--splash-inner', '#d4ae61');
  }

  window.addEventListener('flutter-first-frame', function () {
    var splash = document.getElementById('omerta-splash');
    if (!splash) return;
    splash.classList.add('done');
    setTimeout(function () { splash.remove(); }, 300);
  });
})();

_flutter.loader.load({
  config: {
    canvasKitBaseUrl: 'canvaskit/',
    fontFallbackBaseUrl: 'assets/fonts/',
  },
});
