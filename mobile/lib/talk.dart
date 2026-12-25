import 'dart:async';
import 'dart:math';
import 'dart:typed_data';

import 'api.dart';

const _rate = 16000, _frame = 320; // 20 ms

/// Ses akışından konuşmanın başını ve sonunu bulur; web'deki `endpointer.ts` ile aynı kurallar.
class Endpointer {
  Endpointer({required this.onStart, required this.onEnd});
  final void Function() onStart;
  final void Function(Uint8List wav) onEnd;

  /// Asistan konuşurken açılır: hoparlörden sızan ses söz sanılmasın diye daha yüksek ve uzun ses ister.
  bool guarded = false;

  static const _preRoll = 15, _window = 150, _pause = 65, _longest = 60 * 50, _minLevel = 0.008;
  final _levels = <double>[], _recent = <Uint8List>[];
  List<Uint8List>? _speech;
  double _smooth = 0;
  int _loud = 0, _quiet = 0;

  /// 16 kHz tek kanal 16 bit ses.
  void add(Uint8List pcm) {
    for (var at = 0; at + _frame * 2 <= pcm.length; at += _frame * 2) {
      _push(Uint8List.sublistView(pcm, at, at + _frame * 2));
    }
  }

  void _push(Uint8List frame) {
    final data = ByteData.sublistView(frame);
    var sum = 0.0;
    for (var i = 0; i < _frame; i++) {
      final s = data.getInt16(i * 2, Endian.little) / 32768;
      sum += s * s;
    }
    final level = sqrt(sum / _frame);
    _smooth = _levels.isEmpty ? level : _smooth + (level - _smooth) * 0.5;
    _levels.add(_smooth);
    if (_levels.length > _window) _levels.removeAt(0);
    // İlk 200 ms ortam dinlenir.
    final loud = _levels.length > 10 && _smooth > max(_minLevel, _levels.reduce(min) * 3) * (guarded && _speech == null ? 2.5 : 1);

    final speech = _speech;
    if (speech == null) {
      _recent.add(frame);
      _loud = loud ? _loud + 1 : 0;
      final needed = guarded ? 18 : 10;
      if (_recent.length > _preRoll + needed) _recent.removeAt(0);
      if (_loud < needed) return;
      _speech = [..._recent];
      _recent.clear();
      _quiet = 0;
      return onStart();
    }
    speech.add(frame);
    _quiet = loud ? 0 : _quiet + 1;
    if (_quiet < _pause && speech.length < _longest) return;
    _speech = null;
    _loud = 0;
    onEnd(_wav(speech));
  }
}

Uint8List _wav(List<Uint8List> frames) {
  final size = frames.length * _frame * 2, head = ByteData(44);
  void text(int at, String s) => head.buffer.asUint8List().setAll(at, s.codeUnits);
  text(0, 'RIFF');
  head.setUint32(4, 36 + size, Endian.little);
  text(8, 'WAVEfmt ');
  head
    ..setUint32(16, 16, Endian.little)
    ..setUint16(20, 1, Endian.little)
    ..setUint16(22, 1, Endian.little)
    ..setUint32(24, _rate, Endian.little)
    ..setUint32(28, _rate * 2, Endian.little)
    ..setUint16(32, 2, Endian.little)
    ..setUint16(34, 16, Endian.little);
  text(36, 'data');
  head.setUint32(40, size, Endian.little);
  final out = BytesBuilder(copy: false)..add(head.buffer.asUint8List());
  frames.forEach(out.add);
  return out.takeBytes();
}

enum TalkState { listening, hearing, transcribing, thinking, speaking }

/// Sorulan sorunun okunan cevabı.
class Reading {
  Reading({required this.done, required this.pause, required this.resume, required this.stop});
  final Future<void> done;
  final void Function() pause, resume;

  /// Okumayı ve süren üretimi keser.
  final Future<void> Function() stop;
}

/// Sesli sohbetin döngüsü; web'deki `talk.ts` ile aynı kurallar.
/// Söze girilince okuma önce durur; gerçekten bir şey söylendiyse cevap kesilir, yalnızca gürültüyse okuma sürer.
class Talk {
  Talk({required this.transcribe, required this.ask, required this.onState, required this.onError});
  final Future<String> Function(Uint8List wav) transcribe;
  final Future<Reading> Function(String text, void Function() onSpeaking) ask;
  final void Function(TalkState) onState;
  final void Function(String code) onError;

  Reading? _reading;
  String _draft = '';
  bool _hearing = false, _asking = false, _spoken = false, _closed = false;
  int _transcribing = 0;

  Future<void> stop() async {
    _closed = true;
    await _reading?.stop();
  }

  void _show() {
    if (_closed) return;
    onState(switch (null) {
      _ when _hearing => TalkState.hearing,
      _ when _transcribing > 0 => TalkState.transcribing,
      _ when _asking => TalkState.thinking,
      _ when _reading != null => _spoken ? TalkState.speaking : TalkState.thinking,
      _ => TalkState.listening,
    });
  }

  void heard() {
    _hearing = true;
    _reading?.pause();
    _show();
  }

  Future<void> said(Uint8List wav) async {
    _hearing = false;
    _transcribing++;
    _show();
    try {
      final text = (await transcribe(wav)).trim();
      if (text.isNotEmpty) _draft = _draft.isEmpty ? text : '$_draft $text';
    } on ApiException catch (e) {
      if (!_closed) onError(e.code);
    }
    _transcribing--;
    await _advance();
  }

  /// Konuşma bittiyse birikeni sorar. Düşünürken verilen arayla bölünen söz böylece tek soru olur.
  Future<void> _advance() async {
    if (_closed || _asking) return;
    if (_hearing || _transcribing > 0) return _show();
    final text = _draft;
    if (text.isEmpty) {
      _reading?.resume();
      return _show();
    }
    _draft = '';
    _asking = true;
    _spoken = false;
    _show();
    final old = _reading;
    _reading = null;
    try {
      await old?.stop();
      final reading = await ask(text, () {
        _spoken = true;
        _show();
      });
      if (_closed) return await reading.stop();
      _reading = reading;
      if (_hearing || _transcribing > 0) reading.pause();
      unawaited(_finish(reading));
    } on ApiException catch (e) {
      if (!_closed) onError(e.code);
    } finally {
      _asking = false;
      _show();
    }
    if (_draft.isNotEmpty) await _advance();
  }

  Future<void> _finish(Reading reading) async {
    try {
      await reading.done;
    } on ApiException catch (e) {
      if (!_closed) onError(e.code);
    }
    if (_reading != reading) return;
    _reading = null;
    _show();
  }
}
