import 'dart:convert';
import 'package:shared_preferences/shared_preferences.dart';

class SavedGameRecord {
  final String title;
  final String mode; // 'Online Match', 'Pass & Play', 'vs Bot'
  final String date;
  final String whitePlayer;
  final String blackPlayer;
  final String result;
  final String finalFen;
  final List<Map<String, dynamic>> moves; // [{from, to, san, fen}]
  final String? pgn;
  final String? gameId;

  const SavedGameRecord({
    required this.title,
    required this.mode,
    required this.date,
    required this.whitePlayer,
    required this.blackPlayer,
    required this.result,
    required this.finalFen,
    required this.moves,
    this.pgn,
    this.gameId,
  });

  Map<String, dynamic> toJson() => {
        'title': title,
        'mode': mode,
        'date': date,
        'whitePlayer': whitePlayer,
        'blackPlayer': blackPlayer,
        'result': result,
        'finalFen': finalFen,
        'moves': moves,
        if (pgn != null) 'pgn': pgn,
        if (gameId != null) 'gameId': gameId,
      };

  factory SavedGameRecord.fromJson(Map<String, dynamic> json) {
    final rawMoves = (json['moves'] as List?) ?? [];
    return SavedGameRecord(
      title: json['title']?.toString() ?? 'Saved Game',
      mode: json['mode']?.toString() ?? 'Pass & Play',
      date: json['date']?.toString() ?? '',
      whitePlayer: json['whitePlayer']?.toString() ?? 'White',
      blackPlayer: json['blackPlayer']?.toString() ?? 'Black',
      result: json['result']?.toString() ?? '*',
      finalFen: json['finalFen']?.toString() ?? '',
      moves: rawMoves.map((m) => Map<String, dynamic>.from(m as Map)).toList(),
      pgn: json['pgn']?.toString(),
      gameId: json['gameId']?.toString(),
    );
  }
}

class GameArchive {
  static const String _storageKey = 'chesspasant_saved_games_v1';
  static SavedGameRecord? lastPlayedGame;
  static final List<SavedGameRecord> recentGames = [];

  static Future<void> init() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      final raw = prefs.getString(_storageKey);
      if (raw != null && raw.isNotEmpty) {
        final decoded = jsonDecode(raw) as List;
        recentGames
          ..clear()
          ..addAll(decoded.map((e) => SavedGameRecord.fromJson(Map<String, dynamic>.from(e as Map))));
        lastPlayedGame = recentGames.isNotEmpty ? recentGames.first : null;
      }
    } catch (_) {}
  }

  static Future<void> saveGame(SavedGameRecord game) async {
    lastPlayedGame = game;
    recentGames.removeWhere((g) => g.gameId != null && g.gameId == game.gameId);
    recentGames.insert(0, game);
    if (recentGames.length > 20) {
      recentGames.removeLast();
    }
    await _persist();
  }

  static Future<void> clear() async {
    lastPlayedGame = null;
    recentGames.clear();
    await _persist();
  }

  static Future<void> _persist() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      final encoded = jsonEncode(recentGames.map((g) => g.toJson()).toList());
      await prefs.setString(_storageKey, encoded);
    } catch (_) {}
  }
}
