# Omerta mobile app (Flutter)

Native Android and iOS client for a self-hosted Omerta server (plan 11).
Application ID / bundle ID: `com.redlez.omerta`. Minimum OS: Android 14 (API 34), iOS 17.

## Setup

```bash
cd mobile
./tool/fetch_fonts.sh          # brand fonts (OFL), checksum-verified, not committed
flutter pub get                # also generates lib/l10n/generated
flutter run                    # pair against a server or use "Try the demo"
```

Local server for development: `make demo` in the repository root. Plain HTTP is
accepted only for `localhost`, `127.0.0.1` and `10.0.2.2` in debug builds; release
builds require HTTPS.

"Try the demo" opens the demo inside the app: synthetic data, no server, nothing stored. Store
reviewers use it too. `--dart-define=OMERTA_DEMO_URL=https://…` pairs with a demo server instead.

The link to the project's support section at the end of "More" is on in the browser
and off in native builds, because the app stores restrict links to outside payments.
Builds distributed outside the stores can add `--dart-define=OMERTA_SUPPORT_LINK=true`.

## Generated code

- `lib/api/generated/` is generated from `../api/openapi.yaml`:
  `dart run tool/generate_api.dart` (CI fails on drift via `--check`).
- Launcher icons: `python3 tool/generate_icons.py` (Pillow) renders them from the
  brand mark geometry in `docs/brand/`.
- Strings live in `lib/l10n/app_en.arb` and `app_de.arb` (edit both; every
  key needs a German and an English text, placeholders are typed in the EN file).

## Checks

```bash
dart run tool/generate_api.dart --check
dart format --output=none --set-exit-if-changed lib test tool
flutter analyze
flutter test                                    # unit, widget and golden tests
flutter test --update-goldens --tags golden     # after intentional UI changes
flutter build apk --debug
```

- Widget and golden tests run the whole app against `test/fixtures/demo_api.json`,
  responses captured from the sandboxed demo server (`omerta demo --sandbox`).
  Re-capture after API changes; the fixture-decode test fails when the spec and
  the captured responses drift apart. The fixed test clock matches the capture date.
- Golden images are rendered at 1x on Linux with the fetched brand fonts and are
  skipped when `tool/fetch_fonts.sh` has not run. Regenerate them on Linux (CI
  runner or container) to avoid platform font-rendering differences.
- Chart series colours (`OmertaTokens.chartIncome/chartExpense`) were checked for
  colour-vision-deficiency separation and contrast on both surfaces; re-check
  when changing them.

## App in the browser (`/m/`)

`tool/build_server_web.sh` (or `make app-web-build`) builds the app into `web/dist/m/`, which
the server embeds and serves at `/m/`. Run it after `make web-build`, which empties `web/dist/`.
Fonts and CanvasKit come from the server; its CSP allows no other host. Without this build the
server answers 404 there and does not offer the link. The interactive demo on the landing page
is a separate build (`tool/build_web_demo.sh`).

Differences to the native app: no camera scanner (use the invite link or the short code) and no
biometric key, so critical actions (invites, roles, bank connections) are done in the web UI or
the native app.

## Links

- `omerta://pair?url=…&secret=…` pairs the phone with a signed-in user.
- `omerta://invite?url=…&secret=…` opens an invite: a new phone registers or signs in and is
  paired in the same step, a paired one joins with its user. The scanner also reads the QR code
  of the web link `https://<server>/invite#<secret>`.

## Release builds

### Android

Create `android/key.properties` (never committed) pointing at the upload keystore:

```properties
storeFile=/absolute/path/upload-keystore.jks
storePassword=…
keyAlias=upload
keyPassword=…
```

Then `flutter build appbundle --release`.
Without `key.properties`, release builds fall back to the debug key (CI smoke builds).

### iOS (GitHub Actions)

`.github/workflows/ios.yml` builds the app on a macOS runner and uploads it to TestFlight, for every
`v*` tag or started by hand. The build job has no secrets; only the upload job can read them. It needs:

- the repository variable `IOS_RELEASE` = `true` (without it the workflow is skipped)
- an environment `app-store`, limited to `v*` tags and `main`, with the secrets `ASC_KEY_P8`,
  `ASC_KEY_ID`, `ASC_ISSUER_ID` (App Store Connect API team key, role Admin for cloud signing) and
  `APPLE_TEAM_ID`

The version comes from `pubspec.yaml`, the build number from the workflow run.

### iOS (maintainer's Mac)

Requirements: Xcode 26+, an Apple Developer team with the `com.redlez.omerta` App ID.

```bash
cd mobile
./tool/fetch_fonts.sh && flutter pub get
open ios/Runner.xcworkspace     # Signing & Capabilities: select the team
flutter build ipa --release --dart-define=OMERTA_DEMO_URL=https://…
```

Upload `build/ios/ipa/*.ipa` with Transporter or `xcrun altool`, then distribute via
TestFlight. Check on a real device: Face ID prompt for the device key (Secure
Enclave), QR scanning, the `omerta://` pairing and invite links and the Enable Banking in-app
browser return (`omerta://enable-banking/callback`).

## Security model

See ADR-0009, and ADR-0012 for roles and shared accounts. The app stores only its device token (Keychain / Android Keystore via
`flutter_secure_storage`) and a salted PIN hash. Admin actions require a fresh
biometric signature from a hardware-bound P-256 key; the server grants a 5-minute
elevation and records it in the audit log. Android sets `FLAG_SECURE` and disables
backups; the app content is hidden in the app switcher.
