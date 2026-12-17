# painel-pc: servidor

Servidor Go (Windows e Linux) do painel de mesa: métricas do PC, ações do deck e página local de administração. Falando JSON sobre WebSocket com TLS fixado pelo QR de pareamento.

## Rodar

```
cd servidor && go run ./cmd/painel-pc run
painel-pc open      # abre a página de administração (QR, aparelhos, aprovações)
painel-pc status    # diz se está rodando
```

Portas padrão fixas: transporte TLS `47821` (todas as interfaces) e admin `47822` (só `127.0.0.1`). Mudam por `--port`/`--admin-port` ou `PAINELPC_PORT`/`PAINELPC_ADMIN_PORT`. O IP de LAN do QR é a interface principal; force com `--lan-ip` ou `PAINELPC_LAN_IP` (ou escolha na página). Dados em `os.UserConfigDir()/painel-pc` (`PAINELPC_DATA_DIR` troca).

Só uma instância por usuário (lock de arquivo). Um segundo `run` sai com mensagem clara e não mexe no segredo de bootstrap. Encerrar: Ctrl+C/SIGTERM, ou "Sair" na bandeja (Windows); o shutdown cancela as sessões, fecha admin, transporte e download do APK, para o mDNS e libera a NVML.

O APK servido pela página vem de `PAINELPC_APK_PATH`, senão `<pasta do binário>/painel-pc.apk`, senão `app/build/app/outputs/flutter-apk/app-release.apk` na raiz do repo.

## Compilar

`scripts/build-server.sh` gera em `dist/` (amd64, `CGO_ENABLED=0`): `painel-pc-linux-amd64`, `painel-pc-windows-amd64.exe` e o cliente de carga. O `.exe` usa `-ldflags "-H=windowsgui"` (sem console; o log vai para `%AppData%\painel-pc\painel-pc.log`), e por isso o `painel-pc.exe status/open` não imprime nada no terminal; use `go run` ou um build sem `-H=windowsgui` para depurar os comandos.

## Instalar para iniciar no login (sem administrador)

`painel-pc install` / `painel-pc uninstall`. No Windows, o duplo clique no `.exe` já inicia o servidor (igual a `run`).

- Windows: grava `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` (valor `PainelPC`). Na primeira execução o Windows mostra o prompt do Firewall: permita em rede privada, senão o celular não alcança o PC. A bandeja tem "Abrir painel" e "Sair".
- Linux: cria `~/.config/systemd/user/painel-pc.service` (`After=`/`PartOf=graphical-session.target`) e o habilita. Rode `install` DENTRO da sessão gráfica: ele mesmo executa `systemctl --user import-environment` e `dbus-update-activation-environment --systemd` com `DISPLAY`, `XAUTHORITY`, `WAYLAND_DISPLAY`, `XDG_SESSION_TYPE`, `XDG_RUNTIME_DIR` e `DBUS_SESSION_BUS_ADDRESS`, para o serviço enxergar a tela. GNOME/KDE já atualizam o ambiente do manager a cada login; sem isso (WM simples), reinicie o serviço após o `install` (`systemctl --user restart painel-pc`). Se o painel já estiver rodando, o segundo `run` sai com código 75 e a unit não reinicia em loop (`RestartPreventExitStatus=75`). Iniciar já: `systemctl --user start painel-pc`. Log: `journalctl --user -u painel-pc`. Sem bandeja no Linux.

## Medição de recursos

`scripts/measure.sh [segundos]` mede RSS e CPU ocioso e com um cliente a 1 Hz e grava `docs/medicao.md`.

## Testar

`go test -race ./... && go vet ./... && gocognit -over 15 .`; para os arquivos Windows: `GOOS=windows CGO_ENABLED=0 go vet ./... && GOOS=windows CGO_ENABLED=0 go build ./...`.
