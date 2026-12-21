#!/usr/bin/env bash
# Builds the self-hosted Flutter Web interactive demo into site/public/app-demo/
# with zero external CDN requests (self-hosted CanvasKit + local fonts).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT/mobile"

./tool/fetch_fonts.sh
flutter pub get
flutter build web --release --no-web-resources-cdn

DEST="$ROOT/site/public/app-demo"
rm -rf "$DEST"
cp -r build/web "$DEST"

# Use relative base href so the bundle works under root (/app-demo/) and GitHub Pages (/omerta/app-demo/).
python3 - "$DEST/index.html" "$DEST/main.dart.js" <<'PY'
import pathlib, sys

index_path = pathlib.Path(sys.argv[1])
index_html = index_path.read_text(encoding="utf-8")
index_path.write_text(index_html.replace('<base href="/">', '<base href="./">'), encoding="utf-8")

# Neutralise Flutter web engine's unused default Google Fonts fallback string so static privacy gates
# and offline bundles carry zero third-party font host references (flutter_bootstrap.js sets local fallback).
js_path = pathlib.Path(sys.argv[2])
js = js_path.read_text(encoding="utf-8")
js = js.replace("https://fonts.gstatic.com/s/", "./assets/fonts/")
js_path.write_text(js, encoding="utf-8")
PY

echo "Interactive Flutter Web demo ready in $DEST"
