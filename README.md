# bedrock_sivi

Local Bedrock server project for Android. The tree has three parts:

- `helix/` — Go server engine, protocol 2259 / game 1.26.70
- `native_bds/` — Android root daemon and native loader
- `android_app/` — Android controller app

## What a helper should know

This copy includes the local Helix work that was still uncommitted: leash/offhand fixes, missing BDS commands, `/place structure`, and behavior-pack loot table overlay.

Build Helix from `helix/`:

```shell
go test ./...
go run ./cmd/helix
```

Android app notes are in `android_app/README.md`. Native loader notes are in `native_bds/README.md`. Current handoff notes are in `HANDOFF_AI_2027-01-01.md`.

Do not commit worlds, device keys, `local.properties`, or built APK/binaries.
