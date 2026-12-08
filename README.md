# tidy

CLI `tidyup` untuk melihat apa yang memakan disk Mac dan membersihkan cache developer dengan aman.

- Hanya lokasi cache yang dikenal yang bisa dibersihkan; path bebas selalu ditolak.
- `clean` default **dry-run**. Folder dipindah ke **Trash** (bisa "Put Back"), atau dibersihkan lewat perintah resmi alatnya (`brew cleanup`, `npm cache clean`, dst.).
- Tanpa jaringan, tanpa telemetri.

## Pasang

```sh
brew install --cask firhaanali/tap/tidyup
# atau
go install github.com/firhaanali/tidy/cmd/tidyup@latest
```

Atau unduh binary darwin/arm64 dari [Releases](https://github.com/firhaanali/tidy/releases).

## Pemakaian

```sh
tidyup scan                  # ukuran semua lokasi cache yang dikenal
tidyup scan --json
tidyup clean xcode-derived   # tampilkan rencana (dry-run)
tidyup clean xcode-derived --yes
tidyup clean --all           # rencana untuk semua cache yang aman dihapus
tidyup clean -i              # pilih cache lewat daftar interaktif
tidyup big                   # 20 isi terbesar di ~/Downloads
tidyup big ~ -n 10 --json
```

`Ctrl+C` menghentikan pemindaian dan menampilkan hasil parsial.

### Lokasi cache

| Nama | Path | Cara bersih |
| --- | --- | --- |
| xcode-derived | `~/Library/Developer/Xcode/DerivedData` | Trash |
| xcode-device-support | `~/Library/Developer/Xcode/iOS DeviceSupport` | Trash |
| xcode-archives | `~/Library/Developer/Xcode/Archives` | hanya laporan |
| simulators | `~/Library/Developer/CoreSimulator` | `xcrun simctl delete unavailable` |
| gradle | `~/.gradle/caches` | Trash |
| android-avd | `~/.android/avd` | hanya laporan |
| npm | `~/.npm/_cacache` | `npm cache clean --force` |
| pip | `~/Library/Caches/pip` | `pip3 cache purge` |
| homebrew | `~/Library/Caches/Homebrew` | `brew cleanup --prune=all` (juga menghapus versi lama di Cellar) |
| cocoapods | `~/Library/Caches/CocoaPods` | `pod cache clean --all` |
| go-build | `~/Library/Caches/go-build` | `go clean -cache` |
| yarn | `~/Library/Caches/Yarn` | `yarn cache clean` |
| pnpm | `~/Library/pnpm/store` | `pnpm store prune` |
| cargo | `~/.cargo/registry` | Trash |
| deno | `~/Library/Caches/deno` | `deno clean` |
| playwright | `~/Library/Caches/ms-playwright` | Trash |
| typescript | `~/Library/Caches/typescript` | Trash |
| vscode-vsix | `~/Library/Application Support/Code/CachedExtensionVSIXs` | Trash |
| jetbrains | `~/Library/Caches/JetBrains` | Trash |

Ruang dari folder yang dipindah ke Trash baru kembali setelah Trash dikosongkan.

`clean` memberi peringatan bila Xcode, Simulator, Gradle daemon, Android Studio, VS Code, atau IDE JetBrains sedang berjalan; tutup dulu agar build yang sedang jalan tidak gagal.

## Konfigurasi

`~/.config/tidy/config.toml`:

```toml
disable = ["gradle"]

[[target]]
name = "bun"
path = "~/.bun/install/cache"
clean = true        # tanpa ini target hanya dilaporkan
impact = "Paket diunduh ulang"
```

Target dengan `clean = true` harus berada di dalam `$HOME`.

## Izin macOS

- **"tidak bisa dibaca"**: beberapa folder dilindungi macOS. Beri terminal akses di *System Settings › Privacy & Security › Full Disk Access*, lalu buka ulang terminal.
- **Pindah ke Trash gagal** (hanya macOS di bawah 15, yang belum punya `/usr/bin/trash`): izinkan terminal mengontrol Finder di *System Settings › Privacy & Security › Automation*.

## Catatan ukuran

Ukuran dihitung dari blok yang benar-benar terpakai (sama dengan `du`), hard link dihitung sekali, dan symlink tidak diikuti. File hasil clone APFS bisa terhitung dua kali karena berbagi blok yang tidak terlihat dari `stat`.

## Pengembangan

```sh
make check   # go vet + go test -race
make build   # bin/tidyup
git tag v1.0.0 && git push --tags   # rilis via GoReleaser
```
