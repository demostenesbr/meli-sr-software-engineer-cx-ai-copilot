# CX Copilot

**English summary:** A small Go CX copilot prototype with mock and optional OpenAI planners, a shared MCP tool registry, role checks and human confirmation. All records are fictional and in memory; authentication is not implemented.

Protótipo de atendimento para explorar consultas, atualização de tickets e proposta de reembolso com confirmação humana. Os dados são fictícios e reiniciam a cada processo.

```mermaid
flowchart LR
  CRM["Cliente HTTP / CRM"] --> API["API Go"]
  API --> Copilot["Orquestrador + Planner"]
  Copilot --> Registry["Registry de tools"]
  MCP["MCP stdio"] --> Registry
  Registry --> Store["Dados em memória"]
  API --> Confirm["Confirmação humana"]
  Confirm --> Registry
```

## Executar

Requer Go 1.22+ e `make`. Execute `make check`, depois `make run` em outro terminal. `make mcp` inicia o servidor MCP isolado via stdio; `make up` usa Docker Compose. O processo MCP possui seu próprio estado em memória, separado da API.

Exemplo de proposta, usando `python3` para extrair o ID:

```sh
BASE=http://localhost:8080
RESPONSE=$(curl -sS -X POST "$BASE/v1/chat" \
  -H 'Content-Type: application/json' -H 'X-User-ID: ana' -H 'X-Role: agent' \
  -d '{"message":"Reembolse ORD-100 R$ 100,00"}')
echo "$RESPONSE"
ID=$(printf '%s' "$RESPONSE" | python3 -c 'import json,sys; print(json.load(sys.stdin)["pending"]["id"])')
curl -i -X POST "$BASE/v1/actions/$ID/confirm" -H 'X-User-ID: outra' -H 'X-Role: agent' # 403
curl -i -X POST "$BASE/v1/actions/$ID/confirm" -H 'X-User-ID: ana' -H 'X-Role: agent' # 200
curl -i -X POST "$BASE/v1/actions/$ID/confirm" -H 'X-User-ID: ana' -H 'X-Role: agent' # 404
curl -sS -X POST "$BASE/v1/chat" -H 'Content-Type: application/json' \
  -H 'X-User-ID: ana' -H 'X-Role: agent' \
  -d '{"message":"Reembolse ORD-100 R$ 501,00"}' # erro de autorização em steps
curl -sS "$BASE/v1/audit" -H 'X-User-ID: supervisora' -H 'X-Role: supervisor'
```

`POST /v1/actions/{id}/reject` rejeita uma proposta. `GET /healthz` e `GET /debug/vars` estão disponíveis. O valor da tool é representado em centavos. Para MCP, `MCP_USER_ID` e `MCP_ROLE` definem a identidade do processo; papel desconhecido é tratado como agent.

### Planner opcional com OpenAI

Sem `OPENAI_API_KEY`, a API usa o `MockPlanner`. Para usar OpenAI, defina `LLM_PROVIDER=openai` e `OPENAI_API_KEY` no ambiente (opcionalmente `OPENAI_MODEL`, padrão `gpt-4o-mini`) antes de `make run`. Não versione a chave. O provider recebe a mensagem, as observações e os schemas do registry; conteúdo de tickets é tratado no prompt como dado não confiável, mas isso não garante proteção contra injeção.

Compare `go run ./cmd/eval -planner mock` com `go run ./cmd/eval -planner llm -min 0`. Ambos reportam resultados por categoria; o job LLM no Actions é manual e exige o secret `OPENAI_API_KEY`. Respostas variam, chamadas têm custo e o dataset pequeno não é representativo; o critério de texto literal também pode penalizar respostas equivalentes.

## Garantias exercitadas

Os testes com race detector verificam ausência de alteração antes da confirmação, uso único mesmo sob concorrência, usuário incorreto sem consumo, expiração, rejeição, limite por papel, reautorização, excesso de reembolso, auditoria, protocolo MCP e fluxo HTTP. A confirmação não é uma tool MCP. `make eval` avalia 13 exemplos sintéticos e exige 100% de acerto nesse conjunto.

## Honestidade sobre o escopo

- O mock é baseado em regras; a integração OpenAI é opcional. Não há frontend React.
- Os headers são **confiados sem autenticação**: qualquer cliente pode falsificar usuário ou supervisor. A API escuta apenas no loopback por padrão (`LISTEN_ADDR` permite alterar); o Compose também publica apenas em loopback. Isso não é autenticação. Não exponha este protótipo em produção. Em produção, a identidade e o papel devem vir de um token CRM validado no servidor.
- O estado, ações e auditoria são voláteis e locais ao processo; não há persistência, recuperação ou coordenação entre réplicas.
- O MCP é local e não possui autenticação própria. Não existe tracing OpenTelemetry ou integração Jaeger.
- Evals pequenos não provam segurança contra prompt injection nem medem desempenho real.
- Logs usam `slog` para ciclo de vida; `/debug/vars` expõe métricas padrão do Go. Não há métricas específicas de confirmação.

## Roadmap

Adicionar autenticação real e persistência transacional, avaliação independente mais ampla, interface React com confirmação humana e observabilidade distribuída. Consultar os ADRs em `docs/adr/`.
