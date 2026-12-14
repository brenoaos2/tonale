# Teste manual

Passos que exigem Windows real ou o celular. Cada wave acrescenta os seus abaixo.


## W5a: executores de app, mídia, URL e comando livre (Windows real)

1. Abrir app: criar botão `app` para um item do menu Iniciar (ex.: Calculadora/Bloco de Notas clássico com `.lnk` apontando para `.exe`), tocar e conferir que abre. Apps UWP/MSIX (sem `.exe` local no atalho) não aparecem no catálogo (limitação conhecida).
2. Estado: com o app aberto o botão fica ativo; fechar o app à mão apaga o destaque em até alguns segundos.
3. Fechar app: com o app aberto, tocar fecha de forma graciosa (`WM_CLOSE`; apps com "salvar?" mostram o diálogo). Com um app que ignora `WM_CLOSE`, tocar com confirmação (`force=true`) encerra à força.
4. Mídia: com um player tocando (Spotify, navegador), testar play/pausa, próxima e anterior (teclas de mídia via `SendInput`).
5. URL: botão `url` com `https://example.com/?a=1&b=2` abre no navegador padrão com a query intacta; `file:///c:/` é recusado.
6. Comando livre: ligar o interruptor na página de admin, criar `exec` com `["notepad.exe"]`, aprovar (o texto mostra o comando exato) e tocar; desligar o interruptor e conferir que tocar é negado.

## W5b: atalho de teclado e áudio (Windows real)

1. Atalho: criar botão `hotkey` com `ctrl+shift+m` (ou `win+d`), aprovar no PC e tocar; conferir que o atalho age na janela em foco (ex.: `win+d` mostra a área de trabalho, `alt+tab` troca de janela, `ctrl+left`/setas funcionam). `ctrl+alt+delete` não é injetável por `SendInput` (o Windows ignora): comportamento esperado.
2. Atalho inválido (`ctrl+`, `f25`, `ctrl+a;b`) deve ser recusado já na criação, com erro claro.
3. Volume (Windows, WASAPI): botão `volume` com valores 0, 50 e 100 e conferir o controle de volume do Windows; valor acima de 100 vira 100. Botão `mute` alterna o mudo e o estado do botão acompanha (também ao mudar pelo teclado).
4. Volume por app: com Spotify/navegador tocando, criar `appvolume` com `app` = esse app do catálogo e variar o volume; o mixer de volume do Windows deve mostrar só aquele app mudando. Com o app fechado/sem áudio o botão fica indisponível e tocar devolve `unavailable`.

## W5b: áudio e atalho no Linux real

1. Com PipeWire (`wpctl`) e depois com só PulseAudio (`pactl`), conferir que `volume` (0, 50, 100) e `mute` mudam o dispositivo padrão e o estado acompanha. Sem `wpctl` nem `pactl` no PATH o botão fica indisponível.
2. `appvolume`: com um app tocando (navegador/player), o volume do fluxo (`pactl list sink-inputs`) muda; o app é casado por `application.process.binary` (ou `application.name`).
3. Atalho em X11: `ctrl+shift+m`, `alt+tab`, `f5` chegam à janela em foco. Em sessão Wayland pura (sem `DISPLAY`) o botão `hotkey` fica indisponível e tocar devolve `unavailable`.

## App: conexão, pareamento e QR (W9, no celular)

- Instalar o APK debug, abrir o app e tocar em parear: negar a câmera e conferir a mensagem com o botão "Abrir ajustes" (abre os ajustes do app); liberar e ler o QR da página do servidor.
- Após parear, fechar o app (ou mandá-lo ao segundo plano), voltar e conferir que reconecta sozinho e reassina as métricas.
- Descoberta mDNS no Wi-Fi: com o servidor pareado e o IP alterado, conferir que o app reencontra o servidor (MulticastLock).
- Revogar o aparelho na página local: o app deve voltar ao pareamento com a mensagem em PT-BR.

## W7: instalação, bandeja e instância única (Windows real)

1. `scripts/build-server.sh` e copie `dist/painel-pc-windows-amd64.exe` para o Windows. Rode `painel-pc.exe run` (sem console): o Windows mostra o prompt do Firewall; permita em rede privada. Aparece o ícone azul na bandeja.
2. Bandeja: "Abrir painel" abre o navegador na página já autenticada (sem token na barra de endereço); "Sair" encerra o processo (sumiu do Gerenciador de Tarefas) e a porta 47821 é liberada.
3. Instância única: com o servidor rodando, rode `painel-pc.exe run` de novo; deve encerrar sem janela de erro e sem trocar o segredo (a página aberta continua logada; `%AppData%\painel-pc\painel-pc.log` registra o motivo).
4. `painel-pc.exe install`: confira o valor `PainelPC` em `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`. Reinicie a sessão e veja que o servidor sobe sozinho. `uninstall` remove o valor.
5. Medição: com o servidor ocioso, o Gerenciador de Tarefas deve mostrar menos de 20 MB (Conjunto de trabalho) e ~0% de CPU; com o app a 1 Hz, menos de 1%. Anote os números em `docs/medicao.md`.
6. Teclado/áudio/atalhos e catálogo continuam nos passos das waves anteriores.

## W7: autostart no Linux (sessão gráfica real)

1. `painel-pc install` cria a unit; `systemctl --user status painel-pc` mostra `enabled`. Faça logout/login e confirme que `painel-pc status` responde e que `appvolume`/hotkey funcionam (variáveis `DISPLAY`/`WAYLAND_DISPLAY` chegam ao serviço). Se o hotkey falhar como indisponível, confira `systemctl --user show-environment`.

## App: dashboard (no celular)

1. Na horizontal e na vertical, os widgets mostram CPU, RAM, GPU, disco e rede; sensor sem leitura aparece como "indisponível", nunca como 0.
2. Segurar um widget entra na edição: mover, redimensionar, trocar o tipo, remover e adicionar. Girar a tela durante a edição não perde widgets nem muda a outra orientação.

## App: stream deck (no celular)

1. Toque executa com vibração; Mudo, Volume, Play e Próxima funcionam (os botões de fábrica criam a ação sozinhos).
2. App aberto fica destacado; tocar fecha; app que não fecha oferece "Forçar fechamento".
3. Criar botão de URL ou atalho: aparece "aguardando aprovação no PC"; aprovar na página do PC libera o botão; recusar mostra "recusado no PC".
4. No Wayland o botão de atalho aparece indisponível.
5. Editar: segurar e arrastar, remover, "+", girar a tela durante a edição.
6. Voltar do segundo plano: os estados dos botões voltam.

## App: ajustes e modo mesa (no celular)

1. O app abre na horizontal. Trocar para Vertical e Auto, fechar e reabrir: a escolha permanece.
2. Modo mesa: a tela não apaga, as barras do sistema somem, escurece após o tempo escolhido; o primeiro toque só acorda, sem acionar o botão por baixo. Desligar o modo devolve as barras.
3. Proteção OLED: observando a borda por alguns minutos, o conteúdo se desloca poucos pixels.
4. Taxa 0,5 e 5 por segundo: o dashboard muda o ritmo sem reconectar.
5. Tema: trocar, claro/escuro/sistema, exportar, editar o texto copiado e importar.
6. Endereço manual com o IP certo e com um IP errado.
7. Wi-Fi: desligar e religar; o app volta sozinho. Mudar o IP do PC (ou reiniciar o roteador) com o app aberto: ele reencontra o PC por mDNS em até alguns minutos.
8. Bateria e temperatura: deixar uma hora em modo mesa no carregador e anotar.

## Menu escondido e apps abertos

1. O menu não aparece; o ícone ☰ abre, escolher uma aba fecha, tocar fora e o "voltar" do Android também.
2. Arrastar da borda esquerda (horizontal) ou de baixo (vertical) abre o menu. Com navegação por gestos do Android, o sistema pode capturar essa borda; o ícone sempre funciona.
3. No deck, tocar num app fechado abre; atrás ou minimizado traz para a frente; na frente minimiza. Testar com app normal, app só na bandeja e app aberto como administrador.
   - O foco no Windows nunca foi testado em máquina real: conferir se o app vem mesmo para a frente, se apps clássicos (Bloco de Notas) ficam com a barra de menu realçada, se app como administrador mostra aviso sem travar e se algum abre uma segunda cópia em vez de vir para a frente.
4. Segurar um app aberto pede confirmação e fecha.
5. Botões de app mostram o ícone do programa, sem rótulo; app sem ícone mantém o desenho genérico e o nome.

## Acessibilidade, microfone, energia e atualização

1. Lupa, teclado virtual, narrador e legendas ligam e desligam pelo mesmo botão.
2. Microfone: o mudo acende; trocar de microfone muda o padrão nas configurações de som do Windows (precisa de dois microfones).
3. Desligar/reiniciar: o botão só funciona depois de aprovado no PC e pede confirmação no celular.
4. Ligar o PC: com o PC desligado, o botão "Ligar o PC" aparece no topo. Exige Wake-on-LAN ativo na BIOS e na placa de rede, PC no cabo e "inicialização rápida" do Windows desligada.
5. Atualização: gerar versão nova (`scripts/build-apk.sh` e `scripts/build-server.sh`), trocar no PC e abrir o app: aparece "Atualizar app". Na primeira vez o Android pede permissão para instalar.
