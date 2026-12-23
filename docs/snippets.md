# Snippets

Save a pad you want to have again with the bookmark above the code. `Alt+S` (`Option+S` on a Mac) opens the list.

## Where they are kept

| Choice | Where | Who sees it |
| :-- | :-- | :-- |
| **In the project** | `.tinkpad/` in the project's folder | Everyone who has the project, once you commit it |
| **Only for me** | `snippets/` in [Tinkpad's folder](commands.md#where-things-are-kept) | You, in every project |

A snippet is a plain file with the code in it, so you can read, review and edit it without Tinkpad. Its name says what it is:

| File | Opens as |
| :-- | :-- |
| `name.js` | Node.js in a Node.js project, else JavaScript |
| `name.php`, `name.laravel.php` | PHP, Laravel |
| `name.py`, `name.django.py` | Python, Django |
| `name.dart` | Dart |
| `name.go` | Go |
| `name.regex.json` | [The regex playground](regex.md) |

You can add such files by hand. Tinkpad adds `<?php` to the PHP ones for your editor, and leaves it out in the pad.

## Good to know

- Opening a snippet puts it in a pad. It doesn't run until you press Run, so look at one from somebody else first.
- A Laravel or Django snippet opened outside such a project becomes a plain PHP or Python pad.
- To keep the project's snippets to yourself, add `.tinkpad/` to `.gitignore`, or save them for you only.
