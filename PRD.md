# PRD — tidy: CLI pembersih disk Mac yang aman (perintah `tidyup`)

## 1. Masalah

Disk Mac cepat penuh oleh cache developer (Xcode DerivedData, iOS DeviceSupport, simulator, npm, pip, Homebrew, CocoaPods, Gradle) dan file besar yang terlupakan di Downloads. Setiap kali penuh, pembersihan dilakukan manual: menjalankan `du` di banyak folder, menebak mana yang aman dihapus, lalu menghapus satu per satu. Alat GUI yang ada berbayar, terlalu agresif, atau tidak memahami cache developer.

## 2. Tujuan dan non-tujuan

Tujuan:
- Satu perintah menampilkan **apa yang memakan disk** dan **mana yang aman dihapus**, dalam hitungan detik.
- Pembersihan yang **tidak pernah merusak**: hanya cache yang bisa dibuat ulang, selalu dengan konfirmasi, dan bisa dipulihkan lewat Trash.
- Sarana belajar **Go**: goroutine, channel, `context`, error handling eksplisit, interface, testing, dan rilis satu binary.

Non-tujuan:
- Bukan pengganti "Storage" di System Settings, dan tidak menyentuh file sistem macOS atau "System Data".
- Tidak menghapus dokumen, foto, atau media pengguna. File besar hanya **dilaporkan**.
- Tidak ada GUI, daemon latar belakang, atau akses jaringan.

## 3. Pengguna

Developer pemakai Mac (Apple Silicon) dengan Xcode, Android Studio, Node, Python, dan Homebrew. Nyaman di terminal.

## 4. Kebutuhan fungsional

| ID | Kebutuhan | Prioritas |
| --- | --- | --- |
| F1 | `tidyup scan`: memindai daftar lokasi cache yang dikenal secara paralel, lalu menampilkan tabel nama, path, ukuran, dan status aman dihapus, diurutkan dari yang terbesar, dengan total di bawahnya | High |
| F2 | `tidyup clean <nama...>`: membersihkan cache yang dipilih. Default **dry-run** (hanya menampilkan rencana); butuh `--yes` atau konfirmasi interaktif untuk benar-benar menghapus | High |
| F3 | Penghapusan **memindahkan ke Trash**, bukan `rm`. Untuk alat yang punya perintah resmi (misalnya `brew cleanup`, `npm cache clean --force`, `xcrun simctl delete unavailable`), pakai perintah resmi itu | High |
| F4 | `tidyup big [path]`: menampilkan N file/folder terbesar (default `~/Downloads`, N=20). Hanya laporan, tidak ada opsi hapus | High |
| F5 | Ringkasan ruang disk: total, terpakai, sisa (setara `df -h /`) di atas setiap output | Medium |
| F6 | `--json` pada `scan` dan `big` untuk dipakai skrip lain | Medium |
| F7 | `Ctrl+C` menghentikan pemindaian dengan rapi (pakai `context`), dan menampilkan hasil sejauh yang sudah dipindai | Medium |
| F8 | Progres pemindaian di terminal (spinner atau jumlah folder dipindai), mati otomatis bila output bukan TTY | Low |
| F9 | File konfigurasi `~/.config/tidy/config.toml` untuk menambah atau menonaktifkan lokasi cache | Low |
| F10 | `tidyup clean --all`: memilih semua target yang aman dihapus dan ada di mesin; tetap dry-run tanpa `--yes` | Medium |
| F12 | `tidyup clean -i`: memilih target lewat daftar interaktif (bubbletea); rencana dan konfirmasi tetap berlaku | Low |
| F11 | `clean` memperingatkan bila aplikasi pemakai cache (Xcode, Simulator, Gradle, Android Studio, VS Code, JetBrains) sedang berjalan | Medium |

## 5. Lokasi cache awal (v1)

| Nama | Path | Cara bersih | Dampak |
| --- | --- | --- | --- |
| xcode-derived | `~/Library/Developer/Xcode/DerivedData` | Trash | Build Xcode berikutnya lebih lama |
| xcode-device-support | `~/Library/Developer/Xcode/iOS DeviceSupport` | Trash | Dibuat ulang saat iPhone dicolok |
| xcode-archives | `~/Library/Developer/Xcode/Archives` | **Hanya laporan** | Berisi build rilis; tidak dihapus otomatis |
| simulators | `~/Library/Developer/CoreSimulator` | `xcrun simctl delete unavailable` | Hanya simulator yang tidak terpakai |
| gradle | `~/.gradle/caches` | Trash | Dependensi diunduh ulang |
| android-avd | `~/.android/avd` | **Hanya laporan** | Emulator berisi data |
| npm | `~/.npm/_cacache` | `npm cache clean --force` | Paket diunduh ulang |
| pip | `~/Library/Caches/pip` | `pip cache purge` | Paket diunduh ulang |
| homebrew | `~/Library/Caches/Homebrew` | `brew cleanup --prune=all` | Bottle lama hilang |
| cocoapods | `~/Library/Caches/CocoaPods` | `pod cache clean --all` | Pod diunduh ulang |
| go-build | `~/Library/Caches/go-build` | `go clean -cache` | Build Go berikutnya lebih lama |

Lokasi yang tidak ada dilewati tanpa error.

Tambahan v1.1:

| Nama | Path | Cara bersih | Dampak |
| --- | --- | --- | --- |
| yarn | `~/Library/Caches/Yarn` | `yarn cache clean` | Paket diunduh ulang |
| pnpm | `~/Library/pnpm/store` | `pnpm store prune` | Hanya paket yang tidak direferensikan proyek |
| cargo | `~/.cargo/registry` | Trash | Crate diunduh ulang |
| deno | `~/Library/Caches/deno` | `deno clean` | Modul diunduh ulang |
| playwright | `~/Library/Caches/ms-playwright` | Trash | Browser diunduh ulang lewat `npx playwright install` |
| typescript | `~/Library/Caches/typescript` | Trash | Type definition diunduh ulang oleh editor |
| vscode-vsix | `~/Library/Application Support/Code/CachedExtensionVSIXs` | Trash | Installer ekstensi lama; diunduh ulang bila perlu |
| jetbrains | `~/Library/Caches/JetBrains` | Trash | Index IDE dibangun ulang saat proyek dibuka |

Sengaja tidak dimasukkan: Docker (`docker system prune` ikut menghapus container berhenti beserta datanya, dan membaca `~/Library/Containers` memicu prompt izin macOS) dan cache browser (bukan cache developer).

## 6. Aturan keamanan (wajib)

1. Path yang boleh dibersihkan hanya dari **daftar yang dikenal** di atas. Path dari argumen pengguna tidak pernah dihapus.
2. Sebelum menghapus, path di-resolve (`filepath.EvalSymlinks`) dan harus tetap berada di dalam `$HOME`; jika tidak, batalkan.
3. Dry-run adalah default. Penghapusan nyata membutuhkan `--yes` atau jawaban "y" di prompt.
4. Pemindaian tidak mengikuti symlink, sehingga tidak ada perulangan atau penghitungan ganda.
5. Folder yang tidak bisa dibaca (izin macOS / Full Disk Access) dilaporkan sebagai "tidak bisa dibaca", bukan 0 B dan bukan crash.

## 7. Desain teknis

- **Go 1.27** (Homebrew), modul `github.com/firhaanali/tidy`.
- Struktur:

  | Path | Isi |
  | --- | --- |
  | `cmd/tidyup/main.go` | Entry point, parsing subcommand |
  | `internal/scan/` | Walker paralel: worker pool goroutine + channel hasil, `context` untuk pembatalan |
  | `internal/targets/` | Daftar lokasi cache (struct `Target` dengan `Name`, `Path`, `Cleaner`) |
  | `internal/clean/` | Interface `Cleaner` dengan dua implementasi: `TrashCleaner` dan `CommandCleaner` |
  | `internal/report/` | Format tabel, ukuran manusiawi (KB/MB/GB), JSON |

- Ukuran dihitung dari blok yang benar-benar terpakai (`Stat_t.Blocks * 512`), bukan ukuran logis, supaya mendekati Finder pada file sparse/APFS.
- Hard link dihitung sekali (lacak pasangan device + inode).
- Pindah ke Trash memakai `/usr/bin/trash -s` (macOS 15+, tanpa izin Automation); di macOS lebih lama memakai `osascript` (Finder).
- Dependensi seminimal mungkin. Awalnya hanya standar library (`flag`, `text/tabwriter`, `encoding/json`); `cobra` atau `bubbletea` boleh ditambahkan nanti sebagai materi belajar.

## 8. Kebutuhan non-fungsional

| Aspek | Target |
| --- | --- |
| Kinerja | `tidyup scan` selesai < 5 detik pada ±50 GB cache (SSD Apple Silicon) |
| Distribusi | Satu binary `tidyup` (darwin/arm64), dipasang via `go install` atau GitHub Releases |
| Privasi | Tanpa jaringan, tanpa telemetri |
| Kualitas | `go vet` dan `go test ./...` bersih; walker diuji dengan folder sementara (`t.TempDir()`) |

## 9. Kriteria penerimaan

1. `tidyup scan` menampilkan semua lokasi di §5 yang ada di mesin, dengan ukuran selisih maksimal 5% dari `du -sk`.
2. `tidyup clean xcode-derived` tanpa `--yes` tidak mengubah apa pun dan menampilkan rencana beserta perkiraan ruang yang kembali.
3. `tidyup clean xcode-derived --yes` memindahkan folder ke Trash, dan "Put Back" di Finder memulihkannya.
4. `tidyup clean /Users/...` (path bebas) ditolak dengan pesan jelas.
5. `Ctrl+C` di tengah `tidyup big ~` berhenti < 1 detik dengan hasil parsial.
6. Folder tanpa izin baca muncul sebagai "tidak bisa dibaca", bukan crash.

## 10. Tahapan

| Tahap | Isi | Konsep Go yang dipelajari |
| --- | --- | --- |
| M0 | `go mod init`, `tidyup version`, Makefile/justfile, CI GitHub Actions (`go vet`, `go test`) | Modul, struktur proyek, toolchain |
| M1 | Walker sekuensial + ukuran blok + hard link, dengan test | `filepath.WalkDir`, `syscall`, table-driven test |
| M2 | Walker paralel dengan worker pool dan `context` | Goroutine, channel, `sync.WaitGroup`, pembatalan |
| M3 | `scan` dengan daftar target + tabel + `--json` | Struct, interface, `tabwriter`, `encoding/json` |
| M4 | `clean` (dry-run, Trash, perintah resmi) + aturan keamanan | `os/exec`, error wrapping (`%w`, `errors.Is`) |
| M5 | `big`, ringkasan disk, progres, rilis binary (GoReleaser) | `syscall.Statfs`, deteksi TTY, cross-compile |

## 11. Risiko

| Risiko | Prioritas | Mitigasi |
| --- | --- | --- |
| Salah hapus data pengguna | High | Daftar target tetap, cek path di dalam `$HOME`, dry-run default, Trash bukan `rm` |
| Ukuran berbeda dengan Finder (APFS clone, purgeable) | Medium | Pakai blok terpakai; dokumentasikan bahwa clone APFS bisa terhitung dua kali |
| Izin macOS (Full Disk Access) membatasi pemindaian | Medium | Laporkan folder yang tidak bisa dibaca; jelaskan cara memberi izin di README |
| Perintah resmi (`brew`, `npm`) tidak terpasang | Low | Lewati dengan pesan "tidak terpasang", jangan fallback ke `rm` |

## 12. Keputusan desain (2026-12-03)

| # | Keputusan | Prioritas |
| --- | --- | --- |
| D1 | Output `clean` menyatakan bahwa ruang baru kembali setelah Trash dikosongkan | High |
| D2 | Lokasi dari config (F9) default **hanya laporan**; bisa dibersihkan hanya jika diaktifkan eksplisit dan tetap lolos cek path | High |
| D3 | Path hasil resolve harus **sama persis** dengan path target terdaftar (bukan sekadar di dalam `$HOME`) dan tidak boleh sama dengan `$HOME` | High |
| D4 | Tanpa `--yes` dan stdin bukan TTY → tolak, tetap dry-run | High |
| D5 | Untuk `CommandCleaner`, perkiraan ruang ditampilkan sebagai batas atas ("≤ X") | Medium |
| D6 | Dampak `brew cleanup --prune=all` (juga menghapus versi lama di Cellar) ditampilkan di dry-run | Medium |
| D7 | `big` menampilkan anak langsung dari path dengan ukuran agregat (setara `du -d1`) | Medium |
| D8 | Benchmark kinerja diukur dalam jumlah file (±500k file), bukan GB | Low |
| D9 | Pelacakan hard link berlaku global untuk satu kali scan | Low |
| D10 | Cari `pip3` lebih dulu, lalu `pip` | Low |

Tambahan tahapan: F5 dipindah ke M3; F9 dikerjakan di M6 (v1.1). CLI dimigrasi ke `cobra` dan F12 memakai `bubbletea` (M7, materi belajar §10).
