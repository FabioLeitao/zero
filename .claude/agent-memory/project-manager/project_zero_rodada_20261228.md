---
name: project-zero-rodada-20261228
description: Rodada em andamento desde 28/dez (2.12 no OpenCode), fila e pedidos do operador (sync do fork, issues approved do upstream)
metadata:
  type: project
---

Pedidos do operador (28/dez, chat): tratar no fork as issues `issue-approved` do upstream que faltam (#1148 e #1237 como exemplos), abrir PR no fork quando provado com build local; e **arrumar o sync do fork logo** (116 atrás, 198 à frente).

Próximos passos:
- 2.12 (#55): pronta no branch `impl/2.12-build-branch`; build real `--no-install` saída 0 em `c6a4e649` (com `ZERO_DATABOAR_GOTOOLCHAIN=go1.27.5`; host go1.27.2 reprova no govulncheck). Binários em `out/databoar-build/`. Depois: zero-gate, PR no fork, cyber, revisor. OpenCode em `w2C:p2` (Auto lento e travou 1x; passar código pronto).
- A 2.9 (#75) deixou o `main` sem fechar o build (6 arquivos sem rótulo): corrigido no branch da 2.12.
- 2.18 (#78) sync: arquiteto desenha com as resoluções dos 5 conflitos.
- 2.8 (#51): `ghnet` cobre Twigpine#1237 na forma do review de 28/nov da #1244.
- 2.19 (#79) MCP (#1217): depois do sync.
- #1148: já no fork; #1234 aprovada por gnanam1990 (24/dez), `BLOCKED`, nada a fazer sem "vai".
- `fila.py` pede testes para 2.8/2.12/2.13 que já existem em `aceitacao/` (#68, #70, #71): provável falta do evento `testes-prontos`.

Substitui a nota antiga de [[project-zero-pm-estado]]: worktree efêmera no `zero-databoar-build` NÃO vale (ordem de 24/nov); não rodar o script até a 2.12 sair.
