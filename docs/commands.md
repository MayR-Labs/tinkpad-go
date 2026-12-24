# Commands

## `tinkpad [language]`

Opens a pad. It starts Tinkpad in the background if it isn't running, and otherwise adds the pad to the one that is.

- Without a language, it opens a pad for the project in this folder (or a folder above it). With no project, the pad asks for a language.
- With one, it opens a pad for that language, inside the project when the project uses it.

Languages: `javascript` (`js`), `php`, `python` (`py`), `dart`, `go`, and inside a project `laravel`, `django` and `node`. `regex` opens [the regex playground](regex.md).

| Flag | |
| :-- | :-- |
| `-C`, `--dir <folder>` | Use this folder instead of the one you are in |
| `--plain` | Leave the folder's project out |
| `-w`, `--window` | Open a browser tab, even if Tinkpad is open already or is an app |
| `--no-open` | Print the link and leave the browser alone. This is also what happens when `CI` is set |
| `-p`, `--port <number>` | The port to try first when Tinkpad starts. The default is 4070, or the one in Settings. If it is taken, Tinkpad uses the next free one |

When Tinkpad is already open in a browser tab, the pad appears there. That tab's title flashes if you are looking at something else.

On a Mac with the Tinkpad app, the pad opens in the app instead.

## `tinkpad app`

Makes Tinkpad an app on this Mac and opens it. See [the README](../README.md#as-an-app-on-a-mac).

| Flag | |
| :-- | :-- |
| `--no-open` | Make the app without opening it |
| `--remove` | Delete the app. Your pads are kept |

Until there is an app, Tinkpad asks after a command if you want it. Answer `v` for never. It doesn't ask in scripts, over SSH, or when `CI` or `TINKPAD_HOME` is set.

In the app, `Cmd+T` opens a pad, `Cmd+W` closes it and `Shift+Cmd+T` brings it back. It takes the `PATH` and other variables from your login shell when it starts Tinkpad, so it finds the same programs as your terminal. You may move the app to the Applications folder of the whole computer.

## `tinkpad stop`

Stops Tinkpad and any code it is still running. Your pads are kept. `kill`, `close`, `quit` and `end` do the same.

## `tinkpad status`

Shows the address, the number of pads and projects, and where the log is. `--json` prints it for scripts:

```bash
tinkpad status --json
```

## `tinkpad doctor`

Lists Node.js, PHP, Python, Dart and Go: the version, where it is, or the command to install it.

## `tinkpad completion <shell>`

Prints completion for bash, zsh, fish or PowerShell.

## Where things are kept

| System | Folder |
| :-- | :-- |
| macOS | `~/Library/Application Support/tinkpad` |
| Linux | `~/.config/tinkpad`, or in `$XDG_CONFIG_HOME` |
| Windows | `%AppData%\tinkpad` |

It holds the pads, the history with its output, your own [snippets](snippets.md), the settings and the log, readable only by you. Set `TINKPAD_HOME` to use another folder. To forget everything, stop Tinkpad and delete the folder.
