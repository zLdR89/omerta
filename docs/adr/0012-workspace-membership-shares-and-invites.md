# ADR-0012: Workspace Membership, Account Shares and Invites

- **Status:** Accepted
- **Date:** 2026-12-22

## Context

Several people use one Omerta server: a household shares a workspace, a couple shares single accounts, and everyone keeps something private. Before, `workspace_members` existed but nobody could be added, editors were blocked from daily work and clients did not know the caller's role. Self-hosted servers often have no mail server and no known public domain at build time.

## Decision

1. **The workspace is the privacy boundary.** Every member sees all of it. The only exception is an **account share**, which exposes exactly the listed accounts to one user. A share appears as its own entry "Shared by <name>" and never mixes into the recipient's workspaces or totals.
2. **The server decides, clients only hide.** Roles are `owner`, `editor` and `viewer`. Each route names one scope (table below), and a test (`internal/api/access_test.go`) fails for a route without an entry.
3. **Shares are deny by default.** A share reaches only routes registered with `requireWorkspaceOrShare`. The middleware puts the allowed accounts into the request context (`store.WithAccountScope`), and the store queries filter by themselves. A query that has no filter for shares returns `ErrOutOfScope` instead of data. Every open route has a leak test. API tokens and MCP never use shares.
4. **One share per workspace and recipient.** Its id is the recipient's user id. When two accounts are linked (ADR-0010), the share follows to the new primary account on automatic linking; linking by hand, moving or deleting an account ends it. New accounts are never added on their own.
5. **Invites are single-use secrets.** 32 random bytes, stored as a SHA-256 hash, valid for 7 days (password resets 24 hours), revocable. The secret sits in the URL fragment and is sent only in request bodies, so it reaches no proxy log. Expired, used, revoked and unknown invites get the same answer. An invite dies when its creator loses the right to make it. The lookup of a share invite does not name the workspace.
6. **Registration is invite-only by default** (`OMERTA_REGISTRATION=invite|open`). The first user can always register.
7. **A workspace always has an owner.** The last one can neither leave nor be demoted, and their user cannot be deleted while others are members. Removing a member revokes their API tokens for that workspace. Tokens work only in workspaces their user owns, checked on every request.
8. **Changes of rights are critical.** Creating invites and widening shares, role changes, removals and deletions need `admin:critical` (biometric elevation on paired phones, ADR-0009) and are written to `audit_events`, which the workspace's owners can read. An admin cannot act on their own user.
9. **Mail is optional.** Links and QR codes are always shown to whoever creates them. With SMTP, Omerta also mails invites, password resets and security notices. TLS is mandatory, mailed links use `OMERTA_PUBLIC_URL` and never the Host header, mails never contain financial data or the workspace's name, and a failed mail never blocks the action. Reset requests are answered alike for known and unknown addresses.
10. **Limits.** A manual sync counts per bank connection (4 runs in 24 hours), whoever starts it. After 5 failed sign-ins a user account answers with a growing delay of at most 30 seconds, never a lock. Invite redemption is limited per invite and IP.
11. **The app for the browser ships with the server** at `/m/` (extends [ADR-0005](./0005-single-static-binary-embedded-web-ui.md)), so an invited phone without the native app can join. It has its own CSP, because CanvasKit needs `'wasm-unsafe-eval'`; the web UI keeps the stricter one. All files come from the server itself. A browser has no hardware key, so critical actions stay with the web UI and the native app. A build without Flutter answers 404 there.
12. **App links use `omerta://invite?url=…&secret=…`.** Universal links need a domain known at build time, which a self-hosted server does not have.

### Scope table

| Scope | Owner | Editor | Viewer | Routes |
|---|---|---|---|---|
| `read:*` | yes | yes | yes | accounts, bookings, categories, contracts, analytics, budgets, rules, holdings, connections (status only), members |
| `write:transactions`, `write:rules`, `write:budgets` | yes | yes | no | category, note, person, transfer, duplicates, categories, rules, budgets, AI suggestions |
| `write:workspace` | yes | yes | no | persons, contracts, account name, order, type and visibility |
| `sync:trigger` | yes | yes | no | start a sync of an existing connection, enter its TAN |
| `admin` | yes | no | no | workspace settings, imports, holdings, merge, unlink and move accounts, list and end shares, list and revoke invites and tokens |
| `admin:critical` | yes, elevated on phones | no | no | connections and their credentials, member roles and removal, new invites, changed shares, tokens, backup and restore, delete the workspace |

The CSV export uses a read scope, so tokens can fetch it, but only owners may. User administration (`/api/v1/admin/*`) belongs to the instance admin, not to workspace owners.

Routes open to account shares, always filtered to the shared accounts:

| Route (`/api/v1/workspaces/{id}/…`) | `view` | `edit` |
|---|---|---|
| `GET persons`, `accounts`, `transactions`, `contracts` | yes | yes |
| `GET categories` | the ones in use | all |
| `GET analytics/{spending,forecast,price-increases,cashflow,net-worth}` | yes | yes |
| `PATCH transactions/{id}` | no | `category_id`, `note`, `is_internal_transfer` |

## Consequences

- **Positive:** One place filters shares, and a forgotten filter fails closed. People without mail, a public domain or the native app can still join. A person alone notices nothing.
- **Trade-off:** Every new route needs an entry in the scope table test; every new query needs a decision about shares.
- **Trade-off:** Booking texts on a shared account can name accounts that are not shared. The share dialog says so.
- **Trade-off:** The release build needs Flutter, and the binary grows by about 22 MB to roughly 46 MB.
- **Upgrade:** Servers that left registration open become invite-only; `OMERTA_REGISTRATION=open` keeps the old behaviour.
