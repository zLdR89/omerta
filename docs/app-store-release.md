# Store release of the app

Drafts and answers for App Store Connect and the Play Console, checked against the code on
2026-12-28. Texts are in `mobile/fastlane/metadata/` (German and English, within the length limits).

## Read this before opening an account

- **Google Play wants an organization account for finance apps.** Google lists "financial products
  and services" among the categories only organizations may publish, asks organizations for a D-U-N-S
  number, and the
  [account type cannot be changed later](https://support.google.com/googleplay/android-developer/answer/13634885).
  Whether a read-only client of the user's own server counts is Google's decision.
- **A personal account needs a test first:** at least 12 testers for
  [14 days without a break](https://support.google.com/googleplay/android-developer/answer/14151465)
  before the app can go public.
- **Apple guideline 3.2.1 (viii)** says apps for money management should be submitted by the
  financial institution that performs the service
  ([guidelines](https://developer.apple.com/app-store/review/guidelines/)). Omerta performs no
  financial service: it shows data from the user's own server, reads only and moves no money. Say so
  in the review notes. A refusal is possible. TestFlight and a signed APK on GitHub are the way out.

## Review notes (paste into both consoles)

> Omerta is an open-source client for a server that users run themselves. We operate no server and
> receive no data. The app is read-only: it cannot start payments and offers no financial service or
> advice. To review it without a server, tap "Try the demo" on the first screen. The demo runs inside
> the app with synthetic data. Source code: https://github.com/zLdR89/omerta

## Privacy answers

What the app does:

| Data | Where it goes |
|---|---|
| Financial data, settings | Between the phone and the user's own server, HTTPS only |
| Device name, model, platform and public key | To the user's own server when pairing, to list and revoke the device |
| Access token, PIN hash | Secure storage of the phone, excluded from Android backup |
| Camera | Reads the pairing code on the device; no picture is stored or sent |
| Biometrics | Checked by the system; the app never sees them |
| Bank sign-in (Enable Banking), Amazon Visa portal | The user signs in at the provider's own page |

No ads, analytics, crash reporting or push service. The Android QR scanner (Google ML Kit) contains
a diagnostics upload to Google. The app removes its transport in `AndroidManifest.xml`; confirm on a
device that scanning works and that nothing is sent before giving the answers below.

- **Apple, App Privacy:** "Data Not Collected". The developer and partners have no access to any data.
- **Google, Data safety:** no data collected or shared by the developer. Google's form counts data
  that leaves the device, so mention the user's own server in the description, as the text does.
- **Google, Financial features:** the app offers none of the listed services. Read the list in the
  console before answering.
- **Encryption (Apple):** only HTTPS and system functions, `ITSAppUsesNonExemptEncryption` is false.
- **Age rating:** nothing that raises it. **Price:** free. **Category:** Finance.

## Privacy policy (draft)

Both stores need a public address with this text. It is no legal advice; have it checked. The
controller's name and contact have to be added before publishing.

> **Omerta app.** The app connects to an Omerta server that you or someone you trust operates. The
> operator of that server is responsible for the data on it. The publisher of the app operates no
> server for it and receives no data from the app: no accounts, no usage statistics, no crash reports.
>
> On your phone the app stores the address of your server, an access token, a hash of your PIN and
> display settings. Unpairing the device deletes the token. Uninstalling the app deletes the rest;
> iOS can keep entries of its keychain. The camera is used only to read the pairing code. Biometric
> checks are done by your phone.
>
> When you connect a bank, you sign in on the page of your bank or its access provider; their privacy
> policies apply there. If you got the app from a store, the store processes data under its own policy.

## Pictures

`mobile/tool/store_screenshots.mjs` takes them from the demo for iPhone 6.9", iPad 13", Android phone
and tablet, in both languages. They are not in the repository. The demo shows real brand marks (shops,
banks); use pictures without them if a store objects. Google also wants a 1024 x 500 feature graphic.

## Order

1. Accounts, app entry with the bundle ID `com.redlez.omerta`, privacy policy online.
2. Android: create the upload key, keep it in the password manager, `flutter build appbundle --release`.
3. iOS: the workflow `ios.yml` builds, signs and uploads to TestFlight (setup in `mobile/README.md`).
4. On real devices: pairing by QR code, Face ID and fingerprint, bank sign-in and return, TAN.
5. Test groups, then review.
