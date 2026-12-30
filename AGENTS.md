# Waves - Terminal Music Player

## Dev Workflow

```bash
make fmt           # Format code (goimports-reviser)
make lint          # Run golangci-lint
make check         # Verify format (no rewrite) + lint + test
make build         # Verify compilation (no binary output)
make run           # Run with go run
make install-hooks # Install git pre-commit hook
```

Run `make install-hooks` after cloning. Pre-commit runs `make fmt check` before each commit.

## Git Workflow

Always wait for user confirmation before committing or pushing changes.
Autonomous agents (no human at the keyboard) follow "Autonomous Runs" below instead.

## Conventions

- English everywhere: code, comments, docs, commit messages, issues, PR titles.
- Commits: Conventional Commits, `type(scope): summary`, lowercase, the summary
  states the resulting behaviour (`fix(import): never overwrite a track already in the library`).
  Types in use: `feat`, `fix`, `refactor`, `perf`, `docs`, `test`, `build`, `ci`, `chore`.
- Branches: `type/issue-N-slug` (`refactor/issue-72-download-lifecycle`), `type/slug` without an issue.
- Pull requests: squash-merged, so each one is a single commit on `main`. The PR title is that
  commit's summary line and follows the commit convention; the merge adds ` (#N)` to it.

## Autonomous Runs

- Commit on your own branch without asking; never push, tag or release. One exception: the
  ship steps of the `issue_pipeline` and `minor_batch` workflows push their branch, open the PR
  and merge it once the review and CI pass. They still never tag or release.
- Do not touch `.github/workflows/`, `.goreleaser.yaml`, `aur/` or `flake.lock`.
- A fresh clone has no pre-commit hook: run `make check` yourself before finishing,
  and never bypass it (`--no-verify`, bare `//nolint`).
- If `go.mod`/`go.sum` changed, run `go mod tidy` then `make update-vendor-hash`
  (what the hook does), and commit `default.nix` with them.
- Never launch `waves` / `make run` to check behaviour: it needs a TTY and an
  audio device. Verify through tests (next section).

## Testing Without a Terminal

Bubble Tea models are plain values, so the TUI is tested without a terminal:

- Build the model, feed key presses (`testutil.Key("ctrl+d")`, a `tea.KeyPressMsg`)
  or domain messages to `Update()`, then assert on the returned model, on the
  returned `tea.Cmd` (call it to get its message), and on `View()` passed through
  `testutil.StripANSI` (the root model's `View().Content`; the album art is in
  `View().Images`).
  Root model: `internal/app/integration_test.go` (`newIntegrationTestModel`, `keyMsg`).
  Popups: `testutil.PopupHarness` in `internal/ui/testutil`.
  The test helpers build started models; the loading screen, before the initialization
  is applied, is driven by `newStartup` (`internal/app/loading_test.go`).
- No teatest, no golden files: assert on lines or substrings of the rendered view
  (`testutil.ContainsLine`, `testutil.FindLine`).
- Audio: build the core on `player.NewMock()` (`core.Options.Player`; `newTestCore`
  and `testPlayer` in `internal/app/app_test.go`); never open the real speaker (`speaker.Init`).
- Database: every core opens one, at `core.Options.Database`; an empty path is an error of
  `core.New`, never the user's database. `newTestCore` in `internal/app` (behind
  `newIntegrationTestModel`, `newPlaybackTestModel`, `newTestModel`) builds its core on an
  empty database in `t.TempDir()` and closes it when the test ends. A test that needs data
  builds its model with `newLibraryTestModel` (`internal/app/library_test.go`): the database
  is seeded and closed before the core opens it. Feed it the core's events with `pumpUntil`.
  The core's own tests do the same (`newTestCore`, `openTestState` and `closed` in
  `internal/core/core_test.go`): they seed a database, close it and give its path; they read
  it through `c.state` while the core runs, and open it again after `Close` (`reopen`).
- Remote services (slskd, MusicBrainz, Last.fm, ListenBrainz, lrclib): fake them with
  `httptest.NewServer`. slskd has a shared fake, `slskdtest.New` (`internal/slskd/slskdtest`):
  `newDownloadsCore` in `internal/core/downloads_test.go` builds a core on it,
  `newDownloadsTestModel` in `internal/app/downloads_test.go` a model.
  Last.fm's client only yields to a swapped `http.DefaultTransport`: `lastfmtest.Serve`
  (`internal/lastfm/lastfmtest`) does it, so its tests take no `t.Parallel`. A core is
  linked by a session saved in its state before it opens (`linkedState` in
  `internal/core/core_test.go`); a model built by hand opens no browser (`Model.openBrowser`
  is nil), `newLastfmTestModel` in `internal/app/lastfm_test.go` records what it would open.
  MusicBrainz, ListenBrainz and lrclib are replaced in the core's own tests only
  (`Options.musicbrainz`, `Options.listenbrainz` and `Options.lrclib`, set by `newTestCore`).
  From another package, import a release
  with no ID: `PrepareImport` then asks MusicBrainz nothing (`internal/app/import_test.go`);
  seed a fresh cache of new releases: `Releases().Refresh(false)` then asks ListenBrainz
  nothing (`newReleasesTestModel` in `internal/app/releases_test.go`); and put a `.lrc` file
  next to a track: `Lyrics().Fetch` then asks lrclib nothing (`internal/app/lyrics_test.go`).
  Tests must pass offline.
- Files: `t.TempDir()` for databases and fixtures. Never read or write the real
  `~/.config/waves`, `~/.local/share/waves` or `~/.cache/waves`: `t.Setenv("HOME", t.TempDir())`
  redirects `os.UserHomeDir`, but `adrg/xdg` caches its dirs at init, so code
  using it must take the path as a parameter to be tested. The core caches lyrics where
  `core.Options.LyricsCache` says, and nowhere when a test leaves it empty.
- Audio fixtures: `tagstest.WriteMP3` (`internal/tags/tagstest`) writes a tagged MP3 with
  no ffmpeg, for the tests that import, retag or scan files. A test about a format
  generates its file with ffmpeg and skips when it is missing (`internal/tags/read_test.go`).
  D-Bus tests skip without a session bus.
- Exports: the removable devices are faked in the core's own tests only (`Options.volumes`,
  none plugged in by `newTestCore`). From another package, export to a target that is a
  folder: it asks for no device (`newExportTestModel` in `internal/app/export_test.go`).
  A copy that must still run when the test acts is a track whose file is a FIFO
  (`slowTrack` and `feed` in `internal/core/exports_test.go`; from the app package,
  `holdFirstTrack` and `feedTrack` in `internal/app/quit_test.go`).
- Session bus: a core whose `Options.MPRIS` and `Options.Notifications` are unset stays off
  it, so a test from another package leaves them unset. The core's own tests replace the
  MPRIS server and the desktop (`Options.mpris`, `Options.notifier`; `fakeMPRIS` in
  `internal/core/mpris_test.go`, `fakeNotifier` and `holding` in `notifications_test.go`).
  The MPRIS event loop is tested on a real playback service and a fake event handler
  (`internal/mpris/mpris_test.go`).

## Agent skills

### Issue tracker

Issues live in GitHub Issues for `llehouerou/waves`, via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

The five canonical labels, unchanged: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` + `docs/adr/` at the repo root (created lazily when needed). See `docs/agents/domain.md`.

## Architecture

### Stack

- **Bubble Tea**: TUI framework (Elm architecture)
- **Beep**: Audio playback (MP3/FLAC)
- **SQLite**: Persistence (library index, queue, playlists, FTS5 search)
- **Miller columns**: Three-panel navigator layout

### Package Structure

```
internal/
├── app/           # TUI client: root model, update, view, managers, controllers
├── core/          # Embedded core: domain state and background logic (ADR 0001)
├── navigator/     # Generic Miller columns with sourceutil helpers
├── library/       # Music library with SQLite storage
├── playlists/     # Playlist management with folders
├── player/        # Audio playback engine
├── playlist/      # Queue and track management
├── downloads/     # Download lifecycle, Sync with slskd, scoring of search results
├── importer/      # Import of a download and retag of an album: plan, track matching, per-file loop
├── export/        # Export to a device or a folder: targets, volumes, per-file loop
├── lyrics/        # Lyrics of a track: LRC parsing, .lrc file next to it, cache, lrclib
├── lrclib/        # lrclib API client
├── mpris/         # MPRIS server on the session bus, over the playback service
├── notify/        # Desktop notifications over D-Bus
├── cover/         # Cover of a track as a file, for MPRIS and the notifications
├── slskd/         # Soulseek client API and its search
├── musicbrainz/   # MusicBrainz API client
├── lastfm/        # Last.fm API client: scrobbling, linking, similar artists
├── listenbrainz/  # ListenBrainz API client: fresh releases
├── releases/      # New releases: ListenBrainz cache, match with the library, similar-artists warm-up
├── rename/        # Picard-compatible file renaming
├── state/         # The database: schema, queue, volume, Last.fm session, pending scrobbles, client state
├── config/        # Configuration loading
├── db/            # Database utilities
├── linkfs/        # Folders as waves sees them: a symbolic link is what it points to, a dot-named entry hidden
├── icons/         # Icon rendering (nerd/unicode/none)
├── keymap/        # Key binding definitions
├── stderr/        # C library stderr capture
└── ui/            # UI components
    ├── queuepanel/     # Queue display with selection
    ├── playerbar/      # Playback status
    ├── headerbar/      # Navigation breadcrumbs
    ├── downloads/      # Download progress UI
    ├── download/       # Download popup (new releases, MusicBrainz, slskd search), over the core
    ├── importpopup/    # Import popup (plan preview, library source, progress), over the core
    ├── retag/          # Retag popup (release lookup, tag preview, progress), over the core
    ├── tagdiff/        # Tag previews of the import and retag popups: each file compared with what is written on it
    ├── export/         # Export popup (targets, new target on a device or a folder), over the core
    ├── lyrics/         # Lyrics popup, following playback, over the core
    ├── mbworkflow/     # MusicBrainz requests as Bubble Tea commands
    ├── request/        # Requests of the popups and navigator: an ID per request, the answer waited for
    ├── popup/          # Generic popup container
    ├── fit/            # A popup's view fitted to its box: lines that give way, a list that scrolls
    ├── confirm/        # Confirmation dialogs
    ├── textinput/      # Text input popup
    ├── search/         # Search popup: trigram match over items, or an external search (FTS)
    ├── helpbindings/   # Keybinding help
    ├── librarysources/ # Library source manager
    ├── librarynav/     # Library nodes and navigator source, over the core
    ├── playlistnav/    # Playlist nodes and navigator source, over the core
    ├── scanreport/     # Scan results display
    ├── jobbar/         # Background job status
    ├── styles/         # Shared lipgloss styles
    └── render/         # Rendering utilities
```

### Key Patterns

**Elm Architecture (MVU)**
- All state changes flow through `Update()` - never mutate elsewhere
- `View()` is pure - only renders, never modifies state
- Commands handle side effects - async operations return messages

**Message Routing**
- INTERCEPT: Root handles completely (`q`, `ctrl+c`, `tab`)
- BROADCAST: All children need it (`tea.WindowSizeMsg`)
- DELEGATE: Only focused child handles (`hjkl` navigation)
- TARGET: Route by message type (`NavigationChangedMsg`)
- Keys: read a key press with `keymap.Canonical(msg)`, never `msg.String()`, so bindings work
  on a Russian keyboard layout; text fields excepted (they take `msg.Text`)

**State Ownership**
- Playback (queue, volume, scrobbling, radio), library (sources, scan, retag, search index),
  playlists (folders, favorites), downloads (Sync, slskd search, import, MusicBrainz),
  Last.fm (linking, pending scrobbles, similar artists), new releases (refresh, warm-up),
  exports (targets, volumes, the exports that run) and lyrics: owned by the core. The TUI
  sends commands to `m.Core.Playback()`, `m.Core.Library()`, `m.Core.Playlists()`,
  `m.Core.Downloads()`, `m.Core.MusicBrainz()`, `m.Core.Lastfm()`, `m.Core.Releases()`,
  `m.Core.Exports()` and `m.Core.Lyrics()`, reads their data, and reacts to `m.Core.Events()`;
  `internal/app/architecture_test.go` lists the packages only the core may import
- A command the client waits for returns its error and emits nothing: the client refreshes
  its own views. Events report background work only (a scan, a Sync, a slskd search, an
  import, a retag, a radio fill, a refresh of the new releases, a warm-up, an export, a failure)
  and what changed from outside waves (`VolumeChanged`: a volume set over MPRIS;
  `PlaybackFailed`: a track that failed to open on a Play or PlayPause over MPRIS),
  and what the core changed on its own (`RadioTurnedOff`: a queue saved in radio mode
  restored with repeat off, Last.fm not being configured)
- MPRIS and desktop notifications: the core serves and sends them, with no command or query
  for the client; the TUI only asks for them (`core.Options.MPRIS`,
  `core.Options.Notifications`). `Model.Notifications` is the TUI's own message bar
- The database: the core opens it from its path (`core.Options.Database`) and closes it in
  `Close`. What the TUI keeps between two runs (navigation state, album presets) goes
  through `m.Core.ClientState()`
- UI state (cursor, selection): Owned by each component
- Components can READ shared state but MUST emit messages to WRITE

**Dependencies**
```
main.go → internal/app → internal/core + internal/ui/* + plain data shared with the core (config, errmsg, albumpreset)
internal/core → domain packages
domain packages the core owns → NO ui, navigator, icons or Bubble Tea imports
```

**Command Pattern**
Commands are async functions that return `tea.Cmd`. Follow these conventions:
- **Naming**: Use `xxxCmd` suffix (e.g., `SearchArtistsCmd`, `LoadReleasesCmd`)
- **Parameters**: Use a params struct for 3+ parameters (e.g., `LoadReleasesParams`, `RetryPendingParams`)
- **Results**: All result messages use `Err error` field (not `Error`)
- **Structure**:
  ```go
  // For complex commands, define a params struct
  type fooParams struct {
      client *Client
      id     string
      // ...
  }

  // Command function returns tea.Cmd
  func fooCmd(params fooParams) tea.Cmd {
      return func() tea.Msg {
          result, err := params.client.DoSomething(params.id)
          return FooResultMsg{Result: result, Err: err}
      }
  }

  // Result message with Err field
  type FooResultMsg struct {
      Result SomeType
      Err    error
  }
  ```

**Adding Async Commands to UI Components**
When adding new `tea.Cmd` functions that return messages to popups/components:
1. Define the message type in the component's `commands.go`
2. Handle the message in the component's `Update()`
3. **Register the message in `internal/app/update.go`** pass-through cases so it routes to the component

A popup sends each request through the shared mechanism, `request.Pending`
(`internal/ui/request`): its result message carries the `request.ID` the request was
asked with, and the popup takes it only with `Take`, dropping any answer it does not wait
for (one asked before, by a popup closed since, or delivered again). The navigator takes
the answers of its slow reads the same way. Such a request of a popup is
not a `xxxCmd`: it is a builder with no suffix that returns `func(request.ID) tea.Cmd`,
named for what it asks (`loadTargets`, `mbworkflow.ReleaseDetails`), and the popup sends
it with `Pending.Ask`:
```go
func loadTargets(exports Exports) func(request.ID) tea.Cmd {
    return func(id request.ID) tea.Cmd {
        return func() tea.Msg {
            targets, err := exports.Targets()
            return TargetsLoadedMsg{Request: id, Targets: targets, Err: err}
        }
    }
}

return m, m.targetsRead.Ask(loadTargets(m.exports))
```
`TestPopupAnswersNameTheirRequest` (`internal/app/architecture_test.go`) fails on a
message of the UI packages with an `Err error` field and no `request.ID`.

**Error Handling**
- All result messages use `Err error` field (not `Error`)
- Never swallow errors silently - either:
  1. Propagate to caller via return value or message
  2. Display to user via `Popups.ShowError(errmsg.Format(op, err))`
  3. Log with context (for non-critical background operations)
- Use `internal/errmsg` package for consistent formatting:
  ```go
  import "github.com/llehouerou/waves/internal/errmsg"

  // Simple error
  m.Popups.ShowError(errmsg.Format(errmsg.OpDownloadDelete, err))

  // Error with context
  m.Popups.ShowError(errmsg.FormatWith(errmsg.OpFileDelete, filename, err))
  ```
- Intentionally ignored errors must use `//nolint:nilerr` or `//nolint:errcheck` with comment

### Anti-Patterns

- Mutating state in `View()` or commands
- Blocking I/O in `Update()` or `View()`. One exception: the navigator waits 20 ms in
  `Update()` for the read of a `navigator.SlowSource` (the Files view) before leaving it to
  run; the root `Update` runs what `Reads()` then returns
- Components directly mutating shared state without emitting messages
