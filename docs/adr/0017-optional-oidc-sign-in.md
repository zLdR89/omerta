# ADR-0017: Optional Sign-In With an Identity Provider (OIDC)

- **Status:** Accepted
- **Date:** 2026-12-28

## Context

Homelabs often run an identity provider (Authentik, Authelia, Pocket ID, Keycloak) and want one sign-in for all services. Omerta holds financial data, so a second way in must not become a weaker one.

## Decision

1. **Next to local passwords, never instead of them.** The operator sets `OMERTA_OIDC_*`; without it nothing changes. Omerta starts and works when the provider is down.
2. **OpenID Connect only.** No forward-auth headers: a request that reaches Omerta past the proxy could set them and be anyone.
3. **Authorization code flow with PKCE, state and nonce.** The flow lives in an encrypted `HttpOnly` cookie for 10 minutes. ID tokens are verified (signature, issuer, audience, expiry) with `coreos/go-oidc`. The issuer must use `https` (loopback excepted).
4. **A user is found by issuer and subject, never by email.** Otherwise whoever can set an email address at the provider could take over a user. An existing user connects once under Settings -> My account with their password; it is audited and announced by mail.
5. **Unknown identities are refused by default.** `OMERTA_OIDC_AUTO_REGISTER=true` creates a user with an own workspace. A known or unverified email is refused, and the first user (the admin) is always created locally.
6. **Users without a password** cannot disconnect the provider; a password reset link gives them one.
7. **The provider only signs people in.** Roles, memberships and disabling users stay in Omerta. Removing someone at the provider does not end their Omerta session or paired devices: disable the user under Settings -> Users.
8. **Browser only.** The app and `/m/` are paired from the browser as before (ADR-0009).

## Consequences

- **Positive:** One sign-in for the homelab, and a compromised or misconfigured provider cannot take over users who never connected it.
- **Trade-off:** Connecting is a manual step per user. Invites still create a local password first.
- **Trade-off:** Two more dependencies (`go-oidc`, `x/oauth2`). Verifying tokens by hand would be riskier.
- **Demo:** The demo has no identity provider and does not show the button.
