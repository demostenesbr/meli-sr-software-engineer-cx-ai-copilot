# 0001 — Registry único

O registry define schemas, autorização e handlers tanto para o orquestrador in-process quanto para MCP. Isso evita implementar regras diferentes para cada transporte. O servidor MCP usa uma identidade local configurada no processo; ele não autentica clientes por si só.
