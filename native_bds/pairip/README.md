# pairip_check module

`libminecraftpe.so` (Bedrock arm64-v8a, SHA-256
`4c52b6c0c64726add7f84316e19f1ae771dcdf3ac3adccba091f1b77987771b2`) has
`DT_NEEDED libpairipcore.so`. The bundled `libpairipcore.so` (608.120 byte,
SHA-256 `816226fe9006702bc85e0524be19962ed734993db1b59f178af8b6a5c89599a2`)
exports `JNI_OnLoad`, `JNI_OnUnload`, `ExecuteProgram` and contains **7
`.init_array` constructors** that the dynamic linker executes inside
`dlopen(libminecraftpe.so)` — before the loader gets a handle or can intercept
anything.

This module keeps that problem isolated from the UI/JNI app code:

| Piece | Purpose |
|---|---|
| `native_bds/loader/pairip_check.{h,cpp}` | Runtime audit compiled into `bds_android_loader` (`--pairip-policy warn\|strict\|off`). Checks file presence, size, SHA-256, exports, `.init_array` count, JNIEnv presence and app-sandbox context. |
| `pairip_profile.json` | Machine-readable fingerprint + list of risks/fields, consumed by docs/tests. |
| `pairip_probe.sh` | On-device script that runs the loader under `--pairip-policy strict` and captures the audit JSON/log. |

## What "passing" PairIP would require (not done here)

The module is deliberately honest: **it does not bypass PairIP**. To run
`libminecraftpe.so` headless or inside a custom host you must do one of:

1. **Real app environment** — run inside the installed Minecraft/Bedrock app
   sandbox process (or equivalent) with a real ART `JNIEnv*`, valid package
   signature and `untrusted_app` SELinux domain, so the PairIP constructors and
   `JNI_OnLoad` can perform their integrity checks legitimately; or
2. **Patch/neutralize** `libpairipcore.so` (and likely anti-tamper code merged
   into `libminecraftpe.so`) and strip the 7 `libpairipcore` + 1883
   `libminecraftpe` `.init_array` entries that run before our code; this is
   separate reverse-engineering work, version-specific and legally sensitive.

Without one of these, expect `SIGILL` / `SIGSEGV` / `SIGABRT` at `dlopen()` or
at first JNI call. `--pairip-policy warn` (default) continues anyway and logs
the risks; `--pairip-policy strict` blocks cleanly with exit code 7.

See `docs/NATIVE_APP_LIMITATIONS.md` for the complete risk register.
