import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:painel_pc/app_shell.dart';
import 'package:painel_pc/connection/connection.dart';

class _Status extends Notifier<ConnState> {
  @override
  ConnState build() => ConnState.online;
  void set(ConnState s) => state = s;
}

final _status = NotifierProvider<_Status, ConnState>(_Status.new);

void main() {
  testWidgets('queda curta não aparece; queda longa aparece', (t) async {
    final c = ProviderContainer(
      overrides: [connStatusProvider.overrideWith((ref) => ref.watch(_status))],
    );
    final seen = <ConnState>[];
    c.listen(shownConnStatusProvider, (_, s) => seen.add(s));
    Future<void> go(ConnState s, Duration wait) async {
      c.read(_status.notifier).set(s);
      await t.pump();
      await t.pump(wait);
    }

    await go(ConnState.reconnecting, const Duration(seconds: 1));
    await go(ConnState.online, const Duration(seconds: 10));
    expect(seen, isEmpty);

    await go(ConnState.reconnecting, reconnectGrace);
    expect(seen, [ConnState.reconnecting]);
    await go(ConnState.online, Duration.zero);
    expect(seen.last, ConnState.online);
    c.dispose();
  });
}
