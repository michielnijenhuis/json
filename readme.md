# Interactive JSON Viewer Guide & Keyboard Controls

## Installation

Download a pre-built binary from the [Releases](https://github.com/michielnijenhuis/json/releases) page—no Go installation required.

#### Install script

```bash
$ curl -fsSL https://raw.githubusercontent.com/michielnijenhuis/json/main/bin/install.sh | sh
```

#### Manually

Replace `<VERSION>`, `<OS>` (`linux` or `darwin`), and `<ARCH>` (`amd64` or `arm64`) with your target release and machine architecture:

```bash
VERSION="v1.1.0"
OS="darwin"
ARCH="arm64"

$ curl -fsSL "https://github.com/michielnijenhuis/json/releases/download/${VERSION}/json_${VERSION}_${OS}_${ARCH}.tar.gz" -o /tmp/json.tar.gz
$ tar -xzf /tmp/json.tar.gz -C /tmp
$ sudo install -m 0755 "/tmp/json" /usr/local/bin/json
$ rm -f /tmp/json.tar.gz "/tmp/json"
```

Verify the installation:

```bash
$ json --version
```

#### Windows (PowerShell)

Download the matching `.zip` archive (`windows_amd64` or `windows_arm64`) from the [Releases](https://github.com/michielnijenhuis/json/releases) page, extract `json.exe`, and add its folder to your `PATH`.

## Navigating Through the JSON

* **Move line by line:** Use `j` (or `Down`) to move down and `k` (or `Up`) to move up.
* **Jump by `<N>` rows:** Type any number before `j` or `k`—for example `5j` moves down 5 rows and `12k` moves up 12 rows.
* **Jump to top or bottom:** Press `g` (or `Home`) to jump to the first line, or `G` (or `End`) to jump to the last line.
* **Scroll with context (`ScrollOff`):** When `ScrollOff` is set (for example `10`), the view keeps up to 10 lines visible above and below your cursor as you move up or down.

#### Expanding and Collapsing Objects & Arrays

* **Toggle current container:** Place the cursor on an object or array line and press `Enter` or `Space` to collapse or expand it.
* **Close or open current container:** Press `h` to close an open container or `l` to open a collapsed one.
* **Toggle nested values only:** Press `z` to collapse or expand nested objects and arrays while keeping top-level keys or root items visible. Press `Z` to toggle sub-trees.
* **Collapse or expand everything:** Press `M` to collapse all objects and arrays, or `E` to expand the entire document.

#### Working with Truncated Strings & Horizontal Scrolling

* **Toggle string truncation:** Place the cursor on a key whose value is a string and press `t` to toggle truncation on or off.
* **Scroll horizontally:** When a string is truncated and wider than the truncation limit, use `Left` / `Right` or `[` / `]` to scroll horizontally (type a count first for larger steps, such as `3Right`).
* **Jump to start or end of a truncated string:** Press `0` (with no count prefix) to jump to the beginning of the string, or `$` to jump to the end.

#### Searching JSON

* **Start a search:** Press `/`, type your search term (matching keys or scalar values), and press `Enter` to jump to the first match. Collapsed parent containers open automatically when needed.
* **Cycle through matches:** Press `n` to jump to the next match, or `N` to jump to the previous match.

#### Line Numbers & Commands

* **Toggle line numbers:** Press `u` to toggle standard line numbers, or `r` to toggle relative line numbers.
* **Run Vim-style `:set` commands:** Press `:` to enter command mode and press `Enter` to run:
* `:set number` / `:set nonumber` (or `:set nu` / `:set nonu`)
* `:set relativenumber` / `:set norelativenumber` (or `:set rnu` / `:set nornu`)
* `:set scrolloff=<N>` / `:set noscrolloff` (or `:set so=<N>` / `:set noso`)
* `:q` to quit (or press `q` / `Ctrl+C` in normal mode).



#### Keyboard Cheat Sheet

| Action | Keys | Notes |
| --- | --- | --- |
| Move down / up | `j` / `k` or `Down` / `Up` | Prefix with digits for `<N>` rows (`5j`, `12k`) |
| Top / bottom | `g` / `G` or `Home` / `End` | Jumps to first / last visible line |
| Toggle container | `Enter` or `Space` | Collapses or expands object/array at cursor |
| Close / open container | `h` / `l` | Explicit collapse / expand on container |
| Nested collapse / expand | `z` / `Z` | Keeps top-level keys/items visible |
| All collapse / expand | `M` / `E` | Collapses or expands all containers |
| Toggle string truncation | `t` | Use when cursor is on a string key |
| Horizontal scroll | `Left` / `Right` or `[` / `]` | Prefix with digits for stepped scrolling |
| String start / end | `0` / `$` | `0` with no count prefix jumps to start |
| Search & cycle hits | `/` then `n` / `N` | Auto-expands ancestors to reveal match |
| Line / relative numbers | `u` / `r` | Also via `:set number` / `:set relativenumber` |
| Scroll offset command | `:set scrolloff=<N>` | Sets lines kept above/below cursor |
| Quit | `q`, `:q`, or `Ctrl+C` | Exits interactive viewer |