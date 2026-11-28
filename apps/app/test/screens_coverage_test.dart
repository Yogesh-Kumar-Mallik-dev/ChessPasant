import 'dart:convert';
import 'dart:typed_data';

import 'package:chesspasant/api/api_client.dart';
import 'package:chesspasant/audio/sounds.dart';
import 'package:chesspasant/chess/engine.dart';
import 'package:chesspasant/chess/game_archive.dart';
import 'package:chesspasant/screens/bot_game_screen.dart';
import 'package:chesspasant/screens/game_screen.dart';
import 'package:chesspasant/screens/home_screen.dart';
import 'package:chesspasant/screens/pass_and_play_screen.dart';
import 'package:chesspasant/websocket/game_socket.dart';
import 'package:chesspasant/widgets/chess_board.dart';
import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

class ScreenMockHttpAdapter implements HttpClientAdapter {
  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    Map<String, dynamic> payload = {'ok': true};
    if (options.path.contains('/puzzles/daily')) {
      payload = {
        'id': 'daily-1',
        'fen': initialFen,
        'solution': ['e2e4', 'e7e5'],
        'rating': 1100,
        'themes': ['opening'],
      };
    } else if (options.path.contains('/puzzles/weekly')) {
      payload = {
        'puzzles': [
          {
            'id': 'wk-1',
            'fen': initialFen,
            'solution': ['d2d4', 'd7d5'],
            'rating': 1250,
            'themes': ['fork'],
          }
        ]
      };
    } else if (options.path.contains('/puzzles/random')) {
      payload = {
        'id': 'rnd-1',
        'fen': initialFen,
        'solution': ['c2c4', 'e7e5'],
        'rating': 1000,
        'themes': ['mate'],
      };
    } else if (options.path.contains('/leaderboard')) {
      payload = {
        'players': [
          {'username': 'alice', 'rating': 1420, 'games': 12, 'wins': 8}
        ]
      };
    } else if (options.path.contains('/chess/bot-move')) {
      payload = {'from': 'e7', 'to': 'e5'};
    } else if (options.path.contains('/analysis/evaluate')) {
      payload = {'scoreCp': 30, 'bestMove': 'e2e4', 'depth': 12};
    } else if (options.path.contains('/auth/login') || options.path.contains('/auth/register')) {
      payload = {
        'tokens': {'accessToken': 'tok_screen_123'},
        'user': {'id': 'u1', 'username': 'alice', 'email': 'alice@example.com'},
      };
    } else if (options.path.contains('/users/me')) {
      payload = {
        'user': {'id': 'u1', 'username': 'alice', 'email': 'alice@example.com'},
        'ratings': {'bullet': 1100, 'blitz': 1250, 'rapid': 1300},
      };
    } else if (options.path.contains('/matchmaking/join')) {
      payload = {'status': 'queued'};
    } else if (options.path.contains('/matchmaking/status')) {
      payload = {'status': 'searching'};
    } else if (options.path.contains('/friends')) {
      payload = {
        'friends': [
          {'id': 'u2', 'username': 'bob', 'rating': 1320, 'online': true}
        ],
        'pendingRequests': [
          {'id': 'fr1', 'fromUserId': 'u3', 'fromUsername': 'carol'}
        ],
      };
    } else if (options.path.contains('/challenges')) {
      payload = {
        'incoming': [
          {
            'id': 'ch1',
            'challengerId': 'u2',
            'challengerUsername': 'bob',
            'initialSeconds': 300,
            'increment': 0,
            'rated': false,
          }
        ],
        'outgoing': [],
      };
    } else if (options.path.contains('/users/search')) {
      payload = {
        'users': [
          {'id': 'u2', 'username': 'bob', 'rating': 1320}
        ]
      };
    } else if (options.path.contains('/external-stats')) {
      payload = {
        'username': 'alice',
        'chessComUser': 'alice_cc',
        'lichessUser': 'alice_li',
        'chessPasant': {'bullet': 1100, 'blitz': 1250, 'rapid': 1300},
      };
    } else if (options.path.contains('/external-games')) {
      payload = {'games': []};
    } else if (options.path.contains('/games')) {
      payload = {'games': []};
    }
    return ResponseBody.fromBytes(
      utf8.encode(jsonEncode(payload)),
      200,
      headers: {
        Headers.contentTypeHeader: [Headers.jsonContentType],
      },
    );
  }

  @override
  void close({bool force = false}) {}
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() async {
    SharedPreferences.setMockInitialValues({});
    await SoundEffects().setEnabled(false);
    ApiClient().dioClient.httpClientAdapter = ScreenMockHttpAdapter();
    GameArchive.clear();
  });

  group('PassAndPlayScreen Tests', () {
    testWidgets('renders, plays move, flips board, and prompts before reset/resign/leave', (tester) async {
      await tester.pumpWidget(const MaterialApp(
        home: PassAndPlayScreen(initialMinutes: 0),
      ));
      await tester.pump();

      expect(find.text('Pass & Play'), findsOneWidget);
      expect(find.byType(ChessBoardWidget), findsOneWidget);

      // Play e2 -> e4
      final board = find.byType(ChessBoardWidget);
      final topLeft = tester.getTopLeft(board);
      final size = tester.getSize(board);
      final sq = size.width / 8.0;

      await tester.tapAt(topLeft + Offset(4 * sq + sq / 2, 6 * sq + sq / 2));
      await tester.pump();
      await tester.tapAt(topLeft + Offset(4 * sq + sq / 2, 4 * sq + sq / 2));
      await tester.pump();

      // Flip board
      await tester.tap(find.byTooltip('Flip Board'));
      await tester.pump();

      // Reset Game -> should prompt confirmation dialog since 1 move played
      await tester.tap(find.byTooltip('Reset Game'));
      await tester.pumpAndSettle();
      expect(find.text('Reset Match?'), findsOneWidget);
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();

      // Resign Current Turn -> should prompt confirmation dialog
      await tester.tap(find.byTooltip('Resign Current Turn'));
      await tester.pumpAndSettle();
      expect(find.textContaining('Resign as'), findsOneWidget);
      await tester.tap(find.text('Resign'));
      await tester.pumpAndSettle();
      expect(find.text('White Victory!'), findsOneWidget);
    });

    testWidgets('navigates move history first/prev/next/live in timed mode', (tester) async {
      await tester.pumpWidget(const MaterialApp(
        home: PassAndPlayScreen(initialMinutes: 5),
      ));
      await tester.pump();

      final board = find.byType(ChessBoardWidget);
      final topLeft = tester.getTopLeft(board);
      final sq = tester.getSize(board).width / 8.0;

      // Play e2 -> e4
      await tester.tapAt(topLeft + Offset(4 * sq + sq / 2, 6 * sq + sq / 2));
      await tester.pump();
      await tester.tapAt(topLeft + Offset(4 * sq + sq / 2, 4 * sq + sq / 2));
      await tester.pump();

      // Scrub move history
      for (final tip in ['First Move', 'Next Move', 'Previous Move', 'Jump to Live']) {
        final f = find.byTooltip(tip);
        if (f.evaluate().isNotEmpty) {
          await tester.tap(f);
          await tester.pump();
        }
      }
    });
  });

  group('BotGameScreen Tests', () {
    testWidgets('renders and prompts before resigning', (tester) async {
      await tester.pumpWidget(const MaterialApp(
        home: BotGameScreen(initialLevel: 1),
      ));
      await tester.pump();

      expect(find.text('Bot Match (Level 1)'), findsOneWidget);

      await tester.tap(find.byTooltip('Resign'));
      await tester.pumpAndSettle();
      expect(find.text('Resign Match?'), findsOneWidget);
      await tester.tap(find.text('Resign'));
      await tester.pumpAndSettle();

      expect(find.text('Match Concluded'), findsOneWidget);
      expect(GameArchive.lastPlayedGame?.mode, 'vs Bot');
    });

    testWidgets('plays move against bot and handles bot reply', (tester) async {
      await tester.pumpWidget(const MaterialApp(
        home: BotGameScreen(initialLevel: 2),
      ));
      await tester.pump();

      final board = find.byType(ChessBoardWidget);
      final topLeft = tester.getTopLeft(board);
      final sq = tester.getSize(board).width / 8.0;

      await tester.tapAt(topLeft + Offset(4 * sq + sq / 2, 6 * sq + sq / 2));
      await tester.pump();
      await tester.tapAt(topLeft + Offset(4 * sq + sq / 2, 4 * sq + sq / 2));
      await tester.pump(const Duration(milliseconds: 500));
    });
  });

  group('GameScreen Tests', () {
    testWidgets('renders Live Duel, handles init/move/game_over WS events and Resign confirm', (tester) async {
      late Function(Map<String, dynamic>) emitMsg;
      late Function() emitConn;

      await tester.pumpWidget(MaterialApp(
        home: GameScreen(
          gameId: 'test-game-1',
          token: 'test-token',
          currentUserId: 'u1',
          socketFactory: ({
            required String gameId,
            required String token,
            required Function(Map<String, dynamic> data) onMessage,
            required Function() onConnected,
            required Function(dynamic error) onError,
            required Function() onDisconnected,
          }) {
            emitMsg = onMessage;
            emitConn = onConnected;
            return GameSocketClient(
              gameId: gameId,
              token: token,
              onMessage: onMessage,
              onConnected: onConnected,
              onError: onError,
              onDisconnected: onDisconnected,
              channelFactory: (_) => throw StateError('mocked'),
            );
          },
        ),
      ));
      await tester.pump();

      emitConn();
      emitMsg({
        'type': 'init',
        'fen': initialFen,
        'turn': 'w',
        'white': {'userId': 'u1', 'username': 'alice', 'rating': 1200},
        'black': {'userId': 'u2', 'username': 'bob', 'rating': 1210},
        'whiteTime': 300000,
        'blackTime': 300000,
      });
      await tester.pump();
      expect(find.text('Live Duel'), findsOneWidget);

      // Simulate move broadcast
      emitMsg({
        'type': 'move',
        'from': 'e2',
        'to': 'e4',
        'san': 'e4',
        'fen': 'rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq e3 0 1',
        'turn': 'b',
        'whiteTime': 299000,
        'blackTime': 300000,
      });
      await tester.pump();

      // Scrub move history
      for (final tip in ['First Move', 'Previous Move', 'Next Move', 'Jump to Live']) {
        final f = find.byTooltip(tip);
        if (f.evaluate().isNotEmpty) {
          await tester.tap(f);
          await tester.pump();
        }
      }

      // Resign confirmation -> Cancel
      await tester.tap(find.byTooltip('Resign'));
      await tester.pumpAndSettle();
      expect(find.text('Resign Match?'), findsOneWidget);
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();

      // Simulate game_over
      emitMsg({
        'type': 'game_over',
        'winner': 'white',
        'reason': 'Checkmate!',
      });
      await tester.pumpAndSettle();
      expect(find.text('Victory!'), findsOneWidget);
      expect(GameArchive.lastPlayedGame?.gameId, 'test-game-1');
    });
  });

  group('HomeScreen Navigation & Tabs Tests', () {
    testWidgets('renders Play tab and switches across all 5 NavigationDock tabs', (tester) async {
      await tester.pumpWidget(const MaterialApp(
        home: HomeScreen(),
      ));
      await tester.pump(const Duration(milliseconds: 200));

      expect(find.text('Play'), findsOneWidget);
      expect(find.text('Online'), findsOneWidget);
      expect(find.text('Puzzles'), findsOneWidget);
      expect(find.text('Analysis'), findsOneWidget);
      expect(find.text('Profile'), findsOneWidget);

      for (final tab in ['Online', 'Puzzles', 'Analysis', 'Profile', 'Play']) {
        await tester.tap(find.text(tab));
        await tester.pump(const Duration(milliseconds: 200));
      }

      // Exercise Puzzles tab interactions (Hint / Solution / Flip / Next)
      await tester.tap(find.text('Puzzles'));
      await tester.pump(const Duration(milliseconds: 250));
      for (final label in ['Daily', 'Weekly', 'Random', 'Hint', 'Solution', 'Flip']) {
        final f = find.text(label);
        if (f.evaluate().isNotEmpty) {
          await tester.ensureVisible(f.first);
          await tester.pump();
          await tester.tap(f.first, warnIfMissed: false);
          await tester.pump(const Duration(milliseconds: 100));
        }
      }

      // Exercise Analysis tab (Save a game first so saved games list renders)
      await GameArchive.saveGame(const SavedGameRecord(
        title: 'Test Saved',
        mode: 'Pass & Play',
        date: '2026-11-27',
        whitePlayer: 'P1',
        blackPlayer: 'P2',
        result: '1-0',
        finalFen: initialFen,
        moves: [
          {'from': 'e2', 'to': 'e4', 'san': 'e4', 'fen': initialFen},
        ],
      ));
      await tester.tap(find.text('Analysis'));
      await tester.pump(const Duration(milliseconds: 250));

      // Exercise Profile tab (Auth toggle + Leaderboard)
      await tester.tap(find.text('Profile'));
      await tester.pump(const Duration(milliseconds: 250));
      for (final label in ['Create Account', 'Sign In', 'Leaderboard']) {
        final f = find.text(label);
        if (f.evaluate().isNotEmpty) {
          await tester.ensureVisible(f.first);
          await tester.pump();
          await tester.tap(f.first, warnIfMissed: false);
          await tester.pump(const Duration(milliseconds: 150));
        }
      }

      // Sign in via TextFields on Profile tab
      final fields = find.byType(TextField);
      if (fields.evaluate().length >= 2) {
        await tester.enterText(fields.at(0), 'alice');
        await tester.enterText(fields.at(1), 'secret123');
        await tester.pump();
      }
      final signInBtns = find.widgetWithText(ElevatedButton, 'Sign In');
      if (signInBtns.evaluate().isNotEmpty) {
        await tester.ensureVisible(signInBtns.first);
        await tester.tap(signInBtns.first, warnIfMissed: false);
        await tester.pump(const Duration(milliseconds: 300));
      }

      // Online tab: Find Match -> search -> tab switch cancel confirmation
      await tester.tap(find.text('Online'));
      await tester.pump(const Duration(milliseconds: 250));
      final findMatchBtn = find.textContaining('Find');
      if (findMatchBtn.evaluate().isNotEmpty) {
        await tester.ensureVisible(findMatchBtn.first);
        await tester.tap(findMatchBtn.first, warnIfMissed: false);
        await tester.pump(const Duration(milliseconds: 200));
      }

      // If searching, tapping another tab triggers Cancel Matchmaking dialog
      if (find.text('Cancel Search').evaluate().isNotEmpty) {
        await tester.tap(find.text('Puzzles'));
        await tester.pumpAndSettle();
        if (find.text('Cancel Matchmaking?').evaluate().isNotEmpty) {
          await tester.tap(find.text('Cancel Search'));
          await tester.pumpAndSettle();
        }
      }
    });

    testWidgets('exercises Daily/Weekly/Random puzzles, Analysis moves, and Play dashboard cards', (tester) async {
      await tester.pumpWidget(const MaterialApp(
        home: HomeScreen(),
      ));
      await tester.pump(const Duration(milliseconds: 250));

      // Scroll Play tab to cover all dashboard cards
      final listFinder = find.byType(ListView);
      if (listFinder.evaluate().isNotEmpty) {
        await tester.drag(listFinder.first, const Offset(0, -400));
        await tester.pump(const Duration(milliseconds: 200));
      }

      // Play a move on the Puzzles board (triggers wrong-move revert & solution checks)
      await tester.tap(find.text('Puzzles'));
      await tester.pump(const Duration(milliseconds: 250));
      final board = find.byType(ChessBoardWidget);
      if (board.evaluate().isNotEmpty) {
        final topLeft = tester.getTopLeft(board.first);
        final sq = tester.getSize(board.first).width / 8.0;
        // Play a2 -> a3 (wrong move vs e2e4 solution -> triggers revert)
        await tester.tapAt(topLeft + Offset(0 * sq + sq / 2, 6 * sq + sq / 2));
        await tester.pump();
        await tester.tapAt(topLeft + Offset(0 * sq + sq / 2, 5 * sq + sq / 2));
        await tester.pump(const Duration(milliseconds: 700));
      }

      // Analysis tab: load saved game + evaluate
      await GameArchive.saveGame(const SavedGameRecord(
        title: 'Analysis Test Game',
        mode: 'Pass & Play',
        date: '2026-11-28',
        whitePlayer: 'White',
        blackPlayer: 'Black',
        result: '1-0',
        finalFen: initialFen,
        moves: [
          {'from': 'e2', 'to': 'e4', 'san': 'e4', 'fen': 'rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq e3 0 1'},
        ],
      ));
      await tester.tap(find.text('Analysis'));
      await tester.pump(const Duration(milliseconds: 250));
      final savedCard = find.text('Analysis Test Game');
      if (savedCard.evaluate().isNotEmpty) {
        await tester.ensureVisible(savedCard.first);
        await tester.tap(savedCard.first, warnIfMissed: false);
        await tester.pump(const Duration(milliseconds: 250));
      }
      final evalBtn = find.textContaining('Evaluate');
      if (evalBtn.evaluate().isNotEmpty) {
        await tester.ensureVisible(evalBtn.first);
        await tester.tap(evalBtn.first, warnIfMissed: false);
        await tester.pump(const Duration(milliseconds: 250));
      }

      // Switch to Puzzles tab and play the correct solution move (e2 -> e4)
      await tester.tap(find.text('Puzzles'));
      await tester.pump(const Duration(milliseconds: 250));
      final pBoard = find.byType(ChessBoardWidget);
      if (pBoard.evaluate().isNotEmpty) {
        final tl = tester.getTopLeft(pBoard.first);
        final sq = tester.getSize(pBoard.first).width / 8.0;
        await tester.tapAt(tl + Offset(4 * sq + sq / 2, 6 * sq + sq / 2));
        await tester.pump();
        await tester.tapAt(tl + Offset(4 * sq + sq / 2, 4 * sq + sq / 2));
        await tester.pump(const Duration(milliseconds: 400));
      }
      for (final btnText in ['Hint', 'Next Puzzle', 'Daily', 'Random']) {
        final f = find.textContaining(btnText);
        if (f.evaluate().isNotEmpty) {
          await tester.ensureVisible(f.first);
          await tester.tap(f.first, warnIfMissed: false);
          await tester.pump(const Duration(milliseconds: 150));
        }
      }

      // Online tab time control presets & Custom toggle
      await tester.tap(find.text('Online'));
      await tester.pump(const Duration(milliseconds: 250));
      for (final tcLabel in ['Bullet', 'Blitz', 'Rapid', 'Custom']) {
        final f = find.textContaining(tcLabel);
        if (f.evaluate().isNotEmpty) {
          await tester.ensureVisible(f.first);
          await tester.tap(f.first, warnIfMissed: false);
          await tester.pump(const Duration(milliseconds: 120));
        }
      }

      // Profile tab: test Logout if signed in
      await tester.tap(find.text('Profile'));
      await tester.pump(const Duration(milliseconds: 250));
      for (final authLabel in ['Logout', 'Sign Out']) {
        final f = find.textContaining(authLabel);
        if (f.evaluate().isNotEmpty) {
          await tester.ensureVisible(f.first);
          await tester.tap(f.first, warnIfMissed: false);
          await tester.pump(const Duration(milliseconds: 200));
        }
      }
    });

    testWidgets('boots logged-in Profile, Friends, Challenges, and Leaderboard', (tester) async {
      SharedPreferences.setMockInitialValues({'auth_token': 'tok_screen_123'});
      await ApiClient().setAuthToken('tok_screen_123');
      await ApiClient().init();
      addTearDown(() async => ApiClient().setAuthToken(null));
      await tester.pumpWidget(const MaterialApp(
        home: HomeScreen(),
      ));
      await tester.pump(const Duration(milliseconds: 300));

      await tester.tap(find.text('Profile'));
      await tester.pump(const Duration(milliseconds: 350));

      for (final label in ['Friends', 'Challenges', 'Leaderboard', 'Edit', 'Link']) {
        final f = find.textContaining(label);
        if (f.evaluate().isNotEmpty) {
          await tester.ensureVisible(f.first);
          await tester.tap(f.first, warnIfMissed: false);
          await tester.pump(const Duration(milliseconds: 200));
        }
      }
    });
  });
}
