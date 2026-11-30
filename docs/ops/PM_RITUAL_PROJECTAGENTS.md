# Ritual do project-manager (PA) — fluxo de uma tarefa no fork

Referências: `docs/operacao.md` (regras duras), `docs/plano.md` (tarefas e estado), issue #22 (`[registro] Eventos do projeto`).

## Sequenciamento (proposital)

```
desenho (arquiteto) → testes de aceitação (QA, PR próprio, pendentes) → liberação (PM) →
implementação (dev externo: o próprio zero, Cursor eventual, reserva OpenCode) →
segurança (cyber-senior, por SHA, antes do revisor) → revisão (revisor-senior) →
merge-green (só o operador mescla)
```

- **Só o operador mescla** (`gh pr merge <n> --merge`; nunca squash, `--admin` nem force-push). Todo `gh` de escrita leva `--repo FabioLeitao/zero` por extenso. **Nada no upstream (`Twigpine/zero`) sem o "vai" explícito do operador** — nem issue, nem PR, nem comentário.
- **Gate local:** `zero-gate <SHA>` (wrapper fora do repo). Só abre PR pronta, com `ZERO_GATE_EXIT=0` (ou 3, só exceção conhecida) no corpo, no SHA exato. Saída 1 = volta ao autor, sem revisor.
- **Eventos de passagem** na issue #22 com os tipos da skill `registrar-evento`, comentário assinado `— project-manager (harness …, modelo …)`.
- **PM nunca commita no `main`:** tudo em branch + PR, commits assinados (SSH), sem trailer de ferramenta. Um PR por épico, nunca rascunho.
- **Toda tarefa nova tem ID `[x.y]` no título e linha no `docs/plano.md`** — sem isso auditoria e `custos.py` não ligam a issue à tarefa.

## Regras duras aprendidas (rodadas 18/nov–30/nov)

1. **`merge-green`** (wrapper do operador): `merge-green <org>/<repo>#<n> …` aceita várias PRs numa linha; exige confirmação `[y/N]` no stdin (`printf 'y\n' | merge-green …`); `UNKNOWN` assenta em ~60s — `MUDOU` = rodar de novo; para fila, laço com `sleep 12`. Nunca `gh pr merge` direto.
2. **CI do fork não roda desde 2026-10-14** (por isso a proteção do `main` não foi aplicada). O `zero-gate` é o CI de fato.
3. **O `zero-gate` roda com `umask 0022` e `TZ=UTC`** em ambiente de runner: teste que compara modo de arquivo não pode fixar `0o755` (o umask do dev varia — foi o caso do `reserve_test.go` da 2.7); compare consistência entre chamadas e o mínimo do dono (`&0o700`).
4. **`//go:build linux` num arquivo novo só vale se nenhum arquivo sem tag o referenciar** — `vulncheck-windows` e o build do Windows falham com `undefined` (pego no gate da 2.7). A reserva de spec é inofensiva nos outros SOs (desenho 2.7).
5. **Travas do harness (`permission.rejected`)** barram `reset --hard`, `checkout --`, `stash`, `branch -D`, `rebase`, `commit --amend`: nunca contornar com cópia/worktree (ordem do operador, 24/nov); reportar ao operador. Caminho que funciona: commit no branch da tarefa; para reaproveitar trabalho de outro branch, `git format-patch` + `git apply`.
6. **`go.mod`/`go.sum` sujos no clone** (deps do QA via `aceitacao/`) travam o gate ("tracked files differ from HEAD"): commitar num commit próprio antes do gate, dizendo a origem.
7. **TDD legível no histórico:** commit `test:` com a falha colada na PR, depois `feat:`. O gate pega o que o teste esqueceu (umask, build tags, `gofmt` de `aceitacao/`).

## Limites do harness (opencode)

- Subagente não herda ambiente do KP → `cyber-senior` pode devolver `inconclusivo` (matriz inválida); a correção entra pelo repo do framework, não por aqui.
- `main` sem proteção aplicada (CI parado); mesmo assim: nunca push direto ao `main`, só PR.
- Painéis do herdr: despacho do dev externo pela TUI (`herdr pane run <id> zero`); `send-text` colado no pane errado (o do próprio agente) não conta — usar o pane `author` (`w1N:p2`) para comandos do operador.

— project-manager (harness opencode, modelo freellmapi:auto)
