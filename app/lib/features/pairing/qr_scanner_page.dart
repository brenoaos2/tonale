import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';
import 'package:mobile_scanner/mobile_scanner.dart';

import '../../connection/connection.dart';
import '../../connection/pairing.dart';

/// Lê o QR do servidor e devolve o texto lido (use com `pairFromQr`).
/// Fecha com `Navigator.pop(context, payload)`.
class QrScannerPage extends StatefulWidget {
  const QrScannerPage({super.key, this.controller, this.onOpenSettings});

  /// Injetável para testes.
  final MobileScannerController? controller;
  final Future<void> Function()? onOpenSettings;

  @override
  State<QrScannerPage> createState() => _QrScannerPageState();
}

class _QrScannerPageState extends State<QrScannerPage> {
  late final MobileScannerController _controller =
      widget.controller ?? MobileScannerController(formats: const [BarcodeFormat.qrCode]);
  bool _done = false;

  @override
  void dispose() {
    if (widget.controller == null) _controller.dispose();
    super.dispose();
  }

  void _onDetect(BarcodeCapture capture) {
    if (_done) return;
    final raw = capture.barcodes.map((b) => b.rawValue).whereType<String>().firstOrNull;
    if (raw == null) return;
    _done = true;
    Navigator.of(context).pop(raw);
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Ler QR do servidor')),
      body: MobileScanner(
        controller: _controller,
        onDetect: _onDetect,
        errorBuilder: (context, error) => CameraDeniedView(
          denied: error.errorCode == MobileScannerErrorCode.permissionDenied,
          onOpenSettings: widget.onOpenSettings ?? openAppSettings,
        ),
      ),
    );
  }
}

const _settingsChannel = MethodChannel('com.painelpc.app/settings');

/// Abre os ajustes do app no Android (permissão de câmera).
Future<void> openAppSettings() =>
    _settingsChannel.invokeMethod<void>('openAppSettings');

class CameraDeniedView extends StatelessWidget {
  const CameraDeniedView({
    super.key,
    required this.denied,
    required this.onOpenSettings,
  });

  final bool denied;
  final Future<void> Function() onOpenSettings;

  @override
  Widget build(BuildContext context) {
    final text = denied
        ? 'Sem permissão para usar a câmera. Libere a câmera nos ajustes do app para ler o QR.'
        : 'Não foi possível abrir a câmera.';
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(text, textAlign: TextAlign.center),
            const SizedBox(height: 16),
            // O atalho para os ajustes só foi implementado no Android.
            if (defaultTargetPlatform == TargetPlatform.android)
              FilledButton(
                onPressed: onOpenSettings,
                child: const Text('Abrir ajustes'),
              ),
          ],
        ),
      ),
    );
  }
}

/// Abre o scanner e pareia com o QR lido. Devolve a mensagem de erro, ou nulo
/// se deu certo ou o usuário cancelou.
Future<String?> scanAndPair(BuildContext context, ServerConnection conn) async {
  final payload = await Navigator.of(context)
      .push<String>(MaterialPageRoute(builder: (_) => const QrScannerPage()));
  if (payload == null) return null;
  try {
    await conn.pairFromQr(payload);
    return null;
  } on QrFormatException catch (e) {
    return e.message;
  } on PairingFailure catch (e) {
    return e.message;
  } on Exception {
    return 'Não foi possível parear.';
  }
}
