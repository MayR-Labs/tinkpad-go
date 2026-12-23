# Safety

## Your code runs for real

Tinkpad isn't a sandbox. Code in a pad can do what you can do in a terminal: read and delete files, use the network, change the project's database. Only run code you understand.

- Tinkpad marks a project that looks live, and asks before the first run in it. It looks at the project's settings at every run, in every language. The next section says what it looks for.
- There is no undo for what your code changed. In a database you can wrap a try in a transaction and roll it back.

## Projects that look live

A project is marked **production** when one of these holds:

- `.env`, `.env.local` or the shell you opened the project from sets `APP_ENV`, `NODE_ENV`, `GO_ENV`, `DJANGO_ENV`, `FLASK_ENV`, `ENVIRONMENT`, `ENV` or a similar name to `production`, `prod` or `live`.
- Django's settings module is called `production`, `prod` or `live`, or it has `DEBUG = False`.

It is marked **remote database** when `DB_HOST`, `DATABASE_URL`, `PGHOST`, `MONGODB_URI`, `REDIS_URL` or a similar name points to another computer, or Django's settings name one as `HOST`. `localhost`, names without a dot such as `mysql`, and names that end in `.local`, `.localhost` or `.test` count as this computer.

The shell's variables win over the files, as they do for the project itself. Once you agree, Tinkpad doesn't ask again until you reload the page or the reason changes.

This is a help, not a guard. A project can keep its settings where Tinkpad doesn't look, and an address in your code isn't noticed.

## Stopping

- The stop button, `Cmd/Ctrl+.` and `tinkpad stop` end the code and the programs it started.
- Code is stopped after one minute, unless you choose another limit, or none, in Settings.
- Code that prints more than 5 MB is stopped.

## Who can reach it

- Tinkpad listens on this computer only (`127.0.0.1` and `::1`).
- Every request needs a key, made new each time Tinkpad starts. The browser tab keeps it until you close the tab.
- The link in your terminal holds a code that works once and for ten minutes. It is swapped for the key, so an old link in your browser's history opens nothing.
- Requests that come from another website, or under another host name, are refused, even with the key.
- The page loads nothing from outside, and its content policy allows no other scripts.

Other programs running as you can read Tinkpad's files, as they can read all of yours. Tinkpad doesn't protect you from those.

## Environment variables

Tinkpad stays running after you close the shell that started it, so it is careful with that shell's variables:

- A project's pads get the variables of the shell you last opened that project from.
- Other projects don't get them, and neither do pads without a project. Those get only what programs need to run, such as `PATH` and `HOME`.
- They are kept in memory. After a restart, a project has only those basics until you run `tinkpad` in it again. Its own `.env` file works as always.

## What is kept on disk

Your pads, the last 200 runs with their code and output, the list of projects and your settings, in a [folder only you can read](commands.md#where-things-are-kept).

- Output can hold private data, such as rows of a database. Up to 256 KB of each run is kept. Turn off **Keep output in the history** in Settings to keep none, which also deletes what was kept.
- You can delete the history, or parts of it, in the history panel. The output goes with it.
