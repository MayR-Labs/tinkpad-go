# Safety

## Your code runs for real

Tinkpad isn't a sandbox. Code in a pad can do what you can do in a terminal: read and delete files, use the network, change the project's database. Only run code you understand.

- When a Laravel project's `.env` says `APP_ENV=production`, the pad is marked, and Tinkpad asks before the first run. Other kinds of project aren't checked.
- There is no undo for what your code changed. In a database you can wrap a try in a transaction and roll it back.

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

Your pads, the code of the last 200 runs, the list of projects and your settings, in a [folder only you can read](commands.md#where-things-are-kept). Output isn't kept. You can delete the history, or parts of it, in the history panel.
