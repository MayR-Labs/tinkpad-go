# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.5.0] - 2026-12-24

### Added

- **Tinkpad as an app on a Mac**, with its own window and icon. `tinkpad app` makes it, and other commands ask if you want it. The app starts Tinkpad by itself, so there is no address to remember, and `tinkpad` opens its pads there. It updates itself after Tinkpad is updated.
- A button in the app to choose a project's folder.

### Changed

- A new logo: a notepad with a prompt and a cursor, which make a T with the bound edge of the pad.
- `tinkpad status` says "window or tab" where it said "browser tab", and shows where the app is.

## [0.4.0] - 2026-12-23

### Added

- **Go pads**, alone or inside a Go project. No `package`, `main()` or imports of the standard library are needed, and in a project the `internal` packages can be imported too. Nothing is written to the project.
- **Choose a version for a pad, a project or all pads.** Click the version above the code to see every one installed, from the `PATH` and from version managers such as nvm, Herd, pyenv and Homebrew. When a project asks for a version you have, one button uses it.
- **Warnings in every kind of project**, not only Laravel. A project whose settings say production, or whose database is on another computer, is marked, and Tinkpad asks before the first run. It looks again at every run, so a changed `.env` is noticed.
- **The history keeps the output** and the language's version. Open an entry to see what it gave. The same code with another output gets an entry of its own, so two runs can be compared. A switch in Settings turns it off.
- **Snippets.** Save a pad in the project, as a file in `.tinkpad/` that git can share with your team, or only for you. `Alt+S` lists them.
- **A regex playground.** `tinkpad regex` tries a pattern on a text as you type, the way JavaScript, PHP, Python or Go does it, with groups, flags and replacements. It opens the pattern as code in any of them, and stops one that never ends.

### Fixed

- `tinkpad stop` could end with a crash when a run finished at the same moment.

## [0.3.0] - 2026-12-23

### Added

- A note when the project asks for another version than the one that runs, from `.nvmrc`, `.node-version`, `engines.node`, `.python-version` or the `php` in `composer.json`. The pad still runs.

### Fixed

- Older Laravel projects on a newer PHP showed deprecations from their packages and config above every result, such as four in Laravel 11 on PHP 8.5. Deprecations raised while a project starts are now left out.

## [0.2.0] - 2026-12-23

### Changed

- The real logos of JavaScript, Node.js, PHP, Laravel, Python, Django and Dart, instead of letters on a coloured square.

### Fixed

- In a low window, the end of Settings, with the button that stops Tinkpad, was out of reach.

## [0.1.0] - 2026-12-23

The first release.

### Added

- **Pads for JavaScript, PHP, Python and Dart**, run with the programs already installed. The value of the last line is shown, `await` works at the top level, and TypeScript runs with Node.js 22.13 or newer.
- **Pads inside a project**: Laravel and Django with their models ready to use, and Node.js, PHP, Python and Dart with the project's own files and packages. The project is found from the folder `tinkpad` runs in.
- **One Tinkpad in the background.** Running `tinkpad` again adds a pad to the tab that is open. `tinkpad stop` ends it, and so do `kill`, `close`, `quit` and `end`.
- **Values** as a tree or a table, text with its terminal colours, and errors that point at the line in the pad.
- **Database queries** of Laravel and Django pads, with their time and a note when one repeats.
- **Stopping**: a button, a time limit and an output limit.
- Pads that save themselves, can be renamed, reordered and reopened, and a history of the last 200 runs.
- Install hints for a language that is missing, in the pad and in `tinkpad doctor`.
- A warning before the first run in a Laravel project that is in production.
- Light and dark modes, six colours, and the output beside or below the code.
