import 'dart:collection';

import 'dashboard_constants.dart';

/// Janela deslizante das últimas [capacity] amostras (nulo = sem dado).
class HistoryBuffer {
  HistoryBuffer([this.capacity = kHistoryCapacity]);

  final int capacity;
  final Queue<double?> _items = Queue();

  void add(double? v) {
    _items.addLast(v);
    while (_items.length > capacity) {
      _items.removeFirst();
    }
  }

  List<double?> get values => List.unmodifiable(_items);
}
