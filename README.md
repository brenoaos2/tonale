<p align="center"><img src="docs/imagens/icone.svg" width="96" alt="Ícone do Tonale"></p>

# Tonale

**Um celular Android parado vira o painel de instrumentos e o controle remoto do seu computador.**

O Tonale tem duas partes: um **programa que roda no computador** (o servidor) e um **aplicativo no celular**. Os dois conversam pela sua rede Wi-Fi, sem internet, sem conta e sem nuvem.

## Como é

| Painel (celular em pé) | Botões (stream deck) |
|---|---|
| <img src="docs/imagens/painel-retrato.png" width="300" alt="Painel com medidores, processos e energia"> | <img src="docs/imagens/stream-deck.png" width="300" alt="Grade de botões de atalho"> |

Celular deitado:

<img src="docs/imagens/painel-paisagem.png" width="720" alt="Painel na horizontal">

*As imagens usam dados de exemplo.*

## O que dá para fazer

**Acompanhar o computador**
- Quanto o processador, a memória, a placa de vídeo, o disco e a rede estão sendo usados.
- Quais são os programas mais pesados no momento.
- Temperatura e energia (tomada ou bateria), quando o sistema informa.
- No Windows, a saúde do WSL (o Linux que roda dentro do Windows).
- Um cartão fica com borda amarela ou vermelha quando algo pede atenção.

**Comandar o computador com um toque**
- Volume, mudo, tocar e pausar, microfone.
- Abrir programas, sites e atalhos de teclado.
- Ligar recursos de acessibilidade, desligar, reiniciar, reiniciar o WSL.

**Usar também pelo navegador** do próprio computador: o mesmo painel e os mesmos botões.

## Como funciona, em palavras simples

```mermaid
flowchart LR
  subgraph PC["Seu computador"]
    S["Servidor Tonale"]
    N["Navegador<br/>(administração, painel, botões)"]
  end
  C["Celular com o app"]
  S <-- "Wi-Fi da sua casa, com criptografia" --> C
  N <-- "só dentro do computador" --> S
```

1. O servidor fica rodando no computador, discreto, perto do relógio.
2. Na primeira vez, ele mostra um **QR code**. O celular lê o código e os dois passam a se conhecer. É o **pareamento**.
3. Depois disso, o servidor mede o computador e manda os números para o celular. Ele só mede quando alguém está olhando.
4. Quando você toca num botão, o celular envia apenas o **número daquele botão**. O computador sabe o que fazer com ele.

## É seguro?

- **Só funciona na sua rede.** Nada passa por servidores de terceiros.
- **A conversa é criptografada**, e o celular só aceita o computador cujo "carimbo digital" veio no QR.
- **Botões sensíveis precisam do seu "sim" no computador** antes de funcionar.
- **O celular não manda comandos.** Ele só pede "execute o botão tal", e o botão precisa já existir no computador.
- **Comando livre vem desligado.**
- As páginas do navegador só abrem no próprio computador, com sessão temporária.

Dois detalhes para você saber: ao criar um botão de site, o computador busca o ícone desse site na internet; e o aplicativo é assinado com uma chave de teste, para uso pessoal.

## Como colocar para funcionar

### O que instalar antes

| Para | Precisa de |
|---|---|
| Servidor | [Go](https://go.dev/dl/) 1.26 ou mais novo |
| Aplicativo | [Flutter](https://docs.flutter.dev/get-started/install) (com o Android SDK e o JDK 17) |
| Celular | Android 8 ou mais novo, na mesma rede Wi-Fi |

### 1. Baixe o projeto

Clique em **Code → Download ZIP** nesta página, ou use `git clone` com o endereço dela.

### 2. Gere o aplicativo

A partir da pasta do projeto:

```sh
cd app
flutter build apk --release
```

O arquivo sai em `app/build/app/outputs/flutter-apk/app-release.apk`. Faça isso antes de ligar o servidor, para ele encontrar o arquivo.

### 3. Ligue o servidor e instale o app

Em uma nova janela do terminal, a partir da pasta do projeto:

```sh
cd servidor
go run ./cmd/painel-pc run
```

Deixe essa janela aberta. Em outra, também a partir da pasta do projeto, abra a página de administração:

```sh
cd servidor
go run ./cmd/painel-pc open
```

No Windows, se o Firewall perguntar, **permita em redes privadas**. Sem isso o celular não encontra o computador.

Na página, clique em **Baixar APK para o celular**, leia o QR com a câmera e permita a instalação. Com cabo USB, `flutter install` (dentro de `app`) também serve.

### 4. Pareie

Abra o app, leia o QR mostrado na página de administração e pronto.

### Deixar sempre ligado

Gere os programas prontos com `scripts/build-server.sh` (saem em `dist/`) e rode o executável com a palavra `install`. Ele passa a iniciar junto com o computador, sem precisar de administrador. Detalhes em [`servidor/README.md`](servidor/README.md).

## Por dentro (para curiosos)

| Peça | O que é | Para que serve aqui |
|---|---|---|
| Go | linguagem de programação | o servidor, um único arquivo executável |
| Flutter | ferramenta para criar aplicativos | o app do celular |
| WebSocket | canal de conversa que fica aberto | enviar números ao vivo e receber toques |
| TLS | o mesmo cadeado dos sites seguros | criptografar a conversa |
| JSON | formato de texto para trocar dados | o "idioma" entre app e servidor ([protocolo](docs/protocolo.md)) |

```
servidor/   programa do computador
app/        aplicativo Android
protocolo/  mensagens de exemplo, testadas pelos dois lados
docs/       protocolo, instalação e testes manuais
scripts/    geração dos programas e testes completos
```

Portas usadas: `47821` (celular) e `47822` (navegador, só no próprio computador).

## Testes

```sh
# a partir da pasta do projeto
(cd servidor && go test ./...)
(cd app && flutter test)      # precisa do openssl instalado
```

## Estado do projeto

É um projeto pessoal, em desenvolvimento. O núcleo tem testes automatizados, mas alguns recursos ainda não foram confirmados em aparelhos reais: trazer janelas para a frente, abrir apps da loja do Windows, atalhos de acessibilidade, trocar de microfone, desligar e reiniciar (inclusive o WSL), atualização do app pelo próprio app e ligar o computador pela rede.

Antes de usar os botões de desligar e reiniciar, salve seu trabalho.

## Novidades no painel e no deck

- **Internet:** widget de teste de velocidade (download, upload e ping). Mede de hora em hora ou ao tocar, contra o servidor público da Cloudflare; cada teste gasta cerca de 70 MB.
- **Atalhos salvos:** combinações de teclas, comandos e endereços criados no computador aparecem no app em **Novo botão → Salvos no PC**.
- **Páginas do deck:** no modo de edição, toque no título para renomear.
- **Administração:** menu lateral, estado dos celulares e renomear aparelho.

## iOS (adiado)

Situação: o projeto `app/ios` existe, com as permissões de câmera e rede local, mas **nunca foi compilado nem executado**.

**Compilar.** Exige macOS com Xcode; não dá para compilar no Windows nem no WSL. O workflow `.github/workflows/ios.yml` gera o `.ipa` sem assinatura num Mac do GitHub Actions (gratuito em repositório público). Ele é disparado manualmente, na aba Actions, depois de enviado ao repositório.

**Instalar no iPhone:**

| Opção | Custo | Limitação |
|---|---|---|
| Sideloadly ou AltStore no Windows, com um Apple ID | grátis | reinstalar a cada 7 dias |
| Apple Developer Program com TestFlight | US$ 99 por ano | cada versão vale 90 dias |

**Pendências:**

- primeira compilação, que pode pedir ajustes;
- ícone do app (ainda é o padrão do Flutter);
- atualização automática (só existe no Android);
- atalho para os ajustes quando a câmera é negada (só no Android);
- definir para quem é o iPhone, o que decide a forma de instalar.

## Extensão do navegador

Faz o botão de endereço (URL) focar a aba que já está aberta, em vez de abrir outra. Vale a aba cujo endereço começa com o do botão. Funciona no Chrome e no Edge (116 ou mais novo).

1. Na administração, em **Ajustes**, clique em **Gravar no computador**.
2. No navegador, abra `chrome://extensions` (ou `edge://extensions`), ligue o **Modo do desenvolvedor** e use **Carregar sem compactação** com a pasta que a página mostra.

A extensão conversa só com o servidor no próprio computador (`127.0.0.1`), com um token gravado nessa pasta. Depois de atualizar o Tonale, grave de novo e recarregue a extensão. Regra de endereço: `node servidor/internal/browserext/match_test.mjs`.

## Créditos

Fonte [Inter](https://rsms.me/inter/) (licença em `app/assets/fonts/LICENSE`).

## Licença

[MIT](LICENSE): pode usar, modificar e distribuir, mantendo o aviso de autoria.
