# Languages

Tinkpad runs your code with the program you have installed, in a process of its own. It adds a small script that shows the value of the last line and reports errors.

In every language:

- **The last line's value is shown**, if it has one. Declarations and loops show nothing.
- **Promises, futures and coroutines** on the last line are awaited.
- **Large values are shortened**: 100 items to a level, six levels deep, 20,000 characters to a text.
- **Errors printed to `stderr`** can show a little before or after what was printed to `stdout` at the same moment, because programs send the two separately.
- **There is no input.** Code that reads from the keyboard finds nothing there.
- **Each run starts fresh.** Nothing is left over from the run before.

## Which program is used

1. The one you chose: for the pad, else for its project, else for all pads.
2. For Python, the project's `.venv`, `venv` or `env`, then an active virtual environment.
3. The first on the `PATH` of the shell you opened the pad from. This is how nvm, pyenv, Herd and others are followed.

If you switch versions in a shell, run `tinkpad` again there.

### Choosing another version

Click the version at the top right of a pad. It lists the versions on this computer: those on the `PATH`, and those kept by Homebrew, Herd, nvm, fnm, Volta, pyenv, uv, asdf, mise, Flutter, fvm, Go and the usual installers. Choose one for this pad, for its project or for all pads, or type the path of another. Tinkpad doesn't install versions.

A Python that isn't the project's own virtual environment doesn't have the packages installed there.

### When the project asks for another version

Tinkpad doesn't switch versions by itself. If the project asks for another one than the program above, a note beside the project's name shows both, such as "This project asks for Node.js 26 (.nvmrc); running 24.22.3". The pad still runs. If you have a version that fits, a button beside the note uses it for the whole project.

These files in the project's folder are read. The first with a version Tinkpad can compare decides.

| Language | Files |
| :-- | :-- |
| Node.js | `.nvmrc`, `.node-version`, then `engines.node` in `package.json` |
| Python | `.python-version`, its first line |
| PHP | `php` under `require` in `composer.json` |

`3.11` means any 3.11, and `3.11.4` only that one. Names such as `lts/*` aren't compared.

Go is different: `go` and `toolchain` in `go.mod` name the oldest version that will do, and an older Go downloads a newer one by itself. The note says when that will happen.

## JavaScript and Node.js

Needs Node.js 16 or newer.

- `import` and `require` both work, at the top level, and so does `await`.
- TypeScript runs with Node.js 22.13 or newer. Node.js drops the types without checking them. `enum` and other parts that aren't only types don't work.
- Packages that can only be imported, not required, need Node.js 20.6 or newer.
- In a project, paths are relative to the project's folder: `import { total } from './src/cart.js'`.

## PHP

Needs PHP 7.4 or newer.

- `<?php` and the last semicolon are optional.
- `dump()` and `dd()` always work.
- Notices and warnings are shown, and the code goes on.
- With a `composer.json`, the project's autoloader is used.
- Deprecations raised while a project starts are left out, because they are about its packages and config and not about your code. Warnings and errors from there are shown.

## Laravel

The app is started as `php artisan tinker` would start it.

- `User` means `App\Models\User`, and facades need no `use`. A `use` you write yourself wins.
- A query that hasn't run yet is shown as its SQL. Add `->get()` or `->first()` to run it.
- Queries are listed beside the output with their values and time.

## Python

Needs Python 3.8 or newer. `await` works at the top level.

## Django

Django is set up with the settings that `manage.py` names, or `DJANGO_SETTINGS_MODULE` if your shell sets it.

- Every model is there under its own name. If two apps have a model with the same name, import the one you mean.
- The ORM works after an `await` too.
- Queries are listed beside the output.

## Dart

Needs Dart 3.0 or newer.

- `main()` is optional. If you write one, it runs as usual.
- `dart:async`, `dart:convert`, `dart:io` and `dart:math` are imported for you.
- In a project, `package:` imports work after `dart pub get`, and so do paths such as `import 'lib/cart.dart';`.
- A class shows its fields if it has a `toJson()`. Otherwise it shows its `toString()`.
- Dart compiles before it runs, so a run takes longer than in the others.
- In a Flutter project, code that uses `package:flutter` or `dart:ui` can't run, because it needs the Flutter engine. The rest of the project's code can.

## Go

Needs Go 1.21 or newer.

- `package main` and `main()` are optional. If you write a `main()`, the pad runs as it is.
- The standard library needs no `import`. `rand` means `math/rand` and `template` means `text/template`; import the other one if you want it.
- Variables of the pad and imports may be left unused.
- If the last line gives several values, each is shown. An `error` at the end is left out when it is `nil`, and shown as a warning when it isn't.
- A function sees a variable of the pad when you make it with `var` and its value doesn't come from another variable. One made with `:=` belongs to the lines around it, as in any Go function.
- In a project, the pad is a package of the project's module. It can import every package that `go.mod` knows, `internal` ones too. No file is added to the project.
- Outside a project, only the standard library is there.
- Go compiles before it runs, so a run takes longer than in the others, most of all the first. The time shown, and the time limit, are of your code alone.
