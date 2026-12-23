# Instructions for AI assistants working on Tinkpad

## Project overview

Tinkpad is a Go CLI with a web UI for trying out code: JavaScript, PHP, Python,
Dart and Go, alone or inside a project of theirs, Laravel or Django. It also
has a regex playground. It uses the languages people have installed. One daemon runs in the
background; `tinkpad` starts it or hands it another folder. See README.md and
docs/.

## Architecture

```
tinkpad-go/
├── cmd/                 # Cobra commands only: parse flags, call internal/, print
│   ├── root.go          # tinkpad [language]
│   ├── daemon.go        # stop, status, and the hidden command that is the daemon
│   ├── doctor.go        # which languages are installed
│   └── output.go        # emoji + color helpers (stderr)
├── internal/
│   ├── daemon/          # starting, finding and talking to the one daemon
│   ├── server/          # HTTP: key, one-time codes, Host and Origin checks, CSP, the API
│   ├── pads/            # pads, projects, runs, history, snippets, settings, and pages that follow
│   ├── runner/          # runs a pad and turns it into events (see below)
│   ├── snippets/        # snippets as files, read and written inside one folder only
│   ├── detect/          # what kind of project a folder is, and whether it looks live
│   ├── lang/            # the languages' programs, versions, what a project asks for, and install hints
│   ├── env/             # which environment variables reach which code
│   ├── state/           # the state folder: its lock and its files
│   ├── web/             # the embedded UI (dist/ built from ui/)
│   └── utils/           # atomic writes, opening the browser
├── scripts/projects.sh  # makes a Laravel and a Django project for the tests
└── main.go
```

`internal/runner` starts the language's program with a script from
`runner/scripts`. The script runs the pad, shows the last value, and reports
through marked lines in the output: a record separator, `TP`, a random mark and
one JSON object. `collector.go` splits those from what the pad printed. Dart
has no way to run loose statements, so `dart.go` turns a pad into a program and
maps its lines back. `go.go` does the same for Go with line comments the
compiler follows, builds it (laid over the project with `-overlay`), and then
runs it. The helper it is built with is `scripts/tinkpad.go.txt`, which isn't
named `.go` so that this module doesn't compile it.

Which program a pad uses is decided in `pads/programs.go`: the pad's choice,
the project's, the one for all pads, then the `PATH`. `lang/all.go` finds every
installed version. `pads.Run` asks `detect.LiveIn` at each run whether the
project looks live, and refuses until the person agreed.

A `regex` pad has no language (`Kind.Lang` is empty) and never runs. Its code
is JSON: pattern, flags, flavour, text and replacement. JavaScript patterns are
tried in a worker of the page, the others by `runner/regex.go`.

## Rules

- **It runs code, so nobody else may reach it.** Keep every check in
  `internal/server`: loopback listeners, the key on every API route, `Host`,
  `Origin` and `Sec-Fetch-Site`. The key never goes in a link, a log or an error.
- **Errors name the person's line**, never one Tinkpad added. Every script maps
  lines and columns back. Add a test with the line whenever you touch this.
- **Variables stay with their project.** The daemon runs with `env.Basic`. A
  shell's variables go to the pads of the project opened from it, in memory only.
- **One daemon.** The lock decides, not a process id or a port. Whatever is read
  from `daemon.json` may be stale until the lock is seen held.
- A stop ends the whole process tree: a process group on Unix, `taskkill /T` on Windows.
- The scripts run on the oldest versions in `lang.go`: Node.js 16, PHP 7.4,
  Python 3.8, Dart 3.0 and Go 1.21. No newer syntax. The Go helper keeps to
  Go 1.16, which a project's `go.mod` may ask for.
- The pad's names are its own. A script may not leave names behind that the pad
  could trip over.
- **Snippets of a project come from other people.** Read and write them through
  `os.Root`, and never run one by opening it.
- Tests never touch the user's folder: use `t.TempDir()` and `TINKPAD_HOME`.
- Status goes to **stderr**; stdout is for results.
- Files are written with `utils.WriteFileAtomic`.
- Keep dependencies few and pure Go (no cgo).

## Web UI

The UI (Preact + htm, built with Vite) lives in `internal/web/ui/` and is built
into `internal/web/dist/`, which is committed so `go build` needs no Node.
After changing it run `go generate ./internal/web` and commit `dist/`; CI fails
when they don't match. The build also runs `contrast.mjs`, which fails when a
colour is hard to read or an accent looks like a status colour.

`ui/src` modules: `api.js` (key, fetch, the stream), `state.js` (the one state
object `S`, `draw()`, everything a click does), `editor.js` (CodeMirror),
`output.js` (text, values, errors, queries), `start.js` (a pad without a
language), `dialogs.js` (settings, versions, history, snippets, menus,
toast), `regex.js` with `regex-worker.js` and `regex-code.js` (the playground),
`split.js`, `lib.js` (htm,
icons, badges) and `main.js` (tabs, layout, keys). The daemon is the source of
truth: change something by calling the API, and let the stream bring it back.
The CSP forbids inline styles in HTML strings; set `style` through Preact.

## Coding standards

- `gofmt`, `go vet`, idiomatic Go; wrap errors with `fmt.Errorf("context: %w", err)`.
- Tests: `go test -race ./...`. Languages that aren't installed are skipped,
  unless `TINKPAD_TEST_LANGS=node,php,python,dart,go` names them.
  `TINKPAD_TEST_LARAVEL` and `TINKPAD_TEST_DJANGO` name real projects, and
  `TINKPAD_TEST_NODE` (or `_PHP`, `_PYTHON`, `_DART`, `_GO`) another program.
- Update README.md, docs/ and CHANGELOG.md with user-visible changes.
