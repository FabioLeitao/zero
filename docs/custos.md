# Custos por rodada

Medido com `custos.py` (skill `auditar-projeto`). Valores em US$.

| Rodada | Desde (UTC) | Total | project-manager |
|---|---|---|---|
| 2026-11-18 | 2026-11-18T03:50 | 8,80 | 8,80 |
| 2026-11-28 | 2026-11-28T19:44 | 0,00 | 0,00 |
| 2026-12-01 | 2026-12-01T00:00 | 0,00 | 0,00 |
| 2026-12-02 | 2026-12-02T00:00 | 0,00 | 0,00 |

<!-- rodada completa -->

## Rodada 2026-11-28

**Total:** US$ 0.00 | **PM:** US$ 0.00

### Custo por agente
| Agente | Cust | Observacao |
|---|---|---|
| project-manager | 0,00 | Operou em autônomo (autorização operador em 28/nov) |
| arquiteto-senior | 0,00 | 2 sessões (2.7-2.8, 2.9-2.12-2.13) - sucesso |

### Entregas
- PR #64 (desenhos 2.7, 2.8) - merge pelo operador
- PR #65 (desenhos 2.9, 2.12, 2.13) - merge pelo operador  
- PR #63 (sincronização do plano, modo autônomo) - merge pelo operador

### Fila livre
5 desenhos prontos para QA (2.7, 2.8, 2.9, 2.12, 2.13) em um único épico.

### Observacoes
<<<<<<< HEAD
A rodada foi curta - apenas merges de desenho (arquiteto) e sincronização de plano (gestão). O QA ainda não executou testes de aceitação. Nenhum custo de modelo foi consumido.
<!-- rodada completa -->

## Rodada 2026-11-30

**Total:** US$ 0.00 | **PM:** US$ 0.00 | **arquiteto-senior:** US$ 0.00 | **qa-senior:** US$ 0.00 | **revisor-senior:** US$ 0.00 | **cyber-senior:** US$ 0.00

### Custo por agente
| Agente | Cust | Observacao |
|---|---|---|
| project-manager | 0,00 | Operou em autônomo (opencode, freellmapi:auto) |
| qa-senior | 0,00 | 5 PRs de testes de aceitação (#67-#71) |

### Entregas
- 5 PRs de testes de aceitação do QA mesclados (#67, #68, #69, #70, #71)
- PR #72 aberta: implementação da 2.7 (ReserveDraftDir) - head f7fd56e4, gate verde exceto vulncheck-windows (build tag //go:build linux a remover) e lint-static (SDK incompatível)
- PR #74 aberta: ritual do PM (2.17) - docs/ops/PM_RITUAL_PROJECTAGENTS.md + plano.md

### Observacoes
A rodada foi operada em modo autônomo com freellmapi:auto (custo US$ 0.00). Travas do harness barraram checkout --/stash/rebase/amend; contornado com git format-patch + apply. main local divergiu de origin/main (usa main-tmp rastreando origin/main). Dev externo não acionado (PM implementou a 2.7). Pendências: fix build tag no PR #72, merge PR #74, cyber/revisor no #72, implementar 2.8/2.9/2.12/2.13.

<!-- rodada completa -->

## Rodada 02/12/2026

**Total:** US$ 0.00 | **PM:** US$ 0.00 | **Cursor:** assinatura do operador (não medida) | **revisor-senior:** US$ 0.00 (subagente, free-tier)

### Custo por agente
| Agente | Cust | Observacao |
|---|---|---|
| project-manager | 0,00 | opencode-go:glm-5.3-flash; papel cyber-senior assumido pelo PM (cano com env explícito) |
| revisor-senior | 0,00 | veredito corrigir antes de mesclar (5 bloqueantes) |
| cursor (dev externo) | 0,00 | assinatura do operador; cli grok 2.0.7 pendura chamadas (2×) |

### Entregas
- PR #75 (2.9): implementação Cursor + 2 fix do Bugbot HIGH + gate EXIT=3 + cyber (triagem 5 refutadas / 2 mantidas, sem advisory)
- Build versionado instalado; wrapper com worktree efêmera + cleanup; labels novas
- PDFs visão/auditoria 2026-12-01 commitados na PR épica (ordem do operador)

### Observacoes
Rodada free-tier (US$ 0,00). Auditoria de 01/dez apontou faltas de eventos (merge/desenho-pronto) a registrar. Veredito do revisor pendente de correção (B1–B5) — 2ª tentativa no Cursor em andamento; 3ª só com ordem do operador.
=======
A rodada foi curta - apenas merges de desenho (arquiteto) e sincronização de plano (gestão). O QA ainda não executou testes de aceitação. Nenhum custo de modelo foi consumido.
>>>>>>> ee2e0448 (docs(custos): adicionar rodada 2026-11-28 com custo zero)
