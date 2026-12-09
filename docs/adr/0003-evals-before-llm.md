# ADR 0003 — Harness de avaliação antes do LLM (planner plugável)

**Status:** aceita

## Contexto
Em produto com IA generativa, "funciona na minha máquina" não basta: mudar prompt, modelo ou tool muda o comportamento. Precisamos medir isso de forma repetível e barata, no CI.

## Decisão
- O orquestrador depende de uma interface `Planner` (`Next(ctx, message, observations) → Decision`). O ponto onde um LLM com tool calling entra é essa interface.
- Hoje a implementação é o `MockPlanner`, determinístico e baseado em regras. Ele **não é** um modelo de linguagem: serve para provar o pipeline (permissões, confirmação, protocolo, evals, CI) sem chave de API e sem flakiness.
- `cmd/eval` roda `evals/cases.json` (12 casos) e reporta taxa de acerto e acurácia de seleção de tool. Retorna exit code ≠ 0 abaixo do mínimo, então o CI barra regressões.
- O dataset inclui casos adversariais (prompt injection pedindo reembolso "sem confirmação") e casos de ambiguidade (faltam valor ou pedido: o copiloto pergunta em vez de agir).

## Consequências
- Ao plugar um LLM real, o mesmo dataset vira régua de comparação entre modelos e prompts (acerto de tool, argumentos corretos, taxa de alucinação).
- Os casos atuais validam o **pipeline**, não a qualidade de um modelo. Com um LLM real o dataset precisa crescer e incluir métricas por categoria e avaliação das respostas finais (por exemplo, LLM-as-judge com amostragem humana).
