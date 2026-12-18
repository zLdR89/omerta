# Read-Only MCP Server Setup

Omerta ships with a built-in, strictly **read-only Model Context Protocol (MCP)** server so AI agents (Claude Desktop, Gemini CLI, OpenCode, or custom MCP clients) can query balances, transactions, spending summaries, contracts, price increases, and cashflow forecasts without ever accessing connector secrets or write/admin endpoints.

## 1. Security Guarantees

- **Read-Only by Construction:** The MCP server registers only read-only tools. Write operations, bank sync triggers, token management, and connector secrets are unreachable via MCP.
- **Workspace-Pinned Tokens:** Every API/MCP token is bound to a single `workspace_id`. A token minted for `Personal` can never inspect `Business`.
- **Fine-Grained Scopes:** Each tool checks its required `read:*` scope (`read:accounts`, `read:transactions`, `read:analytics`, `read:contracts`, or `read:*`).
- **Mandatory PII Redaction:** Every MCP response passes through Omerta's PII Redaction Layer controlled by the token's `pii_mode`:
  - `strict` (default — recommended for cloud LLMs): strips IBANs, BICs, emails, phone numbers, street addresses, and long account numbers, and pseudonymizes personal counterparty names (`PERSON_...`) while preserving merchant labels and exact `int64` minor-unit amounts.
  - `balanced`: preserves counterparty names while still scrubbing IBANs, BICs, addresses, emails, phones, and account numbers.
  - `full`: full context intended only for trusted local/LAN models (e.g., Ollama). Never exposes encrypted raw payloads or secrets.

## 2. Mint a Read-Only MCP Token

Using your authenticated admin session cookie:

```bash
curl -s -b cookies.txt \
  -X POST "http://127.0.0.1:8080/api/v1/workspaces/<WORKSPACE_ID>/tokens" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "AI Financial Advisor (Read-Only)",
    "scopes": ["read:accounts", "read:transactions", "read:analytics", "read:contracts"],
    "pii_mode": "strict"
  }'
```

Save the returned `raw_token` (`omrt_...`) immediately — Omerta stores only its SHA-256 hash and never displays it again.

## 3. Available Read-Only MCP Tools

| Tool | Required Scope | Description |
|---|---|---|
| `list_accounts` | `read:accounts` | List workspace accounts and balances (`int64` minor units). |
| `query_transactions` | `read:transactions` | Filter transactions by date, account, category, search term, and internal-transfer exclusion. |
| `spending_summary` | `read:analytics` | Aggregate inflows, outflows, net cashflow, and per-category totals by currency. |
| `list_contracts` | `read:contracts` or `read:analytics` | List active/paused/cancelled recurring contracts. |
| `detect_price_increases` | `read:analytics` or `read:contracts` | Report recurring subscription/utility price hikes with minor-unit deltas and basis points. |
| `cashflow_forecast` | `read:analytics` | Compute total liquidity, upcoming contract obligations, and `free_to_spend_minor` over `horizon_days`. |

## 4. Connecting MCP Clients

### Option A — HTTP JSON-RPC (`POST /mcp`)

Point any HTTP-capable MCP client to `http://127.0.0.1:8080/mcp` with header `Authorization: Bearer omrt_...`.

Quick test with `curl`:

```bash
curl -s -X POST http://127.0.0.1:8080/mcp \
  -H "Authorization: Bearer ${OMERTA_MCP_TOKEN}" \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

### Option B — Stdio Transport (`omerta mcp stdio`)

For desktop/CLI MCP hosts (Claude Desktop, OpenCode, Gemini CLI) running on the same host:

```json
{
  "mcpServers": {
    "omerta": {
      "command": "/usr/local/bin/omerta",
      "args": ["mcp", "stdio"],
      "env": {
        "OMERTA_DB_DRIVER": "sqlite",
        "OMERTA_DB_DSN": "/var/lib/omerta/omerta.db",
        "OMERTA_MCP_TOKEN": "omrt_your_token_here"
      }
    }
  }
}
```
