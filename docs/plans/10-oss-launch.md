# Plan 10: Public launch

Status: in progress. The repository, CI, releases, GHCR images, landing page and interactive demo are
public. What was planned for them is done and lives in git history.

## Decided

- The interactive demo on the landing page is enough; no hosted server demo.
- The launch no longer blocks work on the native app ([Plan 11](11-phase4-flutter-mobile-app.md)).
- The Proxmox submission may happen before the native app is released.

## Open

1. [ ] **Proxmox VE Helper-Scripts:** check `deploy/proxmox/` against the current upstream rules
   (project age and popularity requirements, script layout, Debian version), test a fresh
   installation and an update, then submit.
2. [ ] **`awesome-selfhosted`:** check the current contribution rules (minimum age of the first
   release among them), then submit.
3. [ ] **Announcement** when v1.0 is out: one place at a time, so questions can be answered. Read each
   community's rules on self-promotion first. Focus on read-only banking, one binary, data that stays
   at home, and AI that is optional.
4. [ ] **Triage** of the first feedback: bank and CSV quirks, PostgreSQL setups, API questions.
