---
status: in_progress
---

# Plan 19: AI provider settings in the UI

## Goal

The instance admin connects a language model in **Settings -> AI & MCP** instead of editing
environment variables. Category suggestions use it at once, without a restart.

## Decisions ([ADR-0014](../adr/0014-ai-provider-settings.md))

1. **One provider per server**, set by the instance admin. Not per user or workspace.
2. **Providers:** OpenAI-compatible URL (Ollama, LM Studio, vLLM, OpenRouter, ...), OpenAI,
   Claude (native Messages API) and Gemini (Google's OpenAI-compatible endpoint). The cloud
   providers have fixed addresses.
3. **Stored encrypted** as one AES-256-GCM value in `instance_metadata`; no schema change. The API
   only says whether a key exists. A stored key is never sent to a different address.
4. **Settings win over `OMERTA_AI_*`.** Removing them returns to the environment.
5. **The prompt can be replaced, the answer format cannot.** Omerta always appends the JSON format,
   so a custom prompt cannot break the parser. The prompt passes the PII redaction too.
6. **`full` redaction mode is refused for the cloud providers.**
7. **Test and model list** work on the unsaved form. The test sends a made-up booking.
8. **Demo:** shown, but not changeable; no outbound calls (ADR-0001).

## Open

- [ ] Form in the mobile app (it shows the status only).
- [ ] Try each cloud provider with a real key.
