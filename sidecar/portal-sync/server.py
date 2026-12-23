#!/usr/bin/env python3
"""
Optional Omerta Portal-Sync Sidecar (Openbank Pay / Amazon Visa).

- Strictly read-only: captures JSON responses loaded by the real customer portal.
- On-demand Chromium: zero browser processes run while idle (~20 MB idle RAM).
- Zero credentials persisted on disk: credentials are received transiently over
  localhost only when executing a login; only browser cookies/profile persist.
- Thread-affine Playwright worker per active 2FA challenge with a hard 180s TTL.
- Never attempts to solve CAPTCHAs or bypass anti-bot challenges; reports waf_blocked.
"""

from __future__ import annotations

import hmac
import json
import logging
import os
import queue
import re
import secrets
import shutil
import signal
import sys
import threading
import time
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from typing import Any

logging.basicConfig(
    level=os.environ.get("PORTAL_SYNC_LOG_LEVEL", "INFO").upper(),
    format='{"time":"%(asctime)s","level":"%(levelname)s","msg":"%(message)s"}',
)
logger = logging.getLogger("omerta-portal-sync")

LISTEN_ADDR = os.environ.get("PORTAL_SYNC_LISTEN_ADDR", "127.0.0.1:8089")
DATA_DIR = Path(os.environ.get("PORTAL_SYNC_DATA_DIR", "/var/lib/omerta-portal-sync"))
SHARED_SECRET = os.environ.get("PORTAL_SYNC_SECRET", "").strip()
CHALLENGE_TTL_SECONDS = int(os.environ.get("PORTAL_SYNC_2FA_TTL", "180"))
PORTAL_LOGIN_URL = os.environ.get(
    "OPENBANKPAY_LOGIN_URL", "https://kunden.openbankpay.com/amazon/login"
)
PORTAL_HOME_URL = os.environ.get(
    "OPENBANKPAY_HOME_URL", "https://kunden.openbankpay.com/amazon"
)
HEADLESS = os.environ.get("PORTAL_SYNC_HEADLESS", "true").lower() not in ("0", "false", "no")

SECRET_KEY_RE = re.compile(
    r"(token|secret|password|passwd|pin|authorization|cookie|session|jwt)", re.IGNORECASE
)
CONN_ID_SAFE_RE = re.compile(r"[^a-zA-Z0-9_-]")


def scrub_json(val: Any, depth: int = 0) -> Any:
    if depth > 14 or val is None:
        return val
    if isinstance(val, list):
        return [scrub_json(x, depth + 1) for x in val]
    if isinstance(val, dict):
        out: dict[str, Any] = {}
        for k, v in val.items():
            if SECRET_KEY_RE.search(str(k)):
                continue
            out[k] = scrub_json(v, depth + 1)
        return out
    return val


def sanitize_conn_id(raw: str) -> str:
    cleaned = CONN_ID_SAFE_RE.sub("", (raw or "").strip())
    return cleaned[:64] if cleaned else "default"


def detect_waf_or_captcha(page) -> bool:
    try:
        title = (page.title() or "").lower()
        body_text = (page.locator("body").inner_text(timeout=1500) or "").lower()
    except Exception:
        return False
    waf_markers = (
        "aws waf",
        "human verification",
        "verify that you are human",
        "captcha",
        "access denied",
        "request blocked",
        "bot check",
        "bestätigen sie, dass sie ein mensch sind",
    )
    combined = f"{title}\n{body_text}"
    return any(m in combined for m in waf_markers)


def detect_invalid_credentials(page) -> str | None:
    try:
        body_text = (page.locator("body").inner_text(timeout=1500) or "").lower()
    except Exception:
        return None
    err_markers = (
        "zugangsdaten",
        "passcode ist falsch",
        "falsches passwort",
        "ungültige anmeldedaten",
        "e-mail oder passwort",
        "incorrect",
        "invalid credentials",
        "wrong password",
        "wrong passcode",
        "konto gesperrt",
        "account locked",
        "zu viele fehlversuche",
    )
    for m in err_markers:
        if m in body_text:
            return f"portal rejected credentials ({m})"
    return None


def detect_2fa_prompt(page) -> tuple[bool, str]:
    try:
        body_text = (page.locator("body").inner_text(timeout=1500) or "")
    except Exception:
        return False, ""
    lower = body_text.lower()
    otp_selectors = [
        'input[autocomplete="one-time-code"]',
        'input[name*="otp" i]',
        'input[name*="sms" i]',
        'input[name*="code" i]',
        'input[id*="otp" i]',
        'input[id*="sms" i]',
    ]
    has_otp_input = False
    for sel in otp_selectors:
        try:
            loc = page.locator(sel).first
            if loc.is_visible(timeout=200):
                has_otp_input = True
                break
        except Exception:
            pass

    if not has_otp_input:
        # Check for 6 single-digit OTP boxes.
        try:
            single_boxes = page.locator('input[maxlength="1"]')
            if single_boxes.count() >= 5:
                has_otp_input = True
        except Exception:
            pass

    otp_markers = (
        "sms",
        "bestätigungscode",
        "sicherheitscode",
        "einmalcode",
        "einmalpasswort",
        "verifizierungscode",
        "verification code",
        "security code",
        "one-time",
        "2-faktor",
        "zwei-faktor",
        "mobilnummer",
        "an dein handy",
        "code gesendet",
        "code eingegeben",
    )
    if has_otp_input or any(m in lower for m in otp_markers):
        if "/login" in (page.url or "").lower() and not has_otp_input and "sms" not in lower:
            return False, ""
        # Return a clean, non-sensitive summary hint.
        return True, "Enter the SMS verification code sent by Openbank Pay."
    return False, ""


def is_logged_in(page, captured: list[dict[str, Any]]) -> bool:
    # Check if we already captured card balance or transactions JSON.
    for item in captured:
        text = json.dumps(item.get("body", {})).lower()
        if (
            "currentbalance" in text
            or "transactionstatuscode" in text
            or "availableamount" in text
            or "lastfourdigits" in text
            or "maskedpan" in text
        ):
            return True
    url = (page.url or "").lower()
    if "/login" in url or "openbankpay.com" not in url:
        return False
    # Do not treat the unauthenticated landing/login screen as logged in.
    try:
        body_text = (page.locator("body").inner_text(timeout=1500) or "").lower()
        if "e-mail-adresse eingeben" in body_text or "identifizieren und konto bestätigen" in body_text:
            return False
        if "umsätze" in body_text or "verfügbar" in body_text or "meine karte" in body_text or "kreditrahmen" in body_text:
            return True
    except Exception:
        pass
    return False


IGNORED_API_PREFIXES = (
    "/cb-api-localization/",
    "/cb-api-feature-flag/",
    "/cb-api-feat-roll-out/",
    "/cb-api-comm-offers/",
    "/cb-api-auth/",
    "/mb-api-cm-notifications/",
    "/mb-api-sss-devices/",
    "/poeditor/",
    "/rest/v1/delivery",
    "/api/v1/sendlogs",
    "/v4/",
    "/assets/",
)


def should_capture_url(host: str, path: str) -> bool:
    if "openbankpay" not in host and "openbank" not in host and "zinia" not in host:
        return False
    lower_path = path.lower()
    if any(lower_path.startswith(p) for p in IGNORED_API_PREFIXES):
        return False
    if lower_path.endswith("/de.json") or lower_path.endswith("/en.json"):
        return False
    if "localization" in lower_path or "biocatch" in lower_path or "translation" in lower_path or "poeditor" in lower_path:
        return False
    return True


def dismiss_cookies(page) -> None:
    selectors = [
        'button:has-text("Akzeptieren")',
        'button:has-text("Alle akzeptieren")',
        "#onetrust-accept-btn-handler",
        'button:has-text("Accept all")',
        'button:has-text("Accept")',
    ]
    # Give the cookie banner a brief moment to appear on fresh profiles.
    try:
        page.wait_for_selector('button:has-text("Akzeptieren"), #onetrust-accept-btn-handler', timeout=2500)
    except Exception:
        pass
    for sel in selectors:
        try:
            btn = page.locator(sel).first
            if btn.is_visible(timeout=500):
                btn.click(timeout=2000)
                page.wait_for_timeout(500)
                return
        except Exception:
            pass


def fill_code_inputs(page, code: str, prefer_selectors: list[str], allow_multi_box: bool = True) -> bool:
    # Check multi-box single-digit inputs FIRST when filling numeric PIN/OTP codes so
    # generic selectors like input[type="tel"] never dump all digits into box 0.
    if allow_multi_box and code.isdigit() and 4 <= len(code) <= 8:
        try:
            boxes = page.locator('input[maxlength="1"]')
            cnt = boxes.count()
            visible_boxes = []
            for idx in range(cnt):
                b = boxes.nth(idx)
                if b.is_visible(timeout=300):
                    visible_boxes.append(b)
            if len(visible_boxes) >= len(code):
                for idx, ch in enumerate(code):
                    box = visible_boxes[idx]
                    box.click(timeout=1000)
                    try:
                        box.press_sequentially(ch, delay=40)
                    except Exception:
                        box.fill(ch, timeout=1000)
                page.wait_for_timeout(300)
                return True
        except Exception:
            pass
    for sel in prefer_selectors:
        try:
            loc = page.locator(sel).first
            if loc.is_visible(timeout=400):
                # Never dump a multi-char value into a single-char OTP box.
                if len(code) > 1 and loc.get_attribute("maxlength") == "1":
                    continue
                loc.click(timeout=1000)
                loc.fill(code, timeout=2000)
                return True
        except Exception:
            pass
    return False


def click_first_visible(page, selectors: list[str]) -> bool:
    for sel in selectors:
        try:
            loc = page.locator(sel).first
            if loc.is_visible(timeout=400) and loc.is_enabled(timeout=400):
                loc.click(timeout=2500)
                return True
        except Exception:
            pass
    return False


def collect_portal_data(page, captured: list[dict[str, Any]]) -> None:
    """Walk overview & transactions tabs so both card position and bookings JSON are captured."""
    try:
        page.wait_for_load_state("networkidle", timeout=8000)
    except Exception:
        page.wait_for_timeout(2000)

    # Try visiting Transactions tab if visible.
    tx_clicked = click_first_visible(
        page,
        [
            'a:has-text("Alle Umsätze")',
            'button:has-text("Alle Umsätze")',
            'a:has-text("Umsätze")',
            'button:has-text("Umsätze")',
            'a:has-text("Transaktionen")',
            'button:has-text("Transaktionen")',
            'a:has-text("Transactions")',
            'a:has-text("Movements")',
            '[href*="transaction" i]',
            '[href*="movement" i]',
        ],
    )
    if tx_clicked:
        try:
            page.wait_for_load_state("networkidle", timeout=7000)
        except Exception:
            page.wait_for_timeout(2000)

    # Return to Overview / Card Summary so currentBalance + limit + last4 are freshly fetched.
    ov_clicked = click_first_visible(
        page,
        [
            'a:has-text("Übersicht")',
            'button:has-text("Übersicht")',
            'a:has-text("Startseite")',
            'a:has-text("Meine Karte")',
            'button:has-text("Meine Karte")',
            'a:has-text("Overview")',
            'a:has-text("Home")',
        ],
    )
    if ov_clicked:
        try:
            page.wait_for_load_state("networkidle", timeout=7000)
        except Exception:
            page.wait_for_timeout(2000)


class PendingChallenge:
    def __init__(self, challenge_id: str) -> None:
        self.challenge_id = challenge_id
        self.created_at = time.monotonic()
        self.code_queue: queue.Queue[str | None] = queue.Queue(maxsize=1)
        self.result_queue: queue.Queue[dict[str, Any]] = queue.Queue(maxsize=1)


class ChallengeRegistry:
    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._items: dict[str, PendingChallenge] = {}

    def put(self, ch: PendingChallenge) -> None:
        with self._lock:
            self._items[ch.challenge_id] = ch

    def pop(self, challenge_id: str) -> PendingChallenge | None:
        with self._lock:
            return self._items.pop(challenge_id, None)

    def remove(self, challenge_id: str) -> None:
        with self._lock:
            self._items.pop(challenge_id, None)

    def count(self) -> int:
        with self._lock:
            return len(self._items)

    def cancel_all(self) -> None:
        with self._lock:
            items = list(self._items.values())
            self._items.clear()
        for ch in items:
            try:
                ch.code_queue.put_nowait(None)
            except queue.Full:
                pass


CHALLENGES = ChallengeRegistry()
CONN_LOCKS_GUARD = threading.Lock()
CONN_LOCKS: dict[str, threading.Lock] = {}


def get_conn_lock(conn_key: str) -> threading.Lock:
    with CONN_LOCKS_GUARD:
        lock = CONN_LOCKS.get(conn_key)
        if lock is None:
            lock = threading.Lock()
            CONN_LOCKS[conn_key] = lock
        return lock


def run_openbankpay_sync(
    connection_id: str,
    email: str,
    passcode: str,
    interactive: bool,
) -> dict[str, Any]:
    """
    Execute an on-demand Playwright session in a dedicated worker thread so an optional
    interactive SMS-2FA challenge stays cleanly thread-affine without leaking Chromium.
    """
    first_result: queue.Queue[dict[str, Any]] = queue.Queue(maxsize=1)
    conn_key = sanitize_conn_id(connection_id)
    profile_dir = DATA_DIR / "profiles" / conn_key
    profile_dir.parent.mkdir(parents=True, exist_ok=True)
    os.chmod(profile_dir.parent, 0o700)

    def worker() -> None:
        from playwright.sync_api import sync_playwright

        lock = get_conn_lock(conn_key)
        if not lock.acquire(timeout=10):
            first_result.put(
                {"status": "error", "error": "another sync for this connection is already running"}
            )
            return

        captured: list[dict[str, Any]] = []
        challenge: PendingChallenge | None = None
        try:
            with sync_playwright() as p:
                context = p.chromium.launch_persistent_context(
                    user_data_dir=str(profile_dir),
                    headless=HEADLESS,
                    locale="de-DE",
                    timezone_id="Europe/Berlin",
                    viewport={"width": 1366, "height": 900},
                    user_agent=(
                        "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 "
                        "(KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
                    ),
                    args=[
                        "--disable-blink-features=AutomationControlled",
                        "--no-sandbox",
                        "--disable-dev-shm-usage",
                    ],
                )
                try:
                    context.add_init_script(
                        "Object.defineProperty(navigator, 'webdriver', {get: () => undefined});"
                    )
                    page = context.pages[0] if context.pages else context.new_page()
                    page.set_default_timeout(15000)

                    def on_response(resp) -> None:
                        try:
                            if resp.status < 200 or resp.status >= 300:
                                return
                            ct = (resp.headers.get("content-type") or "").lower()
                            if "json" not in ct:
                                return
                            parsed = urllib.parse.urlparse(resp.url)
                            host = (parsed.hostname or "").lower()
                            if not should_capture_url(host, parsed.path):
                                return
                            body = resp.json()
                            if isinstance(body, (dict, list)):
                                captured.append({"url": parsed.path, "body": scrub_json(body)})
                        except Exception:
                            pass

                    page.on("response", on_response)

                    # First open the portal home; if persistent cookies are valid we skip login.
                    page.goto(PORTAL_HOME_URL, wait_until="domcontentloaded", timeout=25000)
                    page.wait_for_timeout(3500)
                    dismiss_cookies(page)

                    if detect_waf_or_captcha(page):
                        first_result.put(
                            {
                                "status": "waf_blocked",
                                "error": "Openbank Pay presented an anti-bot/CAPTCHA challenge.",
                            }
                        )
                        return

                    # If redirected to login (or not logged in yet), perform interactive/saved login.
                    if not is_logged_in(page, captured):
                        if "/login" not in (page.url or "").lower():
                            page.goto(PORTAL_LOGIN_URL, wait_until="domcontentloaded", timeout=25000)
                            page.wait_for_timeout(3500)
                            dismiss_cookies(page)

                        if detect_waf_or_captcha(page):
                            first_result.put(
                                {
                                    "status": "waf_blocked",
                                    "error": "Openbank Pay presented an anti-bot/CAPTCHA challenge on login.",
                                }
                            )
                            return

                        if not email or not passcode:
                            first_result.put(
                                {
                                    "status": "2fa_required",
                                    "error": "Portal session expired; credentials required to sign in.",
                                }
                            )
                            return

                        # Wait for either step 1 (email) or step 2 (remembered email -> 4-digit passcode boxes).
                        try:
                            page.wait_for_selector(
                                'input[placeholder*="E-Mail" i], input[maxlength="1"], input[type="password"], input[type="email"]',
                                timeout=8000,
                            )
                        except Exception:
                            pass
                        dismiss_cookies(page)

                        pass_selectors = [
                            'input[type="password"]',
                            'input[autocomplete="current-password"]',
                            'input[name*="pass" i]',
                            'input[name*="pin" i]',
                        ]

                        # Check if Openbank Pay already remembered the e-mail and jumped straight to step 2.
                        already_on_passcode = False
                        try:
                            if page.locator('input[maxlength="1"]').count() >= 4:
                                already_on_passcode = page.locator('input[maxlength="1"]').first.is_visible(timeout=300)
                        except Exception:
                            pass

                        if not already_on_passcode:
                            email_filled = fill_code_inputs(
                                page,
                                email,
                                [
                                    'input[placeholder*="E-Mail" i]',
                                    'input[type="email"]',
                                    'input[autocomplete="username"]',
                                    'input[name*="mail" i]',
                                    'input[name*="user" i]',
                                    'input[id*="mail" i]',
                                    'input[type="text"]',
                                ],
                            )
                            if not email_filled:
                                first_result.put(
                                    {
                                        "status": "portal_schema_changed",
                                        "error": "Could not locate Openbank Pay email input field.",
                                    }
                                )
                                return
                            logger.info("openbankpay step1 email filled")

                            # Tick "Merken" checkbox if present on step 1.
                            try:
                                cb = page.locator('input[type="checkbox"]').first
                                if cb.is_visible(timeout=400) and not cb.is_checked():
                                    cb.check(timeout=1000)
                            except Exception:
                                pass

                        # Fill 4-digit passcode (step 2 after clicking "Weiter" on Openbank Pay).
                        pass_filled = fill_code_inputs(page, passcode, pass_selectors)
                        if not pass_filled:
                            # Explicitly match "Weiter" / "Continue" FIRST (never generic button[type="submit"]
                            # because "Beenden" and "Ablehnen" also have type="submit" on Openbank Pay!).
                            click_first_visible(
                                page,
                                [
                                    'button:has-text("Weiter")',
                                    'button:has-text("Continue")',
                                    'button:has-text("Next")',
                                ],
                            )
                            try:
                                page.wait_for_selector(
                                    'button:has-text("Login"), input[maxlength="1"], input[type="password"]',
                                    timeout=8000,
                                )
                                page.wait_for_timeout(400)
                            except Exception:
                                page.wait_for_timeout(2500)
                            pass_filled = fill_code_inputs(page, passcode, pass_selectors)

                        if not pass_filled:
                            first_result.put(
                                {
                                    "status": "portal_schema_changed",
                                    "error": "Could not locate Openbank Pay passcode input field.",
                                }
                            )
                            return
                        logger.info("openbankpay step2 passcode filled")

                        # Submit login form (Openbank Pay's button text is exact "Login"!).
                        submitted = click_first_visible(
                            page,
                            [
                                'button:has-text("Login")',
                                'button:has-text("Anmelden")',
                                'button:has-text("Einloggen")',
                                'button:has-text("Weiter")',
                                'button:has-text("Bestätigen")',
                                'button:has-text("Sign in")',
                                'button:has-text("Log in")',
                            ],
                        )
                        if not submitted:
                            page.keyboard.press("Enter")
                        logger.info(f"openbankpay login submitted (button_clicked={submitted})")

                        # Wait for navigation, error banner, WAF, or SMS-2FA prompt.
                        deadline = time.monotonic() + 18.0
                        need_2fa = False
                        challenge_text = ""
                        while time.monotonic() < deadline:
                            page.wait_for_timeout(700)
                            if detect_waf_or_captcha(page):
                                first_result.put(
                                    {
                                        "status": "waf_blocked",
                                        "error": "Openbank Pay presented an anti-bot/CAPTCHA challenge after submit.",
                                    }
                                )
                                return
                            cred_err = detect_invalid_credentials(page)
                            if cred_err:
                                first_result.put({"status": "invalid_credentials", "error": cred_err})
                                return
                            need_2fa, challenge_text = detect_2fa_prompt(page)
                            if need_2fa:
                                logger.info("openbankpay 2fa challenge detected")
                                break
                            if is_logged_in(page, captured):
                                logger.info("openbankpay logged in without 2fa")
                                break

                        if not need_2fa and not is_logged_in(page, captured):
                            path_now = urllib.parse.urlparse(page.url or "").path
                            logger.warning(f"openbankpay login did not advance past {path_now} (captured={len(captured)})")
                            first_result.put(
                                {
                                    "status": "portal_schema_changed",
                                    "error": f"Login did not trigger 2FA or load account overview (stayed on {path_now}).",
                                }
                            )
                            return

                        if need_2fa:
                            if not interactive:
                                first_result.put(
                                    {
                                        "status": "2fa_required",
                                        "challenge_text": challenge_text,
                                        "error": "SMS 2FA verification required (run interactive sync in Omerta).",
                                    }
                                )
                                return

                            cid = secrets.token_urlsafe(24)
                            challenge = PendingChallenge(cid)
                            CHALLENGES.put(challenge)
                            first_result.put(
                                {
                                    "status": "2fa_required",
                                    "challenge_id": cid,
                                    "challenge_text": challenge_text,
                                }
                            )

                            # Wait for the user to submit the SMS code (hard TTL to prevent zombie browsers).
                            try:
                                sms_code = challenge.code_queue.get(timeout=CHALLENGE_TTL_SECONDS)
                            except queue.Empty:
                                CHALLENGES.remove(cid)
                                logger.info("2FA challenge expired; closing on-demand browser")
                                return

                            if not sms_code:
                                return

                            otp_filled = fill_code_inputs(
                                page,
                                sms_code,
                                [
                                    'input[autocomplete="one-time-code"]',
                                    'input[name*="otp" i]',
                                    'input[name*="sms" i]',
                                    'input[name*="code" i]',
                                    'input[inputmode="numeric"]',
                                    'input[type="tel"]',
                                    'input[type="text"]',
                                ],
                            )
                            if not otp_filled:
                                challenge.result_queue.put(
                                    {
                                        "status": "portal_schema_changed",
                                        "error": "Could not locate SMS 2FA input field.",
                                    }
                                )
                                return

                            # Tick "trust this device" if offered so future background syncs skip SMS 2FA.
                            click_first_visible(
                                page,
                                [
                                    'input[type="checkbox"]',
                                    'label:has-text("Gerät merken")',
                                    'label:has-text("vertrauen")',
                                    'label:has-text("Trust")',
                                    'label:has-text("Remember")',
                                ],
                            )

                            if not click_first_visible(
                                page,
                                [
                                    'button:has-text("Bestätigen")',
                                    'button:has-text("Weiter")',
                                    'button:has-text("Verifizieren")',
                                    'button:has-text("Verify")',
                                    'button:has-text("Confirm")',
                                ],
                            ):
                                page.keyboard.press("Enter")

                            post_deadline = time.monotonic() + 14.0
                            while time.monotonic() < post_deadline:
                                page.wait_for_timeout(700)
                                cred_err = detect_invalid_credentials(page)
                                if cred_err:
                                    challenge.result_queue.put(
                                        {"status": "invalid_credentials", "error": cred_err}
                                    )
                                    return
                                if is_logged_in(page, captured):
                                    break

                            collect_portal_data(page, captured)
                            challenge.result_queue.put(
                                {
                                    "status": "ok",
                                    "source": "openbankpay-portal-sidecar",
                                    "responses": captured,
                                }
                            )
                            return

                    # Logged in directly (either via persistent cookies or password login without 2FA).
                    collect_portal_data(page, captured)
                    first_result.put(
                        {
                            "status": "ok",
                            "source": "openbankpay-portal-sidecar",
                            "responses": captured,
                        }
                    )
                finally:
                    try:
                        context.close()
                    except Exception:
                        pass
        except Exception as exc:
            err_payload = {"status": "error", "error": str(exc)}
            if challenge is not None:
                CHALLENGES.remove(challenge.challenge_id)
                try:
                    challenge.result_queue.put_nowait(err_payload)
                except queue.Full:
                    pass
            else:
                try:
                    first_result.put_nowait(err_payload)
                except queue.Full:
                    pass
        finally:
            lock.release()

    t = threading.Thread(target=worker, daemon=True)
    t.start()
    try:
        return first_result.get(timeout=75)
    except queue.Empty:
        return {"status": "error", "error": "portal sync timed out waiting for browser response"}


class PortalSyncHandler(BaseHTTPRequestHandler):
    server_version = "OmertaPortalSync/1.0"

    def log_message(self, fmt: str, *args: Any) -> None:
        logger.info(fmt % args)

    def _authorized(self) -> bool:
        if not SHARED_SECRET:
            return True
        got = (self.headers.get("X-Portal-Sync-Secret") or "").strip()
        return hmac.compare_digest(got, SHARED_SECRET)

    def _send_json(self, code: int, payload: dict[str, Any]) -> None:
        raw = json.dumps(payload).encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def _read_json(self) -> dict[str, Any] | None:
        try:
            length = int(self.headers.get("Content-Length") or "0")
            if length <= 0 or length > 1_000_000:
                return {}
            raw = self.rfile.read(length)
            data = json.loads(raw.decode("utf-8"))
            return data if isinstance(data, dict) else None
        except Exception:
            return None

    def do_GET(self) -> None:
        if self.path == "/healthz":
            self._send_json(
                200,
                {
                    "status": "ok",
                    "engine": "playwright",
                    "active_challenges": CHALLENGES.count(),
                },
            )
            return
        self._send_json(404, {"error": "not found"})

    def do_POST(self) -> None:
        if not self._authorized():
            self._send_json(401, {"error": "unauthorized"})
            return

        body = self._read_json()
        if body is None:
            self._send_json(400, {"error": "invalid JSON body"})
            return

        if self.path == "/openbankpay/sync":
            conn_id = str(body.get("connection_id") or "")
            email = str(body.get("email") or "").strip()
            passcode = str(body.get("passcode") or "").strip()
            interactive = bool(body.get("interactive", False))
            res = run_openbankpay_sync(conn_id, email, passcode, interactive)
            self._send_json(200, res)
            return

        if self.path == "/openbankpay/2fa":
            cid = str(body.get("challenge_id") or "").strip()
            code = str(body.get("code") or "").strip()
            if not cid or not code:
                self._send_json(400, {"error": "challenge_id and code are required"})
                return
            ch = CHALLENGES.pop(cid)
            if ch is None:
                self._send_json(404, {"status": "expired", "error": "2FA challenge expired or not found"})
                return
            ch.code_queue.put(code)
            try:
                res = ch.result_queue.get(timeout=75)
            except queue.Empty:
                res = {"status": "error", "error": "2FA verification timed out"}
            self._send_json(200, res)
            return

        if self.path == "/openbankpay/clear-session":
            conn_id = sanitize_conn_id(str(body.get("connection_id") or ""))
            profile_dir = DATA_DIR / "profiles" / conn_id
            if profile_dir.exists():
                shutil.rmtree(profile_dir, ignore_errors=True)
            self._send_json(200, {"status": "cleared"})
            return

        self._send_json(404, {"error": "not found"})


def needs_secret(host: str) -> bool:
    """Without a shared secret only this machine may reach the sidecar."""
    return not SHARED_SECRET and host not in ("127.0.0.1", "localhost", "::1", "[::1]")


def main() -> None:
    host, _, port_str = LISTEN_ADDR.rpartition(":")
    if not host:
        host = "127.0.0.1"
    if needs_secret(host):
        logger.error("PORTAL_SYNC_SECRET is required when listening on a network address")
        sys.exit(1)
    DATA_DIR.mkdir(parents=True, exist_ok=True)
    port = int(port_str or "8089")

    srv = ThreadingHTTPServer((host, port), PortalSyncHandler)

    def handle_sig(_signum, _frame) -> None:
        logger.info("shutting down omerta-portal-sync")
        CHALLENGES.cancel_all()
        threading.Thread(target=srv.shutdown, daemon=True).start()

    signal.signal(signal.SIGTERM, handle_sig)
    signal.signal(signal.SIGINT, handle_sig)

    logger.info(f"starting omerta-portal-sync on {host}:{port} (on-demand Chromium)")
    try:
        srv.serve_forever()
    finally:
        srv.server_close()


if __name__ == "__main__":
    main()
