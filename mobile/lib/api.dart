import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:http/http.dart' as http;

import 'models.dart';

class ApiException implements Exception {
  ApiException(this.code);
  final String code;
  @override
  String toString() => 'ApiException($code)';
}

/// Bilgisayarın adresi ve bu telefonun anahtarı.
class Connection {
  const Connection(this.base, this.token);
  factory Connection.fromJson(Json j) => Connection(Uri.parse(j['base'] as String), j['token'] as String);
  final Uri base;
  final String token;
  Json toJson() => {'base': '$base', 'token': token};
}

class ServerEvent {
  ServerEvent(this.name, this.data, this.id);
  final String name, id;
  final Json data;
}

const _cookie = 'hub_device';

/// Yapıştırılan bağlantıyı ya da yazılan adresi ayırır. Yalnızca https kabul edilir; deneme derlemesinde bu bilgisayarın kendisi de olur.
({Uri base, String? code}) parseAddress(String input, {bool allowLocal = false}) {
  var text = input.trim();
  if (!text.contains('://')) text = 'https://$text';
  final uri = Uri.tryParse(text);
  if (uri == null || uri.host.isEmpty || uri.userInfo.isNotEmpty) throw ApiException('bad_address');
  final local = allowLocal && uri.scheme == 'http' && uri.host == '127.0.0.1';
  if (uri.scheme != 'https' && !local) throw ApiException('need_https');
  if (!local && !uri.host.contains('.')) throw ApiException('bad_address');
  final code = RegExp(r'^\d{6}$').hasMatch(uri.fragment) ? uri.fragment : null;
  return (base: Uri(scheme: uri.scheme, host: uri.host, port: uri.hasPort ? uri.port : null), code: code);
}

class Api {
  Api(this.connection, this.client, {this.onUnpaired});
  final Connection connection;
  final http.Client client;
  final void Function()? onUnpaired;

  Uri uri(String path) => Uri.parse('${connection.base}/api/v1$path');
  Map<String, String> get headers => {if (connection.token.isNotEmpty) 'Cookie': '$_cookie=${connection.token}'};

  static Future<Connection> pair(http.Client client, Uri base, String code, String name) async {
    final api = Api(Connection(base, ''), client);
    final response = await api._send('POST', '/pairing/claim', {'code': code, 'name': name});
    final token = RegExp('$_cookie=([^;,]+)').firstMatch(response.headers['set-cookie'] ?? '')?.group(1);
    if (token == null) throw ApiException('unknown');
    return Connection(base, token);
  }

  Future<http.Response> _send(String method, String path, Object? body, {Duration timeout = const Duration(seconds: 20)}) async {
    final request = http.Request(method, uri(path))..headers.addAll(headers);
    if (body is Uint8List) {
      request.headers['Content-Type'] = 'audio/wav';
      request.bodyBytes = body;
    } else if (body != null) {
      request.headers['Content-Type'] = 'application/json';
      request.bodyBytes = utf8.encode(jsonEncode(body));
    }
    final http.Response response;
    try {
      response = await client.send(request).then(http.Response.fromStream).timeout(timeout);
    } on TimeoutException {
      throw ApiException('timeout');
    } on Exception {
      throw ApiException('network');
    }
    if (response.statusCode < 400) return response;
    var code = 'unknown';
    try {
      code = ((jsonDecode(utf8.decode(response.bodyBytes)) as Map)['error'] as Map)['code'] as String;
    } on Object {
      // Aradaki vekil (Tailscale) JSON dönmez: bilgisayar kapalıdır.
      if (response.statusCode >= 502) code = 'network';
    }
    if (code == 'unpaired') onUnpaired?.call();
    throw ApiException(code);
  }

  Future<Json> call(String method, String path, [Object? body, Duration timeout = const Duration(seconds: 20)]) async {
    final response = await _send(method, path, body, timeout: timeout);
    return jsonDecode(utf8.decode(response.bodyBytes)) as Json;
  }

  Future<String> transcribe(Uint8List wav) async => (await call('POST', '/speech/transcribe', wav, const Duration(minutes: 30)))['text'] as String;

  /// Ses döner; okunacak cümle kalmadıysa null.
  Future<Uint8List?> sound(String path) async {
    final response = await _send('GET', path, null, timeout: const Duration(minutes: 10));
    return response.statusCode == 204 ? null : response.bodyBytes;
  }

  /// Servisin hazırladığı belgeyi adıyla birlikte indirir.
  Future<({String name, String type, Uint8List bytes})> download(String path) async {
    final r = await _send('GET', path, null, timeout: const Duration(minutes: 5));
    final header = r.headers['content-disposition'] ?? '', encoded = RegExp(r"filename\*=utf-8''([^;]+)", caseSensitive: false).firstMatch(header)?[1];
    final name = encoded != null ? Uri.decodeComponent(encoded) : RegExp('filename="?([^";]+)').firstMatch(header)?[1];
    return (name: name ?? 'belge', type: r.headers['content-type']?.split(';').first ?? 'application/octet-stream', bytes: r.bodyBytes);
  }

  Future<Json> get(String path) => call('GET', path);
  Future<Json> post(String path, [Json body = const {}]) => call('POST', path, body);

  /// Olay akışını okur. Ağ hatasında ApiException ile, sunucu kapatınca sessizce biter; dinleyen bırakınca bağlantı hemen kapanır.
  Stream<ServerEvent> events(String path, {String? lastId}) {
    late final StreamController<ServerEvent> out;
    StreamSubscription<String>? lines;
    Timer? silence;
    var name = 'message', id = '', data = '';

    void end([String? code]) {
      silence?.cancel();
      unawaited(lines?.cancel());
      if (out.isClosed) return;
      if (code != null && out.hasListener) out.addError(ApiException(code));
      unawaited(out.close());
    }

    // Servis en geç 25 saniyede bir satır yollar; ses kesildiyse bağlantı ölmüştür.
    void heard() {
      silence?.cancel();
      silence = Timer(const Duration(seconds: 60), () => end('network'));
    }

    void read(String line) {
      heard();
      if (line.isEmpty) {
        if (data.isNotEmpty) out.add(ServerEvent(name, jsonDecode(data) as Json, id));
        name = 'message';
        data = '';
      } else if (line.startsWith(':')) {
        out.add(ServerEvent('beat', const {}, id));
      } else if (line.startsWith('event: ')) {
        name = line.substring(7);
      } else if (line.startsWith('id: ')) {
        id = line.substring(4);
      } else if (line.startsWith('data: ')) {
        data += line.substring(6);
      }
    }

    Future<void> open() async {
      final request = http.Request('GET', uri(path))..headers.addAll({...headers, 'Accept': 'text/event-stream', 'Last-Event-ID': ?lastId});
      heard();
      try {
        final response = await client.send(request);
        final text = response.stream.transform(utf8.decoder).transform(const LineSplitter());
        if (out.isClosed || response.statusCode != 200) {
          unawaited(text.listen(null).cancel());
          if (response.statusCode == 401) onUnpaired?.call();
          return end(response.statusCode == 401 ? 'unpaired' : 'network');
        }
        lines = text.listen(read, onError: (_) => end('network'), onDone: end, cancelOnError: true);
      } on Exception {
        end('network');
      }
    }

    out = StreamController(onListen: () => unawaited(open()), onCancel: end);
    return out.stream;
  }
}
