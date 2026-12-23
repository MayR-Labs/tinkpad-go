// Runs a Tinkpad pad: dart run.dart <mark>
import 'dart:async';
import 'dart:io';

import 'pad.dart' as pad;
import 'tinkpad.dart' as tinkpad;

void main(List<String> args) {
  tinkpad.mark = args[0];
  tinkpad.send({'t': 'start'});
  runZonedGuarded(() async {
    final dynamic start = pad.main;
    final dynamic result = start is Function() ? start() : start(<String>[]);
    if (result is Future) await result;
  }, (e, stack) {
    tinkpad.error(e, stack);
    stdout.flush().whenComplete(() => exit(1));
  });
}
