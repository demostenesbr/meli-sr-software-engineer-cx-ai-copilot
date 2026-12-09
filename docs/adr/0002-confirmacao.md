# 0002 — Confirmação humana em duas fases

Uma tool sensível cria uma proposta com expiração e não executa o handler. A confirmação e a rejeição são endpoints HTTP fora do catálogo MCP e exigem o mesmo usuário; a autorização é verificada novamente ao confirmar. A resolução é serializada e de uso único.

Limitações: identidade por headers é apenas uma simulação, sem autenticação ou proteção contra falsificação; estado e auditoria vivem em memória, desaparecem no reinício e não são compartilhados entre instâncias. Em produção seriam necessários identidade validada no servidor, armazenamento transacional, auditoria durável, proteção contra abuso e isolamento de acesso.
