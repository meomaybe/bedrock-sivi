# Handoff cho AI tiếp theo — 2027-01-01 (tạm dừng ~13:30 +07)

> **Đọc file này trước khi làm gì.** User yêu cầu tạm ngưng giữa lúc đang điều tra 2 lỗi mới.
> Không tự ý sửa/xóa world, player data hay restart server khi chưa backup và chưa hỏi user.
> Ghi chú này tự chứa toàn bộ bối cảnh cần thiết; không có file session nào khác là nguồn chính thức
> (bỏ qua `session-*.md` trong repo root).

## 1. Ưu tiên ngay lập tức (P0/P1)

### P0 — User mất cây kiếm sau khi bấm đổi tay (Off-hand Parity)
User nhắn: **“ụa t bấm đổi tay mất mịa cây kiếm kc fuoo ench của t rồi”**
(“bấm đổi tay là mất cây kiếm full enchant”). Đây là regression thực tế đầu tiên của offhand / swap.

Bằng chứng đã có lúc 13:26–13:27 +07:
- Device online lại (adb OK). Server vẫn đang chạy: `helix` pid **19600** (từ 13:10:32), `bds_rootd` pid **20154**; không reboot.
- Loader log (UTC): `Player connected name=ItsDinhmcReal xuid=2535459810351338` lúc **06:23:54.575Z** (13:23:54 +07), `Player spawned` lúc **06:24:01.434Z**; sau đó chỉ có `region tick over budget` (06:23:57, 06:24:28, 06:26:08) — **không có log lỗi/swap nào**.
- `worlds/SinhTon/players.hx` (29.888 B) mtime 13:26, `journal/000000000000000d.hxj` (22.098 B) mtime 13:27, `level.dat` (3.390 B) mtime 13:27 → player auto-save đã ghi sau khi user vào (autosave 30 s: `DefaultAutoSaveTicks = 600`, `player_save.go::autoSave`).
- **Chưa đọc nội dung player save.** Chưa biết kiếm đang nằm ở server offhand (lỗi sync client), hay thực sự mất khỏi inventory.

Việc cần làm:
1. Reconnect adb (có thể cần lại `adb connect 192.168.1.234:37245`), xem `loader.log` mới nhất và `CONSOLE list` xem user còn online không.
2. **Snapshot world trước khi sửa bất cứ thứ gì** (root copy cả `/data/local/tmp/native_bds/helix/worlds/SinhTon`, gồm `players.hx`, `level.dat`, `journal/...`). Không ghi trực tiếp lên world đang chạy.
3. Đọc player data offline bằng Go + module cache (xem mục 4). Kiểm tra `Inventory` (36 slot), `Offhand` (1), `Mainhand`, `SelectedInventorySlot`, `HideArmor`, `Health`, `Pos`… của `ItsDinhmcReal`. Tìm cây kiếm trong đó (tên/enchant).
   - Nếu kiếm **vẫn còn** trong server (offhand hoặc slot hotbar khác): đó là lỗi sync/desync phía server↔client, không phải mất item thật. Kiểm tra packet `InventorySlot`/`MobEquipment`/`PlayerAuthInput`/`ItemStackRequest`; xem `actor/player/offhand_parity.go`, `player_send.go` (`sendHeld`, `sendOffhand`, `flush`), `container_player_items.go`.
   - Nếu kiếm **không còn** trong NBT: tìm khả năng khôi phục:
     * `journal/000000000000000d.hxj` và các file journal cũ có thể còn bản ghi trước đó (chưa nghiên cứu format).
     * `/data/local/tmp/native_bds/helix/worlds/SinhTon-bds` là bản world BDS gốc còn giữ — có thể còn player data cũ (kiểm tra).
     * `/data/local/tmp/native_bds/backups/` (chưa list đầy đủ; mới biết có backup binary `helix_patch0001_0008_lanjoin.bak` và backup server.properties — chưa chắc có backup world).
     * Nếu phải khôi phục item: phải xác nhận với user, backup world trước; `/give` không gắn enchant NBT trực tiếp, có thể phải sửa NBT offline khi server dừng hoặc dùng cách khác.
4. Tìm root cause trong code trước khi deploy lại. Nghi vấn cần kiểm tra:
   - `swapOffhand()` trong `helix/actor/player/offhand_parity.go`: swap `inv.main[inv.held]` ↔ `inv.offhand[0]`, rồi `sendHeld()`, `sendOffhand()`, `sendEquipment()`, `p.flush()`. Debounce 2 tick cho 2 tín hiệu cùng một lần bấm (`PlayerAuthInput` flag `SwapOffhand` + `PlayerActionSwapOffhand` trong `combat_death.go:422`).
   - Có thể xung đột với `ItemStackRequest` đang bay / client prediction / slot gửi sai (`sendHeld` khi `actingOffhand`). Kiểm tra test hiện có (`TestActingHand`, `TestUsingStackOffhand`) nhưng lưu ý **chưa có real-client test nào trước đây** — user vừa test thật và bị mất kiếm.
   - Đừng vội kết luận; log hiện không có debug swap. Có thể cần thêm log tạm hoặc đọc NBT trước.
5. Sau khi xác định: sửa code → unit/servertest → build ARM64 → deploy (backup binary cũ) → xin user test lại. Cập nhật docs/VERIFY: hiện docs ghi offhand “chưa test client thật”, **không được ghi là đã chạy OK** cho đến khi fix xong.

### P1 — “invisible armor chưa có tác dụng”
User nhắn thêm: **“à xong r cái invisible armor chưa có tác dụng”**.
- Gamerule liên quan: `invisibleArmor` (trong `gamerule` list lúc 13:03 là `invisibleArmor = true`; level.dat parse trước đó không thấy key này — cần kiểm tra lại level.dat hiện tại).
- Helix **đã có code**: `helix/actor/player/combat_armorvisibility.go`
  - Comment: “Hidden armour, matching BDS 1.26.70: with the invisiblearmor game rule on, a player may ask (`PlayerToggleArmorVisibilityRequest`) to have its armour hidden. The server sets an actor flag the clients draw from; it changes at most once a second.”
  - Actor flag 132 (third flag set → entity data key 139 = `protocol.EntityDataKeyReserved139`), `armorToggleTicks = 20`, tag `HideArmor`.
  - Handler `handleToggleArmorVisibility(p, pk)` chỉ set `p.armor.asked/hide`; tick `tickArmorVisibility()` mới đổi flag và broadcast `EntityMetadata`; khi rule tắt thì clear flag.
- **Chưa kiểm tra**: `tickArmorVisibility()` có được gọi mỗi tick không, `handleToggleArmorVisibility` có được dispatch từ packet handler không. Lúc grep nhanh trong `actor/player/*.go` **không thấy caller** (mới grep định nghĩa + test). Đây là nghi vấn số 1: code port đã có nhưng chưa nối vào vòng tick / packet dispatch.
- Cần hiểu đúng ý user “invisible armor chưa có tác dụng”:
  - Có thể user bật gamerule trong app Live / lệnh console rồi mong armor biến mất ngay, nhưng cơ chế vanilla cần client gửi request ẩn armor (nút/UI phía client?). Cần hỏi user thao tác cụ thể (bật rule ở đâu, bấm nút gì, armor vẫn hiện với chính user hay người khác).
  - Cần kiểm tra protocol/module cache xem `PlayerToggleArmorVisibilityRequest` có được đăng ký nhận không; xem packet ID, handler map; xem `invisibleArmor` trong `level.dat` thực tế.
  - Có thể phải thêm log tạm khi nhận request / đổi flag; test với client thật.
- Đừng nhầm với `/gamerule invisibleArmor` (chỉ bật quyền cho phép ẩn armor, không tự động ẩn armor của mọi người).

## 2. Trạng thái server/device lúc tạm dừng
- Device RMX3235: `192.168.1.234:37245` (cũng mở `:5555`); PC IP `192.168.1.64`; Android 11, userspace 32-bit, chạy native ARM64 không cần box64.
- `bds_rootd` 1.4.1 mode `helix`; base `/data/local/tmp/native_bds`; `box64.disabled`.
- Server hiện tại: Helix **patch 0001..0009** (game 1.26.70 / protocol 2259), binary ARM64 tĩnh 58.523.808 B, sha256 `21939eda572c4d775319166cb46fe82ca5e7d7fab94dde328bf2f186e049b07d`.
- Sau `RESTART helix` 13:10:32 +07: `helix` pid 19600, `bds_rootd` pid 20154; log 06:10:41Z `Server started`; mở world `SinhTon` (`new=false`, `type=vanilla`, seed `-7221017933139774913`), experiments `nether_spawning_balance` + `offhand_parity` enabled; VeinMiner + ZenRegeneration plugin Go enabled; packs 2 BP + 2 RP.
- Lúc 13:26–13:27: `ItsDinhmcReal` đang online (kết nối 06:23:54Z, spawn 06:24:01Z), có thể vẫn còn trong world. **Không restart/kill server khi chưa hỏi user** vì có thể làm mất thêm trạng thái/auto-save.
- `server.properties` (1.058 B, LF): `server-name=SinhTon`?, `level-name=SinhTon`, `difficulty=easy`, `allow-cheats=true`, `tick-distance=4`, `view-distance=16`, `mob-spawning=true`, `online-mode=false`, `texturepack-required=true`; đã có backup `server.properties.20270101-130629.bak`, `...130721.bak` trong `data/backups/`.
- `level.dat` (SinhTon) trước khi user vào (13:03/13:09): `Difficulty=1` (easy), `domobspawning=1`, `showcoordinates=1`, `serverChunkTickRange=4`, `spawnMobs=1`, `experiments={experiments_ever_used:1, nether_spawning_balance:1, offhand_parity:1, saved_with_toggled_experiments:1}`; chưa rõ `invisibleArmor` lúc 13:27.
- World dir: `/data/local/tmp/native_bds/helix/worlds/SinhTon` (~52 MB); `SinhTon-bds` là bản BDS gốc giữ lại. Logs: `/data/local/tmp/native_bds/data/logs/loader.log` (UTC, +07 = UTC+7).
- App Android build 12:30 +07 (17.765.021 B, sha256 `c50117fc8b876c405883cb2f35beb6d6c441eb5906734780b7839c47604db84a`) **đã cài 13:03:45 +07**, đang chạy. Có tab **Settings → Live (world)** đã test UI thật OK lúc 13:04–13:09 (xem mục 5). Không cần build lại app cho bug hiện tại trừ khi quyết định thêm UI.

## 3. Việc đã xong trước khi user báo 2 lỗi (đừng làm lại)
- Patch 0009: `native_bds/experiments/helix_native/patches/0009-offhand-parity-experiments-live-settings.patch` (58.747 B, sha256 `e3fb0dc1949f6a3bb82b74c68006f5376ccfff4104a81fd3fdbf62aa6b3053f8`, 49 file +536/−99): experiment Off-hand Parity + Nether Spawning Balance, offhand logic, `mob-spawning` default true, `/changesetting mob-spawning`, `difficulty`, Live settings gamerule.
- Tests PASS: `TestActingHand`, `TestUsingStackOffhand`, `TestMobSpawningLive`, `TestServerCommands`; `gofmt`/`go vet` sạch. Evidence: `offhand_settings_helix_{build_info,test_results,deploy_evidence}.txt`.
- Kiểm lại device 13:02–13:10 +07 (máy tự online lại, user không đụng gì, không reboot):
  - Console: `gamerule doMobSpawning` → `doMobSpawning = true`; `gamerule` list đủ 40+ rule (trong đó `invisibleArmor = true`); `simdistance` → `The simulation distance is 4 chunks.`; `changesetting mob-spawning false/true`, `changesetting allow-cheats true`, `difficulty easy` đều success. Lưu ý: `difficulty` không có dạng query (gõ trần báo syntax WARN); app chỉ gửi `difficulty <tên>`.
  - `level.dat` 13:03/13:09: `Difficulty=1` (easy), `domobspawning=1`, `showcoordinates=1`, `serverChunkTickRange=4`, experiments đủ.
  - Cài APK 13:03:45; test UI tab Live bằng ADB tap + `uiautomator dump`: refresh gọi `gamerule` + `simdistance` (06:04:55Z); difficulty `easy` OK (06:06:17Z); gamerule `showCoordinates` false→true OK (06:05:46Z/06:05:59Z); switch mob-spawning off→on OK + lưu `server.properties` + backup (06:06:28Z/06:07:20Z); lệnh tự nhập `simdistance` OK (06:09:31Z); lệnh gõ sai hiện `Lỗi` + `commands.generic.syntax` (06:08:17Z). Lưu ý `adb shell input text` làm hỏng chữ hoa/khoảng trắng (tạo `dooMbSpawning`) — dùng chữ thường hoặc `%s`.
  - `RESTART helix` 13:10:32 +07 → helix pid 19600, log 06:10:41Z `Server started`; sau restart `list` 0/10, `gamerule doMobSpawning=true`, `simdistance` 4; cổng TCP 19132 + UDP 7551 listen.
  - Evidence: `native_bds/experiments/helix_native/evidence/offhand_settings_device_recheck.txt`, `app_ui_live_tab.xml`, `app_ui_live_mobspawning_on.xml`, `app_ui_live_custom_ok.xml`, `app_ui_live_texts.txt`. Raw local copies ở `C:\Users\Dinhmc\AppData\Local\Temp\opencode\recheck_0009\`.
- Docs đã cập nhật cho recheck 13:02–13:10 (còn cần sửa lại sau khi fix 2 lỗi mới):
  - `native_bds/experiments/helix_native/README.md` (mục 2a/2c/4/7/8/9)
  - `native_bds/README.md` (block đợt 8)
  - `native_bds/VERIFY.txt` (appended section 13:02–13:10)
  - `docs/NATIVE_APP_LIMITATIONS.md` (đợt 8 block + bảng + giới hạn)
  - `android_app/README.md` (đợt 8)
- **Chưa xác minh / còn thiếu**:
  - Offhand Parity với client thật: giờ đã có user test nhưng **bị mất kiếm** → coi như FAIL, phải điều tra P0.
  - Farm sắt: chưa quan sát mob/dân làng/golem spawn thực tế; lúc kiểm trước 0 player, giờ user đã vào (`ItsDinhmcReal`) nên có thể hỏi user xem farm có spawn chưa (nếu user còn chơi) — nhưng ưu tiên cứu kiếm trước.
  - Chưa test switch `allow-cheats` qua UI (console đã test); chưa có ảnh chụp màn hình (chỉ XML dump); chưa audit offhand drop (Q) và tương tác ít gặp.
  - App không có nút đổi experiment; experiment sửa trong `level.dat`.

## 4. Cách đọc `players.hx` / `level.dat` offline (chưa làm — gợi ý)
- Go toolchain: `C:\Users\Dinhmc\AppData\Local\Temp\opencode\go126\go\bin\go.exe` (go1.27.5), `GOPATH=C:\Users\Dinhmc\AppData\Local\Temp\opencode\gopath`, `GOMEMLIMIT=1024MiB`; module cache offline đã có đủ deps.
- Helix source working tree: `C:\Users\Dinhmc\AppData\Local\Temp\opencode\helix` (0001..0009 uncommitted; upstream clean base ở `...\helix-base`; patch files ở repo).
- `players.hx`, `blocks.hx`, `world.hx`, `level.hx` là format **hxdb** của Helix, không phải LevelDB. Package: `github.com/helix-bedrock/world/hxdb` (trong module cache):
  `C:\Users\Dinhmc\AppData\Local\Temp\opencode\gopath\pkg\mod\github.com\helix-bedrock\world@v0.0.0-20261229182914-7d3d17f2afea\hxdb`
  và wrapper `...\world\mcdb` (`mcdb.Config{Blocks: nil}.Open(dir)` — comment trong `mcdb/db.go`: “without Blocks, level keys, players and level.dat work; column calls return ErrNoBlocks”).
- `world/open/world.go` mở DB bằng `hxdb.Config{Log: ..., Blocks: ..., SkipBlockEntities: true, LightItems: player.LoadsCold}.Open(dir); w.db, w.Store, w.playerStore = db, mcdb.WorldStore(db), mcdb.PlayerStore(db)`.
- `mcdb/player.go`: key lookup `player_<id>` (NBT `MsaId`, `SelfSignedId`, `ServerId`), data record key `player_server_<uuid>` chứa NBT player; `mcdb.PlayerStore(db).LoadPlayer(mcdb.PlayerIDs{MsaID: ..., SelfSignedID: ...})`.
- Chưa biết MsaID/SelfSignedID của `ItsDinhmcReal`; có thể quét `player_` keys bằng `hxdb`/`mcdb.DB.ForEachLevel` hoặc đọc `players.hx` sau khi xem API `hxdb/db.go` (các lần đọc file này bị user interrupt, chưa đọc được).
- Cách nhanh: copy world ra PC, viết `cmd/inspectplayers/main.go` tạm trong Helix tree (hoặc temp module) dùng `mcdb.Config{}.Open(copyDir)`, dump toàn bộ key `player_*` + NBT player (JSON hoặc in các tag chính: `Inventory`, `Offhand`, `Mainhand`, `SelectedInventorySlot`, `HideArmor`, `Pos`, `Health`, `PlayerGameMode`). Nhớ dọn file tool tạm sau khi xong, không commit.
- `level.dat`: root-only `600`; copy bằng `su -c 'cp ... /data/local/tmp/level_copy.dat; chmod 644 ...'` rồi `adb pull`; NBT little-endian không nén sau 8-byte header (version 10 + length). Script parse cũ ở `C:\Users\Dinhmc\AppData\Local\Temp\opencode\recheck_0009\` (đọc bằng UTF-8-sig vì có BOM).
- Pull world an toàn: dùng root `tar` hoặc copy; tránh đọc trực tiếp file đang được server sửa. Tốt nhất hỏi user rời world hoặc chấp nhận snapshot auto-save hiện tại; **không dừng server khi chưa hỏi**.

## 5. Commands / môi trường hay dùng
- ADB: `C:\Users\Dinhmc\AppData\Local\Temp\opencode\android_toolchain\sdk\platform-tools\adb.exe`
  - `& $adb connect 192.168.1.234:37245`; kiểm tra `& $adb devices -l`.
  - Shell: `& $adb -s 192.168.1.234:37245 shell "su -c '...'"`. Tránh nested quote phức tạp: viết script local rồi `adb push` vào `/data/local/tmp/` và chạy `su -c 'sh /data/local/tmp/script.sh'`.
  - Toolbox toybox grep BRE `\|` không đáng tin; dùng `grep -E`.
  - `adb shell input text` hỏng chữ hoa/khoảng trắng; dùng chữ thường.
- Scripts device cũ: `C:\Users\Dinhmc\AppData\Local\Temp\opencode\bdsbox\` (gồm `live_query.sh`, `recheck_props.sh`, `collect_recheck.sh`, `restart_check_0009.sh`, `live_root.sh`, v.v. — kiểm tra nội dung trước khi dùng lại; một số script chứa path/endpoint cũ).
- Quyền root: `su -c` trên device; app điều khiển qua `bds_rootd` socket `${base}/run/rootd.sock` + token file (không ghi token ra ngoài).
- Build Helix ARM64:
  ```
  $env:GOPATH='C:\Users\Dinhmc\AppData\Local\Temp\opencode\gopath'
  $env:GOMEMLIMIT='1024MiB'
  cd C:\Users\Dinhmc\AppData\Local\Temp\opencode\helix
  $env:GOOS='linux'; $env:GOARCH='arm64'; $env:CGO_ENABLED='0'
  & 'C:\Users\Dinhmc\AppData\Local\Temp\opencode\go126\go\bin\go.exe' build -ldflags="-checklinkname=0 -s -w" -o helix-arm64-localmod ./cmd/helix
  ```
- Build app nếu cần:
  ```
  JAVA_HOME=C:\Users\Dinhmc\AppData\Local\Temp\opencode\android_toolchain\jdk\jdk-17.0.21.1+2
  ANDROID_HOME=C:\Users\Dinhmc\AppData\Local\Temp\opencode\android_toolchain\sdk
  ANDROID_NDK_HOME=C:\Users\Dinhmc\AppData\Local\Temp\opencode\ndk\android-ndk-r27c
  ...\gradle\gradle-8.7\bin\gradle.bat --offline --no-daemon assembleDebug
  ```
  APK: `android_app\app\build\outputs\apk\debug\app-debug.apk`.
- Patch/backup quy ước: backup binary cũ vào `native_bds/backups/` trước khi deploy; không commit binary 58 MB; Helix license PolyForm Noncommercial 1.0.0 (chỉ dùng cá nhân, không bán binary); giữ nguyên patches/artifact cũ.
- Deploy/restart cũ tham khảo `recheck_0009\restart_check_0009.sh` / evidence; nhớ `RESTART helix` graceful để `Server stop requested` và save world. Nếu sửa binary phải `chmod +x` và backup bản cũ trước.

## 6. File/source trọng tâm cho 2 lỗi mới
- `C:\Users\Dinhmc\AppData\Local\Temp\opencode\helix\actor\player\offhand_parity.go` — `swapOffhand()`
- `...\helix\actor\player\player_input.go` (~line 295: xử lý `InputFlagSwapOffhand`)
- `...\helix\actor\player\combat_death.go` (~line 422: `PlayerActionSwapOffhand`)
- `...\helix\actor\player\player_send.go` — `sendHeld`, `sendOffhand`, `sendEquipment`, `sendOwnItems`
- `...\helix\actor\player\container_player_items.go` — lưu inventory NBT (`Inventory`, `Armor`, `Offhand`, `Mainhand`, `SelectedInventorySlot`), `handleMobEquipment`
- `...\helix\actor\player\container_request.go` — xử lý transaction đổi tay.
- `...\helix\game\container\inventory.go` — `SendSlot`/`sendSlots`.
- `...\helix\actor\player\combat_armorvisibility.go` — invisible armor.
- `...\helix\actor\player\player_send.go` / nơi tick player để tìm call `tickArmorVisibility()`; tìm toàn repo `ToggleArmorVisibility` (kể cả protocol module cache) và handler dispatch.
- Protocol module: `C:\Users\Dinhmc\AppData\Local\Temp\opencode\gopath\pkg\mod\github.com\helix-bedrock\protocol@v0.0.0-20261229222257-3f57f16e1b8f` (nếu cần tra packet).
- Log device: `/data/local/tmp/native_bds/data/logs/loader.log`; config: `/data/local/tmp/native_bds/data/server.properties`.
- Evidence cũ: `native_bds/experiments/helix_native/evidence/offhand_settings_*`, `app_ui_live_*`.
- Docs sẽ cần sửa sau khi fix: `native_bds/experiments/helix_native/README.md`, `native_bds/README.md`, `native_bds/VERIFY.txt`, `docs/NATIVE_APP_LIMITATIONS.md`, `android_app/README.md` (đang ghi offhand chờ client test; phải cập nhật kết quả user test + fix + invisible armor).

## 7. Những điều KHÔNG được quên
- User đang bực vì mất kiếm; ưu tiên **cứu item** và xác nhận với user trước khi làm thay đổi world/player data. Không tự ý `/give` bừa hoặc xóa/khôi phục đè.
- Không được che giấu giới hạn Helix: không có Script API (VeinMiner/ZenRegeneration là plugin Go compile cứng); behavior-pack JS không chạy; app không có toggle experiment (experiment nằm trong `level.dat`); `difficulty` Helix không có query, app đồng bộ qua `server.properties`.
- `server.properties` trên device đang được app ghi; tránh đọc/ghi đồng thời gây race ngắn; backup timestamped nằm ở `data/backups/`.
- Không chạy thêm lệnh adb/sửa file cho đến khi viết xong handoff này (user đã yêu cầu tạm ngưng; có mấy lệnh đọc file bị interrupt giữa chừng, không ảnh hưởng state).
- Khi bắt đầu lại: hỏi user xác nhận có muốn tiếp tục điều tra mất kiếm không, và xin thêm mô tả thao tác (bấm F hay nút nào, offhand lúc đó có gì, kiếm tên gì/enchant gì) — nhưng vẫn có thể đọc NBT trước để tự xác minh.
