# ADR 0001 — Um único registry de tools, exposto via MCP e usado pelo copiloto

**Status:** aceita

## Contexto
O copiloto precisa agir no CRM (consultar pedidos, mexer em tickets, propor reembolsos). Outros agentes e plataformas também vão querer essas capacidades. Se cada cliente reimplementar a integração, permissões e validações se espalham e divergem.

## Decisão
Todas as capacidades vivem em `internal/tools.Registry`. Ele é a única porta de entrada para o CRM e é consumido por dois adaptadores:
- `internal/mcp`: servidor MCP (stdio, JSON-RPC 2.0) para qualquer cliente MCP;
- `internal/copilot`: orquestrador in-process, usado pela API HTTP.

Cada tool declara nome, JSON Schema de entrada, `Authorize`, e se é `Sensitive`. Argumentos são decodificados com `DisallowUnknownFields`.

## Consequências
- Permissões, validação e auditoria são escritas uma vez e valem para todos os clientes.
- O contrato (schema da tool) é o que o modelo enxerga: mudar o contrato é uma mudança versionável e revisável.
- Custo: o registry vira ponto central; precisa de testes fortes (ver `registry_test.go`).
- O servidor MCP foi escrito à mão sobre a stdlib (apenas `initialize`, `ping`, `tools/list`, `tools/call`) para manter o repo sem dependências. Em produção eu avaliaria o SDK oficial.
