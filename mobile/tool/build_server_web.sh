#!/usr/bin/env bash
# Builds the app for the browser into web/dist/m/, where the Go server embeds it and serves
# it at /m/. Run it after `npm run build` (which empties web/dist/). Nothing is loaded from a
# CDN: CanvasKit and the fonts come from the server itself.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT/mobile"

./tool/fetch_fonts.sh
flutter pub get --enforce-lockfile
flutter build web --release --no-web-resources-cdn --base-href /m/

DEST="$ROOT/web/dist/m"
rm -rf "$DEST"
mkdir -p "$ROOT/web/dist"
cp -r build/web "$DEST"

# Leave out what the browser never asks for: debug symbols, the renderers of a --wasm build,
# the experimental one and the service worker stub.
find "$DEST" -name '*.symbols' -delete
rm -rf "$DEST"/canvaskit/skwasm* "$DEST"/canvaskit/wimp* "$DEST"/canvaskit/webparagraph "$DEST"/flutter_service_worker.js "$DEST"/.last_build_id

# The engine's default font host is unused (flutter_bootstrap.js points to local files), but
# the address must not even be in the bundle.
sed -i.bak 's#https://fonts.gstatic.com/s/#assets/fonts/#g' "$DEST/main.dart.js"
rm -f "$DEST/main.dart.js.bak"

echo "App for the browser ready in $DEST"
