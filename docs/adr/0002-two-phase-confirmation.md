# ADR 0002 — Ações sensíveis em duas fases (propor, depois confirmar fora do modelo)

**Status:** aceita

## Contexto
Um LLM pode errar, ser manipulado por prompt injection (inclusive via conteúdo de tickets escrito pelo cliente) ou simplesmente interpretar mal um pedido. Ações com efeito financeiro ou irreversível, como reembolsos, não podem depender do "bom comportamento" do modelo.

## Decisão
Tools marcadas como `Sensitive` nunca executam na chamada. Elas retornam uma `PendingAction` (id, resumo legível, quem pediu, expiração). A execução acontece só em `Registry.Confirm`, com estas garantias:

1. **Fora do alcance do modelo:** não existe tool `confirm_action` no MCP nem no planner. A confirmação é um endpoint HTTP chamado pela UI, por um humano.
2. **Mesmo solicitante:** só quem pediu pode confirmar ou rejeitar (`ErrNotRequester`).
3. **Uso único:** a ação é removida ao ser resolvida; reenvio retorna 404.
4. **Expira:** TTL de 10 minutos (relógio injetável nos testes).
5. **Reautorização na confirmação:** `Authorize` roda de novo, caso o papel tenha mudado.
6. **Limite por papel:** reembolsos acima de R$ 500,00 exigem `supervisor` já na proposta.
7. **Auditoria:** `proposed`, `denied`, `confirmed`, `confirm_failed`, `rejected` ficam registrados.

O orquestrador interrompe o loop assim que recebe uma proposta: o planner nunca "vê" o que acontece depois.

## Consequências
- Mais atrito de UX (um clique de confirmação), em troca de segurança previsível.
- Limitação conhecida: validações de negócio que dependem de estado (ex.: valor acima do saldo reembolsável) só falham na confirmação. Próximo passo: validar já na proposta.
- Limitação conhecida: a identidade vem de headers (`X-User-ID`, `X-Role`) para simplificar o demo. Em produção, vem da sessão/token do CRM.
