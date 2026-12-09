# 0003 — Avaliação antes de um LLM

O orquestrador depende da interface `Planner` e começa com um mock determinístico. Os exemplos de avaliação verificam seleção e resultado sem custos de provedor nem chamadas de rede. O planner OpenAI opcional usa os mesmos casos, mas envolve custo e não determinismo. O conjunto pequeno e sintético não demonstra qualidade em produção nem segurança contra todas as formas de injeção.
