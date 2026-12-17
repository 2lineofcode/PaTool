# Patool

Dashboard pribadi dengan Go, Vite, React, dan shadcn/ui (preset Nova/Radix). Login satu akun dengan SQLite di `.appdata`, tanpa Docker socket.

## Struktur Go

```text
main.go                      # embed frontend dan jalankan server
internal/app/
  auth.go                    # akun, sesi SQLite, proteksi API
  server.go                  # router dan konfigurasi HTTP
  status.go                  # status layanan
  metrics.go                 # resource host/GPU
  files.go                   # listing, streaming, download file
  file_actions.go            # rename, delete, mkdir, archive
  file_upload.go             # upload atomik
  compress.go                # integrasi FFmate
  subtitle_jobs.go           # job Whisper / JP → ID
  kiyo.go                    # API proxy worker Kukkiri
  *_test.go                  # test di samping implementasinya
```

Handler dan helper tetap private dalam package `app`; `NewAuthenticatedServer` dipakai entrypoint. `go.mod` dan `go.sum` tetap di root. `go run .`, `go build .`, dan `go test -race ./...` tetap memakai module yang sama. Build frontend (`npm --prefix web run build`) diperlukan sebelum build Go karena `web/dist` di-embed ke binary.

## Login

Saat startup pertama, Patool membuat `.appdata/patool.sqlite` dan `.appdata/setup-token` (direktori 0700, file 0600). Compose me-mount folder `.appdata` di root repo ke `/app/.appdata`; data bertahan setelah recreate/restart. Folder ini dikecualikan dari Git dan build context. Selama akun pertama belum dibuat, `make up` menampilkan token setup di terminal setelah dashboard siap. Masukkan token itu di dashboard, lalu buat username dan password (satu karakter pun diterima; tidak boleh kosong). Setelah akun dibuat, setup ditutup dan token dihapus. Tombol kunci di bawah sidebar membuka dialog ganti password (password lama + baru, boleh satu karakter). Perubahan mencabut sesi perangkat lain, sesi saat ini tetap aktif. Tidak ada registrasi publik, akun kedua, atau reset password tanpa password lama.

Password disimpan sebagai PBKDF2-SHA256 600000 iterasi dengan salt acak, sesi sebagai hash token acak di SQLite. Cookie HttpOnly/SameSite Strict berlaku 7 hari, logout mencabut sesi saat ini; sesi tetap valid setelah restart. Login/setup dibatasi 10 percobaan/menit untuk akun personal. Mutasi dilindungi dari cross-origin; semua API Patool termasuk file download/stream wajib login. `/healthz`, static frontend, dan endpoint login/status tetap publik. UI mengecek sesi tiap 15 detik dan saat window mendapat fokus; API menolak sesi kedaluwarsa langsung.

Login ini khusus Patool. Port langsung Whisper dan aplikasi lain tetap mengikuti auth masing-masing. Listener saat ini HTTP: gunakan jaringan tepercaya/Tailscale, atau HTTPS reverse proxy untuk koneksi publik. Cookie Secure aktif pada koneksi TLS langsung; forwarded headers tidak dipercaya otomatis. Backup `.appdata` sebagai data rahasia (berisi hash kredensial dan sesi).

## Terminal server

Ikon terminal di sebelah tombol Keluar membuka panel SSH ke host. Masuk ke dashboard lewat alamat IPv4 Tailscale server, masukkan kata sandi akun SSH, lalu klik **Hubungkan**. Tombol **Putuskan** atau menutup panel mengakhiri sesi.

Terminal aktif setelah empat variabel `PATOOL_TERMINAL_*` diisi di `.env`. Gunakan akun SSH non-root yang sudah ada, alamat SSH yang bisa dijangkau container Patool, dan public host key dari server SSH (misalnya isi `/etc/ssh/ssh_host_ed25519_key.pub`). Kata sandi SSH dimasukkan saat membuka sesi. Buka dashboard langsung lewat Tailscale agar koneksi browser terenkripsi oleh tunnel dan IP klien bisa diperiksa oleh Patool.

Jika dashboard diakses lewat container Tailscale terpisah, masukkan IPv4 Tailscale node itu ke `PATOOL_TERMINAL_TAILSCALE_IP`. Pisahkan beberapa alamat dengan koma. Set `PATOOL_TERMINAL_PROXY_IP=172.30.81.3` di `.env`, lalu jalankan perintah berikut. Ganti `tailscale-node` dengan nama container Tailscale yang sudah login, dan jalankan kembali `docker network connect` jika container tersebut dibuat ulang.

```sh
make up SERVICE=patool
docker network connect --ip 172.30.81.3 patool_terminal tailscale-node
docker exec tailscale-node tailscale serve --bg --tcp=80 --proxy-protocol=2 tcp://patool:8080
```

Jika subnet bawaan bentrok, set `PATOOL_TERMINAL_PROXY_SUBNET` ke subnet kosong dan sesuaikan IP proxy di `.env` serta perintah `docker network connect`. Biarkan jaringan `patool_terminal` khusus untuk Patool dan container Tailscale yang dipercaya.

## Jalankan stack

Deployment membutuhkan Docker Engine dan Docker Compose dengan dukungan CDI, driver NVIDIA, NVIDIA Container Toolkit, serta Make. Jalankan `nvidia-ctk cdi list` untuk memastikan `nvidia.com/gpu=all` tersedia. Port dashboard (`PATOOL_PORT`, default 8080) dan port 9000 serta 9001 harus tersedia. Semua listener publik di-bind ke `0.0.0.0`.

```sh
cp .env.example .env
chmod 600 .env
make config
make prepare  # download/build seluruh image dan model terlebih dahulu
make up
```

`make prepare` dan `make up` membuat folder media, log, cache, dan model di bawah `.appdata` di root repo. Set `PATOOL_UID` dan `PATOOL_GID` di `.env` sesuai akun pemilik data (lihat `id -u` dan `id -g`), lalu jalankan Makefile dari akun itu. Jika hanya akses Docker yang perlu sudo, gunakan `make up DOCKER="sudo docker"` agar pembuatan folder tetap berjalan sebagai akun pemilik data. Pada deployment lama, hentikan service dan sesuaikan ownership data di bind mount (termasuk cache Whisper yang sebelumnya ditulis sebagai root), volume FFmate, dan profil Chromium dengan UID/GID baru. Siapkan juga direktori kustom yang bisa ditulis oleh akun tersebut sebelum menjalankan Compose. Instalasi pertama membutuhkan internet untuk image, dependencies, dan model. Cache/model dipertahankan antar-restart. Buka dashboard melalui IP host dan port `PATOOL_PORT`. Untuk mengganti port pada instalasi aktif, edit `PATOOL_PORT` di `.env` lalu jalankan `make up SERVICE=patool`. Tombol aplikasi mengikuti hostname/protokol dashboard.

```text
deploy/
  compose.yaml                  # seluruh stack dan network internal
  patool/Dockerfile             # build Vite + Go
  subtitles/Dockerfile          # FastAPI bridge JP → EN → ID
  subtitles/bridge.py
  ffmate/Dockerfile             # binary resmi + FFmpeg Debian untuk NVENC
  kiyo/Dockerfile               # worker HTTP dengan runtime Kukkiri resmi
  kiyo/api.py                   # job, subprocess, cancel, history/log
  tests/check_compose.py
Makefile
.env.example                    # template tanpa kredensial
```

## Download semua image dan model

Setelah `.env` siap, cukup jalankan:

```sh
make prepare
```

Command ini menarik image upstream dan membangun image custom, termasuk CLI Kiyo pada profile `tools`, lalu mengunduh model Whisper yang dipilih lewat `ASR_MODEL` di `.env` (default `medium`), Hy-MT2-7B Q4_K_M untuk Inggris → Indonesia, Kiyo v4 dan Kiyo LTX v1. Cache memakai mount/volume yang sama dengan aplikasi; model yang sudah lengkap dipakai ulang. Kegagalan download menghentikan command dan tidak dilaporkan sebagai sukses; jalankan lagi untuk melanjutkan melalui cache upstream.

Tidak menjalankan web service, memproses video, atau me-restart container yang sedang aktif. Setelah selesai, `make up` menjalankan stack. `make prepare ENV_FILE=/path/to/.env` memakai konfigurasi lain. Pengunduhan Kiyo menyiapkan permission direktori workspace/model sesuai `PATOOL_UID`/`PATOOL_GID` (tidak melakukan chown rekursif). Jika mengatur `DOWNLOADS_DIR` sendiri, siapkan foldernya agar bisa ditulis oleh `PATOOL_UID`.

Butuh koneksi internet dan ruang disk puluhan GB: image Kiyo sendiri besar dan model LTX sekitar 15 GB. NVIDIA driver dan Container Toolkit tetap prasyarat host; command ini tidak memasangnya. GPU kernel/TensorRT cache untuk inferensi baru dibangun saat job pertama, bukan saat download. Ini menyiapkan model default yang dipakai stack, bukan seluruh varian Whisper/Kiyo/VR. Image bertag `latest` dapat diperbarui oleh `make prepare`; container aktif tetap memakai image lama hingga direcreate.

## Layanan

| Service Compose | Aplikasi | Port host |
| --- | --- | --- |
| patool | Dashboard dan Files | `PATOOL_PORT` (default 8080) |
| whisper | Whisper ASR GPU, `/docs` | 9000 |
| subtitles | JP → ID, `/docs` | 9001 |
| translate | Hy-MT2-7B EN → ID | internal 5000 |
| ffmate | Worker untuk panel Compress | internal 3000 |
| kiyo-worker | Kukkiri API untuk Patool | internal 9010 |

Patool memeriksa aplikasi melalui DNS service Docker pada network stack, tanpa `host.docker.internal` atau network eksternal wajib. Status HTTP bukan pemeriksaan model/job. Timeout 3 detik, cache 15 detik, browser refresh setiap 30 detik.

FFmate terintegrasi pada halaman Compress dan context menu video di Files. Kiyo / LTX tersedia sebagai service CLI `kiyo` dalam profile `tools` (lihat di bawah). Panel Kiyo/LTX terintegrasi dengan service internal `kiyo-worker`. DIP tidak termasuk stack ini.

## Operasional dan data

- `make up`: build dan jalankan semua service; `make up SERVICE=patool` untuk rebuild dashboard saja.
- `make list` menampilkan semua service Compose yang tersedia, termasuk service dalam profil opsional.
- `make exec SERVICE=kiyo-worker` membuka shell di container aktif. Gunakan `ARGS` untuk menjalankan perintah langsung, misalnya `make exec SERVICE=kiyo-worker ARGS='ls /weights'`.
- `make build`, `make ps`, `make logs SERVICE=whisper`, `make restart SERVICE=patool`.
- `make down`: hentikan/hapus container dan network stack, **tetap simpan data/volume**. Tidak memakai `down -v`.
- `make test` mencakup tes deployment, build dan tes frontend, tes Go, dan vet. `make test-deploy` memeriksa konfigurasi Compose dan alur deployment.
- Semua command menerima `ENV_FILE=/path/to/.env`.

Instalasi baru menyimpan media di `.appdata/downloads`, cache Whisper di `.appdata/whisper-cache`, workspace dan model Kiyo di `.appdata/kiyo` dan `.appdata/kiyo-weights`, serta model Hy-MT2 di `.appdata/hy-mt2`. Backup `.appdata`, `.env`, dan folder yang diatur terpisah. Volume Docker menyimpan profil Chromium dan database FFmate.

`make prepare` sudah mengunduh Hy-MT2. Jika hanya perlu mengunduh Hy-MT2 saat migrasi dari LibreTranslate, jalankan `make appdata && sh deploy/models/translate.sh`, lalu `make up SERVICE="translate subtitles patool"`. Model lama tetap tersimpan. Unduhan Hy-MT2 sekitar 4,62 GB dan diverifikasi dengan SHA-256.

Migrasi dari Compose terpisah membutuhkan container lama dihentikan/dihapus terlebih dahulu agar tidak berbenturan port. Hapus **container saja**, bukan volume atau direktori data. Compose lama di `/home/fulabs/apps/whisper-asr`; jangan menjalankannya bersamaan dengan stack baru.

Whisper dan server llama.cpp memakai image upstream.

## Subtitle di Patool

Halaman Subtitle dan context menu **Buat subtitle** di Files menerima video/audio dalam Downloads. Pilih bahasa sumber Auto/Jepang/English/Indonesia dan output SRT bahasa asli atau English. Untuk sumber Jepang, **English + Indonesia** menyimpan dua SRT dari satu proses Whisper. Hy-MT2-7B menerjemahkan hasil Inggris hingga 20 baris sekaligus dan memakai dua baris sebelumnya sebagai konteks. Kedua file memakai timestamp dari Whisper. Saat memuat model, llama.cpp menargetkan sisa VRAM 4 GiB dan menaruh sebagian layer di RAM bila perlu. Terjemahan bisa lebih lambat saat GPU dipakai bersama. Hy-MT2 melepas model dari GPU setelah 60 detik idle.

Patool memproses satu job Subtitle per giliran sesuai urutan submit. Antrean tersimpan saat browser ditutup atau PaTool direstart, dan job yang menunggu bisa dibatalkan. Media mulai dikirim ke Whisper secara streaming saat job mendapat giliran. UI menunjukkan progres pengiriman, lalu status pemrosesan. Service Whisper menjalankan model `ASR_MODEL` dengan faster-whisper pada CUDA float16.

SRT UTF-8 maksimal 5 MiB disimpan di folder sumber sebagai `<nama>-sub-<bahasa>.srt`. Setiap job mencadangkan nama hasil saat masuk antrean. Jika nama sudah dipakai, pilih nama baru atau timpa bila tersedia. Hasil kosong, upstream gagal, atau SRT invalid ditampilkan sebagai error. Input tetap utuh.

Riwayat job Subtitle, Kiyo dan Compress serta perubahan status disimpan di tabel `jobs` dan `job_events` pada `.appdata/patool.sqlite`. Kolom `start_time` dan `end_time` memakai Unix epoch dalam milidetik, dan `duration` menyimpan selisihnya dalam milidetik. Timestamp job lama yang tidak tercatat bernilai NULL. Subtitle mencatat detail error HTTP yang tersedia. Restart Patool menandai subtitle aktif sebagai terputus; file SRT yang sudah selesai tetap ada di Files. Timeout upstream 2 jam. Gunakan Buka Whisper untuk akses API langsung. Endpoint `GET /api/subtitles`, `POST /api/subtitles` (JSON `path`, `language`, `mode`) membatasi file melalui `os.Root`, memvalidasi opsi dan memasang cross-origin protection untuk mutasi. Tes: `go test -race ./...`, `node web/tests/subtitle-jobs.test.ts`.

## Konfigurasi environment

File `.env.example` adalah template instalasi baru. File `.env` menyimpan konfigurasi privat mesin ini dengan izin `0600` dan dikecualikan dari Git dan Docker.

Path relatif di template dihitung dari `deploy/compose.yaml`, termasuk saat memakai `ENV_FILE=/path/to/file.env`.

`.env` mesin ini tetap memakai direktori data dan cache lama. Jangan mengganti `.env` deployment yang sudah berjalan dengan template karena template menunjuk state fresh install. `make config` memvalidasi konfigurasi tanpa mencetak kredensial. `make test-deploy` memeriksa kelengkapan template, serta penyimpanan fresh install, tanpa membaca `.env` privat.

## FFmate

Buka panel **Compress** untuk mengantrekan video penuh atau sample. FFmate menjalankan satu job per giliran. Job yang masih menunggu bisa dibatalkan dari panel yang sama. Backend Patool mengakses FFmate lewat `http://ffmate:3000` di jaringan Docker. API, UI, Swagger, dan health FFmate hanya tersedia di jaringan Docker.

Di **Atur preset**, pilih **Container** MP4 atau MKV. Preset lama memakai MP4. MKV ditulis langsung saat encode dan bisa diunduh dari hasil Compress. Untuk Quick Look di Mac dengan ekstensi QuickLook Video, pilih AV1 + MKV.

Binary FFmate resmi dipin digest pada `deploy/ffmate/Dockerfile`. Runtime memakai Debian dan paket FFmpeg karena FFmpeg Alpine bawaan upstream tidak menyertakan NVENC; container berjalan sebagai `PATOOL_UID`. SQLite/preset/antrean tersimpan di volume `patool_ffmate-db`, termasuk setelah `make down`. Downloads dipasang read-write di `/downloads`. GPU NVIDIA tersedia untuk NVENC, satu job aktif (`MAX_CONCURRENT_TASKS=1`). FFmate hanya memproses job yang dikirim; tidak ada watchfolder otomatis. Pilih output file berbeda dari input untuk mempertahankan sumber.

Tes live opsional: `python3 deploy/tests/check_ffmate.py` (membuat video sintetis, menguji job API H.264/HEVC/AV1 NVENC, lalu membersihkan file/task tes).

Jalankan/rebuild dengan `make up SERVICE=ffmate`, log melalui `make logs SERVICE=ffmate`. Container tidak diberi Docker socket. Pada versi 2.1.1, upstream mencatat error `failed to clean up running tasks on startup` (SQLite code 21). Job API baru H.264/HEVC/AV1 NVENC sudah diuji berhasil; pemulihan job yang terputus saat crash/restart belum diverifikasi.

### Pilih file media

Compress, Subtitle, dan Kiyo menggunakan dialog pemilih file di Downloads. Klik memilih satu item; klik dua kali/Enter membuka folder atau langsung memakai file. Tombol Buka/Pilih mengonfirmasi item. Breadcrumb dan Naik untuk navigasi, pencarian hanya di folder saat ini. Batal tidak mengganti sumber yang sudah dipilih. Daftar hanya dimuat saat dialog dibuka, mengikuti filter video atau video/audio tiap panel. Dialog memakai API file yang sama dan tetap wajib login.

Ikon info di samping tombol pilih file, atau **Video info** di context menu video pada Files, membuka dialog metadata. Context menu menaruh Buat subtitle/Kiyo/Compress/Play video dalam submenu Actions; Video info dan operasi file tetap di menu utama, dengan divider serta ikon. Saat video dipilih di Compress, Kiyo/LTX, atau Subtitle, ringkasan di bawah pemilih menampilkan resolusi, codec video, dan bitrate total. Dialog info menampilkan durasi, ukuran, resolusi/FPS/codec video, bitrate total, dan seluruh track audio (codec, channel, sample rate, bitrate bila tersedia). Audio-only tidak menampilkan field video. Nilai tidak diketahui ditampilkan `—`, kegagalan probe bisa dicoba ulang dan tidak memblokir job. Endpoint `GET /api/files/metadata?path=...` wajib login, hanya file regular di Downloads, menolak hidden path/symlink. ffprobe berjalan melalui file descriptor dengan timeout 5 detik, output maksimum 1 MiB, tanpa playlist/network demuxer. Pembacaan durasi sample/target size memakai probe yang sama. Menutup dialog membatalkan request yang masih berlangsung. Membuka kembali membaca metadata terbaru; tidak memantau perubahan isi file secara live.

### Konfirmasi aksi

Cancel Compress/Kiyo, cancel upload, hapus riwayat satuan/semua selesai, dan hapus preset meminta konfirmasi. Dialog menjelaskan dampaknya; Batal/Escape tidak menjalankan aksi, tombol dikunci saat permintaan berlangsung. Hapus semua selesai mengunci daftar ID saat dialog dibuka, sehingga job yang baru selesai sesudahnya tidak ikut terhapus. Delete memindahkan file dan folder ke Trash setelah konfirmasi. Tombol Batal untuk menutup form atau membatalkan seleksi tidak memunculkan konfirmasi tambahan.

### Bandingkan video

Hasil sukses di Compress dan Kiyo memiliki tombol **Bandingkan**. Dialog Video.js menampilkan asli/hasil berdampingan dengan play/pause dan seek bersama, pilihan audio satu sisi atau mute, serta download kedua file. Sample memakai offset awal sumber dan batas durasi sample; hasil penuh/Kiyo mulai dari nol, dibatasi durasi terpendek. Player mengoreksi drift di atas 0,25 detik dan berhenti bersama saat buffering atau ujung rentang. Buka pembanding tidak membuat encode/job baru; sumber/hasil harus masih tersedia dan format/codec keduanya harus didukung browser. Tidak ada transcode otomatis atau jaminan sinkron sampai per frame.

### Compress di Patool

Buka menu Compress atau klik kanan video di Files → Compress. Preset bawaan: Seimbang (H.265 CQ 30), Hemat 1080p (H.265 2500 kbps), Hemat 720p (H.265 1200 kbps), AV1 1080p (1800 kbps). Preset **CPU H.265 · CRF 26 · Medium · Audio asli** memakai libx265/medium/CRF 26, audio copy trek pertama, resolusi/FPS/pixel format asli, hvc1 dan faststart. Engine CPU saat ini hanya H.265, tersedia dari dialog; engine kosong pada client lama tetap GPU NVENC. Audio copy memerlukan codec yang kompatibel dengan MP4, jika tidak job gagal; pilih AAC. Mode target ukuran memerlukan AAC atau tanpa audio, bukan copy. Sample dan Compress penuh memakai engine/opsi yang sama. Default tetap Hemat 1080p GPU. Setting tersedia di dialog **Atur preset** dan dapat disimpan sebagai preset custom di database FFmate, tersedia lintas perangkat/restart; Simpan preset membuat preset baru, Hapus preset hanya menghapus preset custom Patool.

Mode Kualitas CQ 18–40 mengutamakan kualitas tanpa menargetkan ukuran. Mode Bitrate menerima 200–50000 kbps, menampilkan estimasi ukuran per jam; estimasi belum memasukkan overhead kontainer dan VBR tidak menjamin MB persis. Bitrate lebih rendah dapat mengurangi detail, dan encode ulang sumber yang sudah efisien masih dapat menghasilkan file lebih besar. Resolusi dibatasi kotak 1920×1080 / 1280×720 / 854×480 atau asli, tanpa upscale; batas FPS 24/30/60 tidak menaikkan FPS sumber. Audio memakai trek pertama, AAC stereo 64/96/128/160/192 kbps, atau dibuang. Trek audio lain/subtitle embedded tidak disalin; HDR belum ditangani dan output 8-bit.

**Target ukuran** di dialog Atur preset menerima MB desimal (500 MB = 500.000.000 byte). Patool menghitung bitrate video dari durasi penuh, mengurangi budget audio dan margin 5%. Target terlalu kecil untuk minimum 200 kbps ditolak; bitrate maksimum 50000 kbps. Ini target perkiraan NVENC, bukan batas byte mutlak. Hasil yang melampaui target ditandai, tanpa memotong video. Preset menyimpan target; setiap source baru dihitung ulang. Sample menggunakan bitrate untuk target video penuh.

**Sample 1 menit** memakai opsi yang sama, dengan waktu mulai dalam detik. Backend membaca durasi dengan ffprobe, menolak waktu di luar video, lalu encode maksimal 60 detik (video pendek/sisa durasi dipakai seluruhnya). Output `sample-<codec>-<random>.mp4` terpisah di folder sumber. Hasil bisa diputar lewat Video.js, diunduh, atau dilanjutkan dengan **Compress penuh** memakai opsi milik sample tersebut. Estimasi penuh = ukuran sample × durasi sumber / durasi sample; perkiraan bisa berbeda, terutama CQ/adegan bervariasi. Sample tetap tersimpan meski riwayat dihapus. Codec preview bergantung dukungan browser.

NVENC memakai preset p6, VBR, multipass full-resolution dan spatial AQ. Hasil MP4 baru `compressed-<codec>-<random>.mp4` disimpan di folder sumber, tidak overwrite (`-n`). Tidak menerima command/script/filter bebas. Path dibatasi Downloads, menolak symlink dan karakter yang berbenturan dengan template FFmate (`${`, `&&`, control characters). Runtime FFmate berlabel `patool-compress` agar mengambil task Patool.

Antrean menampilkan progres setiap 2 detik, ukuran sumber/hasil dan penghematan (atau peringatan Lebih besar), serta setting yang dipakai. Cancel untuk job aktif; Hapus riwayat untuk terminal job; Hapus selesai membersihkan job sukses yang tampil. Job terminal otomatis dihapus dari daftar FFmate melalui API setelah commit arsip SQLite. Tombol Hapus riwayat menghapus catatan job dan log dari SQLite setelah job selesai diarsipkan. File sumber dan hasil tetap disimpan. Job Compress baru menyimpan laporan FFmpeg, sedangkan job lama hanya punya data yang masih tersedia dari FFmate. API menolak penghapusan job aktif. Job tetap berjalan saat halaman ditutup, dan Cancel dapat menyisakan output parsial untuk dihapus melalui Files. Hasil bisa diunduh atau dibuka lokasinya di Files. Preset menampilkan item Patool di antara 100 preset FFmate terbaru.

API: `GET/POST /api/compress`; create menerima `path`, `codec`, `mode`, `quality`, `videoBitrate` (kbps), `resolution`, `fps`, `audioBitrate` (-1 = tanpa audio), `targetSizeMB` (opsional, mode bitrate), `engine` (gpu/cpu; default gpu), audio -2 = copy. Tambahkan `sampleStart` (detik, opsional) untuk sample; respons job menyertakan `sample` (start, duration, sourceDuration). Client lama dengan `codec`/`quality` tetap memakai mode CQ. `POST /api/compress/{id}/cancel`, `/remove`; `GET/POST /api/compress/presets`; `POST /api/compress/presets/{preset}/remove`. Preset hanya menyimpan opsi tervalidasi, command selalu diregenerasi di backend. Mutasi memakai cross-origin protection. Patool memakai `http://ffmate:3000` di Docker tanpa Docker socket. Tes: `go test -race ./...` dan `node web/tests/compression.test.ts`.

## Kiyo / LTX

Buka menu **Kiyo / LTX** atau klik kanan video di Files → **Kiyo / LTX**. Pilih Kiyo v4 atau Kiyo LTX v1, sensitivitas Low/Normal/High, dan batas 1080p. UI menampilkan status, log terakhir (maksimal 16 KiB per job), Cancel, Play video, Download, dan Buka folder setelah selesai. Kukkiri dapat melewati input tanpa menghasilkan output; status Dilewati disertai log. Progress bar membaca persentase native CLI dari log (Persiapan model, Deteksi, Restorasi LTX, Restorasi/encode, Remux), termasuk ETA dan FPS jika dilaporkan. Angka Total (CLI) mengikuti bobot lintas tahap dari Kukkiri, tanpa estimasi buatan. Saat belum ada angka valid, bar tetap indeterminate. Parser memakai log tail yang sudah dikirim worker; tidak mengubah atau me-restart job. Tes parser: `node web/tests/kiyo-progress.test.ts`.

`kiyo-worker` memakai runtime resmi Kukkiri yang dipin digest, ditambah HTTP server Python stdlib tanpa dependency tambahan. Worker bind `0.0.0.0:9010` hanya pada jaringan Docker, tanpa published host port. Patool memanggilnya lewat `http://kiyo-worker:9010`, tanpa Docker socket atau privileged mode. UID/GID mengikuti `PATOOL_UID`/`PATOOL_GID`, GPU NVIDIA, workspace `/data`, model/cache `/weights`, dan Downloads `/downloads` menggunakan variabel KIYO_DATA_DIR/KIYO_WEIGHTS_DIR/DOWNLOADS_DIR yang sudah ada. `KUKKIRI_LOW_RAM=1` diaktifkan untuk GPU server 12 GB; persiapan model pertama dan LTX dapat memerlukan waktu lama. Hindari beban GPU lain saat memakai LTX jika VRAM tidak cukup.

Satu job worker aktif. Setiap job menjalankan argv CLI tetap melalui subprocess tanpa shell; request tidak dapat menyisipkan command atau flags bebas. Path harus berupa file video regular di Downloads, tanpa symlink/traversal. Output selalu berada di folder baru `kiyo-<id>/result.mp4` di sebelah input, sehingga sumber tidak ditimpa. Cancel mengirim SIGTERM ke seluruh process group, lalu SIGKILL setelah 10 detik jika diperlukan. File parsial tetap disimpan dan dapat dihapus melalui Files.

Job dan log Kiyo disimpan sementara pada `KIYO_DATA_DIR/patool-kiyo`. Patool mengarsipkan job terminal dan log lengkap ke SQLite, lalu menghapus catatan dan log job dari worker tanpa menghapus hasil video. Job aktif tetap berjalan saat Patool direstart; restart worker memutus proses, dan history menandainya error saat startup berikutnya. Status akhir disimpan meski log gagal diambil. Log yang gagal diarsipkan, termasuk yang melebihi 64 MiB, tetap berada di worker. API Patool: `GET /api/kiyo`, `POST /api/kiyo` (`path`, `model`, `sensitivity`, `max1080`, `skipCheck`), `POST /api/kiyo/{id}/cancel`, dengan cross-origin protection untuk mutasi. Tes worker memakai executable fixture yang tidak menjalankan GPU; tes API proxy dan router memakai `go test -race ./...`.

Untuk membuka shell di worker yang aktif, jalankan `make exec SERVICE=kiyo-worker`. Untuk bantuan CLI Kukkiri atau pemeriksaan GPU dan model, jalankan service sekali jalan `kiyo` dari profil `tools`.

```sh
docker compose --env-file .env -f deploy/compose.yaml run --build --rm --no-deps kiyo --help
docker compose --env-file .env -f deploy/compose.yaml run --build --rm --no-deps kiyo check
make logs SERVICE=kiyo-worker
```

Jalankan `make prepare` untuk menyiapkan image, model, dan izin sebelum memulai instalasi baru. `make up` menjalankan worker. Model LTX memerlukan sekitar 15 GB unduhan pertama.

## Build aplikasi

Frontend dibundel ke binary Go; dashboard sendiri tetap satu container/satu port. Jalankan `make test` untuk build dan pemeriksaan. Akses ke port dashboard memberi akses file di Downloads; tidak ada login tambahan di Patool.

## Resource footer

`GET /api/metrics` menyediakan CPU, GPU, RAM, dan penggunaan filesystem root host sebagai persentase. Data diperbarui setiap 5 detik. CPU dibaca dari delta `/proc/stat`, RAM memakai `MemAvailable`, GPU memakai utilisasi compute `nvidia-smi`, VRAM ditampilkan sebagai terpakai / total (GiB), dan disk mengikuti persentase `df` (ruang terpakai dibanding terpakai + tersedia). Nilai yang tidak tersedia dikembalikan sebagai `null` dan ditampilkan sebagai `—`.

Dashboard membaca statistik host dari `/proc/stat`, `/proc/meminfo`, dan filesystem folder Downloads. Docker menyediakan akses GPU melalui NVIDIA CDI agar perangkat tetap tersedia saat systemd dimuat ulang.

## Files

Panel Files mengelola folder `DOWNLOADS_DIR` (default `.appdata/downloads`) dengan mode Tree / Grid / List / Columns. Pilihan mode disimpan di browser. Single-click memilih item, double-click membuka folder, video membuka player, file lain membuka Info, Ctrl/Cmd-click atau checkbox menambah pilihan, Shift-click memilih rentang, Ctrl/Cmd+A memilih item yang terlihat, F2 rename, Delete membuka konfirmasi. Tree memuat subfolder ketika diperluas.

Klik kanan atau toolbar: Info, Rename, Download, Delete. Rename hanya untuk satu item dan tidak menimpa nama yang sudah ada. Delete memindahkan pilihan beserta isi folder ke Trash setelah konfirmasi. Download multi-item atau folder menghasilkan ZIP (tanpa kompresi ulang video), maksimal 100 pilihan / 10000 entri arsip. File besar mendukung HTTP Range pada download tunggal. Nama, ukuran file, path, dan tanggal tersedia di Info; mode Columns menampilkan ukuran file dan total isi folder secara rekursif.

API `GET /api/files`, `GET /api/files/download`, `GET /api/files/archive`, dan `POST /api/files/action`, dan `POST /api/files/upload` membatasi path di Downloads melalui `os.Root`. Rename memakai renameat2 NOREPLACE; operasi tulis menolak request browser lintas origin. Multi-delete melaporkan hasil tiap item sehingga kegagalan sebagian terlihat. Symlink dan file tersembunyi tidak ditampilkan. New Folder membuat folder di lokasi yang sedang dibuka. Rename mendukung file maupun folder. Upload mendukung beberapa file dengan progres per file dan Cancel; setiap file dikirim streaming ke file sementara tersembunyi lalu di-rename secara atomik setelah lengkap. Nama yang bentrok ditolak, tidak menimpa data lama. Upload dibatasi 100 GiB per request (UI mengirim satu file per request); pembatalan menghapus file sementara, sedangkan upload yang sudah selesai tetap tersimpan. Gunakan Cut lalu Paste, atau seret pilihan ke folder tujuan untuk memindahkan file di Downloads.

**Trash** di toolbar Files mengelompokkan item menurut folder asal dan menampilkan jadwal penghapusan. Breadcrumb menavigasi folder asal dan pencarian mencocokkan nama atau path di seluruh Trash. Folder yang dihapus dipulihkan beserta isinya. Pulihkan mengembalikan item ke lokasi asal dan menawarkan nama baru jika ada bentrok. **Restore All** memulihkan seluruh Trash, termasuk item di luar hasil pencarian. Item yang bentrok tetap di Trash. Penyimpanan Trash dan jadwal 72 jam bertahan setelah restart. PaTool membersihkan item kedaluwarsa saat mulai berjalan dan setiap menit, sehingga ruang disk baru bebas setelah pembersihan.

**Cleanup Complete Job** menampilkan pratinjau video asli dan versi antara yang terkait dengan hasil Complete di subfolder Downloads. Setelah dikonfirmasi, video dalam daftar dipindahkan ke Trash. Hasil Complete, subtitle, video lain, dan folder yang dipakai job aktif tetap tersedia. Toolbar menampilkan ukuran seluruh Downloads yang terlihat, ukuran yang bisa di-cleanup, dan ukuran isi Trash.

Container berjalan sebagai `PATOOL_UID`/`PATOOL_GID` dengan mount Downloads read-write, tanpa privileged mode atau Docker socket. Panel file melakukan scroll di dalam area kerjanya, desktop-only.

Tes tambahan: `node web/tests/file-selection.test.ts`, bersama `go test -race ./...` untuk selection, path boundary, rename collision, multi-delete, cross-origin protection, dan ZIP.

Tes upload/mkdir: `go test -race ./...` mencakup direktori baru, rename folder tanpa kehilangan isi, upload multipart, nama/path tidak valid, konflik nama, dan upload terputus tanpa file parsial.

## Video preview

Video.js 8 dimuat saat player dibuka. Double-click MP4/M4V/MKV/WebM/MOV/OGV atau gunakan context menu Play video. Endpoint `GET /api/files/stream` membatasi path pada Downloads, menyajikan format yang didukung, dan memakai HTTP Range untuk seeking. Video diputar langsung dari file asli. Dukungan format dan codec tergantung browser.

Subtitle dapat dipilih dari SRT/VTT di folder video yang sama atau melalui Load SRT / VTT dari komputer (maksimal 5 MiB, teks UTF-8). SRT dikonversi ke WebVTT di browser; file asli tidak diubah/diupload. Menu subtitle juga menyediakan Tanpa subtitle. Player dan object URL dibersihkan ketika dialog ditutup. Tes converter: `node web/tests/subtitles.test.ts`.

## Subtitle viewer

Double-click SRT/VTT di Files atau pilih Buka subtitle pada context menu untuk membaca nomor cue, timestamp, dan teks multiline. Pencarian menyaring teks/timestamp tanpa mengubah file. Preview UTF-8 maksimal 5 MiB; file rusak menampilkan pesan error. Viewer hanya baca, tidak menyediakan editing.

### Pencarian, filter, dan drop upload di Files

Cari nama tanpa membedakan huruf besar/kecil hingga seluruh subfolder dari folder yang dibuka. Filter Video, Audio, Subtitle, Gambar, Folder, atau Lainnya tersedia di list/grid/tree; folder tetap ditampilkan agar bisa dinavigasi. Saat mencari, hasil tree ditampilkan sebagai daftar datar dengan path. Pencarian dibatasi 5 detik, 100.000 entri, dan 1.000 hasil; jika terlampaui, persempit pencarian. Folder tersembunyi dan symlink dilewati. Mengubah pencarian/filter mengosongkan seleksi agar aksi tidak menyentuh item tersembunyi.

Drop satu atau beberapa file dari komputer ke area Files untuk upload ke folder yang sedang dibuka, dengan progres dan cancel seperti tombol Upload. Drop folder belum didukung; upload bersamaan ditolak selama upload sebelumnya berjalan. File dengan nama bentrok tetap ditolak tanpa menimpa file lama.

### Browser remote

Halaman Browser menampilkan Chromium dari service `browser` melalui iframe dan reverse proxy `/api/browser/` (HTTP + WebSocket). Semua akses memerlukan login Patool; port 5800/5900 tidak dipublikasikan dan CDP dinonaktifkan. Cookie/header Authorization Patool tidak diteruskan ke browser service. Reverse proxy menolak Origin asing dan tidak meneruskan cookie upstream.

Image `jlesage/chromium` dipin digest; profil/login situs disimpan dalam volume `browser-config`. Satu sesi browser bersama untuk penggunaan personal. Menutup panel tidak menghentikan browser. Profil tetap ada setelah restart. Default download Chromium adalah `/output`, yang terhubung ke `DOWNLOADS_DIR` pada host. Lokasi tetap bisa diubah dari pengaturan browser. Gunakan extension Chromium untuk unduh, lalu buka hasilnya di Files.

Seccomp berasal dari https://github.com/moby/profiles/blob/main/seccomp/default.json dengan tambahan `unshare`, `clone`, `setns`, `mount`, `umount2`, `pivot_root` untuk namespace sandbox Chromium dan bubblewrap loader GTK. `deploy/browser/params.sh` mengganti pemeriksaan PID-only image yang keliru membutuhkan SYS_ADMIN meskipun user namespaces tersedia. Chromium berjalan dengan sandbox, tanpa privileged/SYS_ADMIN, tanpa GPU. Deployment membutuhkan kernel yang mengizinkan unprivileged user namespaces. Web terminal/file manager dimatikan.  WebSocket yang sudah terhubung bertahan sampai koneksi ditutup; logout menutup iframe melalui AuthGate.

Jika `.env` memilih `BROWSER_APPARMOR_PROFILE=patool-browser` seperti pada template, pasang profil Browser di host sebelum menjalankan `make up`. Profil ini diperlukan pada host Ubuntu 24.04 yang membatasi unprivileged user namespaces lewat AppArmor.

```sh
sudo install -m 0644 deploy/browser/apparmor.profile /etc/apparmor.d/patool-browser
sudo apparmor_parser -r /etc/apparmor.d/patool-browser
```

Jalankan `make up SERVICE=browser` untuk browser saja. Reverse proxy frontend mengikuti alamat LAN/Tailscale dashboard. Rujukan image: https://github.com/jlesage/docker-chromium.

Chromium memakai Secure DNS (DNS-over-HTTPS) Cloudflare lewat policy terkelola. Resolver sistem container tetap memakai DNS `1.1.1.1` dan `1.0.0.1` melalui resolver internal Docker `127.0.0.11`. Bridge noVNC menerima paste teks native Ctrl+V/Cmd+V tanpa navigator.clipboard, sehingga dapat bekerja di HTTP; input/textarea kontrol noVNC tetap memakai paste bawaannya. Sinkronisasi clipboard otomatis dua arah masih membutuhkan dukungan browser/secure context; untuk copy dari remote gunakan panel Clipboard bawaan. Image browser custom menambahkan `bridge.js` ke noVNC versi yang dipin.

Footer menampilkan throughput jaringan server (↓ terima/download, ↑ kirim/upload) dalam B/KiB/MiB per detik. Counter berasal dari host `/proc/1/net/dev`, dengan interface default IPv4 ber-metric terendah dari `/proc/1/net/route`; kedua file dipasang read-only. Interface Docker/veth tidak dijumlahkan, sehingga trafik tidak dihitung ganda. Counter mencakup trafik LAN/internet pada interface utama, bukan hanya downloader. Sampling memakai selisih counter/waktu setiap refresh metrics (~5 detik). Sampel pertama, interface berubah, counter reset, atau data tidak tersedia menampilkan —; jaringan idle menampilkan 0 B/s. Interface bisa dilihat lewat tooltip footer. Server IPv6-only tanpa default IPv4 belum didukung.


Chromium memasang folder Downloads host di **dua path**: `/output` dan `/config/Downloads`. Extension yang menyimpan ke path lama `/config/Downloads` kini menulis ke folder host yang sama. File lama pada volume profil tetap tersimpan sebagai backup (tertutup bind mount); recovery membaca volume `browser-config` secara langsung, tanpa menimpa file yang sudah ada.

Fix dialog Save GTK: Glycin memuat ikon SVG melalui bubblewrap; Docker AppArmor default memblokir mount pada namespace loader dan menyebabkan GTK assertion/SIGABRT. Service Browser memakai profil `BROWSER_APPARMOR_PROFILE` (default `unconfined`), dengan seccomp dan sandbox Chromium tetap aktif. Tambahan syscall mount/umount2/pivot_root diperlukan bubblewrap di user namespace; UID aplikasi mengikuti `PATOOL_UID`. Uji regresi: native Save dialog, konfirmasi melalui remote desktop, file sintetis benar-benar muncul pada Downloads host, dan ID proses browser tidak berubah.

## Restore wajah (opsional)

Aktifkan dengan `make up SERVICE=restore-worker`. Worker ini memakai image sendiri, endpoint `/api/restore`, serta direktori `RESTORE_DATA_DIR` dan `RESTORE_WEIGHTS_DIR` sendiri. Panel Restorasi wajah tetap dapat membuka hasil dan log lama saat worker offline. Riwayat KEEP lama tersedia sebagai arsip. File sumber tetap di Downloads.

- **Foto · CodeFormer** menerima JPG, PNG, dan WebP serta menghasilkan PNG pada resolusi asli. Panel menyediakan pembanding foto dan pengaturan Fidelity. Bobot diunduh saat dibutuhkan dan disimpan di `RESTORE_WEIGHTS_DIR/codeformer`. [Lisensi upstream CodeFormer](https://github.com/sczhou/CodeFormer/blob/b33cc7d639d6545bfcccc7e0bc6ae51f24e79c2b/LICENSE) membatasi penggunaan untuk tujuan nonkomersial.

- **Matikan atau restart Restore** dengan `docker compose --env-file .env -f deploy/compose.yaml --profile restore stop restore-worker` atau `make restart SERVICE=restore-worker`. Tunggu job di worker yang dituju selesai sebelum stop, recreate, atau restart.
- **Giliran GPU** dipakai bersama Kiyo dan Restore, termasuk service CLI `kiyo`. Setiap worker memproses antreannya sesuai urutan submit dan otomatis memulai satu job saat slot GPU kosong. Job yang masih menunggu tetap tercatat saat workernya direstart.

## Mengganti layanan lain

- **Whisper** memakai image berpaku digest secara default, bisa dioverride lewat `WHISPER_IMAGE`. Ganti model lewat `ASR_MODEL`, lalu `make up SERVICE=whisper`. Cache model ada di `WHISPER_CACHE_DIR`.
- **Translate** memakai satu GGUF dari `TRANSLATE_MODELS_DIR` dan `TRANSLATE_MODEL_FILE`. Letakkan model pilihan di direktori tersebut, ubah nama file di `.env`, lalu `make up SERVICE=translate`. Bridge Subtitle memakai alias yang sama untuk setiap model. Jalur JP → ID memakai Translate, sedangkan bahasa asli dan English langsung memakai Whisper.
- **FFmate** dan **Browser** bisa di-stop atau di-start per service. Pertahankan volume `ffmate-db` atau `browser-config` agar riwayat FFmate dan profil Chromium ikut tersimpan.
