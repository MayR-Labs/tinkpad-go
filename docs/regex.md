# The regex playground

`tinkpad regex` opens it, or choose Regex for a new pad. Type a pattern and a text: the matches are marked as you type, with their groups beside them.

## Flavours

Patterns differ between languages, so each is tried by the language itself.

| Flavour | Tried by |
| :-- | :-- |
| **JavaScript** | Your browser |
| **PHP** | `preg_match_all` in your PHP |
| **Python** | `re` in your Python |
| **Go** | `regexp`, as in Go. You don't need Go for it. |

PHP and Python are the versions your pads without a project use. The version is shown beside the flavours. Dart isn't there: its patterns are JavaScript's.

## What it does

- **Flags** are buttons beside the pattern. Point at one to see what it does.
- **Replace the matches** shows the text after a replacement, written as the flavour writes it (`$1`, `\1`, `\g<name>`, `${name}`).
- **Open as code** puts the pattern in a pad of that language, quoted the right way.
- The bookmark saves it as a [snippet](snippets.md), in a file that ends with `.regex.json`.

## Limits

- A pattern that takes longer than 2 seconds in the browser, or 3 in PHP or Python, is stopped. Such a pattern can also hang your app, so change it before you use it.
- The first 1,000 matches are found and the first 200 listed.
- The places beside the matches count as JavaScript does. An emoji is often two.
