<p align="center"><img src="docs/assets/logo.svg" width="72" height="72" alt="Tinkpad logo"></p>

# Tinkpad

<sub>Made by [MLabs](https://opensource.mlabs.ng) · free and open source</sub>

**Tinkpad** is a scratchpad for code, in your browser. Write a few lines of JavaScript, PHP, Python, Dart or Go, press run, and see what the last line gives. Start it inside a Laravel, Django or Node.js project and your code can use the project's models and packages.

```bash
cd ~/code/shop && tinkpad   # a pad inside this project
tinkpad python              # or an empty one
tinkpad stop                # when you are done
```

<p align="center"><img src="https://raw.githubusercontent.com/MayR-Labs/tinkpad-go/main/docs/assets/screenshots/laravel.png" alt="A Laravel pad: a few lines of Eloquent on the left, and on the right the printed total and a table of six orders" width="860"></p>

<table>
<tr>
<td width="50%" valign="top"><a href="https://raw.githubusercontent.com/MayR-Labs/tinkpad-go/main/docs/assets/screenshots/queries.png"><img src="https://raw.githubusercontent.com/MayR-Labs/tinkpad-go/main/docs/assets/screenshots/queries.png" alt="The queries of a run, with a note that one of them ran six times" width="100%"></a><br><b>See the queries it ran</b><br><sub>And which one ran again and again.</sub></td>
<td width="50%" valign="top"><a href="https://raw.githubusercontent.com/MayR-Labs/tinkpad-go/main/docs/assets/screenshots/error.png"><img src="https://raw.githubusercontent.com/MayR-Labs/tinkpad-go/main/docs/assets/screenshots/error.png" alt="A Python error, with the line it came from marked in the code" width="100%"></a><br><b>Errors point at your line</b><br><sub>Not at Tinkpad's own code.</sub></td>
</tr>
<tr>
<td width="50%" valign="top"><a href="https://raw.githubusercontent.com/MayR-Labs/tinkpad-go/main/docs/assets/screenshots/start.png"><img src="https://raw.githubusercontent.com/MayR-Labs/tinkpad-go/main/docs/assets/screenshots/start.png" alt="A new pad in dark mode: four languages with their versions, and two projects" width="100%"></a><br><b>Any language you have installed</b><br><sub>And the command to install the others.</sub></td>
<td width="50%" valign="top"><a href="https://raw.githubusercontent.com/MayR-Labs/tinkpad-go/main/docs/assets/screenshots/values.png"><img src="https://raw.githubusercontent.com/MayR-Labs/tinkpad-go/main/docs/assets/screenshots/values.png" alt="A nested JavaScript value as a tree that opens and closes" width="100%"></a><br><b>Look inside values</b><br><sub>As a tree, or as a table when it is one.</sub></td>
</tr>
</table>

---

## ✨ Why Tinkpad?

- **🧠 It knows your project.** In a Laravel project the app is started first, so `User::first()` works, without `use`. The same goes for Django models. In Node.js, PHP, Python, Dart and Go projects your own files and packages can be imported.
- **👀 The last line is shown.** No need to print it. Lists of records become a table, promises are awaited, and long values open and close.
- **🔎 Database queries** of Laravel and Django pads are listed with their time, with a note when one repeats.
- **🧰 Your own languages.** Tinkpad uses the programs on your computer, including a project's virtual environment and version managers such as nvm and Herd. With several versions of one, choose which a pad or a project uses. If one is missing it tells you how to install it.
- **🗂️ One Tinkpad, many pads.** It runs in the background. Running `tinkpad` in another project adds a pad to the tab you have open.
- **💾 Nothing gets lost.** Pads save themselves, a closed one can be reopened, and the last 200 runs are in the history with their output.
- **🔖 Snippets** keep the code you want again, for you or as files in the project that your team shares through git.
- **🧩 A regex playground** tries patterns as you type, the way JavaScript, PHP, Python or Go does it.
- **🚨 A warning before production.** A project that looks live, or whose database is on another computer, is marked, and Tinkpad asks before the first run.
- **🛑 It can be stopped.** A stop button, a time limit and an output limit, for the loop that never ends.
- **🖥️ An app on your Mac**, if you like: its own window and icon, and no address to remember.
- **📦 One small program.** No Docker, no account, nothing sent anywhere. It runs on macOS, Linux and Windows.

---

## 📋 Table of Contents

- [Quick Start](#-quick-start)
- [Installation](#-installation)
- [Languages](#-languages)
- [Projects](#-projects)
- [The Pad](#️-the-pad)
- [Commands](#-commands)
- [Security](#-security)
- [Development](#️-development)

---

## 🚀 Quick Start

In a project's folder, or any folder inside it:

```bash
tinkpad
```

```
✅ The Laravel pad for shop is open

   Open:  http://localhost:4070/#code=9f3c…
   The link works once, on this computer. Run tinkpad again for another.

   Tinkpad keeps running in the background. `tinkpad stop` ends it.
```

Your browser opens. Type something and press `Cmd+Enter` (`Ctrl+Enter` on Windows and Linux):

```php
User::latest()->take(5)->get()
```

Outside a project, Tinkpad asks which language you want. Or name one:

```bash
tinkpad js        # also javascript, php, python, dart, go
tinkpad regex     # the regex playground
```

---

## 🔧 Installation

### Package managers

| With | Run |
|---|---|
| **Homebrew** (macOS, Linux) | `brew install mayr-labs/tap/tinkpad` |
| **winget** (Windows) | `winget install MayRLabs.Tinkpad` |
| **Go** 1.26+ | `go install github.com/MayR-Labs/tinkpad-go/cmd/tinkpad@latest` |

With **Scoop** (Windows):

```powershell
scoop bucket add mayr-labs https://github.com/MayR-Labs/scoop-bucket
scoop install tinkpad
```

### Install script (Linux, macOS)

```bash
curl -sSL https://raw.githubusercontent.com/MayR-Labs/tinkpad-go/main/install.sh | bash
```

The script detects your OS and CPU, downloads the latest release, verifies its SHA-256 checksum and installs it to `/usr/local/bin`. Set `INSTALL_DIR` to install somewhere else:

```bash
curl -sSL https://raw.githubusercontent.com/MayR-Labs/tinkpad-go/main/install.sh | INSTALL_DIR="$HOME/.local/bin" bash
```

### Download a binary

Every [release](https://github.com/MayR-Labs/tinkpad-go/releases) has binaries for Linux, macOS and Windows, on x64 and ARM64. Check a download's build provenance with the GitHub CLI:

```bash
gh attestation verify tinkpad-darwin-arm64 --repo MayR-Labs/tinkpad-go
```

### Build from source

```bash
git clone https://github.com/MayR-Labs/tinkpad-go && cd tinkpad-go
go build -o tinkpad ./cmd/tinkpad && sudo mv tinkpad /usr/local/bin/
```

### As an app, on a Mac

```bash
tinkpad app
```

This makes Tinkpad an app, in the Applications folder of your home folder, and opens it. From then on, open it from Spotlight, Launchpad or the Dock. It starts Tinkpad by itself, and `tinkpad` in a project's folder opens its pad there instead of in the browser. Without the app, `tinkpad` asks if you want it.

The app is put together on your Mac from the program you installed, so there is nothing more to download. After you update Tinkpad, the app updates itself the next time you open it. Closing the window leaves Tinkpad running; **Stop Tinkpad and Quit** in the menu ends both. `tinkpad app --remove` takes the app away and keeps your pads.

### Verify the installation

```bash
tinkpad --version
tinkpad doctor      # which languages it found, and how to install the others
```

---

## 🔤 Languages

| Pad | Needs | Good to know |
| :-- | :-- | :-- |
| **JavaScript** | Node.js 16+ | `import`, `require` and `await` all work at the top level. TypeScript too, with Node.js 22.13 or newer. |
| **PHP** | PHP 7.4+ | No `<?php` and no last semicolon needed. `dump()` and `dd()` always work. |
| **Python** | Python 3.8+ | `await` works at the top level. |
| **Dart** | Dart 3.0+ | No `main()` needed. `dart:async`, `convert`, `io` and `math` are imported for you. |
| **Go** | Go 1.21+ | No `package`, `main()` or imports of the standard library needed. |

Click the version above the code to use another one you have. More in [docs/languages.md](docs/languages.md). For patterns there is a [regex playground](docs/regex.md).

---

## 📁 Projects

Tinkpad looks in the folder you run it from, and the folders above it:

| It finds | You get |
| :-- | :-- |
| `artisan` and `bootstrap/app.php` | **Laravel**: the app is started, and models, facades and helpers work without `use` |
| `manage.py` | **Django**: set up with your settings, and models are there without importing them |
| `pubspec.yaml` | **Dart**: `package:` imports of the project and its packages |
| `go.mod` | **Go**: with the module's packages, `internal` ones too |
| `composer.json` | **PHP**: with the project's autoloader |
| `pyproject.toml`, `requirements.txt`, `.venv`… | **Python**: with the project's virtual environment |
| `package.json` | **Node.js**: with the project's files and `node_modules` |

A project can be several of these; choose another in the pad. `tinkpad --plain` leaves the project out.

Your code runs for real, on the project's real database. When its settings say production, or its database is on another computer, the pad says so and asks before the first run. This is a help, not a guarantee: [what it looks at](docs/safety.md#projects-that-look-live).

---

## 🖥️ The Pad

| Key | What it does |
| :-- | :-- |
| `Cmd/Ctrl+Enter` | Run |
| `Cmd/Ctrl+.` | Stop |
| `Alt+N`, `Alt+W`, `Alt+R` | New pad, close it, reopen the last one closed |
| `Alt+1` to `Alt+9` | Go to a pad |
| `Alt+H` | History |
| `Alt+S` | Snippets |

On a Mac, `Alt` is `Option`. Double-click a tab to rename it, and drag tabs to reorder them. The bookmark above the code saves a [snippet](docs/snippets.md). Settings has the theme, six colours, the text size, where the output goes, the time limit (one minute unless you change it) and which program runs each language.

<p align="center"><img src="https://raw.githubusercontent.com/MayR-Labs/tinkpad-go/main/docs/assets/screenshots/history.png" alt="The history in dark mode: earlier runs with their code, time and project" width="860"></p>

---

## 📖 Commands

| Command | What it does |
| :-- | :-- |
| `tinkpad` | Open a pad for this folder's project, or one that asks for a language |
| `tinkpad <language>` | Open a pad for `javascript`, `php`, `python`, `dart`, `go`, `laravel`, `django` or `node` |
| `tinkpad regex` | Open the regex playground |
| `tinkpad stop` | Stop Tinkpad and what it is running. `kill`, `close`, `quit` and `end` do the same |
| `tinkpad status` | Show whether it is running, and where |
| `tinkpad doctor` | Show which languages are installed, and how to install the others |

Every flag is in [docs/commands.md](docs/commands.md).

---

## 🔐 Security

A program that runs code must not take it from anyone else, so:

- Tinkpad only listens on this computer. Every request needs a key made new at each start, and requests from other websites or host names are refused.
- The link it prints holds a code that works once, not the key.
- The variables of the shell you open a project from go to that project's pads only, and are never written to disk.
- Nothing leaves your computer: no analytics, no update checks, no outside fonts or scripts.

**Tinkpad isn't a sandbox.** Your code can do anything you can do in a terminal. More in [docs/safety.md](docs/safety.md).

---

## 🛠️ Development

```bash
go build ./...
go test -race ./...
gofmt -l . && go vet ./...
```

The UI's source is in `internal/web/ui` (Preact + htm, built with Vite). After changing it, rebuild the embedded files and commit them:

```bash
go generate ./internal/web
```

Tests skip the languages you don't have. To run pads in real projects (this downloads Laravel and Django):

```bash
scripts/projects.sh /tmp/projects
TINKPAD_TEST_LARAVEL=/tmp/projects/shop TINKPAD_TEST_DJANGO=/tmp/projects/blog go test ./internal/runner
```

See [.github/copilot-instructions.md](.github/copilot-instructions.md) for the architecture and rules.

---

Made by [MLabs](https://opensource.mlabs.ng), the open-source side of [MLabs Technologies](https://mlabs.ng). MIT licensed.

Tinkpad isn't connected to Laravel, Django, Tinkerwell or the makers of the languages it runs.
