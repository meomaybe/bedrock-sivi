# Helix 1.26.70 native ARM64 — server Bedrock thật không còn box64 (RMX3235)

Đường chạy server **duy nhất** từ 2026-12-31: **Helix** — server Bedrock viết lại bằng Go
từ BDS decompile, theo **game 1.26.70 / protocol 2259**, build **native ARM64 tĩnh**
(`CGO_ENABLED=0`) chạy trực tiếp trên kernel `aarch64` của RMX3235 (Android 11,
userspace 32-bit `armeabi-v7a`, **không cần `/system/bin/linker64`**, không cần box64).
Toàn bộ đường box64/BDS cũ đã bị gỡ khỏi vận hành (`box64` đổi tên thành
`box64.disabled`; `bds_rootd` 1.3.0 chỉ còn 3 mode `helix | headless | jni`, mặc định
`helix`; app cũng mặc định `helix_native`). Từ **2027-01-01**: `bds_rootd` **1.4.1** +
Helix mod **9 patch** (0001 lưu identity key, 0002 hook console `__bds_export` +
`debug.FreeOSMemory()`, 0003 plugin Go `plugin/localmods` thay hiệu ứng 2 pack Script
API — xem mục 2b, 0004 gửi resource pack cho client, 0005 LAN discovery mới cho client
1.26.70+, 0006 tăng tỉ lệ sapling dark oak 0.05 → 0.10, 0007 cho phép offer LAN anonymous
khi offline, 0008 đọc `world_*_packs.json` từ world BDS giữ lại `<world>-bds`, 0009 bật
thử nghiệm **Off-hand Parity** + **Nether Spawning Balance**, sửa `mob-spawning` mặc định
**true** (`config.go`), thêm realtime `/changesetting mob-spawning`) + nút
**Export .mcworld** trong app (world đang active được export trực tiếp không cần dừng
server; world khác hoặc server đã dừng thì export offline — xem mục 6, 7, 8). Bản 1.4.1 +
app build 07:27 sửa lỗi import `.mcaddon`/`.mcpack`: addon dạng thư mục (VeinMiner), tên
pack có `§`/khoảng trắng (ZenXveda), lệnh rootd `WRITE/RENAME/COPY/COPYIN/EXPORT` dùng TAB
cho đường dẫn có khoảng trắng, và symlink `<base>/helix/{behavior,resource}_packs` để Helix
thấy pack của app. Từ **10:41 +07 cùng ngày**: binary `helix` trên máy là bản **patch
0001..0008** (58.458.272 B, sha256 `decdd6f7...aa0e2e`): client Bedrock 1.26.71 thật đã
thấy server ở tab Worlds và join qua LAN, nhận đủ 2 resource pack (ZenXveda + VeinMiner),
spawn vào world `SinhTon`; app build 10:45 +07 (sha256 `8fafa234...bfe481`) đóng gói
`root_daemon.sh` mới có symlink `resource_packs`. Từ **12:13 +07 cùng ngày**: binary
`helix` trên máy là bản **patch 0001..0009** (58.523.808 B, sha256
`21939eda...49b07d`; `RESTART helix` 05:13:56Z → log
`Experiments enabled="[nether_spawning_balance offhand_parity]"`, `Server started`) và
app build 12:30 +07 thêm tab **Settings → Live (world)** gửi lệnh console realtime
(difficulty, mob-spawning, allow-cheats, simdistance, gamerule, time/weather, lệnh bất kỳ;
lưu key vào `server.properties`). Chi tiết ở mục 2c, 4, 7, 8. Từ **13:02 +07** máy tự
online lại (user không đụng gì; máy không reboot, `helix` pid 28225 vẫn chạy từ 12:13):
đã query lại console (`doMobSpawning=true`, `simdistance` 4 chunks, `gamerule` list),
xác nhận `level.dat` có `Difficulty=1` (easy) + đủ experiment, cài APK 12:30 lên máy lúc
13:03:45 +07, test thật tab Live (refresh, difficulty, gamerule, mob-spawning + lưu
server.properties, lệnh tự nhập) và `RESTART helix` lúc 13:10 xác nhận giá trị được giữ
sau restart. Còn lại cần client thật join để test offhand/farm (mục 8).

> **Nguồn & giấy phép:** source `https://github.com/helix-bedrock/helix`, commit
> `d750f8b93c1bd50cd6938080cc98461617194dc2` (2026-12-30). Giấy phép **PolyForm
> Noncommercial 1.0.0** (dùng cá nhân / server không bán Helix: OK; không bán lại binary).
> Helix tự nhận *"in early development, not ready for real servers yet"*; mục tiêu
> "100% hành vi BDS" là **đang hướng tới**, xem mục 8 để biết phần đã kiểm chứng và
> phần còn thiếu so với BDS.

## 1. Vì sao đổi từ BDS+box64 sang Helix

| | BDS 1.26.70.3 + box64 (cũ) | Helix 1.26.70 native (hiện tại) |
|---|---|---|
| Kiến trúc | x86_64 BDS chạy qua box64 + glibc aarch64 | Go static ARM64 chạy thẳng trên kernel |
| Khởi động | ~5p51s–7p11s | **~8–9 s** (lần đầu có convert world ~9 s) |
| RAM (RSS) | ~2,0–2,3 GB | **~284–410 MB** (16 thread, chơi 1 người) |
| MemAvailable | ~0,86–0,94 GB | **~2,0–2,4 GB** (máy 4 GB) |
| Cổng | TCP 19132 (NetherNet) + LAN UDP 7551 | TCP 19132 (NetherNet) + LAN UDP 7551 |
| Thế giới | BDS LevelDB | BDS LevelDB **tự động convert** sang `.hx` (giữ bản gốc), world mới sinh vanilla |

## 2. Bản mod Helix của repo này

Để server dùng thật thuận tiện (BDS lưu identity key khi gõ `serveridentity save`; Helix
**chưa có lệnh này** nên mặc định sinh key dùng 1 lần rồi mất, client phải tin server lại
sau mỗi lần restart), để app export được world ra `.mcworld`, để có hiệu ứng VeinMiner +
ZenXveda thật (2 pack gốc cần Script API mà Helix chưa có), để client nhận được resource
pack, để server hiện trên tab Worlds của client 1.26.70+ và join được qua LAN, để world
BDS convert vẫn giữ pack list, và để bật thử nghiệm Off-hand Parity + sửa mob spawning/farm
sắt, bản build đã áp **9 patch** trong `patches/` (thứ tự bắt buộc 0001 → 0009):

- `patches/0001-save-identity-key-automatically.patch` — trong `cmd/helix/main.go` đặt
  `conf.NetherNet.SaveIdentityKey = true`: key đầu tiên sinh ra được ghi vào
  `keys/server_identity_key.pem`, các lần sau log `server identity key loaded`.
  Đã kiểm chứng sau khi người chơi rời server (14:59:06Z `Player disconnected`):
  - 15:00:23Z START với binary patch 0001 (pid 21387) → 15:00:31.614Z
    `server identity key generated and saved path=keys/server_identity_key.pem`
    (file 288 B, mode 0600, sha256 `a8cefb99542ce8007cbd24b76c892b9cce70e88c5d62676b4b1cd243b85d923b`);
  - 15:00:39Z `RESTART helix` (pid 21621) → 15:00:47.383Z
    `server identity key loaded path=keys/server_identity_key.pem`.
  (Bản chạy lúc join thử 14:45 UTC là bản gốc chưa mod, giữ ở `helix.v1`
  sha256 `a1d939ff...e2c36950`.)
- `patches/0002-console-export-bds-command.patch` — trong `cmd/helix/console.go`, vòng đọc
  console nhận lệnh nội bộ `__bds_export <dst_abs>` (không phải lệnh Minecraft, player
  không gõ được): log `bds_export_start`, gọi `srv.ExportBDS(dst, nil)` trong lúc server
  vẫn chạy (không dừng world), log `bds_export_ok dst=... time=...` hoặc
  `bds_export_failed dst=... err=...`, rồi gọi `debug.FreeOSMemory()` để trả heap của bản
  export về OS (nếu không, Go giữ heap ~578 MB thay vì ~120 MB như trước export).
  Đã kiểm chứng: test cô lập (world copy, port 19133) `bds_export_ok` sau 8.9 s, output 85 MB;
  production (xem mục 8) 2 lần live export 12.0 s và 10.9 s, RSS sau export 120.016 kB.
  `ExportBDS` là code sẵn có của Helix (`server.go`: ghi world ra LevelDB giống BDS); patch
  chỉ thêm đường gọi từ console + trả bộ nhớ.
- `patches/0003-compiled-localmods-plugins.patch` — thêm package `plugin/localmods/` (8 file
  `.go`, gồm test) và đăng ký 2 plugin Go trong `cmd/helix/main.go` (`conf.Plugins = append(...,
  &localmods.VeinMiner{}, &localmods.ZenRegeneration{})`); patch áp sạch trên nền 0001+0002.
  Chi tiết ở mục 2b. Tất cả patch trong `patches/` đều LF, không BOM.
- `patches/0004-send-resource-packs-to-clients.patch` — 28.887 B, sha256 `9ae83342d57ec40364fe1d805213e78254aafa3d9e16ea1c76f6914349012b76`,
  LF no BOM: set `network.Config.Packs` và thêm luồng gửi ResourcePacksInfo/Stack/Download +
  xử lý ResourcePackClientResponse (`server/network/packs.go`, `inside.go`, `transport.go`,
  `server.go`, `config.go`, `server/config/{properties,settings}.go`); thêm
  `server/pack/resource.go` (`OpenResourcePacks`) đọc `world_resource_packs.json` (kể cả
  subpack). Test `evidence/resourcepack_helix_test_results.txt` (29 top-level PASS, gồm
  `TestResourcePackDownload`, `TestOpenResourcePacks*`). Kiểm chứng production: client thật
  join 02:42:10Z và 02:53:45Z nhận `resource packs offered packs=2 required=true` →
  `downloaded packs=2` → `loaded packs=2` → `Player connected` → `Player spawned`
  (`evidence/resourcepack_helix_deploy_evidence.txt`).
- `patches/0005-lan-discovery-reliable-signals.patch` — 70.954 B, sha256 `98a1edc206c3664a83144f914b1cfa6a7a4a63c56e97189d76fa6a5c76be896c`,
  LF no BOM: thêm subpackage `server/network/lan` (Request/Response/Message/ReliablePacket +
  AcknowledgementPacket, retransmission, local-only hardening `isLocal`/`maxPeers`/`AllowPublic`/
  `LocalAddr()`/`Notify(nil)` an toàn, so sánh HMAC bằng `hmac.Equal`) và chuyển
  `server/network/transport.go` + `inside.go` sang dùng nó. Client 1.26.70+ gửi discovery
  packet ID 3 (ReliablePacket); bản cũ log `decode: unknown packet ID: 3` nên server không
  hiện trên tab Worlds. Client legacy vẫn nhận MessagePacket; probe phản hồi ResponsePacket
  và Ack ReliablePacket. Test: `./server/network/lan`, `./test/server/network`,
  `./plugin/localmods` — 64 top-level PASS, 47 subtest PASS
  (`evidence/lan_sapling_helix_test_results.txt`).
- `patches/0006-dark-oak-sapling-chance.patch` — 2.662 B, sha256 `1c676d7fbea7fbca3039d03ab29d9ea6691d4f9037f7ca560d533bd4d02c33b0`,
  LF no BOM: `plugin/localmods/tables.go` thêm `const darkOakSaplingChance = 0.1` (vanilla
  0.05) và dùng cho `minecraft:dark_oak_leaves` (giữ `apple: true`); loại cây khác giữ
  nguyên (jungle 0.025).
- `patches/0007-allow-anonymous-offline-lan-offers.patch` — 905 B, sha256 `43c3f67b750c153bac5f29974034226e0195f2b044ba78355ef1be5ab6ea1909`,
  LF no BOM: `cmd/helix/main.go` đặt `conf.NetherNet.AllowAnonymous = !conf.OnlineMode` cạnh
  `SaveIdentityKey = true`. Client join từ tab Worlds gửi NetherNet offer không có identity
  assertion → trước đây bị chặn `rejecting anonymous identity because AllowAnonymous is
  false` / `anonymous identity not allowed [signaling with code 37]`; offline mode
  (`online-mode=false`) giờ nhận, online mode vẫn bắt identity.
- `patches/0008-read-pack-lists-from-kept-bds-world.patch` — 5.542 B, sha256 `0189cd6de82f667a39389e0653c97ec56f57035ea1c03b3c688115f771a83d8e`,
  LF no BOM: `server/pack/pack.go` thêm `bdsSuffix = "-bds"` và `readList(worldDir, name)`
  đọc `<world>/<name>`, nếu không có thì đọc `<world>-bds/<name>`; `server/pack/resource.go`
  dùng `readList`; test mới `TestOpenKeptBDSList`, `TestOpenResourcePacksKeptBDSList`
  (`./test/server/pack` 8/8 PASS, `evidence/lan_join_helix_test_results.txt`). Nhờ vậy pack
  list nằm trong world BDS giữ lại (`SinhTon-bds/`) vẫn được Helix đọc sau khi convert;
  list trong world Helix (nếu có) được ưu tiên.
- `patches/0009-offhand-parity-experiments-live-settings.patch` — 58.747 B, sha256
  `e3fb0dc1949f6a3bb82b74c68006f5376ccfff4104a81fd3fdbf62aa6b3053f8`, LF no BOM, 49 file
  (+536/−99), áp sạch trên nền upstream `d750f8b9...` + patch 0001..0008: bật experiment
  **Off-hand Parity** + **Nether Spawning Balance** khi mở world/StartGame (`actor/player/
  experiments.go`, `offhand_parity.go`, `world/open/world.go`, `server/network/network.go`
  — xem mục 2c), cho offhand dùng item/đặt block/ăn/rìu/xô/nỏ/cung/khiên và đổi main ↔
  offhand (F / nút mặt trái), `mob-spawning` mặc định **true** (`config.go` `DefaultConfig`
  thêm `MobSpawning: true`; trước đó field thiếu nên false), thêm `mob-spawning` vào
  `BoolSettingName` để `/changesetting mob-spawning true|false` đổi realtime
  (`command/vanilla/server.go`, `actor/player/player_serversettings.go`), thêm test
  `TestActingHand`, `TestUsingStackOffhand`,
  `TestMobSpawningLive` + ca `changesetting mob-spawning` trong `TestServerCommands`.
  Evidence: `evidence/offhand_settings_helix_build_info.txt`,
  `offhand_settings_helix_test_results.txt`, `offhand_settings_helix_deploy_evidence.txt`.

Trạng thái binary (2027-01-01):
- `helix` trên thiết bị = bản **patch 0001..0009**: 58.523.808 B, sha256
  `21939eda572c4d775319166cb46fe82ca5e7d7fab94dde328bf2f186e049b07d`
  (`evidence/offhand_settings_helix_build_info.txt`), deploy + `RESTART helix` 12:13 +07 →
  `Server started` 05:14:02.835Z, log `Experiments enabled="[nether_spawning_balance
  offhand_parity]" previously_toggled=true`.
- Bản **patch 0001..0008** trước đó: 58.458.272 B, sha256
  `decdd6f722577e0a7e20f16e8b08f1d724370cdd6f4db82d5c7f4019bbaa0e2e`
  (`evidence/lan_join_helix_build_info.txt`), deploy 10:37 +07, `RESTART helix` 10:41 +07 →
  `Server started` 03:41:45.330Z; giữ ở `backups/helix_patch0001_0008_lanjoin.bak`.
- Các bản trước giữ trên máy trong `backups/`:
  `helix_patch0001_0008_lanjoin.bak` (`decdd6f7...aa0e2e`, patch 0001..0008),
  `helix_patch0001_0007_lanjoin.bak` (`8476a849...6eaa80`, patch 0001..0007),
  `helix_patch0001_0006_lan_sapling.bak` (`acdff257...070a80`, 0001..0006),
  `helix_patch0001_0004_rp.bak` (`8990c52d...1214b`, 0001..0004),
  `helix_patch0001_0002_0003_localmod.bak` (`08423f15...6ec083`),
  `helix_patch0001_0002_export.bak` (`bd6d95c0...f016f21c`).
- `helix.v2-identity` = bản **chỉ patch 0001** trước đó: 58.327.200 B,
  sha256 `938507aa2530dbf341be40b694412986e728b7eb7f916f2f5ef9a8c72437d9f1`.

Build lại (Go **1.27.5**; `go.mod` yêu cầu ≥ 1.26.7; module cache cần mạng/lần đầu):

```bash
git clone https://github.com/helix-bedrock/helix && cd helix
git checkout d750f8b93c1bd50cd6938080cc98461617194dc2
# patch lưu trong repo đều LF, không BOM; apply tuần tự 0001 → 0010
for p in 0001-save-identity-key-automatically 0002-console-export-bds-command \
         0003-compiled-localmods-plugins 0004-send-resource-packs-to-clients \
         0005-lan-discovery-reliable-signals 0006-dark-oak-sapling-chance \
         0007-allow-anonymous-offline-lan-offers 0008-read-pack-lists-from-kept-bds-world \
         0009-offhand-parity-experiments-live-settings 0010-offhand-sync-and-invisible-armor-fix; do
  git apply "/duong/dan/$p.patch"
done
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build \
  -ldflags="-checklinkname=0 -s -w" -o helix-arm64-localmod ./cmd/helix
# Kết quả: ELF64 AArch64 static, 58.458.272 B
# sha256 decdd6f722577e0a7e20f16e8b08f1d724370cdd6f4db82d5c7f4019bbaa0e2e
```

`-checklinkname=0` cần cho Go 1.23+ vì Helix linkname một vài symbol nội bộ; binary
không phụ thuộc thư viện động nào (`file`: ELF 64-bit LSB executable, ARM aarch64, statically linked).

## 2b. `plugin/localmods` — plugin Go biên dịch cứng vào Helix (patch 0003, 2027-01-01)

Hai behavior pack gốc (`Vein Miner + Tree Capitator` 1.1.0 và `ZenXveda Java Regeneration
Pro BP` 2.0.7) đều viết bằng Script API `@minecraft/server`. Helix ở commit này **không có
script engine** nên 2 pack chỉ được nạp metadata, script của chúng không tự chạy. Để có hiệu
ứng thật trong game, patch 0003 thêm package Go `plugin/localmods` và đăng ký trong
`cmd/helix/main.go`:

```go
conf.Plugins = append(conf.Plugins, &localmods.VeinMiner{}, &localmods.ZenRegeneration{})
```

Đây là **plugin Go biên dịch vào binary Helix** (dùng cơ chế `helix.Plugin` sẵn có: `Info`,
`Setup`, `Enable`), **không phải Script API**, không phải plugin nạp động/WASM. Bản cài lần
đầu (08:49 +07, patch 0001..0003, 58.392.736 B, sha256 `08423f15...6ec083`) giữ ở
`backups/helix_patch0001_0002_0003_localmod.bak`; binary hiện tại (patch 0001..0008,
58.458.272 B, sha256 `decdd6f7...aa0e2e`) chứa cùng plugin, kèm patch 0006 (dark oak
sapling 0.05 → 0.10).

**VeinMiner** (`Name: VeinMiner`, `Version: 1.1.0`) — port `scripts/main.js` + `scripts/logic.js`:
- Nghe `player.OnBlockDrops` (Normal, `IgnoreCancelled`); chỉ chạy khi **đang sneak**, cầm
  đúng dụng cụ (pickaxe cho quặng, axe cho log/stem, shovel cho cát/đất sét/sỏi, hoe cho cây
  trồng chín), không ở spectator/adventure. Block gốc do vanilla phá (drop/XP/độ bền gốc giữ
  như vanilla); các block nối thêm mới do plugin phá.
- Chuỗi 26 hướng (BFS gần trước, gồm cả block gốc): quặng 128, đất 128, cây 640, cây trồng 96,
  leaf cleanup 768. Cây trồng chỉ ghép cây chín (wheat, carrot, potato, beetroot, torchflower,
  pitcher trên/dưới).
- Drop gom về tâm block gốc (mỗi stack ≤ 64), XP cộng thẳng, Fortune/Silk Touch theo bảng
  `logic.js`; creative không drop/XP; độ bền tính cho từng block nối thêm (Unbreaking roll
  `1/(level+1)`), tool gãy thì xoá tool + sound `random.break` + dòng "alat rusak!".
- Actionbar tiếng Indonesia như script gốc (`§aVein Miner: N blok ...`, `Tree Capitator`,
  `Crop Harvester`, `+N XP`, `(batas maks N)`, `§c— alat rusak!`); sound `dig.stone` /
  `dig.wood` / `dig.grass` / `dig.sand` / `dig.gravel`.
- Tree capitator: sau khi hạ cây, leaf cleanup chạy theo đợt trên tick của region (mỗi tick
  16 leaf + 8 log seed, quét leaf trong bán kính 5, bỏ qua leaf có `persistent_bit`, gom decay
  drop về tâm origin).

**ZenRegeneration** (`Name: ZenRegeneration`, `Version: 2.0.7`) — port `scripts/index.js`:
- Khi enable thì tắt `NaturalRegeneration`, và mỗi tick ép lại `false` nếu có gì bật lên.
- Mỗi tick server xử lý từng player: hồi máu theo saturation/hunger giống JS (heal 1 hp mỗi
  12 điểm ưu tiên; saturation trước, sau đó hunger nếu > 18; peaceful không trừ; chỉ survival;
  tối đa max health), HUD actionbar `!zxsat.<sat>` / mã nháy màu `§a§0`..`§d§4` theo tim
  vừa hồi (flash 6 tick), heartbeat mỗi 20 tick, text đổi thì gửi ngay.
- Player rời/không còn online thì bỏ entry; disable plugin thì dừng tick.

Kiểm chứng (xem mục 8): `go test ./plugin/localmods` **31/31 test PASS** (unit cho bảng/logic,
playertest cho veinminer/crops/soils/durability/enchant/tree/leaf cleanup và regen, servertest
cho 2 plugin trên server thật: `PluginOn`, log active, `NaturalRegeneration=false`, ép tắt lại
khi bị bật, disable/enable lại), `go vet` sạch, `gofmt -l` rỗng. Sau patch 0006 (dark oak
0.10) chạy lại cùng bộ test: vẫn PASS (64 top-level PASS, 47 subtest PASS trong
`evidence/lan_sapling_helix_test_results.txt`). Trên RMX3235: RESTART helix 08:49 +07 nạp
binary mới, log `Plugin enabled plugin=VeinMiner version=1.1.0`, `Plugin enabled
plugin=ZenRegeneration version=2.0.7`, `chain mining active`, `regeneration active
cooldown_ticks=12 natural_regeneration=false`, `Server started`, 0 lỗi/0 cảnh báo, 0 player.

Giới hạn / khác biệt đã biết:
- Client Bedrock 1.26.71 thật đã join được sau khi có plugin (03:18:55–03:19:06Z binary 0007:
  nhận `packs=2`, `Player connected`, `Player spawned`), nhưng **chưa xác nhận trực tiếp
  cảm giác/hiệu ứng trong game** (vein miner khi sneak, actionbar `!zxsat.*`, heart flash,
  rơi sapling dark oak) — cần Content Log/ảnh từ client nếu có lệch.
- Script API vẫn chưa có trong Helix; 2 behavior pack vẫn nằm trong thế giới nhưng script
  không chạy — hiệu ứng thật đến từ plugin Go. Resource pack (ZenXveda + VeinMiner) đã được
  gửi cho client từ patch 0004 (pack list đọc từ `SinhTon-bds` nhờ patch 0008).
- Khác JS nhỏ: `formatSaturation` dùng float32 (JS double); `UpdateNeighbours` được gọi thêm
  sau khi đặt block; item không có trong registry bị bỏ qua khi spawn drop; thứ tự
  setblock/update của API Helix khác Script API ở vài chi tiết.

## 2c. Off-hand Parity + setting realtime + sửa farm sắt (patch 0009, 2027-01-01 12:13 +07)

Bối cảnh: bật thử nghiệm **Off-hand Parity**, cho chỉnh setting world realtime trong app, và
báo **farm sắt không chạy sau khi mang world từ local lên**. Nguyên nhân tìm được:

1. `server.properties` trên máy **không có key `mob-spawning`** → Helix mặc định
   `Config.MobSpawning = false` → `level.NoMobSpawning = true` → `Host.naturalSpawning()`
   (`DoMobSpawning && !NoMobSpawning`) luôn **false**: không mob nào spawn tự nhiên (kể cả
   mob của farm kiểu spawn tự nhiên); gamerule `doMobSpawning` cũng phải true.
2. World `SinhTon` để **difficulty=peaceful** (trong `level.dat`; `server.properties` cũ
   ghi `difficulty=peaceful` — Helix **không đọc** key `difficulty` từ server.properties) →
   hostile mob kiểu zombie dọa dân làng không spawn/tồn tại. Đã đổi realtime sang `easy`
   bằng `/changesetting difficulty easy`; app ghi thêm `difficulty=easy` vào
   server.properties cho đồng bộ. **Lưu ý**: difficulty là thuộc tính world (`level.dat`),
   không phải key khởi động của Helix.

Sửa trong patch 0009 (`0009-offhand-parity-experiments-live-settings.patch`, 58.747 B, sha256
`e3fb0dc1...b3053f8`, 49 file +536/−99):

- **Tự động bật Off-hand Parity (source 2027-01-02)**: `world/open/world.go` tự bật
  `offhand_parity:1` + `experiments_ever_used:1` + `saved_with_toggled_experiments:1` trong
  `level.dat` khi tạo/mở mọi world (world cũ, world BDS đã convert), giữ nguyên experiment
  khác và lưu ngay khi mở; không cần sửa `level.dat` thủ công nữa. Cần build/deploy lại binary
  Helix để áp dụng trên máy.
- **Experiment Off-hand Parity**: `actor/player/experiments.go` thêm `ExperimentEnabled` /
  `offhandParity()` đọc `experiments` của `level.dat` (`offhand_parity`,
  `nether_spawning_balance`...); `world/open/world.go` giữ `Experiments` +
  `experiments_ever_used`; `player_join.go` copy vào `Host`; `server.go` gọi
  `listener.SetExperiments(...)`; `server/network/network.go` giữ `experimentSet`
  (atomic) và `packs.go` gửi trong ResourcePackStack + StartGame; `player_send.go` gửi
  experiment hiện tại. Log khi mở world: `Experiments enabled="[nether_spawning_balance
  offhand_parity]" previously_toggled=true`. World `SinhTon` đã có sẵn 2 experiment này
  trong `level.dat` (`offhand_parity:1`, `nether_spawning_balance:1`) nên không phải sửa
  world. **App chưa có nút bật/tắt experiment** (nằm trong level.dat; UI chỉ ghi chú trạng
  thái) — muốn đổi phải sửa level.dat hoặc mở world bằng client/BDS.
- **Hành vi offhand khi experiment bật** (`offhand_parity.go`, `container_player_items.go`,
  `block_placing.go`): transaction `UseItem`/`UseItemOnEntity`/`ReleaseItem` mang `Hand`
  offhand sẽ tác động lên stack offhand (`enterHand`/`leaveHand` + `heldSlot()`), nên đặt
  block, ăn/uống, rìu bóc vỏ, xô (múc/đổ/sữa/bucket mob), nỏ/cung/trident/khiên, bình
  thuốc, pháo hoa, la bàn lodestone, bản đồ, giáp (mặc từ offhand), tương tác armor
  stand... dùng được từ tay trái. **Đánh / jab / vung tay vẫn dùng main hand**
  (`UseAsAttack`). **Đổi tay**: client gửi `SwapOffhand` (cờ `InputFlagSwapOffhand` trong
  PlayerAuthInput và action `PlayerActionSwapOffhand`), server đổi stack hotbar đang chọn
  ↔ offhand, gửi lại held/offhand/equipment; hai tín hiệu trong 2 tick bị gộp làm một lần
  bấm. Đòn tấn công/jab vẫn main hand.
- **`mob-spawning` mặc định true**: `config.go` `DefaultConfig()` thêm `MobSpawning: true`
  (trước thiếu → zero value false), `server/config/settings.go` cập nhật mô tả key
  `/changesetting mob-spawning true`; `actor/player/player_serversettings.go` thêm
  `Host.MobSpawning()` / `SetMobSpawning()` (override `level.NoMobSpawning` bằng atomic:
  0 = theo level, 1 = tắt, 2 = bật; mất khi restart), `naturalSpawning()` dùng nó.
- **Realtime settings**:
  - `/changesetting mob-spawning true|false` — Helix extension của `BoolSettingName`
    (`command/vanilla/server.go`: `settingMobSpawning = "mob-spawning"`, `Options()`);
    trả `commands.change-setting.success params=[mob-spawning]`; **chỉ giữ đến khi
    restart** nên app lưu `mob-spawning` vào `server.properties`.
  - `/changesetting allow-cheats true|false`, `/changesetting difficulty <...>` +
    `/difficulty <...>` — có sẵn của Helix; difficulty lưu trong `level.dat` (world save),
    app lưu thêm key `difficulty`.
  - `/simdistance <4..12>` — đổi ngay đến khi stop; muốn giữ phải đặt `tick-distance`
    trong server.properties (app lưu khi bấm trong tab Live).
  - `/gamerule <rule> <value>` — lưu trong `level.dat`; `/gamerule` (không tham số) in
    `name = value, ...`, `/gamerule <rule>` in `rule = value`.
- **Test**: `TestActingHand` / `TestUsingStackOffhand` (`actor/player/offhand_parity_test.go`),
  `TestMobSpawningLive` (`actor/player/mob_spawning_test.go`), `TestServerCommands` mở rộng
  với `changesetting mob-spawning false/true` + kiểm `Host.MobSpawning()`
  (`evidence/offhand_settings_helix_test_results.txt`; tất cả PASS). `gofmt`/`go vet` sạch.
- **Deploy 12:13 +07**: binary mới 58.523.808 B sha256 `21939eda...49b07d`, backup
  `backups/helix_patch0001_0008_lanjoin.bak`; backup `server.properties` →
  `backups/server.properties.before_0009`; thêm `mob-spawning=true`, đổi `difficulty=easy`
  (giữ `tick-distance=4`, không nâng view/tick distance); `RESTART helix` → loader pid
  28225, log `Experiments enabled=...`, pack + localmods nạp đủ, `Server started`
  05:14:02.835Z; console `changesetting mob-spawning false/true`, `changesetting difficulty
  easy`, `changesetting allow-cheats true` đều log success. Chi tiết:
  `evidence/offhand_settings_helix_deploy_evidence.txt`.

## 3. Bố trí trên thiết bị (`/data/local/tmp/native_bds/`)

```
/data/local/tmp/native_bds/
├── helix/
│   ├── helix                    58.523.808 B, sha256 21939eda...49b07d (patch 0001..0009, chạy từ 12:13 +07)
│   ├── helix.v2-identity        58.327.200 B, sha256 938507aa...37d9f1 (chỉ patch 0001, bản trước)
│   ├── helix.v1                 58.327.200 B, sha256 a1d939ff...e2c36950 (bản gốc chạy lúc join thử)
│   ├── worlds/
│   │   ├── SinhTon/             world Helix hiện tại (world.hx, level.hx, level.dat, blocks.hx, players.hx,
│   │   │                        overworld/, nether/, bds/, journal/, levelname.txt); KHÔNG có world_*_packs.json;
│   │   │                        level.dat có experiments {offhand_parity:1, nether_spawning_balance:1,
│   │   │                        experiments_ever_used:1, saved_with_toggled_experiments:1}
│   │   └── SinhTon-bds/         world BDS gốc Helix giữ lại khi convert; chứa world_resource_packs.json +
│   │                            world_behavior_packs.json (+ history) — patch 0008 đọc fallback từ đây
│   ├── keys/                    server_identity_key.pem
│   ├── behavior_packs -> /data/local/tmp/native_bds/packs/behavior_packs  (symlink, root_daemon.sh tạo)
│   ├── resource_packs -> /data/local/tmp/native_bds/packs/resource_packs  (symlink, root_daemon.sh tạo)
│   ├── permissions.json, allowlist.json, banned-ips.json, banned-players.json
│   └── (cwd của tiến trình helix; memwatch/ được tạo khi chạy)
├── worlds -> /data/local/tmp/native_bds/helix/worlds   (symlink; app Worlds & Packs đọc worlds/)
├── data/
│   ├── server.properties        config Helix đọc qua -config (Settings app sửa file này)
│   └── logs/loader.log          stdout/stderr của helix (log slog)
├── exports/                     thư mục staging tạm của EXPORTBDS (rỗng khi không export)
├── bds_rootd                    1.4.1 (ELF32 ARM 587.992 B, sha256 08fa5a0b...b96c68b)
├── root_daemon.sh               mode helix|headless|jni, mặc định helix; tạo symlink helix/{behavior,resource}_packs
├── bdsbox/arm64/box64.disabled  box64 runtime đã vô hiệu hoá; BDS vẫn nằm ở bdsbox/bds (không chạy)
└── backups/
    ├── bds2670_world_before_helix_20261231-213943.tar.gz   world BDS 26.70 gốc (2,7 MB)
    ├── helix_bds_original/Bedrock level-bds                bản BDS gốc do Helix đổi tên khi convert
    ├── bds_rootd_1.3.0.bak                                 rootd 1.3.0 (sha256 261e7da4...b540)
    ├── bds_rootd_1.4.0.bak                                 rootd 1.4.0 (97db36c9...7b0f9, bản trước 1.4.1)
    ├── helix_patch0001_0002_export.bak                     helix patch 0001+0002 (58.327.200 B, bd6d95c0...f016f21c)
    ├── helix_patch0001_0002_0003_localmod.bak              patch 0001..0003 (08423f15...6ec083, bản 08:49)
    ├── helix_patch0001_0004_rp.bak                         patch 0001..0004 (8990c52d...1214b, RP)
    ├── helix_patch0001_0006_lan_sapling.bak                patch 0001..0006 (acdff257...070a80, LAN + sapling)
    ├── helix_patch0001_0007_lanjoin.bak                    patch 0001..0007 (8476a849...6eaa80, LAN join)
    ├── helix_patch0001_0008_lanjoin.bak                    patch 0001..0008 (decdd6f7...aa0e2e, bản trước 0009)
    ├── server.properties.before_0009                       config trước 0009 (difficulty=peaceful, thiếu mob-spawning)
    ├── server.properties.bds2670.20261231-213943           config BDS cũ
    └── server.properties.before_helix.20261231-214428
```

Tiến trình: `bds_rootd --base ... --mode helix --autostart ...` (root) → fork/exec
`/data/local/tmp/native_bds/helix/helix -config /data/local/tmp/native_bds/data/server.properties`
với cwd = `<base>/helix`, stdin = pipe của daemon, stdout/stderr → `data/logs/loader.log`,
env `GOMEMLIMIT=1024MiB` (có thể override từ env daemon). Không truyền `-lan=false` nên
LAN discovery UDP 7551 bật như BDS; không dùng các flag riêng của Helix (`-udp-port`,
`-testcmds`, ...) để giữ hành vi giống BDS.

## 4. Cấu hình `data/server.properties`

Mẫu đầy đủ: `server.properties.sample` (mẫu cấu hình 36 dòng, có `mob-spawning=true`; file
đang chạy trên máy theo mẫu này nhưng Settings đã chỉnh: `level-name=SinhTon`,
`difficulty=easy` (đồng bộ với difficulty trong `level.dat`), `allow-cheats=true`,
`texturepack-required=true`, `max-threads=8`; `tick-distance=4` giữ nguyên). Các điểm chính:

- `server-port=19132` → NetherNet TCP dual-stack `[::]:19132` + LAN UDP `7551`.
- `online-mode=false` — bắt buộc trên mạng/máy này (xem mục 8); client thật join được; từ
  patch 0007, offline mode cũng nhận NetherNet offer anonymous từ tab Worlds
  (`AllowAnonymous = !OnlineMode`), còn `online-mode=true` vẫn bắt identity.
- `level-name=<tên world>` (hiện tại `SinhTon`; mẫu để `Bedrock level`), `level-seed=`,
  `level-type=vanilla` — **không đặt `flat`**: world mới sinh địa hình thường; world đã
  convert giữ generator/seed gốc.
- `texturepack-required=true` — client phải nhận đủ 2 resource pack (patch 0004) rồi mới
  vào game; log `resource packs offered packs=2 required=true` → `downloaded packs=2` →
  `loaded packs=2` → `Player connected`/`Player spawned`.
- `view-distance=16` (Helix yêu cầu tối thiểu 5), `tick-distance=4`, `max-players=10`,
  `default-player-permission-level=member`; `allow-cheats`/`difficulty`/`gamemode` theo
  Settings (file đang chạy: `allow-cheats=true`, `difficulty=easy`, `gamemode=survival`).
- **`mob-spawning=true`** — bắt buộc cho farm sắt / mob spawn tự nhiên. Từ patch 0009,
  nếu **thiếu key** Helix mặc định `true` (trước đây `Config.MobSpawning` zero value =
  `false` → `NoMobSpawning` → không mob nào spawn tự nhiên, farm sắt đứng). Đổi realtime
  bằng `/changesetting mob-spawning true|false` (mất khi restart) hoặc tab Live của app
  (tự ghi key vào file). Gamerule `doMobSpawning` vẫn phải `true` (lưu trong `level.dat`).
- **`difficulty`** — Helix **không đọc** key này từ server.properties; difficulty thật nằm
  trong `level.dat` (lưu khi world save), đổi realtime bằng `/changesetting difficulty
  <peaceful|easy|normal|hard>` hoặc `/difficulty <...>`. App ghi thêm key cho đồng bộ.
  World `SinhTon` đang là `easy` (trước 0009 là `peaceful` → hostile mob không spawn).
- Các key khác (`max-threads`, `compression-threshold`, `client-side-chunk-generation-enabled`,
  `content-log-file-enabled`, ...) theo mẫu BDS/Helix; key lạ được Helix bỏ qua.

App Settings sửa `<base>/data/server.properties` qua rootd; mỗi lần `START` rootd truyền
đúng file này cho `-config`, không cần sync sang thư mục khác như thời box64.

## 5. Chuyển đổi world BDS 26.70 thật

World BDS 1.26.70 `bdsbox/bds/worlds/Bedrock level` (2,7 MB, 486 chunk, 1.292 block
entity, 33 entity) được copy sang `<base>/helix/worlds/Bedrock level`; lần start đầu Helix
tự convert (`world/level/folder.go`):

```
Converting the BDS world to Helix's format; the BDS world is kept as it is
Converting world phase=orphans chunks=486 MB=14 "block entities"=1292 entities=33 time=1s
Converting world phase=done chunks=486 MB=14 "block entities"=1292 entities=33 time=1s
World converted time=2s
The BDS world is kept dir="worlds/Bedrock level-bds"
World opened dir="worlds/Bedrock level" name="Bedrock level" new=false type=vanilla seed=4916548460936364551 spawn="[53 35]"
```

- Helix đổi tên world BDS gốc thành `Bedrock level-bds` trong `worlds/`; bản này đã được
  chuyển vào `backups/helix_bds_original/` để tab Worlds & Packs không hiển thị trùng.
  (Nếu sau này convert world BDS khác, thư mục `<tên>-bds` sẽ xuất hiện cạnh world mới.)
- World đang dùng trên máy hiện là `SinhTon` (convert từ world BDS 10.177 chunk / 236 MB /
  7.887 block entity / 1.420 entity trong 22 s lúc 02:52:42–02:53:05Z, spawn `[-25 -68]`,
  seed `-7221017933139774913`); bản BDS gốc nằm ở `worlds/SinhTon-bds/` cùng
  `world_resource_packs.json` + `world_behavior_packs.json`. Từ patch 0008, nếu world Helix
  không có 2 file list này thì Helix đọc bản trong `SinhTon-bds/` (list trong world Helix
  được ưu tiên). Đã xác nhận sau khi xoá 2 file copy tay khỏi `worlds/SinhTon`:
  `RESTART helix` 03:41:36Z vẫn log `Resource pack place=0/1` + `Behaviour pack place=0/1`
  rồi `Server started` 03:41:45.330Z.
- Lần start thứ 2 không convert lại: `World opened ... new=false type=vanilla seed=...`
  → dữ liệu world (kể cả thay đổi khi chơi, nether) được giữ qua restart.
- World mới tạo trong Helix mặc định cũng vanilla (`level-type=vanilla`).

## 6. `bds_rootd` 1.4.1 — mode `helix` + `EXPORTBDS` (.mcworld) + đường dẫn TAB cho file/pack có khoảng trắng

- CLI: `--mode helix|headless|jni` (mặc định `helix`); mode `box64` **đã bị xoá** khỏi
  binary/script (mọi tham chiếu box64 còn lại chỉ là ghi chú lịch sử).
- **Mới ở 1.4.1**: helper `split_pair(rest, first, second)` tách 2 tham số bằng TAB (`\t`)
  đầu tiên (trim 2 đầu); nếu không có TAB thì fallback `split_ws(rest, 3)` như cũ (client
  cũ vẫn chạy). Áp dụng cho `WRITE <rel>\t<b64>`, `RENAME <from>\t<to>`,
  `COPY <src>\t<dst>`, `COPYIN <abs_src>\t<dest_rel>`, `EXPORT <src_rel>\t<dest_abs>`.
  Nhờ vậy đường dẫn có khoảng trắng / `§` hoạt động đúng: `worlds/Bedrock level/...`,
  `packs/behavior_packs/Vein Miner + Tree Capitator/...`, file SAF trong cache app.
  (`EXPORTBDS` từ 1.4.0 vốn đã dùng TAB, không đổi.) Test cô lập: TAB + legacy đều OK —
  xem `evidence/pack_import_rootd_parse_test.txt`.
- `START helix` / `START` (mặc định helix): kiểm tra `<base>/helix/helix` tồn tại + `X_OK`,
  `<base>/helix/worlds` là thư mục, `<base>/data/server.properties` tồn tại; fork/setsid,
  pipe stdin, log append, chdir `<base>/helix`, exec `helix -config <base>/data/server.properties`,
  `GOMEMLIMIT` mặc định `1024MiB`, `nice` theo `--nice`.
- `STOP`: ghi `stop\n` vào stdin Helix, chờ tối đa **15 s** (Helix dừng sạch ~1 s), log
  `ctl_response: "helix: sent 'stop' to server stdin"`; nếu không thoát → SIGTERM → SIGKILL.
- `RESTART [mode]`: STOP rồi START (mặc định giữ mode hiện tại / `helix`).
- `CONSOLE <line>`: ghi `<line>\n` vào stdin Helix; gom output mới trong `loader.log` đến
  khi log im 500 ms (tối đa 8 s / 256 KiB), lọc ANSI; Helix log đáp án dạng
  `level=INFO msg=Command part=console command=list key=... params=...` (key dịch của
  Bedrock, params nguyên bản) hoặc `text=...` với lệnh trả text.
- **`EXPORTBDS <world_folder>\t<dest_abs.mcworld>`** (mới ở 1.4.0, phân tách bằng TAB):
  - Validate: `world_folder` không chứa `/ \ tab newline`, không `.`/`..`; `dest_abs` phải
    nằm trong vùng cho phép của `path_allowed_for_host` (`/data/data/`, `/data/user/`,
    `/data/user_de/`, `/data/local/tmp/`, `/sdcard/`, `/storage/emulated/`, `/mnt/user/`,
    `/mnt/pass_through/`) và kết thúc bằng `.mcworld`; world phải có trong
    `<base>/helix/worlds/<world_folder>`.
  - **Nhánh live** (loader đang chạy mode helix, stdin mở, `level-name` trong
    `data/server.properties` trùng `world_folder`): ghi `__bds_export <staging>\n` vào stdin
    Helix; staging là `<base>/exports/.stage-<pid>-<ms>`; poll `loader.log` từ offset trước
    lệnh đến khi gặp `bds_export_ok`/`bds_export_failed` có `dst=<staging>` (timeout 240 s,
    gọi `reap()` mỗi 150 ms để phát hiện helix chết). Server **không bị dừng** trong lúc export.
  - **Nhánh offline** (world khác, hoặc loader đang dừng): copy `data/server.properties` →
    `<base>/exports/.offline-<pid>-<ms>.properties` với `level-name=<world_folder>`, rồi
    fork/exec `<base>/helix/helix -config <tmp> -export-bds <staging> -memwatch-dir=`
    (cwd `<base>/helix`, env `GOMEMLIMIT=512MiB`, stdout/stderr → `.offline-*.log`, chờ tối
    đa 240 s, kiểm tra `staging/level.dat`).
  - Đóng gói: ZIP **store-only** tự viết trong rootd (method 0, CRC32 bảng, local header +
    data + central directory + EOCD, UTF-8 flag 0x0800, tên tương đối `/`, `level.dat` ở gốc
    archive, từ chối symlink/file lạ, giới hạn ZIP32 < 4 GiB; ghi ra `dest.part.<pid>` rồi
    rename). File đích trong `/data/data|/data/user|/data/user_de` được `chown` uid/gid app
    + `chmod 0600`; nơi khác `0644`.
  - Dọn staging `.stage-*` / `.offline-*` / `.tmp-*` trong `<base>/exports` lúc bắt đầu và
    sau khi xong/lỗi (thư mục rỗng khi không export).
  - Trả JSON: `{"ok":true,"world":...,"dest":...,"method":"live"|"offline","files":N,
    "bytes":<tổng byte staging>,"mcworld_bytes":<size file zip>,"duration_ms":N}`; lỗi:
    `{"ok":false,"error":"..."}`; log rootd `exportbds start/ok ...` hoặc `exportbds world=... failed: ...`.
  - **Lưu ý**: main loop của rootd đơn luồng (`handle_client` đồng bộ) → trong lúc `EXPORTBDS`
    (~10–15 s, world lớn lâu hơn) các request STATUS/CONSOLE/khác bị chờ; app hiển thị trạng
    thái `exporting` và không poll dồn.
- `STATUS`: báo `version:"1.4.1"`, `loader_mode:"helix"`, `loader_pid`, `rss_kb`,
  `threads`, `temp_c`, ... (đo từ `/proc/<pid>`).
- `ensure_layout` tạo sẵn `<base>/helix`, `<base>/helix/worlds` và `<base>/exports`.
- `root_daemon.sh` (4 bản copy: `android_app/scripts/`, `android_app/app/src/main/assets/`,
  `native_bds/dist/`, `native_bds/dist/armeabi-v7a/`, cả 4 11.173 B, sha256
  `0a5c0f7d0642cd4c8d503c3801cb804f67324b3b3f78be2a47f4442c317de381`): validate
  `helix|headless|jni`, default `helix`, tạo sẵn `helix/worlds`, tạo symlink
  `<base>/helix/behavior_packs -> <base>/packs/behavior_packs` và
  `<base>/helix/resource_packs -> <base>/packs/resource_packs` khi `MODE=helix` (nếu chưa
  có) trong `ensure_layout`, `cmd_stop` chờ tối đa 45 s trước SIGKILL. (Bản 6a6806a8... cũ
  chỉ có symlink behavior_packs; bản mới thêm resource_packs cho patch 0004.)
- Build lại: `ANDROID_API=30 BDS_ABI=armeabi-v7a ANDROID_NDK_HOME=<ndk> ./build_loader.sh`
  (587.992 B sha256 `08fa5a0b...b96c68b`) / bỏ `BDS_ABI` cho arm64 (924.096 B sha256
  `62d5da08...5c96e05`). Chi tiết: `evidence/rootd_1.4.1_build_info.txt` (bản 1.4.0 cũ:
  `evidence/rootd_1.4.0_build_info.txt`).

## 7. App Android

- `DashboardScreen.kt`: mode mặc định `helix`; chip `helix_native (Helix 1.26.70)`,
  `headless_loader`, `jni_gameactivity_host` (không còn chip/box64); mô tả Helix native,
  world vanilla, convert BDS tự động, đường dẫn `native_bds/experiments/helix_native/README.md`.
- `RootLauncher.kt` / `BdsRootClient.kt` / `Models.kt`: default mode `helix`;
  `start/restart(mode="helix")`; `console` timeout 12 s; `stop` timeout 45 s (Helix thực tế ~1 s).
- `ConsoleScreen.kt`: hint mode helix (stdin Helix) + Live log (vẫn đọc `loader.log`).
- Worlds & Packs: `LIST worlds` đi qua symlink `<base>/worlds` → `helix/worlds`, thấy
  `Bedrock level`; đọc `worlds/Bedrock level/levelname.txt` OK. Nút xoá/đổi tên/di chuyển
  hoạt động trên cùng đường dẫn (chưa test xoá world đang chạy — rootd/Helix tự khoá file).
- **Export `.mcworld`** (bản 2027-01-01): mỗi card world có nút **Export .mcworld** →
  `ActivityResultContracts.CreateDocument("application/octet-stream")` (SAF, gợi ý tên
  `<folder>-<yyyyMMdd-HHmmss>.mcworld`, người dùng chọn nơi lưu, vd Downloads) →
  `WorldManager.exportMcWorld(folder, File(cacheDir, "exports/<tên>"))` →
  `BdsRootClient.exportBds` (`EXPORTBDS <folder>\t<dest_abs>`, timeout 300.000 ms) → rootd
  ghi file cache trực tiếp (chown app uid) → app copy stream 256 KiB sang SAF Uri → xoá file
  cache. Trong lúc chạy: các nút Import/Refresh/Backup/Clone/Rename/Delete/pack toggle bị
  disable, nút đổi `Exporting…`, dòng trạng thái `Đang export '<folder>' → .mcworld (...)…`;
  xong báo `Đã export '<folder>' → .mcworld (57.6 MB, live, server vẫn chạy, 12.7s, 9 file)`
  (Toast + dòng chữ). Ghi chú trong màn hình nói rõ: world active + server chạy → live
  (không cần dừng server, ~10–20 s); world khác/server dừng → offline; file là ZIP không nén
  có `level.dat` ở gốc, mở được bằng Minecraft Bedrock/BDS.
- **Import `.mcworld` / `.mcpack` / `.mcaddon`** (sửa 2027-01-01 đợt 5):
  - `WorldImporter.kt`: `.mcaddon` nhận cả `.mcpack` lồng **lẫn pack dạng thư mục**
    (`findPackDirs` tìm thư mục có `manifest.json`, không đệ quy vào trong pack; root có
    manifest → chính root); `importMcPack` refactor thành `importPackDir(packRoot, fileName)`;
    `cleanPackName` bỏ `§.` + control chars + gộp khoảng trắng → tên thư mục sạch
    (`ZenXveda Java Regeneration Pro BP/RP`); strip BOM trong manifest; nhánh sniff ZIP cũng
    nhận pack dạng thư mục. `JsonExt.parseJsonObject` strip BOM; `PackManager` bỏ `§.` khi
    hiển thị tên pack.
  - `BdsRootClient.kt`: chặn lệnh chứa `\n`/`\r`; gửi TAB cho `WRITE/RENAME/COPY/COPYIN/EXPORT`.
  - `root_daemon.sh`: symlink `<base>/helix/behavior_packs -> <base>/packs/behavior_packs`
    và `<base>/helix/resource_packs -> <base>/packs/resource_packs` để Helix (cwd
    `<base>/helix`, `pack.Open` / `OpenResourcePacks` tìm `<cwd>/{behavior,resource}_packs`)
    đọc pack của app (symlink resource_packs thêm cùng patch 0004).
  - Kiểm chứng thực tế: import VeinMiner (addon thư mục, BP 4 file + RP 19 file) và ZenXveda
    (2 `.mcpack` lồng, tên có `§`/khoảng trắng, BP 4 file + RP 13 file) qua SAF → đúng thư
    mục, không còn file rác `§l§bZenXveda`; bật 4 pack ON → `world_behavior_packs.json` +
    `world_resource_packs.json` ghi đúng trong `worlds/Bedrock level/`; `RESTART helix` log
    `Behaviour pack place=0 name="Vein Miner + Tree Capitator" ...` và `place=1 name="§l§bZenXveda
    §aJava Regeneration §6Pro BP" ... path="behavior_packs/..."` rồi `Server started`.
    Chi tiết: mục 8 và `evidence/pack_import_test_results.txt`.
- **Settings → Live (world)** (2027-01-01 12:30 +07, `ui/LiveSettingsScreen.kt` + tab thứ 3
  trong `SettingsScreen.kt`; hàng chip tab cuộn ngang): gửi lệnh console thật tới Helix đang
  chạy qua `BdsRootClient.console` (rootd `CONSOLE` → stdin Helix), không cần restart:
  - **Difficulty** `peaceful/easy/normal/hard` → `/difficulty <d>` (Helix lưu `level.dat`)
    + ghi key `difficulty` vào server.properties cho đồng bộ.
  - **Natural mob spawning** switch → `/changesetting mob-spawning true|false` (realtime
    đến khi restart) + ghi `mob-spawning` vào server.properties (giữ sau restart).
  - **Simulation distance** 4/6/8/10/12 → `/simdistance N` + ghi `tick-distance`.
  - **Allow cheats** switch → `/changesetting allow-cheats true|false` + ghi `allow-cheats`.
  - **Gamerule** 10 rule hay dùng (`doMobSpawning`, `doDayLightCycle`, `doWeatherCycle`,
    `keepInventory`, `mobGriefing`, `doFireTick`, `doMobLoot`, `naturalRegeneration`,
    `doImmediateRespawn`, `showCoordinates`): đọc giá trị hiện tại bằng `/gamerule` (dạng
    list `name = value, ...`), đổi bằng `/gamerule <rule> true|false` (lưu `level.dat`).
  - **Thời gian/thời tiết**: nút `time set ...` (Day/Noon/Sunset/Night/Midnight) và
    `weather clear/rain/thunder/query`; **lệnh console bất kỳ** (không cần `/`).
  - Nút **Làm mới** đọc `STATUS` + `server.properties` + `/gamerule` + `/simdistance`;
    pill trạng thái Helix chạy/chưa chạy; log kết quả OK/Lỗi + tóm tắt dòng
    `msg=Command` (`key=...`/`text=...`); key server.properties chỉ lưu khi lệnh chạy thành
    công (repo tạo backup `data/backups/server.properties.<stamp>.bak`); trạng thái vẫn
    hiển thị đúng khi chưa lưu được file (overrides cục bộ).
  - Ghi chú trong tab: experiment Off-hand Parity + Nether Spawning Balance đọc từ
    `level.dat` (app không có nút đổi experiment); difficulty lưu trong `level.dat`.
  - `ServerPropertiesRepository.kt`: thêm `mob-spawning` vào `COMMON_KEYS` (OPTIONS
    true/false) và `DEFAULT_TEMPLATE`; nhãn difficulty ghi rõ live ở tab Live.
- APK debug universal (arm64-v8a + armeabi-v7a) build **2027-01-01 12:30 +07** (thêm tab
  Settings → Live (world)): **17.765.021 B, sha256
  `c50117fc8b876c405883cb2f35beb6d6c441eb5906734780b7839c47604db84a`**; `classes7.dex`
  656.864 B chứa `"Live (world)"` + `"changesetting mob-spawning"` + `"overrides"`;
  `assets/root_daemon.sh` giữ nguyên 11.173 B sha256 `0a5c0f7d...317de381`; native libs
  không đổi. **Đã cài lên máy lúc 13:03:45 +07** (`adb install -r -d`, `lastUpdateTime`
  2027-01-01 13:03:45; trước đó adb offline từ 12:14 +07) và test UI thật ở mục 8.
  Bản **10:45 +07** trước đó (đóng gói `root_daemon.sh` có symlink `resource_packs`, chưa
  từng cài; trước 13:03 máy đang cài bản 07:27 `a7fac7c6...ea31e8`):
  **17.765.021 B, sha256 `8fafa234285427f0a34466d4dd5394c661a0844d4aaf289319573a564dbfe481`**;
  `assets/root_daemon.sh` trong APK 11.173 B sha256 `0a5c0f7d...317de381`; trong APK có
  `lib/arm64-v8a/libbds_ctrl_jni.so` (445.744 B, sha `1ee458db...`) và
  `lib/armeabi-v7a/libbds_ctrl_jni.so` (270.376 B, sha `0935611e...`), `testzip() = None`.
  Bản 07:27 (sau fix import, `assets/root_daemon.sh` `6a6806a8...`):
  `a7fac7c60068d2769277fdb53d8d0da07eadce9df376eb337215e94190ea31e8`, đã cài đặt + test UI
  import thực tế; bản trước fix import (06:57): `e07931ec45cb5efad504da7bc3bd0ffa8e1d074152151a4d16cb9916e2ec7cbf`
  (thêm nút Export .mcworld + test UI export, ảnh `export_ui_*.png`, dump
  `app_ui_export*.xml`; bản trước nữa: `49654871...0f80c3a`, `evidence/dashboard_helix.png`,
  `app_ui_helix_dashboard.xml`).

## 8. Kiểm chứng thực tế trên RMX3235 (2026-12-31 / 2027-01-01, giờ local +07)

Bằng chứng trong `evidence/` (lấy trực tiếp từ máy đang chạy, không phải smoke test):

| Hạng mục | Kết quả |
|---|---|
| Tiến trình | Từ 2027-01-01 08:49 +07 (sau deploy patch 0003): `bds_rootd` **1.4.1** pid 20154 (`--mode helix --autostart`, sha256 `08fa5a0b...b96c68b`), `helix` pid **6602** (RESTART 08:49) `-config .../data/server.properties` (bản **patch 0001+0002+0003** `08423f15...6ec083`, 58.392.736 B); **0** tiến trình box64/ld-linux/bedrock_server/dragonfly. Trước đó 07:38–08:49: helix pid 29947 (bản `bd6d95c0...`); 07:26–07:38: pid 20156; trước nữa: xem các bản trước |
| Ports | `/proc/net/tcp6` `[::]:19132` LISTEN (0A) + `/proc/net/udp6` `[::]:7551` (07); `check_nethernet.py` TCP connect 192.168.1.234:19132 OK 236 ms |
| Boot | lần đầu: `memory watchdog on` 14:44:33Z → convert 2 s → `Server started` 14:44:42Z (**~9 s**); lần 2: 14:45:29Z → 14:45:37Z (**~8 s**) |
| RAM/thread | RSS 78.016 kB lúc idle (sau restart) – 283.800–410.668 kB khi có 1 người chơi, 15–16 thread; MemAvailable ~2,05–2,49 GB (MemTotal 3.975.152 kB) |
| Client thật | `Player connected ... name=ItsDinhmcReal xuid=2535459810351338` lúc 14:46:03Z (từ IPv6 `2402:800:61e6:4721:...:ddd5`), `Player spawned` 14:46:14Z, sang `dimension=nether` 14:48:15Z; `CONSOLE list` trả `params="[1 10]"` + `names params=[ItsDinhmcReal]` — **client Bedrock 26.70 thật đã join và chơi được trên world BDS convert** |
| Console | `CONSOLE list` / `CONSOLE help` trả output trong ~0,7 s; `help` liệt kê 46 dòng lệnh (còn thiếu 8 lệnh của BDS, xem dưới) |
| Stop/Start/Restart | `STOP` lúc 14:45:23Z → `ctl_stop_sent=true`, exit code 0 (~1 s); `START helix` lúc 14:45:29Z mở lại world cũ `new=false`; client join lại bình thường. Sau khi client rời (14:59:06Z `Player disconnected`): `STOP` 15:00:18Z (exit 0) → `START helix` 15:00:23Z (pid 21387) → **`RESTART helix` 15:00:39Z** (pid 21621, stop exit 0 rồi start, `World opened new=false`) |
| Identity key | `keys/server_identity_key.pem` 288 B mode 0600 sha256 `a8cefb99542ce8007cbd24b76c892b9cce70e88c5d62676b4b1cd243b85d923b`; log `server identity key generated and saved` 15:00:31.614Z (lần start với binary mod), `server identity key loaded` 15:00:47.383Z (sau RESTART) |
| World | 486 chunk, 14 MB, 1.292 block entity, 33 entity convert trong 2 s; `type=vanilla`, seed `4916548460936364551`, spawn `[53 35]`; bản BDS gốc giữ nguyên trong `backups/` |
| Rootd backup | world BDS 26.70 tar.gz 2.717.872 B, config BDS cũ 1.029 B, world BDS gốc đã convert `backups/helix_bds_original/Bedrock level-bds` |
| Box64 đã kill | `bdsbox/arm64/box64` → `box64.disabled`; không còn mode `box64` trong rootd/script/app; `verify_stubs.py` chạy lại sau thay đổi: `TOTAL strong=0 weak=0` |
| UI | ảnh `dashboard_helix.png` + dump XML: Dashboard `daemon OK`, `loader RUNNING`, mode `helix_native (Helix 1.26.70)` chọn sẵn, mô tả đúng, Start/Stop, 4 tab |
| **Export `.mcworld`** | Nút `Export .mcworld` trong card world → SAF `CreateDocument` (Downloads, gợi ý `Bedrock level-20270101-065937.mcworld`) → LƯU. Production live 2 lần (0 player, server vẫn chạy): 06:59:53→07:00:06 (`duration_ms=12747`, loader `bds_export_ok ... time=12.011s`, file 60.389.908 B sha256 `598a148b...7bfb0b`) và 07:06:56→07:07:08 (`duration_ms=11723`, loader `time=10.94s`, file 60.389.908 B sha256 `7e33d5b0...48a5d5`) — cả hai `testzip() = None`, 9 entry, `level.dat` ở gốc + `db/` (LevelDB), `levelname.txt='Bedrock level'` (đúng cấu trúc `.mcworld`; chưa mở lại trực tiếp bằng client Bedrock). RSS helix: 577.832 kB sau export khi chưa có FreeOSMemory → **120.016 kB** sau khi thêm `debug.FreeOSMemory()` (giữ nguyên 3 phút sau). Cache app + staging `<base>/exports` rỗng sau export. Test cô lập trước đó: live 10,1 s; lỗi world không tồn tại / đuôi sai trả JSON lỗi đúng; STOP rồi export offline 9,8 s; export world khác khi server chạy 10,7 s (xem `evidence/export_test_results.txt`, `export_zip_listing.txt`, ảnh `export_ui_*.png`, dump `app_ui_export*.xml`) |
| **Import `.mcaddon` + pack load (đợt 5)** | `bds_rootd` 1.4.1 (deploy 07:26, backup 1.4.0 `backups/bds_rootd_1.4.0.bak` sha256 `97db36c9...`); test cô lập TAB/legacy với space + `§`: COPYIN/READ/LIST/WRITE/RENAME/COPY/EXPORT đều OK (`pack_import_rootd_parse_test.txt`). Production (rootd 1.4.1 pid 20154, 0 player): xoá 4 mục pack hỏng cũ (`§l§bZenXveda` file rác + 2 dir rỗng); UI import VeinMiner `.mcaddon` (dạng thư mục, BP 4 file + RP 19 file) → `packs/behavior_packs/Vein Miner + Tree Capitator` + `packs/resource_packs/Vein Miner + Tree Capitator`; import ZenXveda `.mcaddon` (2 `.mcpack` lồng, `header.name` có `§` + space → tên sạch) → `ZenXveda Java Regeneration Pro BP` (4 file) + `... RP` (13 file); bật 4 pack ON → `world_behavior_packs.json` (`58f06f71...` [1,1,0], `3f0dbd1d...` [2,0,7]) + `world_resource_packs.json` (`4b1e2871...` [1,1,0], `6504f45a...` [2,0,7]) ghi đúng trong `worlds/Bedrock level/`; symlink `helix/behavior_packs -> packs/behavior_packs`; `RESTART helix` 07:38 → log `Behaviour pack` place=0/1 + `World opened new=false` + `Server started`, không cảnh báo. **Lưu ý**: cả 2 BP dùng Script API `@minecraft/server` (1.14.0 / 2.1.0) nên Helix chỉ nạp pack/metadata, **không chạy script** → trong game không có veinminer/regen thực sự; RP lúc đó chưa được gửi cho client (đã gửi được từ 09:37 +07 — xem dòng patch 0004). Ảnh `pack_import_vein_ui.png`, `pack_import_zen_ui.png`, `pack_import_enabled_ui.png`; dump `app_ui_packs_enabled.*`; trạng thái `device_state_packs.txt`; tổng hợp `pack_import_test_results.txt`. APK mới `a7fac7c6...ea31e8` (17.765.021 B) |
| **Plugin Go `localmods` (patch 0003, đợt 6)** | Build: `helix-arm64-localmod` 58.392.736 B, sha256 `08423f15d041ee438002e64202bc755345455329578d5148f3a61fbe746ec083`, ELF64 AArch64 static (go1.27.5, cùng flag `-ldflags="-checklinkname=0 -s -w"` như bản trước), patch 0003 áp sạch trên nền 0001+0002 (`evidence/localmods_helix_build_info.txt`). Test: `go test ./plugin/localmods` **31/31 top-level PASS** (~15 s), `go vet` sạch, `gofmt -l` rỗng (`evidence/localmods_helix_test_results.txt`). Deploy 08:49 +07: backup bản cũ `backups/helix_patch0001_0002_export.bak` (`bd6d95c0...`), cài bản mới, `live_root.sh RESTART helix` → loader.log `Plugin enabled plugin=VeinMiner version=1.1.0` + `chain mining active plugin=VeinMiner features="vein miner, tree capitator, leaf cleanup"` + `Plugin enabled plugin=ZenRegeneration version=2.0.7` + `regeneration active plugin=ZenRegeneration cooldown_ticks=12 natural_regeneration=false` + `server identity key loaded` + `NetherNet listening [::]:19132` + `Server started`; **0 dòng WARN/ERROR** từ 08:49; 0 player (`CONSOLE list`), `helix` chạy ổn định (uptime 161 s, RSS ~96.864 kB lúc 08:52, memwatch không bất thường); `bds_rootd` 1.4.1 vẫn pid 20154. Evidence: `localmods_helix_deploy_evidence.txt`. **Chưa test in-game với client thật** (chưa có player vào sau deploy) |
| **Ghi chú Script API** | Từ 08:49 hiệu ứng veinminer/tree capitator/leaf cleanup và regen **đã có trong binary Helix** nhờ plugin Go (chạy không cần Script API); 2 behavior pack gốc vẫn được nạp metadata nhưng **script JS của chúng vẫn không chạy** (Helix chưa có Script API). Resource pack: từ patch 0004 (deploy 09:37 +07) server **đã gửi** cho client — xem các dòng dưới |
| **RP gửi client + join thật (patch 0004, đợt 7a)** | Patch 0004 (`0004-send-resource-packs-to-clients.patch`, 28.887 B, sha256 `9ae83342...012b76`): set `network.Config.Packs` + luồng gửi ResourcePacksInfo/Stack/Download + `server/pack/resource.go`; build 58.458.272 B, sha256 `8990c52d...1214b`; backup bản 0003 ở `backups/helix_patch0001_0002_0003_localmod.bak`; deploy 09:33–09:37 +07 (binary mới 09:37, `RESTART helix` → `Server started` 02:37:51.105Z); `resourcepack_helix_test_results.txt` 29 top-level PASS; symlink `helix/resource_packs -> packs/resource_packs` thêm vào `root_daemon.sh` (bản mới 11.173 B sha256 `0a5c0f7d...317de381`, trong APK rebuild 10:45 +07). Join thật: 02:42:10Z `resource packs offered packs=2 required=true` → `downloaded packs=2` → `loaded packs=2` → `Player connected` 02:42:10.758Z → `Player spawned` 02:42:17.422Z; lặp lại 02:53:45Z–02:53:59Z sau khi world `SinhTon` convert xong (pack list lúc đó phải copy tay vào world Helix; sau đó patch 0008 thay thế) — `resourcepack_helix_deploy_evidence.txt` |
| **LAN discovery + tăng sapling dark oak (patch 0005 + 0006, đợt 7b)** | Nguyên nhân server không hiện trên tab Worlds của client 1.26.70+: client gửi discovery packet ID 3 (ReliablePacket) → Helix cũ log `error handling packet part=nethernet error="decode: unknown packet ID: 3" from=192.168.1.83:7551` (02:09:49Z–02:10:06Z, 02:53:20Z–02:53:22Z). Patch 0005 thêm subpackage `server/network/lan` (Request/Response/Message/ReliablePacket + AcknowledgementPacket, retransmit, hardening local-only) và dùng ở `transport.go`/`inside.go`; patch 0006 `darkOakSaplingChance = 0.1` (vanilla 0.05) cho `minecraft:dark_oak_leaves` (giữ `apple: true`; loại khác giữ nguyên, jungle 0.025). Test: `./server/network/lan`, `./test/server/network`, `./plugin/localmods` — 64 top-level PASS, 47 subtest PASS, `go vet`/`go build ./...` sạch, `gofmt -l` rỗng (`lan_sapling_helix_test_results.txt`, `lan_sapling_helix_build_info.txt`). Build 58.458.272 B sha256 `acdff257...070a80`; deploy 10:12 +07 (backup 0004 `backups/helix_patch0001_0004_rp.bak`), `START helix` 03:13:08Z, 0 player. **Live probe LAN** từ PC (UDP 7551): `ResponsePacket` senderID `3289337465509221057` (`0x2da612ff4a0f92c1`) 192 B, appdata 60 B hex `070f44696e686d63277320536572766572a62307312e32362e37300753696e68546f6e00140000000001106561303961623663663634623932656608`, ServerData `Dinhmc's Server` / Protocol 2259 / `1.26.70` / `SinhTon` / 0-10 / GameType 0 / `AcceptsOnlineAuth=false` / `AcceptsSelfSignedAuth=true` / Nonce `ea09ab6cf64b92ef` / ConnectionType 4; `MessagePacket Ping` không reply (đúng); `ReliablePacket` nonce `0x5566778899aabbcc` seq 1 → `AcknowledgementPacket` match=true |
| **LAN join thật + anonymous offline offer (patch 0007, đợt 7c)** | Sau 0005+0006 client thật đã thấy server ở tab Worlds và gửi offer nhưng bị chặn: 03:13:37.843Z/03:13:44.001Z `rejecting anonymous identity because AllowAnonymous is false` + `error handling offer ... error="nethernet: anonymous identity not allowed [signaling with code 37]"`. Patch 0007 (`cmd/helix/main.go`: `conf.NetherNet.AllowAnonymous = !conf.OnlineMode`; 905 B sha256 `43c3f67b...ea1909`) → build 58.458.272 B sha256 `8476a849...6eaa80`; deploy 10:18 +07 (backup 0006 `backups/helix_patch0001_0006_lan_sapling.bak`), `RESTART helix` → loader_pid 27854, `Server started` 03:18:34.635Z. Join thật qua LAN từ tab Worlds: 03:18:55.290Z `resource packs offered packs=2 required=true` → 03:18:58.617Z requested `[4b1e2871-..._1.1.0 6504f45a-..._2.0.7]` → 03:18:59.542Z `downloaded packs=2` → 03:19:00.299Z `loaded packs=2` → 03:19:00.308Z `Player connected name=ItsDinhmcReal` → 03:19:06.815Z `Player spawned`; 03:28:14.707Z `Player disconnected`; không còn lỗi anonymous/`unknown packet ID: 3` (`lan_join_helix_deploy_evidence.txt`) |
| **Pack list từ world BDS giữ lại (patch 0008, đợt 7d)** | Sau convert, list pack nằm ở `worlds/SinhTon-bds/` còn world Helix `worlds/SinhTon` không có → lần join 03:14:14Z trước đó chỉ nhận `packs=0`; phải copy tay JSON mới join được. Patch 0008 (`server/pack/pack.go`: `bdsSuffix="-bds"`, `readList` fallback `<world>-bds`; `resource.go` dùng `readList`; 5.542 B sha256 `0189cd6d...a83d8e`): test `./test/server/pack` 8/8 PASS (`TestOpenKeptBDSList`, `TestOpenResourcePacksKeptBDSList`), `go vet ./cmd/helix ./server/pack ./test/server/pack` sạch, `go build ./...` sạch, `gofmt -l` rỗng (`lan_join_helix_test_results.txt`, `lan_join_helix_build_info.txt`); build 58.458.272 B sha256 `decdd6f7...aa0e2e`; deploy 10:37 +07 (backup 0007 `backups/helix_patch0001_0007_lanjoin.bak`), xoá 2 file copy tay `worlds/SinhTon/world_resource_packs.json` + `world_resource_pack_history.json`, `RESTART helix` → loader_pid 9614: 03:41:39.116Z `Resource pack place=0/1` (ZenXveda 2.0.7 + VeinMiner 1.1.0) + 03:41:39.315Z `Behaviour pack place=0/1` (VeinMiner 1.1.0 + ZenXveda 2.0.7) đọc từ `SinhTon-bds`, 03:41:44.062Z `World opened dir=worlds/SinhTon new=false`, 03:41:45.330Z `Server started`; live probe LAN trên bản 0008 vẫn OK; **chưa có client thật join lại sau 03:41Z trên binary 0008** (`lan_join_helix_deploy_evidence.txt`) |
| **Trạng thái cuối (03:43Z)** | `bds_rootd` 1.4.1 pid 20154; helix loader_pid 9614, mode helix, RSS 118.152 kB, uptime 83.647 s, 14 thread, last_exit_code -1; binary patch 0001..0008 sha `decdd6f7...aa0e2e`; world `SinhTon` 0 player; symlinks `helix/behavior_packs`, `helix/resource_packs`, `worlds` đúng; packs 2 BP + 2 RP; backups đủ (`helix_patch0001_0004_rp.bak` `8990c52d...`, `helix_patch0001_0006_lan_sapling.bak` `acdff257...`, `helix_patch0001_0007_lanjoin.bak` `8476a849...`) |
| **Off-hand Parity + mob-spawning + live settings (patch 0009, đợt 8)** | Patch 0009 58.747 B sha256 `e3fb0dc1...b3053f8` (49 file +536/−99), áp sạch trên nền 0001..0008; build `helix-arm64-localmod` 58.523.808 B sha256 `21939eda...49b07d`; test `TestActingHand`/`TestUsingStackOffhand`/`TestMobSpawningLive` + `TestServerCommands` PASS, `gofmt`/`go vet` sạch (`offhand_settings_helix_test_results.txt`, `offhand_settings_helix_build_info.txt`). Deploy 12:13 +07: backup `helix_patch0001_0008_lanjoin.bak`; `server.properties` backup `server.properties.before_0009` (trước: **thiếu `mob-spawning`** → default false, `difficulty=peaceful`) → thêm `mob-spawning=true`, `difficulty=easy`, giữ `tick-distance=4`; `RESTART helix` → loader_pid 28225, log 05:13:56.728Z `Experiments enabled="[nether_spawning_balance offhand_parity]" previously_toggled=true`, `World opened ... name=SinhTon new=false`, VeinMiner/ZenRegeneration enabled, `server identity key loaded`, `NetherNet listening [::]:19132`, 05:14:02.835Z `Server started`. Console lúc khởi động: `changesetting mob-spawning false` + `true` → `key=commands.change-setting.success params=[mob-spawning]`; `changesetting difficulty easy` → success; `changesetting allow-cheats true` → success. Hai query gửi lúc server còn đang khởi động bị `still starting`; Wi-Fi/adb rớt từ 12:14 +07. **Kiểm lại 13:02–13:10 +07** (máy tự online lại, user không đụng gì; `helix` pid 28225 vẫn chạy liên tục): `live_query.sh` → `gamerule doMobSpawning` = `true`, `gamerule` list đầy đủ, `simdistance` = 4 chunks, `changesetting allow-cheats true` + `gamerule doMobSpawning false/true` đều success; `difficulty` không có dạng query (báo syntax — bình thường), `difficulty easy` → `commands.difficulty.success [EASY]`; `level.dat` (kéo qua su, NBT parse) có `Difficulty=1` (easy), `domobspawning=1`, `showcoordinates=1`, `serverChunkTickRange=4`, `experiments{offhand_parity:1, nether_spawning_balance:1, experiments_ever_used:1, saved_with_toggled_experiments:1}`. APK 12:30 +07 **đã cài** 13:03:45 +07 (`lastUpdateTime` 13:03:45) và test UI thật bằng ADB + uiautomator dump (`evidence/app_ui_live_*.xml`, `app_ui_live_texts.txt`): tab Live refresh gọi `gamerule`+`simdistance` (log 06:04:55Z), difficulty chip `easy` OK (`difficulty easy` 06:06:17Z), gamerule `showCoordinates` false→true OK (06:05:46Z/06:05:59Z, `level.dat` trả lại `showcoordinates=1`), switch mob-spawning off→on OK + lưu `mob-spawning=false/true` vào server.properties (06:06:28Z/06:07:20Z, backup `server.properties.20270101-130629.bak` / `...130721.bak`), lệnh tự nhập `simdistance` OK (06:09:31Z), lệnh gõ sai hiện đúng `Lỗi` + `commands.generic.syntax`. `RESTART helix` 13:10:32 +07 → helix pid 19600, log `Experiments enabled="[nether_spawning_balance offhand_parity]" previously_toggled=true`, `World opened ... name=SinhTon new=false`, `Server started` 06:10:41Z; sau restart `list` 0/10, `gamerule doMobSpawning` = `true`, `simdistance` = 4 chunks, cổng 19132 TCP + 7551 UDP listen. Evidence: `offhand_settings_helix_deploy_evidence.txt`, `offhand_settings_apk_build_info.txt`, `offhand_settings_device_recheck.txt` |

### Chưa kiểm chứng / còn lệch so với "100% BDS"

Theo `STATUS.md` của Helix (cập nhật 2026-12-29) và quan sát của repo này:

- Helix **early development**, README gốc nói *"not ready for real servers yet"*. Đã làm
  tốt server/world, movement/combat, items, blocks, farming, containers/crafting, redstone
  (còn vài quirk nhỏ), commands (còn 8 lệnh), mobs đang được so sánh từng con với BDS;
  **plugin API chưa bắt đầu** (chưa có WASM plugin, custom content).
- **8 lệnh còn thiếu** (theo `STATUS.md`): `/editor-allowlist`, `/gametest`, `/reload`,
  `/script`, `/scriptevent`, `/sendshowstoreoffer`, `/serveridentity`, `/wsserver`.
  Vì thiếu `/serveridentity save`, repo đã mod Helix tự lưu identity key (mục 2).
- **Behavior pack (giới hạn)**: ở commit này Helix **có** đọc behavior pack nhưng rất hẹp:
  `server/pack/pack.go` tìm pack theo UUID trong `world_behavior_packs.json` của world (thư
  mục `<world>/behavior_packs`, `<cwd>/development_behavior_packs`, `<cwd>/behavior_packs`
  — cwd là `<base>/helix`, pack dạng thư mục hoặc `.mcpack`), rồi `host.LoadFunctions` /
  `host.LoadDialogues` chỉ nạp **function** (`/function`) và **NPC dialogue** từ pack; không
  có entity behavior, loot table, recipe, Script API (`@minecraft/server`). Từ 2027-01-01
  đợt 5, `root_daemon.sh` tạo symlink `<base>/helix/behavior_packs -> <base>/packs/behavior_packs`
  nên app quản lý `<base>/packs/{resource,behavior}_packs` + ghi `world_behavior_packs.json`
  qua `<base>/worlds` → `helix/worlds` là Helix **thấy được pack** (đã kiểm chứng: sau
  `RESTART helix`, log `Behaviour pack` place=0/1 cho VeinMiner + ZenXveda, `Server started`
  bình thường). **Nhưng** VeinMiner và ZenXveda đều là pack dùng Script API
  (`@minecraft/server` 1.14.0 / 2.1.0, module `script`) → Helix **không chạy script** của
  pack, nên 2 pack chỉ hiện trong danh sách, bật ON và được ghi vào
  `world_behavior_packs.json`. Từ 08:49 +07, hiệu ứng thật (veinminer, tree capitator, leaf
  cleanup, regen) đến từ **plugin Go `plugin/localmods` biên dịch trong binary Helix**
  (mục 2b, patch 0003) — không phải từ Script API; 2 pack gốc để nguyên cho tương thích
  world/app. Resource pack: patch 0004 (deploy 09:37 +07) set `network.Config.Packs` +
  luồng gửi ResourcePacksInfo/Stack/Download và symlink `<base>/helix/resource_packs ->
  <base>/packs/resource_packs`; patch 0008 đọc `world_resource_packs.json` từ
  `<world>-bds` khi world Helix không có → client thật nhận đủ 2 RP (`offered` /
  `downloaded` / `loaded packs=2`, `required=true`). Pack chỉ gồm functions + NPC dialogues
  thì Helix mới thực sự dùng được.
- **Custom plugin**: Helix **chưa có plugin runtime** (`STATUS.md`: plugin API "not
  started"; không có WASM plugin, custom content, Script API). `plugin.go` chỉ có Go plugin
  biên dịch cứng vào binary (`Config.Plugins`; `builtins()` chỉ có `chat`, còn
  `VeinMiner`/`ZenRegeneration` do repo này thêm ở patch 0003); muốn thêm phải viết Go trong
  source Helix rồi build lại binary (không phải drop-in plugin kiểu BDS).
- **Localmods (patch 0003 + 0006)**: kiểm bằng unit/playertest/servertest + log production.
  Client Bedrock thật đã join sau khi có plugin (02:42:10Z, 02:53:45Z, và qua LAN
  03:18:55–03:19:06Z trên binary 0007: `packs=2` offered/downloaded/loaded, `Player
  connected`, `Player spawned`), nhưng **chưa xác nhận trực tiếp hiệu ứng trong game** bằng
  ảnh/Content Log (vein miner khi sneak, tree capitator, leaf cleanup, actionbar `!zxsat.*`,
  heart flash, quick swap/craft/trade/stonecutter UI của RP) — nếu lệch cần log/ảnh từ client.
  Tăng tỉ lệ sapling dark oak 0.05 → 0.10 (patch 0006) mới kiểm bằng unit test bảng drop,
  chưa test rơi thật trong game. Các khác biệt nhỏ so với JS ghi ở mục 2b. Chưa thử nhiều
  player cùng lúc, chưa test disable/enable plugin trên production qua console (chỉ test
  trong servertest), chưa đo ảnh hưởng hiệu năng khi đào quặng/hạ cây lớn (giới hạn
  128/640 block, leaf cleanup 768 block).
- **Off-hand Parity (patch 0009)**: mới kiểm bằng unit test (`TestActingHand`,
  `TestUsingStackOffhand`) + log `Experiments enabled="[nether_spawning_balance
  offhand_parity]"` khi mở world `SinhTon`. **Chưa có client thật join sau khi deploy 0009**
  để xác nhận: nút F / nút mặt trái đổi main ↔ offhand, HUD ô offhand, đặt block/ăn uống/
  rìu/xô/nỏ/cung/khiên từ offhand, đòn đánh vẫn main hand. Cần user join world `SinhTon`
  bằng client 1.26.70+ (world đã có experiment trong `level.dat`) và thử; nếu lệch cần
  log/ảnh từ client. Chưa audit offhand item drop (Q) và một số tương tác ít gặp.
- **Farm sắt / mob spawning**: nguyên nhân cấu hình đã sửa (`mob-spawning` thiếu → default
  false → `NoMobSpawning`; world `difficulty=peaceful`), đã đặt `mob-spawning=true` +
  `difficulty=easy`. Đã kiểm lại 13:02–13:10 +07: `level.dat` ghi `Difficulty=1` (easy) +
  `domobspawning=1`; console `gamerule doMobSpawning` = `true`, `gamerule` list đầy đủ,
  `simdistance` = 4 chunks; `changesetting mob-spawning false/true` và
  `changesetting allow-cheats true` chạy thành công; `RESTART helix` 06:10:41Z mở world
  `SinhTon` (`new=false`, còn nguyên `mob-spawning=true` trong server.properties) và sau
  restart vẫn `doMobSpawning=true`, `simdistance` 4. **Còn thiếu**: quan sát mob/dân
  làng/golem spawn thực tế trong game — suốt lúc kiểm 0 player online nên chunk quanh
  farm không tick; cần user join lại gần khu farm (hoặc mở lại farm) để xem; nếu vẫn
  không spawn cần log/vị trí khu farm và kiểu farm (iron golem spawn theo village hay
  zombie scare).
- **App tab Settings → Live (world)**: APK 12:30 +07 (17.765.021 B, sha256
  `c50117fc...04db84a`; DEX `classes7.dex` 656.864 B chứa
  `"Live (world)"` + `"changesetting mob-spawning"`), **đã cài lên RMX3235 lúc 13:03:45 +07**
  và test UI thật bằng ADB + uiautomator dump (không phải smoke test): tab Live hiện
  "Helix đang chạy" + "props đã tải", refresh gọi `/gamerule` + `/simdistance`, difficulty
  chip gửi `/difficulty easy` OK, gamerule chip `showCoordinates` false/true OK (đã trả lại
  true), switch mob-spawning off/on OK + tự lưu `mob-spawning=false/true` vào
  server.properties (có backup), lệnh tự nhập `simdistance` OK, lệnh gõ sai hiện đúng
  trạng thái `Lỗi` + `commands.generic.syntax`; không thấy crash. Chi tiết + dump:
  `offhand_settings_device_recheck.txt`, `app_ui_live_*`. Chưa test allow-cheats switch qua
  UI (console đã test) và chưa có ảnh chụp màn hình (chỉ dump XML + trạng thái checked).
  Hai điểm cần biết: `/difficulty` không có dạng query trong Helix (app chỉ gửi
  `difficulty <tên>` khi bấm chip; giá trị hiển thị lấy từ key `difficulty` của
  server.properties do app đồng bộ), và app chưa có nút đổi experiment (phải sửa `level.dat`).
- **Binary patch 0001..0008 (10:41 +07)**: log chứng minh pack list đọc từ `SinhTon-bds`
  (`Resource pack` + `Behaviour pack` place=0/1) và `Server started`; live probe LAN OK;
  nhưng **chưa có client thật join lại sau 03:41:45Z** trên binary 0008 (lần join LAN thật
  gần nhất là 03:18:55–03:19:06Z trên binary 0007). Cần user join từ tab Worlds để xác nhận
  `offered/downloaded/loaded packs=2` + `Player spawned` trên bản 0008.
- **Export `.mcworld`**: chưa test lúc có player đang online (các lần test đều 0 player;
  live export chạy trong lúc server mở world, không stop server, nhưng chưa xác minh player
  đang chơi có bị ảnh hưởng/lag không), chưa test world > 2 GB (ZIP32 giới hạn 4 GiB), hết
  dung lượng đích, hủy giữa lúc export; rootd đơn luồng nên STATUS/CONSOLE bị chờ ~10–15 s
  trong lúc export.
- **Console**: Helix log đáp án lệnh dưới dạng message key + params
  (`key=commands.players.list params="[1 10]"`) thay vì câu tiếng Anh đã dịch như BDS
  console; app hiển thị nguyên văn (in-game client vẫn được dịch vì nhận component).
- **`online-mode=true`** chưa test được (BDS cũng lỗi kết nối tới Minecraft services trên
  mạng/máy này); đang dùng `online-mode=false` với client join thật thành công. Patch 0007
  đặt `AllowAnonymous = !OnlineMode`: offline mode nhận NetherNet offer anonymous từ tab
  Worlds (đã kiểm chứng join thật), online mode vẫn yêu cầu identity (chưa test).
- **STOP lúc đang có người chơi**: chưa test STOP khi player còn online (lần STOP
  15:00:18Z thực hiện sau khi client đã tự rời lúc 14:59:06Z); cơ chế `stop` qua stdin
  Helix đã test nhiều lần lúc 0 player và RESTART helix hoạt động (exit code 0).
- **Xuất world ngược lại BDS**: đã tích hợp vào rootd 1.4.0 (`EXPORTBDS`) + app (nút Export
  .mcworld) + Helix patch 0002 (hook live export) — xem các mục 2, 6, 7 và dòng Export ở
  bảng trên. File là LevelDB BDS chuẩn (`.mcworld` ZIP store-only); chưa test mở lại trực
  tiếp bằng client Minecraft Bedrock trên máy này (đã kiểm ZIP/CRC + cấu trúc entry).
- **Rollback BDS+box64**: không còn trong vận hành. Dữ liệu BDS gốc vẫn đủ để rollback
  (`backups/bds2670_world_before_helix_*.tar.gz`, `bdsbox/bds`, `box64.disabled`), nhưng
  `bds_rootd` 1.3.0/1.4.0 đã xoá mode box64 — muốn chạy lại BDS phải chạy thủ công
  `bdsbox/run_box.sh` (hoặc phục hồi bản rootd 1.2.0 cũ, không còn trong repo).
- Hiệu năng: log có vài cảnh báo `region tick over budget` 60–280 ms lúc client vào world
  / đổi chiều (chunk load ban đầu), không có crash; chưa đo TPS ổn định lâu dài.
- Chưa thử nhiều client cùng lúc, chưa test mobs/redstone/farming so với BDS.

## 9. Danh sách file trong thư mục này

```
experiments/helix_native/
├── README.md                      tài liệu này
├── server.properties.sample       mẫu cấu hình đang chạy
├── patches/
│   ├── 0001-save-identity-key-automatically.patch
│   ├── 0002-console-export-bds-command.patch   hook __bds_export + debug.FreeOSMemory()
│   ├── 0003-compiled-localmods-plugins.patch   plugin/localmods (VeinMiner + ZenRegeneration) + đăng ký ở main.go
│   ├── 0004-send-resource-packs-to-clients.patch   network.Config.Packs + gửi RP + server/pack/resource.go
│   ├── 0005-lan-discovery-reliable-signals.patch   server/network/lan (ReliablePacket + Ack) + transport/inside
│   ├── 0006-dark-oak-sapling-chance.patch      darkOakSaplingChance 0.1 (vanilla 0.05)
│   ├── 0007-allow-anonymous-offline-lan-offers.patch   AllowAnonymous = !OnlineMode
│   ├── 0008-read-pack-lists-from-kept-bds-world.patch   readList fallback <world>-bds
│   └── 0009-offhand-parity-experiments-live-settings.patch   Off-hand Parity + Experiments StartGame +
│                                                              mob-spawning default true + /changesetting mob-spawning
└── evidence/
    ├── offhand_settings_helix_build_info.txt  patch 0009: binary hash/size, go version -m, patch stat, test
    ├── offhand_settings_helix_test_results.txt  TestActingHand, TestUsingStackOffhand, TestMobSpawningLive,
    │                              TestServerCommands (changesetting mob-spawning false/true) PASS
    ├── offhand_settings_helix_deploy_evidence.txt  deploy 12:13 +07: backup, server.properties before/after,
    │                              RESTART helix, log Experiments enabled + Server started, console changesetting, ghi chú adb offline
    │                              (lúc deploy; kết quả kiểm lại 13:02–13:10 +07 ở offhand_settings_device_recheck.txt)
    ├── offhand_settings_apk_build_info.txt  APK build 12:30 +07 (Live tab, sha256 c50117fc...), thay đổi file app (đã cài 13:03)
    ├── offhand_settings_device_recheck.txt  kiểm lại 13:02–13:10 +07: máy tự online lại, console query sau Server started,
    │                              level.dat Difficulty=1 + experiments, cài APK, test UI tab Live thật, RESTART + kiểm persistence
    ├── app_ui_live_tab.xml / app_ui_live_mobspawning_on.xml / app_ui_live_custom_ok.xml  dump uiautomator tab Live (13:04/13:07/13:09)
    ├── app_ui_live_texts.txt    text + trạng thái checked của các dump tab Live (refresh, difficulty, gamerule, mob-spawning, lệnh tự nhập)
    ├── localmods_helix_build_info.txt  go version -m, file, sha256, kích thước, hash file plugin/patch, gofmt/vet/test
    ├── localmods_helix_test_results.txt output đầy đủ `go test -v ./plugin/localmods` (31 top-level PASS)
    ├── localmods_helix_deploy_evidence.txt 2 lần chụp production sau deploy 08:49 +07: tiến trình, binary mới +
    │                              backup, hash, loader.log từ RESTART (Plugin enabled VeinMiner/ZenRegeneration,
    │                              chain mining active, regeneration active natural_regeneration=false, Server started),
    │                              rootd.log, STATUS, CONSOLE list, RSS/uptime lần 2, 0 WARN/ERROR
    ├── resourcepack_helix_build_info.txt  patch 0004: go version -m, file, sha256, diff stat, gofmt/vet/test
    ├── resourcepack_helix_test_results.txt  29 top-level PASS (test/server/pack, test/server/network gồm
    │                              TestResourcePackDownload, test/server/config)
    ├── resourcepack_helix_deploy_evidence.txt  deploy 09:33–09:37 +07 (binary 8990c52d..., symlink resource_packs,
    │                              world_resource_packs.json) + follow-up: join thật 02:42:10Z & 02:53:45Z packs=2,
    │                              convert world SinhTon (10.177 chunk, giữ SinhTon-bds), lỗi unknown packet ID 3
    ├── lan_sapling_helix_build_info.txt  patch 0005+0006: go version -m, file, sha256, diff, gofmt/vet/test
    ├── lan_sapling_helix_test_results.txt  ./server/network/lan + ./test/server/network + ./plugin/localmods
    │                              (64 top-level PASS, 47 subtest PASS)
    ├── lan_join_helix_build_info.txt  patches 0001..0008: hashes, readList, go version -m, file sha256 decdd6f7...
    ├── lan_join_helix_test_results.txt  ./test/server/pack 8/8 PASS (TestOpenKeptBDSList, TestOpenResourcePacksKeptBDSList)
    ├── lan_join_helix_deploy_evidence.txt  deploy v1/v2/v3, STATUS, lỗi anonymous 03:13:37/44Z, join thật 03:18:55–03:19:06Z
    │                              packs=2 + spawn, log 0008 đọc pack từ SinhTon-bds 03:41:39Z + Server started 03:41:45Z,
    │                              live probe LAN, state 03:43Z, backup hashes
    ├── device_state_packs.txt     (2027-01-01 07:40) production rootd 1.4.1 + helix 29947, symlink, pack đã import,
    │                              world_*_packs.json, loader.log restart nạp "Behaviour pack", rootd.log
    ├── rootd_1.4.1_build_info.txt kích thước/sha256 rootd 1.4.1 (2 ABI) + thay đổi split_pair TAB
    ├── pack_import_rootd_parse_test.txt  output test cô lập TAB/legacy (space + §): COPYIN/WRITE/RENAME/COPY/EXPORT
    ├── pack_import_test_results.txt  tổng hợp đợt 5: nguyên nhân, sửa gì, kiểm chứng import/bật pack/Helix nạp pack,
    │                              giới hạn Script API + liệt kê file bằng chứng
    ├── pack_import_vein_ui.png / pack_import_zen_ui.png / pack_import_enabled_ui.png  ảnh app sau import + 4 pack ON
    ├── app_ui_packs_enabled.xml / app_ui_packs_enabled_texts.txt  dump UI + text lúc 4 pack ON
    ├── device_state_export.txt    (2027-01-01 07:10) tiến trình rootd 1.4.0 + helix mod 0002, sha256, exports rỗng, log export
    ├── rootd_1.4.0_build_info.txt kích thước/sha256 rootd 1.4.0 (2 ABI) + mô tả thay đổi EXPORTBDS
    ├── helix_export_build_info.txt go version -m + commit + diff stat của helix-arm64-export
    ├── export_test_results.txt    kết quả test cô lập + production (live/offline/lỗi/RSS)
    ├── export_zip_listing.txt     liệt kê + CRC32 + testzip các .mcworld đã export
    ├── loader_export.log          loader.log production sau deploy 1.4.0 + 2 lần live export
    ├── rootd_export.log           rootd.log production (deploy, restart, exportbds start/ok)
    ├── app_ui_export_worlds.xml / app_ui_export_picker.xml / app_ui_exporting.xml / app_ui_export_done.xml
    ├── app_ui_export_texts.txt    text rút từ 4 dump trên (nút Export, SAF picker, Exporting…, thông báo xong)
    ├── export_ui_picker.png / export_ui_exporting.png / export_ui_done.png  ảnh chụp UI 3 trạng thái
    ├── device_state.txt           (sau restart) tiến trình, ports, meminfo, RSS idle, key, dirs, sha256, config
    ├── device_state_during_player_session.txt  bản lúc ItsDinhmcReal đang online (RSS 283.800 kB)
    ├── status.json                STATUS của bds_rootd 1.3.0 (pid helix 21621, RSS 78.016 kB)
    ├── status_during_player_session.json       STATUS lúc đang chơi (RSS 283.800 kB)
    ├── console_list.json          CONSOLE list sau restart (0/10 players)
    ├── console_list_during_player_session.json CONSOLE list lúc ItsDinhmcReal online (1/10)
    ├── loader.log                 toàn bộ loader.log (convert, boot, join, nether, disconnect, key save/load, RESTART)
    ├── loader_before_identity_key_restart.log  bản loader.log trước khi test lưu key/RESTART
    ├── rootd_tail.log             120 dòng cuối rootd.log (spawn helix, stop/start/restart)
    ├── rootd_tail_before_restart.log           bản trước khi test RESTART
    ├── helix_build_info.txt       go version -m + sha256 + git commit của binary mới
    ├── dashboard_helix.png        ảnh chụp Dashboard app
    ├── app_ui_helix_dashboard.xml dump uiautomator
    └── app_ui_helix_dashboard_texts.txt  text rút từ dump
```
