import 'package:audioplayers/audioplayers.dart';
import 'package:shared_preferences/shared_preferences.dart';

class SoundEffects {
  static final SoundEffects _instance = SoundEffects._internal();
  factory SoundEffects() => _instance;
  SoundEffects._internal();

  AudioPlayer? _player;
  double _volume = 0.85;
  bool _enabled = true;

  double get volume => _volume;
  bool get isEnabled => _enabled;

  AudioPlayer? _ensurePlayer() {
    if (!_enabled) return null;
    if (_player != null) return _player;
    try {
      _player = AudioPlayer();
    } catch (_) {
      return null;
    }
    return _player;
  }

  Future<void> init() async {
    final prefs = await SharedPreferences.getInstance();
    _volume = prefs.getDouble('chess_volume') ?? 0.85;
    _enabled = prefs.getBool('chess_sound_enabled') ?? true;
    final p = _ensurePlayer();
    if (p != null) {
      try {
        await p.setVolume(_volume);
        await p.setReleaseMode(ReleaseMode.stop);
      } catch (_) {}
    }
  }

  Future<void> setVolume(double val) async {
    _volume = val.clamp(0.0, 1.0);
    final p = _ensurePlayer();
    if (p != null) {
      try {
        await p.setVolume(_volume);
      } catch (_) {}
    }
    final prefs = await SharedPreferences.getInstance();
    await prefs.setDouble('chess_volume', _volume);
  }

  Future<void> setEnabled(bool val) async {
    _enabled = val;
    final prefs = await SharedPreferences.getInstance();
    await prefs.setBool('chess_sound_enabled', _enabled);
  }

  Future<void> play(String name) async {
    final p = _ensurePlayer();
    if (p == null) return;
    try {
      await p.stop();
      await p.play(AssetSource('sounds/$name.mp3'), volume: _volume);
    } catch (_) {}
  }

  void playNormalMove() => play('move');
  void playCapture() => play('capture');
  void playCastle() => play('castle');
  void playCheck() => play('check');
  void playPromotion() => play('promote');
  void playEnPassant() => play('en-passant');
  void playGameStart() => play('game-start');
  void playGameEnd() => play('game-end');
  void playIllegal() => play('move');

  void playMoveSound({
    required String san,
    bool isCapture = false,
    bool isCheck = false,
  }) {
    if (san.contains('#')) {
      playGameEnd();
    } else if (san.contains('=')) {
      playPromotion();
    } else if (isCheck || san.contains('+')) {
      playCheck();
    } else if (san.startsWith('O-O')) {
      playCastle();
    } else if (isCapture || san.contains('x')) {
      playCapture();
    } else {
      playNormalMove();
    }
  }
}
