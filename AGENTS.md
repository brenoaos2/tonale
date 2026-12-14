# AGENTS.md — Tonale

Regras para agentes de IA (e pessoas) que forem mexer no projeto.

## Antes de começar

Leia o `README.md` (visão geral e como rodar) e o `docs/protocolo.md` (contrato entre app e servidor).

## Mapa

- `servidor/`: Go (Windows e Linux), sem cgo. `internal/metrics` coleta, `internal/actions` executa os botões, `internal/admin` serve as páginas do navegador, `internal/transport` fala com o celular.
- `app/`: Flutter (Android 8+).
- `protocolo/fixtures/`: mensagens de exemplo, testadas pelas duas pontas.
- `scripts/`: builds, medição e teste ponta a ponta.

## Regras

- Só rede local. TLS autoassinado; o app confia apenas na impressão digital que veio no QR.
- O app envia só o ID da ação, nunca caminho nem comando.
- Nunca execute ações por shell (`sh -c`, `cmd /c`). Argumentos fixos.
- Nenhum segredo, chave ou certificado no repositório.
- Textos da interface em português do Brasil.
- Complexidade cognitiva máxima de 15 por função.
- Mudou o protocolo: atualize `docs/protocolo.md`, as fixtures, os testes das duas pontas e a versão.
- Internamente o projeto ainda se chama `painel-pc` (binários, pasta de configuração, identificador Android). Não renomeie: quebraria o pareamento e a atualização de quem já instalou.

## Verificar antes de entregar

```sh
cd servidor && go test -race ./... && go vet ./...
GOOS=windows go vet ./... && GOOS=windows go build ./...
cd ../app && flutter analyze && flutter test
```

Com pouca memória, use `go test -p 2` e `flutter test -j 2`.
