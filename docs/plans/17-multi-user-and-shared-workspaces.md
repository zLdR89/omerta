# Plan 17: Multi-user, shared workspaces and account shares

Status: phases 1 to 6 implemented. Decisions and the scope table are in
[ADR-0012](../adr/0012-workspace-membership-shares-and-invites.md). Left: checks on real phones and
with a real mail server (list in the pull request).

## Goal

Several people use one Omerta server. Each has a private workspace nobody else sees. They can
share in two ways:

- **Shared workspace** (household, small business): accounts live there, members work on it together.
- **Account share**: single accounts stay with their owner; another user sees them as a separate
  entry "Shared by <name>".

Workspaces stay separate: shared data never appears inside someone's own workspaces and never
counts into their totals. A person alone notices none of this: one user, one workspace, no extra
steps. A combined view across sources is a follow-up ([Plan 18](18-combined-view.md)).

## What existed before

- `users` with email + password, `users.role` (`admin` for the first user, else `user`). No
  display name.
- Registration creates the user and a private workspace "Personal" (owner).
  `OMERTA_DISABLE_REGISTRATION` closes registration once a user exists. Registration is open by
  default.
- `workspace_members (workspace_id, user_id, role)` with roles `owner`, `editor`, `viewer`,
  enforced on every request in `auth.AuthorizeWorkspace`. Editors pass non-admin scopes, viewers
  only `read:*`.
- Persons (`persons`) are labels for attribution, not linked to users.
- Devices, API tokens, preferences and audit events are per user. Tokens are bound to workspaces.
- App login is device pairing (ADR-0009): QR or code from a signed-in web session.
- The auth rate limiter counts per client IP only. The bank sync budget (`ShouldAutoSync`) applies
  to the scheduler only; a manual sync bypasses it.
- The Flutter web build is not part of the server; `/m/` is served only by manual deployments.

Missing: no way to add a member (`AddWorkspaceMember` is only used at registration), no member
list, no role change, no leaving or removal, no invites, no account sharing, no password change or
reset, no user administration, no "me" person. Nothing tells clients the caller's role, so the UIs
show admin buttons to everyone.

## Decisions

1. **Invites.** One invite is a single-use secret (32 random bytes, only the SHA-256 hash is
   stored). It lives 7 days, can be revoked, and is shown once as a **link**
   (`https://<server>/invite#<secret>`) and a **QR code** of the same link. The secret sits in the
   URL fragment and is sent to the API only in request bodies, so it never reaches proxy logs.
2. **Registration modes** `OMERTA_REGISTRATION=invite|open`, default `invite`. The first user can
   always register. `OMERTA_DISABLE_REGISTRATION=true` stays an alias for `invite`. Changelog note:
   existing servers that left registration open move to invite-only; `open` keeps the old behaviour.
3. **Three kinds of invite.**
   - *Workspace invite* (by a workspace owner): carries role and optional person.
   - *Share invite* (by a workspace owner): carries the accounts and the access level.
   - *Server invite* (by the instance admin): a new user with only their own private workspace.

   New and existing users can accept the first two. A new user always gets a private workspace.
   Nobody picks a recipient from a user directory.
4. **Privacy boundary.** The workspace is the default boundary: every member sees all of it. The
   only exception is an explicit account share, which exposes exactly the listed accounts.
5. **Rights** (the server is the only authority, clients just hide what fails):
   - *Owner*: everything, including bank connections and credentials, imports, members, shares and
     invites, API/MCP tokens, export/restore, deleting the workspace.
   - *Editor*: daily work. Categorise, notes, transfers, rules, budgets, contracts (create, edit,
     pause), persons, account names/order/type, start a sync of existing connections. No
     connections, imports, members, shares, tokens, export or deletes of data sources.
   - *Viewer*: read only, including alerts and analytics. Can still set their own preferences.

   Every route's scope gets reviewed: today editors are blocked from contracts, persons and the
   FinTS and Openbank Pay sync because those routes require `admin`. The result goes into a scope
   table in the ADR and a test that checks each route against it.
6. **Account shares.**
   - The accounts stay in the owner's workspace. Persons, categories and contracts are maintained
     there.
   - The recipient sees one entry "Shared by <name>" per sharing workspace, never mixed into their
     own workspaces.
   - Access per share: `view` or `edit`. `edit` covers category, note and the internal-transfer
     flag of bookings on the shared accounts, using the owner's categories. These changes are the
     owner's data. No rules, contracts, persons, budgets, category management or sync.
   - Visible: the listed accounts with their balances and bookings (including linked sources,
     ADR-0010), analytics computed from them only, contracts that have bookings on them, and the
     category and person names they use. Not visible: connections, budgets, rules, export, tokens,
     MCP.
   - New accounts are never added automatically. Moving or deleting an account ends its share.
   - **Deny by default:** a share reaches only an allowlist of routes, and each of them filters by
     account. A missing filter is a data leak, so each has its own test.
   - Booking texts on shared accounts can name transfers from or to accounts that are not shared.
     The share dialog says so.
7. **Member = person.** `workspace_members.person_id` (optional, one member per person). It drives
   a "Me" person filter and is the default filter for that member in shared workspaces.
8. **Safety rules.**
   - A workspace always keeps at least one owner. The last owner can neither leave nor be demoted;
     ownership is handed over first.
   - Removing a member or ending a share takes effect on the next request. API tokens of a removed
     member for that workspace are revoked, and an active-workspace preference pointing there
     falls back to the private workspace.
   - Creating or widening a share, role changes, removals and workspace deletion are critical
     actions (`admin:critical`, biometric elevation on phones).
   - Every member, share and invite change is written to `audit_events`, visible to the
     workspace's owners.
   - Expired, used and unknown invites look alike. Responses never reveal emails of other users.
9. **Rate limits.**
   - A manual sync respects the daily budget of its bank connection, however many members trigger
     it.
   - Sign-in is limited per user account in addition to per IP. A short, growing delay, not a hard
     lock, so nobody can lock another user out for long.
   - Invite redemption is limited per IP and per invite.
10. **Mail is optional.** Everything works without a mail server: links and QR codes are shown to
    whoever creates them. With SMTP configured (`OMERTA_SMTP_HOST`, `_PORT`, `_USERNAME`,
    `_PASSWORD` or `_PASSWORD_FILE`, `_FROM`, STARTTLS or TLS required), Omerta also sends the
    invite to an email address entered by the owner, password reset links on request ("forgot
    password" only appears when mail works, answering the same way for known and unknown emails),
    and optional security notices (new device paired, password changed, removed from a workspace).
    Mails never contain financial data. A failed send never blocks the action. `GET /auth/status`
    reports whether mail is available. A test-mail button sits in admin settings. Demo mode never
    sends mail.
11. **Passwords.**
    - Everyone can change their password (current one required); other sessions end.
    - Without a mail server (or as fallback), a reset is a **reset link/QR made by the instance
      admin**: single use, 24 h, hash stored.
    - The instance admin can list users and disable or delete them. Deleting a user removes their
      memberships and shares and is blocked while they are the last owner of a shared workspace.
12. **`/m/` ships with the server.** The Flutter web build is embedded next to the web UI
    (ADR-0005), so every installation has it and phones without the native app can redeem invites.
    Check: Flutter in the release build, binary size, no CDN assets, CSP for CanvasKit, SPA
    fallback under `/m/`.

## Data model (migration 0018, SQLite + PostgreSQL)

- `invites (id, kind 'workspace'|'share'|'server'|'password_reset', secret_hash UNIQUE,
  workspace_id NULL, role NULL, person_id NULL, access NULL, user_id NULL (reset target),
  created_by, created_at, expires_at, used_at NULL, used_by NULL, revoked_at NULL)`.
- `invite_accounts (invite_id, account_id)` for share invites.
- `account_shares (account_id, user_id, access 'view'|'edit', created_by, created_at,
  PRIMARY KEY (account_id, user_id))`.
- `workspace_members.person_id NULL REFERENCES persons(id) ON DELETE SET NULL`, unique per
  workspace.
- `users.display_name` (shown to people you share with) and `users.disabled_at NULL`. Disabled
  users cannot sign in, pair or use tokens.

## API (OpenAPI first, then the generated Dart client)

- `GET /workspaces` returns the caller's `role` and `person_id` per workspace, plus the "Shared
  by" entries with their access level.
- `GET/PATCH/DELETE /workspaces/{id}/members[/{userId}]`: list (name, email, role, person,
  joined), change role/person, remove; `DELETE .../members/me` to leave.
- `GET/PATCH/DELETE /workspaces/{id}/shares[/{shareId}]`: list, change access or accounts, end.
  The recipient can also give a share up.
- `POST/GET/DELETE /workspaces/{id}/invites[/{inviteId}]`: create (returns link and secret once),
  list open ones, revoke. Server invites under `/admin/invites`.
- Public and rate limited, secret in the body: `POST /invites/lookup` (kind, workspace name,
  inviter's name, role or access, expiry, or one generic "invalid"), `POST /invites/accept`
  (joins; registers first if not signed in), `POST /invites/pair` (app: register or sign in and
  pair in one step, returning the device token as in ADR-0009).
- `POST /auth/me/password`; `GET/PATCH/DELETE /admin/users[/{id}]`;
  `POST /admin/users/{id}/reset-link`.
- `POST /auth/password-reset` (public, mail only) and `POST /auth/password-reset/redeem`;
  `POST /admin/mail/test`.
- `GET /auth/status` reports the registration mode and whether mail is available.
- `AGENTS.md` lists every unauthenticated endpoint; add the new public ones.

## Web

- Settings → Workspace → **Members and shares**: list, role chips, person link, remove, leave,
  open invites. "Invite": member (role, optional person) or account share (accounts, access),
  then link + QR + copy.
- `/invite`: who invites you to what, then sign in or register, then joined. Offers "Open in app".
- Account: change password, display name. Admin: users list, disable, reset link.
- Hide or disable actions by role; read-only banner for viewers and view shares.
- **Desktop workspace and person switcher** like the mobile one, replacing the two dropdowns: one
  button at the top of the sidebar (in the header on narrow screens) opening workspace cards with
  balance and account count, "Shared by" entries and person avatars. Same rules as mobile: app
  mark when there is nothing to switch, name only when the kind alone is ambiguous, no "All"
  without persons.

## App (native and `/m/`)

- Mehr → Workspace → Members and shares with the same actions; the invite shows a QR plus the
  system share sheet.
- The setup screen accepts invite QR codes and `omerta://invite` links: register or sign in, then
  paired. No universal links, because a self-hosted domain is unknown when the app is built.
- The switcher shows "Shared by" entries.
- Role-aware UI: viewers get no edit sheets; editors no connection or import entries. A 403 still
  shows a clear message.
- The person filter offers "Me" when the member is linked.

## Demo parity (ADR-0001)

- Seed a second user (Sam, editor) in the household workspace, one viewer, one open invite and one
  account share from Sam to the visitor. The visitor stays owner. Same in `seed_test` and
  `ResetAllData`.
- The demo never accepts invites or creates users (blocked in demo mode); the screens are visible
  and the invite dialog explains that.

## Tests

- Store parity (SQLite + PostgreSQL) for invites, members, shares, person link, disabled users.
- Route scope table test: every route has an expected minimum role; owner, editor and viewer each
  get exactly their routes.
- Share leak tests: every allowlisted route returns nothing from unshared accounts; every other
  route is refused; `view` cannot write; `edit` writes only the allowed fields.
- Invite lifecycle: expiry, single use, revoke, wrong secret, rate limit, existing vs new user,
  registration modes.
- Manual sync budget, per-account sign-in limit.
- Last-owner protection, removal revokes tokens and falls back preferences, audit entries.
- Web and app widget tests for member screens, switcher and role-aware hiding; app deep-link
  redemption.

## Phases

1. Server: migration, members and invites API, registration modes, route scope review, rate
   limits, password change, OpenAPI, demo seed.
2. Server: account shares (allowlist, filters, leak tests).
3. Optional SMTP: config, sender, invite and reset mails, security notices.
4. Web: members and shares, invite page, password, admin users, desktop switcher.
5. App and `/m/`: members and shares, invite QR/share, redemption on setup, role-aware UI, "Me"
   filter, `/m/` in the server build.
6. Docs: ADR-0012, README/self-hosting (registration modes), CHANGELOG, roadmap.

## Settled questions

- Editors cannot add or reconnect bank connections; they can start a sync of existing ones.
- An invite may name a person right away (optional, can be changed later).
- Workspaces stay separate; no merging of shared accounts into own workspaces and no
  per-recipient categorisation.

## Open, outside this plan

- The floating tab bar in `/m/` on iPhone sometimes sits too high. Reproduce on the device first;
  one candidate is [WebKit bug 313800](https://bugs.webkit.org/show_bug.cgi?id=313800).
