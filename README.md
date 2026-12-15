# pakava

`pakava` is a small terminal TUI for managing packages across the package managers on your system. One interface for whatever you have: `apt`, `apk`, `dnf`, `pacman`, `paru`, `yay`, `zypper`, `xbps`, `flatpak`, `snap`, `brew`, `nix`.

It shows what is installed, lets you search what is available, and can install/remove/update packages.


## Build

```sh
go build -o pakava .
```

## Run

```sh
./pakava            # browse installed
./pakava firefox    # open with query prefilled (press Enter to search)
```

## Keys (vim-style, nixava-like)

Two modes: **INPUT** (type filter/search) and **NORMAL** (navigate/act). `Esc` leaves INPUT, `/` or typing enters it.

| key | action |
|---|---|
| type | filter (installed) / edit query (search) |
| `Enter` | search (search mode) / detail (installed mode) |
| `Esc` | INPUT → NORMAL |
| `/` | focus input |
| `j/k` `g/G` | move / top / bottom |
| `Space` | detail |
| `Tab` / `Shift+Tab` | cycle source filter |
| `Ctrl+S` | toggle installed/search mode |
| `i` / `d` / `u` | install / remove / update selected |
| `r` | refresh/reload |
| `e` | edit `~/.config/pakava/config.toml` in `$EDITOR` (reloads on exit) |
| `c` | copy package name |
| `?` | help |
| `q` | quit |

## Config

Auto-created on first run:

```toml
# ~/.config/pakava/config.toml
[sources]
apt = true
apk = false
dnf = false
pacman = false
paru = false
yay = false
zypper = false
xbps = false
flatpak = false
snap = false
brew = false
nix = false

[elevator]
command = "sudo" # sudo, doas, or pkexec
```

Only managers that exist on `PATH` are used.


