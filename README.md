# oni

A terminal anime streaming client written in Go, inspired by [jerry](https://github.com/justchokingaround/jerry).

| ![Base](./assets/base.png)               | ![Main Menu](./assets/main-menu.png)           |
|------------------------------------------|------------------------------------------------|
| ![Search List](./assets/search-list.png) | ![Episode Select](./assets/episode-select.png) |

## Features

- TUI built with Bubble Tea
- Providers: miruro (default), allanime, yugen, hdrezka
- AniList sync (progress, score, status), with an incognito mode to skip it
- Players: mpv, vlc, iina
- Watch history and resume
- Optional Discord Rich Presence

## Install

```bash
go install github.com/pranshuj73/oni@latest
```

Or build from source:

```bash
git clone https://github.com/pranshuj73/oni.git
cd oni && go build
```

## Usage

```bash
oni                    # start
oni -e                 # edit config
oni -q 720             # set quality
oni -w allanime        # set provider
oni --sub-or-dub dub   # sub or dub
oni -d                 # enable Discord presence
oni -h                 # help
```

On first run you'll be asked for an AniList token from
`https://anilist.co/api/v2/oauth/authorize?client_id=32038&response_type=token`.
It's saved to `~/.local/share/jerry/anilist_token.txt`.

### Keys

| Key               | Action                       |
|-------------------|------------------------------|
| `j/k`, `↑/↓`      | navigate                     |
| `h/l`, `←/→`      | switch tabs (anime list)     |
| `Enter`           | select                       |
| `i`               | toggle incognito (main menu) |
| `r`               | refresh list                 |
| `s`               | save (config editor)         |
| `Backspace`       | back                         |
| `Esc`             | main menu                    |
| `q`               | quit                         |

## Configuration

Config lives at `~/.oni/config.ini`. Edit it directly or with `oni -e`.

```ini
[player]
player = mpv              ; mpv, vlc, iina
player_arguments =

[provider]
provider = miruro         ; miruro, allanime, yugen, hdrezka
download_dir =
quality = 1080

[anilist]
no_anilist = false
score_on_completion = false

[ui]
use_external_menu = false
image_preview = false
json_output = false

[playback]
sub_or_dub = sub
subs_language = english

[discord]
discord_presence = false

[advanced]
show_adult_content = false
```

## Acknowledgements

[jerry](https://github.com/justchokingaround/jerry), [ani-cli](https://github.com/pystardust/ani-cli) (miruro provider logic), [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lipgloss](https://github.com/charmbracelet/lipgloss), [rich-go](https://github.com/hugolgst/rich-go), [AniList](https://anilist.co/).

## License

[MIT](./LICENSE)
