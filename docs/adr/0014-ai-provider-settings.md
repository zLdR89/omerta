# ADR-0014: Instance-Wide AI Provider Settings

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

The AI client could only be configured through `OMERTA_AI_*` and spoke only the OpenAI-compatible format. Admins need to choose a provider, model and prompt in the UI, and Claude has its own API format.

## Decision

1. **One provider per instance**, managed by the instance admin. Saving and removing are `admin:critical` (ADR-0009) and audited.
2. **Two wire formats** behind one client: OpenAI-compatible chat completions (custom URL, OpenAI, Gemini) and the Anthropic Messages API. Only the custom provider has a free address; it may be a LAN address, because local models are a main use case.
3. The settings are one JSON value in `instance_metadata`, **encrypted with AES-256-GCM** and the AAD `instance:ai_settings`. They take precedence over the environment. Settings that cannot be read turn AI off; they never fall back to another provider.
4. **The API key is write-only.** It is kept only while provider and address stay the same, the client follows no redirects and never reaches link-local or cloud metadata addresses, and provider errors are cleaned of the key.
5. **The prompt is replaceable, the output contract is not.** Omerta appends the answer format to every prompt.
6. ADR-0007 stays in force: every payload, custom prompt and test included, passes the redaction. `full` is refused for the built-in cloud providers.

## Consequences

- **Positive:** a model can be connected and changed without a restart; more OpenAI-compatible providers need no code.
- **Trade-off:** everyone on the server uses the same provider.

## Amendment (2026-12-27)

1. **Strict outside the own network.** `balanced` and `full` need a server on a loopback, private or VPN overlay address, checked when saving and on every connection. Older settings that break this rule fall back to `strict`. An own server can have a public address too (IPv6), so the admin may confirm such an address after a warning (`outside_confirmed`); the built-in cloud providers stay `strict`. `OMERTA_AI_*` has no such confirmation.
2. **Functions are switched per workspace** by its owner: category suggestions (off, on click, automatically after a sync) and questions (off, on click). Suggestions count only after a person confirmed them.
3. **Questions are translated, not answered, by the model.** It returns a query from a fixed, read-only list; Omerta computes the result. API tokens cannot ask, because an answer covers more than their scopes.
