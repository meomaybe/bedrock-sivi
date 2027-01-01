# Android controller app audit — 2027-01-01

Scope: `android_app/app/src/main/java/com/bedrock/localbds/**`, `cpp/bds_ctrl_jni.cpp`,
manifest, Gradle files, `scripts/`, `assets/root_daemon.sh`. Read-only cross-checks
against `helix/command/vanilla/{gamerule,difficulty,simdistance,weather,server}.go`,
`helix/cmd/helix/console.go`, `helix/game/gamerule/*.go`, and
`native_bds/rootd/bds_rootd.cpp` (no edits outside `android_app/`).

## Verified fixes (committed)

### Native bridge (`cpp/bds_ctrl_jni.cpp`)
- `jstr`/`to_jstring` used JNI modified UTF-8, which corrupts non-BMP characters
  (e.g. emoji) when reading/writing files or JSON via JNI. Convert explicitly
  UTF-16 ↔ standard UTF-8.
- `parse_props` trimmed the whole line, losing trailing spaces in values; the
  Settings form writes from this map, so typing a space in `server-name`/`level-name`
  was impossible (space vanished on recomposition). Preserve trailing value
  whitespace; only strip leading whitespace after `=`.
- `upsert_prop` replaced only the first duplicate key while the parser is
  last-wins, so editing a duplicated key silently had no effect. Replace the first
  and drop later duplicates.
- `parse_log_line` did not parse Helix Go `slog` lines
  (`time=... level=INFO msg=Command ...`), used by Helix in mode `helix`; the
  Dashboard level/tag filters and colours treated every Helix line as raw/`I`.
  Added slog parsing (tag `Helix`, real level/timestamp/message).
- `nativeSha256File` reported `size` as 1/0 (existence) instead of the file size.

### Repositories
- `OffsetsRepository.validate` accepted non-hex, numeric, or missing values for
  known offset keys (e.g. `server_instance_ctor: "zzz"` passed), rejected BOM
  unexpectedly. Validate `0x` hex strictly, handle `0X`, BOM, null/wrong types.
- `ServerPropertiesRepository.save` / `OffsetsRepository.save` ignored backup
  write failures (claiming a backup) and reported any remote write failure as
  "saved locally only (daemon offline)" even when the daemon was online and the
  write failed. Now check backup response, fail on online write errors, only
  fall back to local cache when offline.
- `WorldManager.setActiveWorld` fell back to `DEFAULT_TEMPLATE` whenever
  `client.readText` failed, discarding cached custom properties on offline
  edits. Use `props.load().raw` cache fallback.
- `WorldManager.activeWorld` now trims trailing value whitespace.
- `WorldManager.renameWorld`: reject control chars/tabs/backslashes, reject
  existing target (POSIX rename would replace an empty existing dir), and only
  set `active_world_updated=true` when `setActiveWorld` actually wrote remotely.
- `WorldManager.deleteWorld` now refuses the active world at repository level
  (previously only the UI checked a possibly stale list).
- `WorldManager.restoreBackup` validates backup name and target folder.
- `PackManager.setPackEnabled`: corrupt/invalid existing pack JSON was silently
  replaced with `[]` (data loss); now returns error. Non-object entries are
  preserved instead of dropped.

### Root / client
- `BdsRootClient.pingAny` ran blocking JNI socket calls on the caller's thread
  (Worlds/Settings called it from main-dispatched coroutines → UI freeze).
  Split into `pingAnyBlocking` + `suspend fun pingAny()` on `Dispatchers.IO`.
- `BdsRootClient.status`: `"temp_c": null` / `"load1": null` produced `NaN`
  (shown as `NaN °C`) because only `has()` was checked. Check `isNull`/finite.
- `RootLauncher.ensureLocalToken` crashed if token file existed but was
  unreadable; now treats read error as missing and ensures parent dir.
- `RootLauncher.startDaemon` validates `mode`/`pairipPolicy` before embedding
  them in the `su -c` shell command.
- `RootLauncher.runSu` used unsynchronized `StringBuilder` shared between reader
  thread and timeout path, and only `destroy()` on timeout; use `StringBuffer`,
  `destroy()` then `destroyForcibly()` and join reader.

### UI
- `SettingsScreen`: text-field spaces fixed via native parse change; OPTIONS
  chips compare trimmed value; after offline save badge no longer stays
  "remote"; restore shows local-only clearly and updates remote/loadError;
  backup list checks authenticated status (not unauthenticated ping); Offsets
  Format clears stale validation.
- `DashboardScreen`: log export treated null SAF output stream as success; now
  throws/fails; uses `"wt"`. `refreshOnce` is exception-safe (a JNI/transport
  failure no longer kills the auto-refresh coroutine); auth/status errors no
  longer count as online for log tail; offline clears tag list/export text;
  STATUS error is surfaced in the card.
- `ConsoleScreen`: Helix slog and loader `[LEVEL]` formats were not coloured
  (only BDS `[ ... LEVEL]` was); fixed error/warn/info/success colouring.
  "Refresh log" was disabled while daemon offline (could not retry unless
  auto-refresh was on); enabled. Auth failure no longer counts as online.
- `LiveSettingsScreen`: require `status.error == null` for online; clear stale
  gamerule/simdistance values when server stops; refresh failure sets running
  false.
- `WorldsScreen`: `daemonOnline` used unauthenticated `pingAny` so token/auth
  failures showed "daemon OK" with empty lists; use authenticated status and
  clear active world/lists on offline/error. Export output uses `"wt"`.
  Restore/Rename/Delete disabled while import/export in progress.

## Helix behaviour cross-check (no mismatch found)
- `/difficulty <name>` is set-only (no query overload) — app only sends set.
- `/changesetting mob-spawning true|false`, `/changesetting allow-cheats ...`
  exist in `command/vanilla/server.go`.
- `/simdistance` prints `The simulation distance is N chunks.` — matches regex.
- `/gamerule` list joins `name = value` with `", "` — matches parser; per-rule
  output uses translate keys, list uses `text=`.
- `/weather clear|rain|thunder|query` all exist in `command/vanilla/weather.go`.
- `readConsole` logs `msg=Command ...` with `level=WARN` on failed messages and
  `level=INFO` on success (or `msg="still starting"` warning) — matches
  `consoleFailed`/`consoleText`.

## Suspects left unfixed (not changed)
- `BdsApp` conditionally composes the four screens, so plain `remember` state
  (unsaved Settings edits, Console transcript/filters, Dashboard filters) is
  discarded when switching tabs. Fix needs state hoisting / retained screen
  state; larger UI refactor.
- `WorldImporter.extractZip` has zip-slip protection but no uncompressed size /
  entry-count limit (zip bomb).
- JNI `send_all` on blocking AF_UNIX sockets has no send timeout for very large
  WRITE payloads; rootd single-threaded blocking during long exports is a known
  design limit.
- `RootLauncher.ensureLocalToken` regenerates a short/corrupt token while a
  daemon using the old token may be running (requires daemon restart).
- `root_daemon.sh start` reports "already running" if pid alive even when
  requested socket/mode differs; `install_and_run.sh` argument parsing doesn't
  validate missing option values/`--mode`.
- `ServerProperties` validation does not check boolean keys or duplicate keys;
  second-resolution backup filename can collide on rapid saves.
- `PackManager` enables by `header.uuid` only (no subpack/dependency handling).
- `Weather query`/other command output parsing depends on Helix's raw message
  keys (known limitation, not app bug).

## Checks run / blockers
- `git diff --check`: clean.
- `gradlew.bat --version`: downloads/uses Gradle 8.7 OK on JDK 25.0.4.
- `gradlew.bat assembleDebug --no-daemon --console=plain` (JAVA_HOME=JDK 25.0.4,
  ANDROID_HOME=C:\Android\Sdk) failed immediately after configuration:
  `FAILURE: Build failed with an exception. * What went wrong: 25.0.4`
  (Gradle 8.7 does not support Java 25; no JDK 17/21 present on this machine).
- Android SDK has `platforms/android-34` and `build-tools/34.0.0`, but no
  `ndk/27.2.12479018` and no `cmake/3.22.1` installed, so the native JNI/CMake
  build could not be verified here either. Full Kotlin/AGP dependency
  resolution never started due to JDK failure.
