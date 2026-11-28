import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:chesspasant/api/api_client.dart';
import 'package:chesspasant/audio/sounds.dart';
import 'package:chesspasant/chess/engine.dart';
import 'package:chesspasant/chess/game_archive.dart';
import 'package:chesspasant/chess/models.dart';
import 'package:chesspasant/theme/app_theme.dart';
import 'package:chesspasant/websocket/game_socket.dart';
import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:web_socket_channel/web_socket_channel.dart';

class MockHttpAdapter implements HttpClientAdapter {
  final dynamic Function(RequestOptions options) responder;
  final int Function(RequestOptions options)? statusProvider;
  MockHttpAdapter(this.responder, {this.statusProvider});

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    final data = responder(options);
    final status = statusProvider?.call(options) ?? 200;
    final bytes = utf8.encode(jsonEncode(data));
    return ResponseBody.fromBytes(
      bytes,
      status,
      headers: {
        Headers.contentTypeHeader: [Headers.jsonContentType],
      },
    );
  }

  @override
  void close({bool force = false}) {}
}

class FakeWebSocketSink implements WebSocketSink {
  final List<String> sent = [];
  bool closed = false;
  final Completer<void> _done = Completer<void>();

  @override
  void add(dynamic data) {
    sent.add(data.toString());
  }

  @override
  void addError(Object error, [StackTrace? stackTrace]) {}

  @override
  Future addStream(Stream stream) async {
    await for (final item in stream) {
      add(item);
    }
  }

  @override
  Future close([int? closeCode, String? closeReason]) async {
    closed = true;
    if (!_done.isCompleted) _done.complete();
  }

  @override
  Future get done => _done.future;
}

class FakeWebSocketChannel implements WebSocketChannel {
  final StreamController<dynamic> incoming = StreamController<dynamic>.broadcast();
  final FakeWebSocketSink _sink = FakeWebSocketSink();

  @override
  Stream<dynamic> get stream => incoming.stream;

  @override
  WebSocketSink get sink => _sink;

  @override
  int? get closeCode => _sink.closed ? 1000 : null;

  @override
  String? get closeReason => null;

  @override
  String? get protocol => null;

  @override
  Future<void> get ready => Future.value();

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() async {
    SharedPreferences.setMockInitialValues({});
    await GameArchive.clear();
  });

  group('Models & Theme', () {
    test('ChessPiece, LegalTarget, LastMoveInfo & AppTheme', () {
      const p = ChessPiece(type: PieceType.queen, color: PieceColor.white);
      expect(p.assetPath, 'assets/pieces/w_q.svg');
      expect(p.symbol, 'Q');

      const bp = ChessPiece(type: PieceType.knight, color: PieceColor.black);
      expect(bp.assetPath, 'assets/pieces/b_n.svg');
      expect(bp.symbol, 'n');

      const lm = LastMoveInfo(from: 'e7', to: 'e8', san: 'e8=Q', isCapture: false, isPromotion: true);
      expect(lm.isPromotion, true);

      const lt = LegalTarget(
        from: 'e2',
        to: 'e4',
        isCapture: false,
        isEnPassant: false,
        isCastle: false,
        isPromotion: false,
        san: 'e4',
      );
      expect(lt.to, 'e4');

      final theme = buildAppTheme();
      expect(theme.brightness, Brightness.dark);
      expect(theme.scaffoldBackgroundColor, AppColors.background);
    });
  });

  group('GameArchive Persistence', () {
    test('saves, deduplicates, caps at 20, and reloads from SharedPreferences', () async {
      const r1 = SavedGameRecord(
        title: 'Online Duel',
        mode: 'Online Match',
        date: '2026-11-27',
        whitePlayer: 'alice',
        blackPlayer: 'bob',
        result: '1-0',
        finalFen: initialFen,
        moves: [
          {'from': 'e2', 'to': 'e4', 'san': 'e4', 'fen': initialFen},
        ],
        gameId: 'g-1',
      );
      await GameArchive.saveGame(r1);
      await GameArchive.saveGame(r1);
      expect(GameArchive.recentGames.length, 1);

      for (int i = 0; i < 25; i++) {
        await GameArchive.saveGame(SavedGameRecord(
          title: 'Game $i',
          mode: 'Pass & Play',
          date: '2026-11-27',
          whitePlayer: 'P1',
          blackPlayer: 'P2',
          result: '1/2-1/2',
          finalFen: initialFen,
          moves: const [],
        ));
      }
      expect(GameArchive.recentGames.length, 20);
      expect(GameArchive.lastPlayedGame?.title, 'Game 24');

      GameArchive.lastPlayedGame = null;
      GameArchive.recentGames.clear();
      await GameArchive.init();
      expect(GameArchive.recentGames.length, 20);
      expect(GameArchive.lastPlayedGame?.title, 'Game 24');
    });
  });

  group('ApiClient', () {
    test('handles auth, matchmaking, puzzles, analysis, and leaderboards with mock adapter', () async {
      final client = ApiClient();
      client.dioClient.httpClientAdapter = MockHttpAdapter((opts) {
        if (opts.path == '/auth/login' || opts.path == '/auth/register') {
          return {
            'tokens': {'accessToken': 'tok_123'},
            'user': {'id': 'u1', 'username': 'alice'},
          };
        }
        if (opts.path == '/users/me') {
          return {'user': {'id': 'u1', 'username': 'alice'}};
        }
        if (opts.path == '/matchmaking/join') {
          return {'status': 'queued'};
        }
        if (opts.path == '/matchmaking/status') {
          return {'status': 'searching'};
        }
        if (opts.path == '/puzzles/daily' || opts.path == '/puzzles/random') {
          return {'id': 'p1', 'fen': initialFen, 'solution': ['e2e4']};
        }
        if (opts.path == '/puzzles/weekly') {
          return [
            {'id': 'p1'}
          ];
        }
        if (opts.path.contains('/solve')) {
          return {'correct': true};
        }
        if (opts.path == '/analysis/evaluate') {
          return {'scoreCp': 25, 'bestMove': 'e2e4'};
        }
        if (opts.path == '/chess/bot-move') {
          return {'from': 'e7', 'to': 'e5'};
        }
        if (opts.path == '/leaderboard') {
          return [
            {'username': 'alice', 'rating': 1200}
          ];
        }
        if (opts.path == '/games/active' || opts.path == '/games/g-1') {
          return {'id': 'g-1', 'status': 'playing'};
        }
        if (opts.path == '/games' && opts.method == 'GET') {
          return [
            {'id': 'g-1', 'result': '1-0'}
          ];
        }
        if (opts.path == '/games' && opts.method == 'POST') {
          return {'id': 'g-new', 'status': 'waiting'};
        }
        if (opts.path.contains('/hint')) {
          return {'from': 'e2', 'to': 'e4', 'hint': 'Advance center pawn'};
        }
        if (opts.path.contains('/solution')) {
          return {'solution': ['e2e4', 'e7e5']};
        }
        if (opts.path == '/analysis/review') {
          return {'whiteAccuracy': 91.2, 'blackAccuracy': 88.4};
        }
        return {'ok': true};
      });

      await client.init();
      await client.login('alice', 'pass123');
      expect(client.isAuthenticated, true);
      expect(client.authToken, 'tok_123');

      final me = await client.getMe();
      expect(me?['user']?['username'], 'alice');

      await client.joinMatchmaking(initial: 300, increment: 0);
      final mmStatus = await client.getMatchmakingStatus();
      expect(mmStatus?['status'], 'searching');
      await client.leaveMatchmaking();

      final daily = await client.getDailyPuzzle();
      expect(daily?['id'], 'p1');
      final weekly = await client.getWeeklyPuzzles();
      expect(weekly.length, 1);
      final rnd = await client.getRandomPuzzle(category: 'fork', tier: 1);
      expect(rnd?['id'], 'p1');

      final evalRes = await client.evaluatePosition(initialFen, depth: 12);
      expect(evalRes?['bestMove'], 'e2e4');
      final botRes = await client.botMove(initialFen, 2);
      expect(botRes['from'], 'e7');
      final lb = await client.getLeaderboard('blitz');
      expect(lb.length, 1);

      await client.register('alice', 'alice@example.com', 'pass123');
      final prof = await client.getUserProfile('alice');
      expect(prof, isNotNull);

      final active = await client.getActiveGame();
      expect(active?['id'], 'g-1');
      final g = await client.getGame('g-1');
      expect(g['id'], 'g-1');
      final gamesList = await client.listGames(userId: 'u1', limit: 5);
      expect(gamesList.length, 1);

      final solveRes = await client.solvePuzzle(
        'p1',
        move: 'e2e4',
        plyIndex: 0,
      );
      expect(solveRes?['correct'], true);
      final hintRes = await client.getPuzzleHint('p1', plyIndex: 0);
      expect(hintRes?['from'], 'e2');
      final solRes = await client.getPuzzleSolution('p1');
      expect(solRes?['solution'], isNotNull);

      await client.listChallenges();
      await client.createChallenge(
        challengedId: 'u2',
        initial: 300,
        increment: 0,
        rated: false,
      );
      await client.respondChallenge('c1', true);

      await client.logout();
      expect(client.isAuthenticated, false);
    });
  });

  group('GameSocketClient', () {
    test('connects, sends frames, handles incoming messages and disconnect', () async {
      late FakeWebSocketChannel fakeChannel;
      final received = <Map<String, dynamic>>[];
      var connected = false;
      var disconnected = false;

      final ws = GameSocketClient(
        gameId: 'g1',
        token: 'tok',
        onMessage: received.add,
        onConnected: () => connected = true,
        onError: (_) {},
        onDisconnected: () => disconnected = true,
        channelFactory: (_) {
          fakeChannel = FakeWebSocketChannel();
          return fakeChannel;
        },
      );

      ws.connect(host: 'localhost');
      expect(connected, true);

      ws.sendMove('e2', 'e4', promotion: 'q');
      ws.resign();
      ws.offerDraw();
      ws.acceptDraw();
      ws.declineDraw();
      ws.sendPing();

      await Future.delayed(const Duration(milliseconds: 20));
      expect(fakeChannel._sink.sent.length, 6);

      fakeChannel.incoming.add(jsonEncode({'type': 'move', 'san': 'e4'}));
      await Future.delayed(const Duration(milliseconds: 20));
      expect(received.length, 1);
      expect(received.first['san'], 'e4');

      await fakeChannel.incoming.close();
      await Future.delayed(const Duration(milliseconds: 20));
      expect(disconnected, true);

      ws.disconnect();
    });
  });

  group('SoundEffects', () {
    test('volume, enable/disable, and SAN sound routing', () async {
      final sfx = SoundEffects();
      await sfx.setEnabled(false);
      expect(sfx.isEnabled, false);
      await sfx.setVolume(0.5);
      expect(sfx.volume, 0.5);

      sfx.playMoveSound(san: 'Qh5#');
      sfx.playMoveSound(san: 'e8=Q');
      sfx.playMoveSound(san: 'Bb5+', isCheck: true);
      sfx.playMoveSound(san: 'O-O');
      sfx.playMoveSound(san: 'exd5', isCapture: true);
      sfx.playMoveSound(san: 'e4');
      sfx.playGameStart();
      sfx.playGameEnd();
      sfx.playIllegal();
      sfx.playEnPassant();
    });
  });
}
