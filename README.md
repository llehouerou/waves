<h1 align="center">Waves</h1>

<p align="center">
  A terminal music player that also gets the music: it lists new releases, downloads them from Soulseek, tags them with MusicBrainz, imports them into your library and plays them.
</p>

<p align="center">
  <a href="https://github.com/llehouerou/waves/actions/workflows/ci.yaml"><img src="https://github.com/llehouerou/waves/actions/workflows/ci.yaml/badge.svg?branch=main" alt="CI"></a>
</p>

<p align="center">
  <a href="https://github.com/llehouerou/waves/releases">Releases</a> ·
  <a href="https://search.nixos.org/packages?channel=unstable&query=waves">nixpkgs</a> ·
  <a href="https://aur.archlinux.org/packages/waves-bin">AUR</a> ·
  <a href="https://github.com/llehouerou/waves/blob/main/LICENSE">GPL-3.0</a>
</p>

<p align="center">
  <img src="assets/demo.gif" alt="Waves terminal music player demo" width="800">
</p>

> **Note:** This project is in active development. Some features may be incomplete.

## From a new release to your queue

Waves does in one keyboard-driven program the jobs usually split between a release tracker and downloader (such as Lidarr), a tagger (such as beets or Picard) and a player:

1. **Find**: `f n` lists the recent and upcoming albums of the artists in your library, and of artists Last.fm considers close to them.
2. **Download**: `Enter` on one of them, or `f d` to look up any album on MusicBrainz, then download it from Soulseek through [slskd](https://github.com/slskd/slskd), among results filtered by format and track count.
3. **Tag and import**: `i` on a finished download tags it from its MusicBrainz release, renames it with a Picard-compatible pattern, fetches its cover and adds it to the library.
4. **Play**: library, playlists and a persistent queue, with Last.fm scrobbling, lyrics, and a radio mode that keeps the queue filled with tracks of your library by similar artists.

Each step is optional. Downloads need a running slskd; scrobbling, radio mode and releases by similar artists need a Last.fm API key. With neither, waves is a player for the music you already have.

It runs on Linux, with builds for macOS and Windows: see [Platforms](#platforms).

## Features
- **Library Browser**: Browse music by Artist > Album > Track hierarchy
- **File Browser**: Navigate filesystem with file/folder deletion
- **Playlists**: Create, organize, and manage playlists with folder hierarchy
- **Favorites**: Quick-access playlist with heart icon display
- **Playing Queue**: Persistent queue with multi-selection, reordering, and undo/redo
- **Audio Playback**: MP3, FLAC, OPUS/OGG, and M4A/AAC support with seeking
- **Album Art**: Display album art in expanded player bar, auto-fetch during import
- **Full-Text Search**: SQLite FTS5 search across library, files, and playlists
- **Download Manager**: Search and download from Soulseek via slskd integration
- **New Releases**: Recent and upcoming albums from your library's artists and lookalikes, one keypress from download
- **Import System**: MusicBrainz tagging, file renaming, and library integration
- **Last.fm Scrobbling**: Track your listening history with offline queue support
- **Radio Mode**: Endless playback with Last.fm similar artists and intelligent track selection
- **Lyrics**: Lyrics that follow playback, from a `.lrc` file next to the track or from lrclib
- **Export**: Copy music from the library or the queue to a removable device or a folder
- **Media Keys**: MPRIS support for media keys and desktop widgets (Linux, FreeBSD)
- **Desktop Notifications**: Optional notifications for track changes and finished imports (Linux, FreeBSD)
- **Mouse Support**: Click to navigate, select tracks, and control playback; scroll lists and popups with the wheel
- **State Persistence**: Queue and navigation saved between sessions

## Platforms

| Platform | Release build | Status |
|----------|---------------|--------|
| Linux x86_64 | `tar.gz`, `.deb`, `.rpm` | Developed on Linux; CI and the tests run there |
| macOS (Intel and Apple silicon) | `tar.gz` | Built at each release, not run in CI |
| Windows x86_64 | `zip` | Built at each release, not run in CI |
| FreeBSD | none | [Third-party port](#third-party-packages) |

The macOS and Windows binaries are cross-compiled from the same code at each release. Nothing runs them before they are published, so expect rough edges and please [report](https://github.com/llehouerou/waves/issues) what you find.

What depends on the platform:

- **Media keys (MPRIS) and desktop notifications** go through D-Bus and are built on Linux and FreeBSD only. On macOS and Windows, `[notifications]` has no effect.
- **Export to a removable device**: devices are detected on Linux only. Export to a folder is offered on every platform.
- **Audio**: on Linux, waves tries PulseAudio first (including PipeWire's `pipewire-pulse` service), then falls back to ALSA. The fallback needs `libasound.so.2` (`libasound2` or `libasound2t64` on Debian/Ubuntu, `libasound2` on openSUSE, `alsa-lib` on Fedora and Arch). The macOS and Windows builds need no extra library.

The configuration file is `.config/waves/config.toml` in your home directory on every platform (`%USERPROFILE%` on Windows).

## Installation

### Release binaries

Each [release](https://github.com/llehouerou/waves/releases) has an archive for Linux (`linux_amd64.tar.gz`), macOS (`darwin_amd64.tar.gz`, `darwin_arm64.tar.gz`) and Windows (`windows_amd64.zip`), with a `checksums.txt`. Extract it and put `waves` (`waves.exe` on Windows) in your `PATH`. The binaries are not code-signed or notarized.

### Debian / Ubuntu

Download the `.deb` from the [releases](https://github.com/llehouerou/waves/releases), then:

```bash
sudo apt install ./waves_*_linux_amd64.deb
```

### Fedora / openSUSE

Download the `.rpm` from the [releases](https://github.com/llehouerou/waves/releases). It is unsigned:

```bash
sudo dnf install ./waves_*_linux_amd64.rpm                      # Fedora
sudo zypper --no-gpg-checks install ./waves_*_linux_amd64.rpm   # openSUSE
```

### Nix

Available in [nixpkgs unstable](https://search.nixos.org/packages?query=waves):

```bash
# Try without installing
nix run nixpkgs#waves

# Install (flake-based)
nix profile install nixpkgs#waves
```

On NixOS, add `waves` to `environment.systemPackages`.

You can also run directly from the repository for the latest development version:

```bash
nix run github:llehouerou/waves
```

### Arch Linux (AUR)

```bash
yay -S waves-bin
```

### Third-party packages

These are maintained by others, not by this project, and may lag behind a release:

- **FreeBSD**: the [`audio/waves`](https://www.freshports.org/audio/waves/) port, `pkg install waves`
- **Windows (Scoop)**: the [`hoilc/scoop-lemon`](https://github.com/hoilc/scoop-lemon) bucket:

  ```
  scoop bucket add lemon https://github.com/hoilc/scoop-lemon
  scoop install lemon/waves
  ```

### From Source

```bash
go install github.com/llehouerou/waves@latest
```

Requires Go 1.26 or later. Linux builds no longer need ALSA development headers. See [Platforms](#platforms) for playback requirements.

## Development

```bash
git clone https://github.com/llehouerou/waves.git
cd waves
make install-hooks  # Install git pre-commit hook
make run            # Run the app
```

### Linux audio smoke test

With `ffmpeg` installed, run each check in a terminal at low volume. Replace `./result/bin/waves` with the binary under test if you don't use Nix.

```bash
nix build
bash scripts/test-audio.sh pulse ./result/bin/waves
bash scripts/test-audio.sh alsa ./result/bin/waves
```

Each run uses a temporary home and two generated FLAC tracks. Press `F2`, select the `tracks` folder and press `Enter`. Check that `Space` pauses and resumes, `M` mutes and unmutes, and the low tone (44.1 kHz) changes to a higher tone (48 kHz) without a stall or distortion. Quit with `q` between runs.

`pulse` disables the ALSA fallback for this run. `alsa` points waves at a nonexistent PulseAudio socket. Run it on a machine with a working ALSA output that doesn't depend on PulseAudio or have the device locked by another sound server.

## Controls

Press `?` at any time to show the keybinding help popup. In it, `/` filters the list by description or key, and `esc` clears the filter.

The letter shortcuts also work on a Russian (ЙЦУКЕН) keyboard layout, by key position.

### Global

| Key | Action |
|-----|--------|
| `q` / `ctrl+c` | Quit |
| `Tab` | Switch focus (navigator / queue) |
| `p` | Toggle queue panel |
| `?` | Show help |
| `ctrl+z` | Undo the last queue edit |
| `ctrl+y` | Redo the last undone queue edit |

### View Switching

| Key | Action |
|-----|--------|
| `F1` | Library view |
| `F2` | File browser view |
| `F3` | Playlists view |
| `F4` | Downloads view |
| `Ctrl+Right` / `Ctrl+Left` | Next/previous view |

### F-Sequence Commands

| Key | Action |
|-----|--------|
| `f` `f` | Deep search |
| `f` `r` | Refresh library (incremental) |
| `f` `R` | Full rescan library |
| `f` `p` | Library sources manager |
| `f` `d` | Download from Soulseek |
| `f` `l` | Last.fm settings |
| `f` `n` | New releases list |
| `f` `y` | Show lyrics |

### Playback

| Key | Action |
|-----|--------|
| `Space` | Play/pause |
| `s` | Stop |
| `v` | Toggle player display |
| `R` | Cycle repeat mode (off/all/one/radio) |
| `S` | Toggle shuffle |
| `+`, `=` / `-` | Volume up/down one step: a tenth of the current level, at least 1% |
| `M` | Toggle mute |
| `Shift+Left/Right` | Seek -/+5 seconds |
| `Alt+Shift+Left/Right`, `Alt+Left/Right` | Seek -/+15 seconds |
| `PgDown` / `PgUp` | Next/previous track |
| `Home` / `End` | First/last track |

Repeat one replays a track that ends by itself; `PgDown` and the media keys still
move on.

### Navigator

| Key | Action |
|-----|--------|
| `h` `j` `k` `l` / Arrows | Navigate |
| `Enter` | Play (replace queue) |
| `a` | Add to queue |
| `g` / `G` | First/last item |
| `ctrl+d` / `ctrl+u` | Half page down/up |
| `/` | Search current items |

### Library (F1 view)

| Key | Action |
|-----|--------|
| `d` | Delete track |
| `F` | Toggle favorite |
| `V` | Toggle album view |
| `ctrl+a` | Add to playlist |
| `t` | Retag album |
| `e` | Export to a device or a folder |
| `i` | Similar artists |

### Album View Options

| Key | Action |
|-----|--------|
| `o` `g` | Album grouping |
| `o` `s` | Album sorting |
| `o` `p` | Album presets |

### File Browser (F2 view)

| Key | Action |
|-----|--------|
| `d` | Delete file/folder |

### Playlists (F3 view)

| Key | Action |
|-----|--------|
| `n` | Create new playlist |
| `N` | Create new folder |
| `ctrl+r` | Rename playlist/folder |
| `ctrl+d` | Delete playlist/folder |

### Playlist Track Editing

| Key | Action |
|-----|--------|
| `d` | Remove track |
| `J` / `K` | Move track down/up |

### Downloads (F4 view)

| Key | Action |
|-----|--------|
| `Enter` | Expand/collapse files |
| `i` | Import download |
| `d` | Delete download |
| `ctrl+r` | Retry failed files |
| `D` | Clear completed |
| `r` | Refresh from slskd |
| `j` / `k` (or `Down` / `Up`) | Move the cursor down/up |
| `g` / `G` | First/last item |
| `ctrl+d` / `ctrl+u` | Half page down/up |

### Queue Panel

| Key | Action |
|-----|--------|
| `x` | Toggle selection |
| `d` / `Delete` | Delete selected |
| `D` | Keep only the selected tracks |
| `c` | Clear except playing |
| `J` / `K` (or `Shift+Down` / `Shift+Up`) | Move selected down/up |
| `F` | Toggle favorite |
| `ctrl+a` | Add to playlist |
| `e` | Export to a device or a folder |
| `Enter` | Play track |
| `Esc` | Clear selection; with nothing selected, back to the navigator |
| `L` | Locate in navigator |
| `/` | Search the items of the navigator's view (not in the Downloads view) |
| `j` / `k` (or `Down` / `Up`) | Move the cursor down/up |
| `g` / `G` | First/last item |
| `ctrl+d` / `ctrl+u` | Half page down/up |

## Configuration

Copy `config.example.toml` to `~/.config/waves/config.toml` or `./config.toml`.

```toml
# Default folder to open on startup (supports ~)
default_folder = "~/Music"

# Icon style: "nerd" (Nerd Font), "unicode" (emoji), "none" (text)
icons = "nerd"

# slskd integration for downloading music from Soulseek
[slskd]
url = "http://localhost:5030"
apikey = "your-api-key-here"
completed_path = "~/downloads/complete"  # For disk verification and importing

[slskd.filters]
format = "both"       # "both", "lossless", or "lossy"
no_slot = true        # Filter out users with no free upload slot
track_count = true    # Filter results with fewer tracks than expected

[musicbrainz]
albums_only = true    # Filter to show only albums (not singles/EPs)

# Last.fm scrobbling (get API key at https://www.last.fm/api/account/create)
[lastfm]
api_key = "your-api-key"
api_secret = "your-api-secret"
```

### Library Sources

Library sources are managed in-app using `f p` in the library view (F1). This opens a popup where you can add, remove, and view source paths. Sources are persisted in the database, not the config file.

### Download Manager

The download manager requires a running [slskd](https://github.com/slskd/slskd) instance. Configure the URL and API key in `config.toml`, then use `f d` to open the download popup. Search for artists/albums, select a release from MusicBrainz, and download matching results from Soulseek. Downloaded files can be imported with MusicBrainz tagging and Picard-compatible file renaming.

See [New Releases](#new-releases) for the `f n` watch screen that feeds the same flow.

**Completed downloads path:**

To enable disk verification and importing, set `completed_path` to match your slskd completed downloads folder:

```toml
[slskd]
url = "http://localhost:5030"
apikey = "your-api-key"
completed_path = "~/downloads/complete"  # Path to slskd's completed folder
```

The app matches files by extracting the folder name from slskd's directory path. For example, if slskd reports a download in `@@username\Music\Pink Floyd - The Wall`, the app looks for files in `completed_path/Pink Floyd - The Wall/`. This means:

- The final folder name from slskd must match the folder on disk
- Files are verified by checking existence and size
- Once verified, downloads can be imported into your library
- A download is refused when its folder name is already used by another download waves tracks, or when that folder already exists in `completed_path` with anything in it. Delete the other download in the Downloads view (F4), or empty or remove the folder. An empty folder, such as one left behind by an earlier version after an import, does not block a download.

**Importing:**

- Only a download queued from a MusicBrainz release can be imported.
- An import never replaces a file that is already at its destination: the track fails with `a file is already at <path>: delete it from disk to replace it`. To replace it, delete the file from disk first: `d` in the library, then "Delete from disk", or from the file browser (F2) when the track is no longer in the library. "Remove from library" keeps the file on disk, so the import keeps failing.
- The album gets the cover fetched for its release; an image from the download folder is not imported.
- `Esc` closes the import popup and the import continues in the background.
- When every file is imported, waves removes the download, its slskd transfers, and its folder if it is empty.

### New Releases

`f n` opens the download popup on a watch screen of album and EP releases from the last and next 90 days — for the artists in your library, and for artists you don't own yet but that Last.fm considers close to the ones you do.

```
 New releases    Recent 166   Upcoming 51    filter: all

 ── Today ──────────────────────────────────────────────────
    ♪  Mogwai — The Bad Fire                     Album
 >  ◉  Jane Weaver — Love In Constant Spacetime  Album · ← Stereolab, Broadcast +2
 ── Yesterday ──────────────────────────────────────────────
    ✓  Radiohead — OK Computer (Remastered)      Album
```

Rows are marked: an artist you already have, a discovery from similar artists (with who recommended it), an album you already own, or one that is already downloading.

| Key | Action |
|-----|--------|
| `Tab` / `h` `l` / `←` `→` | Switch between Recent and Upcoming |
| `j` `k` / `↑` `↓` | Move |
| `f` | Filter: all → library → discoveries |
| `/` | Search by artist or title |
| `r` | Refresh now |
| `Enter` | Download |
| `Backspace` / `Esc` | Close |

Data comes from [ListenBrainz](https://listenbrainz.org), refreshed once a day in the background, plus your Last.fm similar artists. Without slskd the list stays browsable and only `Enter` refuses; without a Last.fm key you get your library's releases only.

### Last.fm Scrobbling

Scrobble your listening history to [Last.fm](https://www.last.fm). Create an API account at [last.fm/api/account/create](https://www.last.fm/api/account/create), add the credentials to `config.toml`, then link your account with `f l`. The track playing shows on your profile from its start, and tracks are scrobbled after 50% of playback or 4 minutes, whichever comes first. Failed scrobbles are kept and sent again at startup and every five minutes; one that Last.fm refuses ten times, or that is older than two weeks, is dropped.

### Radio Mode

Radio mode provides endless playback by automatically adding tracks from similar artists to your queue. It uses the Last.fm API to find artists similar to what you're currently playing, then selects tracks from your local library.

**Requirements:**
- Last.fm API credentials configured in `config.toml` (same as scrobbling). No linked account is needed; with your account linked (`f l`), the tracks you scrobbled get the `user_boost`. Without the credentials, `R` skips radio mode, and a queue saved in radio mode is restored with repeat off.
- A populated music library with indexed artists

**Usage:**
1. Start playing any track from your library
2. Press `R` to cycle repeat modes until you see the radio icon (📻)
3. The queue will automatically fill with related tracks as you listen

**How it works:**
- Finds similar artists via Last.fm API based on the currently playing artist
- Matches similar artists to your local library using fuzzy matching
- Scores tracks based on popularity, your listening history, and artist similarity
- Enforces variety by limiting artist repetition and preventing oscillation patterns
- Caches API responses locally to reduce network requests

**Configuration options:**

```toml
[radio]
# Queue behavior
buffer_size = 1              # Tracks to queue ahead (1-20)

# Artist selection
similar_artists_limit = 50   # Similar artists to fetch from API
artists_per_fill = 5         # Artists to use per fill
artist_match_threshold = 0.8 # Fuzzy match threshold (0.0-1.0); 0 matches the closest library artist, unless none is similar at all

# Variety enforcement
max_artist_repeat = 2        # Max times same artist in window
artist_repeat_window = 20    # Window size for repeat check
recent_seeds_window = 3      # Seeds to remember for A→B→A prevention; 0 remembers none (prevention off)

# Scoring weights
top_track_boost = 3.0        # Boost multiplier for top tracks; 0 scores them as any other track
user_boost = 1.3             # Multiplier for user-scrobbled tracks
favorite_boost = 2.0         # Multiplier for favorite tracks (replaces user_boost)
decay_factor = 0.1           # Score multiplier for recently played (0.0-1.0); 0 scores them 0, so other tracks are picked first
min_similarity_weight = 0.1  # Floor for similarity score (0.0-1.0); 0 is no floor

# Cache
cache_ttl_days = 7           # Cache TTL in days
```

### Desktop Notifications

Desktop notifications are available on Linux and FreeBSD via D-Bus. They are disabled by default and must be enabled in `config.toml`:

```toml
[notifications]
enabled = true           # Master toggle (required)
now_playing = true       # Notify on track change
downloads = true         # Notify when an import finishes
show_album_art = true    # Include album art in notifications
timeout = 5000           # Notification timeout in ms (default: 5000, 0 = never expire)
```

Notifications use the system notification daemon and support album art display when available.

### Media Keys (MPRIS)

On Linux and FreeBSD, waves registers on the session bus as an MPRIS player, with nothing to configure. Media keys, `playerctl` and desktop widgets can play, pause, stop, skip, seek and set the volume, and they show the current track.

### Lyrics

`f y` shows the lyrics of the playing track and follows playback. Lyrics come from a `.lrc` file next to the track, otherwise from [lrclib](https://lrclib.net), and are cached.

### Export

`e` in the library or the queue copies the selected music to an export target: a removable device (detected on Linux only) or a folder. Targets are remembered, and exports run in the background.

### File Renaming (Import)

When importing downloaded files, the rename pattern determines the folder structure and filename. Configure it with templates and smart features:

```toml
[rename]
# Templates (defaults shown)
folder = "{albumartist}/{year} • {album}"
filename = "{artist} • {album} • {tracknumber} · {title}"

# Smart features (all default to true)
reissue_notation = true      # Add [YYYY reissue] suffix for reissues
va_brackets = true           # Wrap "Various Artists" in brackets
singles_handling = true      # Special handling for singles
release_type_notes = true    # Add [soundtrack], [live], etc.
and_to_ampersand = true      # Convert "and" to "&"
remove_feat = true           # Remove "feat." patterns from titles
ellipsis_normalize = true    # Convert "..." to "…"
```

**Available placeholders:**

| Placeholder | Description |
|-------------|-------------|
| `{artist}` | Track artist (falls back to album artist) |
| `{albumartist}` | Album artist |
| `{album}` | Album title (includes reissue/release type notes when enabled) |
| `{title}` | Track title |
| `{year}` | Release year (prefers original release year) |
| `{tracknumber}` | Track number (zero-padded, multi-disc aware: `01` or `01.05`) |
| `{discnumber}` | Disc number |
| `{date}` | Full release date |
| `{originalyear}` | Original release year |

**Examples:**

Simple structure:
```toml
folder = "{albumartist}/{album}"
filename = "{tracknumber} - {title}"
# Result: Pink Floyd/The Dark Side of the Moon/04 - Time.flac
```

Flat structure:
```toml
folder = "{albumartist}"
filename = "{album} - {tracknumber} - {title}"
# Result: Pink Floyd/The Dark Side of the Moon - 04 - Time.flac
```

A folder or file name never starts with a dot, which would hide it: as Picard does, the leading dot is replaced with `_` (`.38 Special` → `_38 Special`). A name the cleaning leaves empty (an artist `?` or `¿?`, an album `?` under `{albumartist}/{album}`, a title `?` under `{title}`) is `_` too: artist `?` is imported to `_/1977 • Animals/…`. The tags keep the name as it is.

### Theme

All colors are optional; omitted values use defaults. Colors are hex, `#RGB` or `#RRGGBB`:

```toml
[theme]
accent = "#a78bfa"      # Primary accent (focused borders, highlights, progress bars)
secondary = "#f1a208"   # Secondary accent (radio mode, logo, warnings)
text = "#c0c0c0"        # Primary text
muted = "#808080"       # Dimmed/secondary text
background = "#1a1a1a"  # Panel backgrounds
border = "#585858"      # Unfocused borders
```

### Album Art Protocol

waves asks the terminal which image protocol it supports. Set the `WAVES_IMAGE_PROTOCOL` environment variable to override it: `kitty`, `sixel`, `iterm2`, `blocks` (unicode half blocks), or `none` to disable album art. Inside tmux, Kitty graphics need `set -g allow-passthrough on`.

## License

GPL-3.0 - See [LICENSE](LICENSE) for details.
