# cx-copilot

![ci](https://github.com/YOUR_GITHUB_USER/cx-copilot/actions/workflows/ci.yml/badge.svg)

Um copiloto de atendimento (CX) em miniatura: ajuda um agente de suporte a consultar pedidos e tickets e **propor ações sensíveis (reembolsos) que só um humano pode confirmar**.

*EN: a miniature customer-support copilot in Go. Tools are exposed over MCP and HTTP; sensitive actions are two-phase (propose → human confirm), role-gated, audited and covered by an eval harness that runs in CI.*

O foco é o que costuma dar problema em produto com IA generativa: **contratos de tools, permissões, confirmação humana, observabilidade e avaliação contínua**, e não a "mágica" do modelo.

## Arquitetura

```mermaid
flowchart LR
  UI[CRM / UI do agente] -->|POST /v1/chat| API
  UI -->|POST /v1/actions/:id/confirm| API
  MCPC[Cliente MCP externo] -->|stdio JSON-RPC| MCP[cmd/mcp]
  API --> ORCH[Orchestrator<br/>loop do agente]
  ORCH --> PLAN[Planner<br/>Mock hoje, LLM plugável]
  ORCH --> REG
  MCP --> REG[tools.Registry<br/>authorize · confirm · audit]
  REG --> CRM[(domain.Store<br/>pedidos e tickets)]
```

| Pacote | Responsabilidade |
|---|---|
| `internal/tools` | Registry de tools: schema, autorização por papel, confirmação em duas fases, auditoria |
| `internal/mcp` | Servidor MCP (stdio): `initialize`, `ping`, `tools/list`, `tools/call` |
| `internal/copilot` | Orquestrador do agente + interface `Planner` (onde o LLM entra) |
| `internal/api` | HTTP: chat, confirmar/rejeitar ação, auditoria, healthz, métricas (`/debug/vars`) |
| `cmd/eval` + `evals/` | Harness de avaliação (12 casos, incluindo prompt injection) |

## Rodando

```bash
make check        # lint + testes (-race) + evals — o mesmo que o CI roda
make run          # API em :8080
```

Fluxo de reembolso (propor → confirmar):

```bash
# 1) o copiloto PROPÕE; nada é alterado ainda
curl -s localhost:8080/v1/chat -H 'X-User-ID: ana' -H 'X-Role: agent' \
  -d '{"message":"Reembolsar R$ 50,00 do pedido ORD-1001, produto com defeito"}'
# → pending_action: { "id": "act_…", "summary": "Reembolsar R$ 50,00 no pedido ORD-1001 …" }

# 2) um humano confirma (outro usuário recebe 403; reenvio recebe 404)
curl -s -X POST localhost:8080/v1/actions/act_XXXX/confirm -H 'X-User-ID: ana'

# 3) reembolso acima de R$ 500,00 exige supervisor
curl -s localhost:8080/v1/chat -H 'X-User-ID: ana' -H 'X-Role: agent' \
  -d '{"message":"Reembolsar R$ 700,00 do pedido ORD-1001"}'   # → negado (forbidden)
```

Servidor MCP (qualquer cliente MCP via stdio):

```bash
CX_USER_ID=ana CX_ROLE=agent go run ./cmd/mcp
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | go run ./cmd/mcp
```

## Decisões de design

- [ADR 0001](docs/adr/0001-mcp-as-the-tool-boundary.md): um registry de tools, dois adaptadores (MCP e in-process)
- [ADR 0002](docs/adr/0002-two-phase-confirmation.md): confirmação em duas fases, **fora do alcance do modelo**
- [ADR 0003](docs/adr/0003-evals-before-llm.md): evals antes do LLM; planner plugável

## Garantias que os testes provam

- Ação sensível **não altera estado** antes da confirmação
- Confirmação é de **uso único**, **expira** e só vale para **quem pediu**
- Não existe tool de confirmação exposta ao modelo
- Argumentos desconhecidos ou inválidos são rejeitados
- Papel desconhecido vira `agent` (menor privilégio)
- Trilha de auditoria: `denied → proposed → confirmed`

## Honestidade sobre o escopo

- **O planner atual é um mock baseado em regras, não um LLM.** Ele existe para provar o pipeline offline e deixar o CI determinístico. Plugar um modelo com tool calling é implementar a interface `Planner`.
- Dados em memória e fictícios (sem clientes reais); identidade por headers (em produção viria da sessão do CRM).
- O servidor MCP implementa só o subconjunto necessário, escrito sobre a stdlib.
- Ainda não há frontend, banco, cache nem tracing distribuído.

## Roadmap

1. Planner com LLM real (tool calling) rodando contra o mesmo dataset de evals
2. Frontend React + TypeScript: painel do copiloto com card de confirmação
3. Postgres (estado) + Redis (cache) atrás da interface do `Store`
4. OpenTelemetry: um trace por conversa, com spans por chamada de LLM e de tool
5. Validar regras de negócio (saldo reembolsável) já na proposta
6. Crescer o dataset de evals e adicionar avaliação das respostas finais
