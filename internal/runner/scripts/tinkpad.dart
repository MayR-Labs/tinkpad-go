// What a Tinkpad pad reports with: values and errors
import 'dart:async';
import 'dart:convert';

String mark = '';

void send(Map<String, Object?> report) => Zone.root.print('\x1eTP$mark${jsonEncode(report)}');

// ---------- values ----------

const _deep = 6, _wide = 100, _long = 20000;
int _left = 0;

/// Shows the value of a pad's last line, once it has arrived
Future<void> show<T>(T given) async {
  final kind = T.toString();
  if (kind == 'void' || kind == 'Never') return;
  Object? v = given;
  final late = v is Future;
  if (v is Future) v = await v;
  if (kind == 'Future<void>') return;
  _left = 5000;
  send({'t': 'value', 'value': _node(v, 0, const []), if (late) 'label': 'awaited'});
}

Map<String, Object?> _text(String s, String k, [String? c]) => {
      'k': k,
      'v': s.length > _long ? s.substring(0, _long) : s,
      if (s.length > _long) 'm': true,
      if (c != null) 'c': c,
    };

Map<String, Object?> _items(Map<String, Object?> node, Iterable<MapEntry<Object, Object?>> items, int? size, int deep, List<Object> above) {
  final got = <Object>[];
  node['i'] = got;
  if (size != null) node['n'] = size;
  if (deep >= _deep) {
    if (size != 0) node['m'] = true;
    return node;
  }
  for (final e in items) {
    if (got.length >= _wide || _left <= 0) {
      node['m'] = true;
      break;
    }
    got.add([e.key, _node(e.value, deep + 1, above)]);
  }
  node['n'] ??= got.length;
  return node;
}

Map<String, Object?> _node(Object? v, int deep, List<Object> above) {
  _left--;
  if (v == null) return {'k': 'nil', 'v': 'null'};
  if (v is bool) return {'k': 'bool', 'v': '$v'};
  if (v is num || v is BigInt) return _text('$v', 'num');
  if (v is String) return _text(v, 'str');
  final type = '${v.runtimeType}';
  if (above.any((x) => identical(x, v))) return {'k': 'cut', 'v': 'the same $type again'};
  above = [...above, v];
  try {
    if (v is Map) return _items({'k': 'map', 'c': type}, v.entries.map((e) => MapEntry('${e.key}', e.value)), v.length, deep, above);
    if (v is Iterable) {
      final known = v is List || v is Set ? v.length : null;
      var i = 0;
      return _items({'k': 'list', 'c': type}, v.map((x) => MapEntry(i++, x)), known, deep, above);
    }
    if (v is Enum) return {'k': 'obj', 'c': type, 'v': v.name};
    if (v is Function) return {'k': 'func', 'v': '$v'};
    final s = v.toString();
    if (s.startsWith('Instance of ')) {
      Object? json;
      try {
        json = (v as dynamic).toJson();
      } on NoSuchMethodError {
        json = null;
      }
      if (json is Map) return _items({'k': 'obj', 'c': type}, json.entries.map((e) => MapEntry('${e.key}', e.value)), json.length, deep, above);
    }
    return _text(s, 'obj', type);
  } catch (e) {
    return {'k': 'obj', 'c': type, 'v': "can't be shown: $e"};
  }
}

// ---------- errors ----------

final _frame = RegExp(r'^#\d+\s+(.+?) \((.+?)(?::(\d+))?(?::(\d+))?\)$');

void error(Object e, StackTrace stack) {
  final trace = <Object>[];
  for (final line in stack.toString().split('\n')) {
    final m = _frame.firstMatch(line);
    if (m == null) continue;
    final at = m[2]!;
    if (at.startsWith('dart:') || at.endsWith('/run.dart') || at.endsWith('/tinkpad.dart')) continue;
    final pad = at.endsWith('/pad.dart');
    trace.add({
      'file': pad ? 'pad.dart' : at,
      'line': int.tryParse(m[3] ?? '') ?? 0,
      if (m[4] != null) 'col': int.parse(m[4]!),
      'fn': m[1] == 'main' ? '' : m[1],
      'pad': pad,
    });
    if (trace.length >= 60) break;
  }
  final type = '${e.runtimeType}'.replaceFirst(RegExp('^_'), '');
  var message = '$e';
  for (final start in ['$type: ', 'Exception: ']) {
    if (message.startsWith(start)) message = message.substring(start.length);
  }
  send({'t': 'error', 'type': type, 'message': message, 'trace': trace});
}
