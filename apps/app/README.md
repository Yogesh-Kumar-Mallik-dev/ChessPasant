# ChessPasant Native App (`apps/app`)

True native multiplatform client for **ChessPasant** built with **Flutter** and **Dart**, targeting **Linux**, **Android**, **Windows**, **macOS**, and **iOS** from a single codebase.

---

## Key Features (v0.2.3+)

- **Studio Noir Monochrome Design**: High-contrast dark monochrome UI (`AppColors` in `lib/theme/app_theme.dart`) with a floating glassmorphic `NavigationDock` (`Play`, `Online`, `Puzzles`, `Analysis`, `Profile`).
- **Online Matchmaking & Live Play**: Full time-control presets (Bullet, Blitz, Rapid) backed by `ApiClient` and real-time `GameSocket` WebSocket synchronization, in-game move history scrubbing, and automatic return to live mode on new moves.
- **Pass & Play + Bot Sparring**: Local over-the-board natural play (`PassAndPlayScreen`) and AI sparring (`BotGameScreen`), with one-click post-game analysis.
- **Tactical Puzzles**: Categorized puzzle training with difficulty selection, Daily and Weekly curated puzzles, orientation-locked wrong-move reverts, hints, and step-by-step solution playback.
- **Analysis Studio**: Interactive evaluation bar (`EvalBar`), Stockfish-powered position evaluation and game review, plus saved local (`GameArchive`) and account game loading.
- **Profile, Auth & Leaderboard**: Login/registration flows, player profile stats, and live platform rankings.

---

## Directory Structure

```text
apps/app/
├── assets/
│   ├── icons/          # Vector SVG icons
│   ├── pieces/         # Staunton SVG chess pieces
│   └── sounds/         # Acoustic move/capture/check/game audio
├── lib/
│   ├── api/            # Dio-based REST API client (api_client.dart)
│   ├── audio/          # AudioPlayers sound effects (sounds.dart)
│   ├── chess/          # Local engine wrapper, models, and game archive
│   ├── screens/        # Home, Game, BotGame, and PassAndPlay screens
│   ├── theme/          # Studio Noir monochrome ThemeData & AppColors
│   ├── websocket/      # Real-time WebSocket client (game_socket.dart)
│   ├── widgets/        # ChessBoard, EvalBar, NavigationDock, AppIcon
│   └── main.dart       # Application entrypoint
└── pubspec.yaml
```

---

## Commands

Run via the root lifecycle orchestrator (`./script.sh app <subcommand>`):

```bash
./script.sh app run      # Run Flutter app on Linux desktop
./script.sh app build    # Build Linux release bundle
./script.sh app apk      # Build Android release APK
./script.sh app check    # Run flutter analyze
./script.sh app test     # Run flutter test
```
