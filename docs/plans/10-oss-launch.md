# Plan 10: Public launch

Status: in progress. The repository, CI, releases, GHCR images, landing page and interactive demo are
public. What was planned for them is done and lives in git history.

## Decided

- The interactive demo on the landing page is enough; no hosted server demo.
- The launch no longer blocks work on the native app ([Plan 11](11-phase4-flutter-mobile-app.md)).
- Proxmox comes before the native app only if the upstream rules allow it (see below).

## Open

1. [ ] **Proxmox VE Helper-Scripts:** new scripts go to `community-scripts/ProxmoxVED`. Its pull
   request template asks for an application that is at least 6 months old and has 1,000+ GitHub stars
   (checked 2026-12-28), so this comes after v1.0. Until then the scripts in `deploy/proxmox/` install
   from this repository. Tested on Proxmox VE 9.2 on
   2026-12-28: fresh installation of v0.5.0 and `update` to v0.6.0; data, settings and master key kept.
2. [ ] **`awesome-selfhosted`:** possible from 2027-04-18 on (first public release v0.3.0 on
   2026-12-18, the rule is more than 4 months). The maintainer writes and submits the entry by hand;
   submissions made by an LLM are not accepted there.
3. [ ] **Announcement** when v1.0 is out: one place at a time, so questions can be answered. Read each
   community's rules on self-promotion first. Focus on read-only banking, one binary, data that stays
   at home, and AI that is optional.
4. [ ] **Triage** of the first feedback: bank and CSV quirks, PostgreSQL setups, API questions.
