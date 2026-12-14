# Protocolo v1

JSON em mensagens de texto de um WebSocket sobre TLS. O campo `t` identifica o tipo. Fixtures canônicas em `protocolo/fixtures/` (uma por mensagem e por código de `err`/`runres`); servidor Go e app Dart as testam.

## Versão

`Version = 3`. Toda mensagem do cliente leva `v` e ele é verificado em todas. Versão ausente ou diferente: o servidor responde `err{version}` e fecha. Fixture `hello_v1.json` cobre o caso. Campos desconhecidos em mensagens do cliente são rejeitados (`DisallowUnknownFields`).

## Cliente para servidor

| `t` | Campos | Fixture |
|---|---|---|
| `hello` | `v, device, token?` (pareamento) ou `cred?` | `hello_pair`, `hello_cred`, `hello_v1` |
| `sub` | `v, topic` (`metrics`\|`deck`), `hz?` (0,5 a 5) | `sub` |
| `unsub` | `v, topic` | `unsub` |
| `catalog` | `v, q?, offset?, limit?` | `catalog_req` |
| `create` | `v, item, params?` | `create` |
| `run` | `v, id, arg?, force?` | `run`, `run_close` |
| `icon` | `v, id` (id da ação) | `icon_req` |
| `ping` | `v` | `ping` |

## Servidor para cliente

| `t` | Campos | Fixture |
|---|---|---|
| `welcome` | `v, host, cred?, execAllowed` | `welcome_pair`, `welcome_cred` |
| `err` | `code, msg` | `err_<code>` |
| `metrics` | `ts (Unix em milissegundos), cpu{usage, perCore[], tempC\|null}, ram{usedB,totalB}, gpu?{usage,vramUsedB,vramTotalB,tempC}, disk{readBps,writeBps}, net{rxBps,txBps}` | `metrics_full`, `metrics_no_gpu` |
| `catalog` | `items[{item,label,kind,icon,available}], total, offset` | `catalog` |
| `created` / `pending` / `approved` / `rejected` | `id` | `created`, `pending`, `approved`, `rejected` |
| `states` | `full, map id→{active, value?, approval, unavailable?}` | `states_full`, `states_delta` |
| `runres` | `id, ok, code?, msg?` | `runres_ok`, `runres_<code>` |
| `pong` | (vazio) | `pong` |
| `icon` | `id, png` (base64; vazio se não há) | `icon` |

- `gpu` ausente: sem GPU NVIDIA ou leitura falhou. `tempC` de CPU é `null` quando indisponível.
- `states`: `full:true` ao assinar `deck`, depois só deltas. `front` (só em app) diz que o app aberto está em primeiro plano no PC. Após um `run` bem-sucedido o servidor reavalia os estados na hora. `approval`: `ok`, `pending` ou `rejected`.
- `catalog`: busca no servidor, sem acento e sem diferenciar maiúsculas, paginada (limite padrão 50).

### `run` em ação de app

Sem `arg`, é o toque: abre se estiver fechado, traz para a frente se estiver atrás ou minimizado e minimiza se já estiver na frente. Onde o sistema não permite (Wayland), responde `unavailable` com a mensagem. Fechar é explícito: `arg: "close"`, com `force: true` para encerrar à força. App e servidor precisam ser da mesma versão.

## Ícones

`icon` só responde a ações aprovadas do próprio aparelho, dos tipos app, volume de um app e URL; nos demais casos `png` vem vazio. Apesar do nome, `png` é a imagem em base64: PNG, ou ICO/JPEG no favicon de sites. No Windows o ícone do app vem do executável; no Linux, do `Icon=` do `.desktop`, só PNG. O favicon é baixado pelo PC (`/apple-touch-icon.png`, depois `/favicon.ico`), no máximo 256 KiB.

## Navegadores

O catálogo traz itens de tipo `browser` (`browser:chrome`, `browser:firefox`…). Não viram botão: o nome curto vai no parâmetro `browser` de uma ação de URL. Sem ele, abre o navegador padrão.

## Acessibilidade, microfone e energia

Itens de catálogo dos tipos `a11y`, `micmute`, `mic` (sem aprovação) e `power` (exige aprovação no PC). `power` usa argv fixo, sem shell.

## HTTPS do app

Na mesma porta, com `Authorization: Bearer <cred>`, estáveis entre versões do protocolo: `GET /app/info` → `{build, sha256, size, mac, broadcast}` (`build` 0 = sem APK) e `GET /app/apk`. O app atualiza quando `build` é maior que o dele e liga o PC por Wake-on-LAN com `mac` e `broadcast` guardados.

## Métricas opcionais

`top` (até 5, processos do PC somados por nome; `cpu` em % de todos os núcleos), `wsl` (`state` = `running`, `stopped` ou `hung`; só no Windows e sem acordar o WSL) e `power` (`ac`, `battery` %, `watts` negativo descarregando). O item `power:wsl` reinicia o WSL com `wsl.exe --shutdown`, com aprovação no PC.

## Códigos

- `err.code`: `version`, `auth`, `revoked`, `unavailable`, `denied`, `pending`.
- `runres.code`: `denied`, `pending`, `unavailable`, `failed`.

## Pareamento e QR

`painelpc://pair?host=H&port=P&tok=T&fp=SHA256HEX`. `fp` é o SHA-256 em hex minúsculo do certificado DER completo (64 caracteres). Token de 128 bits, uso único, expira em poucos minutos. IP manual só reencontra servidor já pareado.

## Transporte

5 s para o `hello`; limite de leitura de 64 KiB; ping/timeout para detectar aparelho que sumiu; `revoked` fecha a sessão.
