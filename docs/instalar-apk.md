# Instalar o app no celular

Gere o APK: `scripts/build-apk.sh`. O arquivo fica em `dist/painel-pc.apk` e é assinado com a chave de debug (uso pessoal, sem loja).

## Pela rede local (sem cabo)

1. No PC, abra a página do servidor (`painel-pc open`) e toque em "Baixar APK para o celular".
2. Leia o QR com a câmera do celular, na mesma rede Wi-Fi. O link fecha após o primeiro download ou em 10 minutos.
3. Abra o arquivo baixado e permita "instalar apps desconhecidos" para o navegador.

No WSL2 em modo NAT a porta do download precisa de encaminhamento (ver `README.md`).

## Por cabo (adb)

Ative a depuração USB no celular e rode `scripts/build-apk.sh`: com um celular no `adb devices`, ele instala com `adb install -r`. Emuladores são ignorados; para escolher o destino, use `ANDROID_SERIAL=SERIAL scripts/build-apk.sh`.

Uma atualização só instala por cima se vier assinada com a mesma chave. Trocando de computador de build, desinstale o app antes e pareie de novo.
