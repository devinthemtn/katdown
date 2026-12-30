# Changelog

## Unreleased

### Changed

- The Linux and Windows binaries are about 5 MB (20%) smaller: the bundled frontend is stored compressed, without the duplicate font formats and second copy of KaTeX it used to carry.

### Fixed

- `katdown-win` no longer reports an error now and then when katdown exits right away.

## 2.11.0 — 2026-12-23

### Added

- katdown can update itself: `:update`, or **Check for updates** in the `?` help, looks for a newer release, shows its notes, and downloads, verifies and installs it if you want, reopening the file you were reading. It only looks when you ask.
- `katdown -checkupdate` says whether a newer version has been released.

## 2.10.1 — 2026-12-23

### Fixed

Data loss:

- Installing the Windows build from WSL removed other apps from Windows' per-user "Open with" list for `.md` and `.markdown` files.
- The Windows uninstaller deleted everything in the install folder, even if katdown was installed into a folder with other files. It now deletes only its own.
- On Linux, an editor opened with `e` could be killed, losing unsaved text, if katdown was closed first.
- `-updateconfig` replaced a symlinked `config.toml` with a regular file instead of updating the file it points to.

Documents:

- A line starting with `$$` but never closed turned the rest of the document into one formula.
- Files starting with a UTF-8 byte order mark lost their first heading or front matter.
- Images imported in `.svx` files were missing if the path had a space in it, and always on Windows.
- Headings with math showed garbled text in the table of contents and `:heading`.
- With `-html`, `srcset` images outside the document's folder didn't load.
- Live reload didn't notice changes when the open file is a symlink into another folder.

Links and history:

- Clicking a link in a Mermaid diagram, or middle-clicking any link, replaced the document with the webpage. Both now open the browser.
- Links to headings such as "Code Style" and "Content", whose ids katdown used itself, and to `<a name="…">` anchors did nothing.
- If the window ended up on a local file, there were no **← Back** and **↩ Document** buttons.
- Pressing `H` or `L` twice quickly mixed up the history.
- Saving a file while it was still loading could lose the heading or position it was opened at.

Files, search and settings:

- `:e` and `:recent` couldn't open files with `#` or `%` in their path.
- Opening a folder replaced the document with an error; now it is refused with a message.
- `Enter` pressed quickly after typing in the `:` window could discard what was typed.
- Search marked the wrong letters in text containing `İ`.
- A setting with the wrong type in `config.toml` reset every setting; now only that one uses its default.
- `editor.command` and `$VISUAL` can use quotes, `~/` and `VAR=value`; on Windows, paths with spaces work.
- `katdown-win` says so when a file doesn't exist, instead of doing nothing.

## 2.10.0 — 2026-12-23

### Added

- Mermaid diagrams can be enlarged: double-click one, or click the button in its top-right corner, to open it full-window. Zoom with the wheel or `+` / `-`, move by dragging or with `h` `j` `k` `l`, and press `Esc` or **← Back** to return.

## 2.9.1 — 2026-12-13

### Security

- With `-html`, a document's JavaScript can no longer read hidden files (`.env`, `.ssh/…`) next to it, or files outside its folder through a symlink. Images in hidden folders such as `.github/` still show.
- Opening a link in the browser only accepts `http`, `https` and `mailto` links, even when a document's JavaScript asks for something else. Before, under WSL, a local path would have been handed to `explorer.exe`, which runs programs.
- Updated DOMPurify (used by Mermaid) for GHSA-qm7q-q8h9-jg8q and GHSA-hrxw-jjj6-2g2j.

### Fixed

- Saving quickly several times in a row could leave an older version of the file on screen.
- A document that fails to load shows the error instead of staying blank.
- With `-html`, typing in a form field in the document no longer scrolls, quits (`q`) or goes back a file (`Backspace`).
- A link to an anchor with a stray `%` (`#100%`) no longer throws.
- A long paragraph with many unmatched `$` signs rendered in quadratic time (seconds on large files, on every save); it's now linear.
- Two katdown windows saving the recent files list at the same moment could clash over the same temporary file.

## 2.9.0 — 2026-12-12

### Added

- `Backspace` goes back to the previous file, like `H`.
- If the window ends up on a webpage, for example after a link is dragged onto it or followed inside an `-html` iframe, two small buttons appear in its top-right corner: **← Back** (one page back, or `Backspace` / `H`) and **↩ Document** (back to the document, or `Esc`). `H` / `L` history survives the trip.

### Changed

- The `?` help is split into sections (Scrolling, Headings, Search, Files, View, App), shown as cards side by side.

## 2.8.3 — 2026-12-04

### Changed

- Highlighting marks `{single braces}` again, as before 2.8.2; `\{x}` skips one. If you changed `[highlight] patterns` in your `config.toml` for 2.8.2, set it back to `'\{[^{}]+\}'`.

## 2.8.2 — 2026-12-04

### Changed

- Highlighting now marks `{{double braces}}` instead of `{single braces}`, so ordinary braces in text are left alone. `\{{x}}` skips one. If your `config.toml` sets `[highlight] patterns`, replace `'\{[^{}]+\}'` with `'\{\{[^{}]+\}\}'` to get this.

## 2.8.1 — 2026-11-30

### Added

- Highlight groups: each `[highlight.<name>]` table in `config.toml` has its own `patterns` and `color`, so different kinds of text can be highlighted in different colors. A group without a color uses the `[highlight]` one.

### Changed

- `@tags` are now light blue, in a built-in `[highlight.tags]` group. Set its `color` to change it, or `patterns = []` to turn tags off. If you added the `@tag` pattern to `[highlight] patterns` for 2.8.0, remove it again, or tags stay the `[highlight]` color.

## 2.8.0 — 2026-11-30

### Added

- `@tags` such as `@alice` or `@needs-review` are highlighted by default, like `{placeholders}`. An `@` right after a letter or digit, as in an email address, doesn't count, and `\@x` skips one. If your `config.toml` sets `[highlight] patterns`, add `'\B@\w+(?:-\w+)*'` to it to get this.
- `r` reloads the file and settings, like `Ctrl-r`. The README already listed it, but only `Ctrl-r` and `:reload` worked.

## 2.7.0 — 2026-11-25

### Added

- Callouts: a blockquote starting with `[!NOTE]`, `[!TIP]`, `[!IMPORTANT]`, `[!WARNING]` or `[!CAUTION]` shows as a coloured box with an icon and title, like on GitHub. Text after the marker sets the title. Add your own types, or restyle these, with `[callouts.<type>]` in `config.toml` (`color`, `icon`, `title`).
- The Windows installer asks whether to add katdown to your `PATH`, so you can run `katdown notes.md` from a terminal. Uninstalling removes it again. Silent installs (`/S`) leave `PATH` alone.
- `task install-windows` (and `task install` in WSL) also checks whether katdown is on the Windows `PATH` and asks to add it. Answer up front with `WIN_PATH=true` or `WIN_PATH=false`.

## 2.1.2 — 2026-11-23

### Added

- `-scripts` flag: like `-html`, and also runs the document's `<script>` tags, for that session only. The window title shows "⚠ scripts enabled" while it's on.
- mdsvex (`.svx`) files: Svelte `<script>` blocks are hidden, and images imported in them (`import pic from '$lib/…'`, used as `src={pic}`) show. `.svx` files are listed in the file dialog and `:e` completion, and `.svx` links open in katdown.

## 2.1.0 — 2026-11-22

### Fixed

- Local images outside the document's folder now show, such as `![](../assets/pic.png)`, as do absolute paths, `~/` paths and `file://` URLs. This also applies to `<video>` and `<audio>`. Only image, video and audio files are served from outside the document's folder.

### Changed

- In WSL, `task install` also installs the Windows build (`install-windows`). Skip it with `task install WINDOWS=false`.

## 2.0.0 — 2026-11-21

### Upgrading from 1.x

- katdown now uses Wails v3 and builds with [Task](https://taskfile.dev) instead of `make`. Install the Wails CLI with `go install -tags gtk3 github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0`, then run `wails3 task install` (or `task install`). See [Install](README.md#install).
- Raw HTML in documents is no longer dropped: it is sanitized, so tags such as `<details>`, `<kbd>` and `<img width=…>` now show up. Scripts, styles and event handlers are still removed.
- Run `katdown -updateconfig` to add the new settings (`[html]`, `[toc]`) to your `config.toml` as comments.

### Added

- `:` command window with completion for commands, files, headings, recent files and settings: `:e`, `:recent`, `:h`, `:set`, `:zoom`, `:config`, `:style` and more. See [Commands](README.md#commands).
- Table of contents as a sidebar: `style = "sidebar"` under `[toc]`, or `:set toc=sidebar`.
- `H` / `L` to go back and forward between files, and `.md` links follow their `#anchor`.
- YAML front matter is shown as a collapsed table.
- `-html` flag and `unsafe` setting under `[html]` to keep raw HTML unsanitized, for files you trust.
- `-version` flag.
- `katDown` alias installed alongside `katdown`.
- Per-user Windows installer: `task build-win-installer`.
- MIT license.

### Changed

- The help overlay lists `f` and the `Ctrl-` scroll keys.
- mermaid 12.3, KaTeX 0.19.

### Development

- Frontend tests with Vitest; `task test` runs both the Go and frontend tests (`test:go`, `test:frontend`).
- More Go tests for serving local files, resolving links and loading documents.
- GitHub Actions runs the tests and builds on every push and pull request.

## 1.2.0 — 2026-10-30

- `Ctrl-+` / `Ctrl--` / `Ctrl-0` change the text size for the session.

## 1.1.0 — 2026-10-30

- App icon, Linux window icon and `.desktop` entry.
- `katdown-win` runs the Windows build from the WSL shell.
- An error is shown when the editor exits right away.

## 1.0.0 — 2026-10-29

- First release.
