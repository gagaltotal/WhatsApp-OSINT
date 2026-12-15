# WhatsApp OSINT (Golang) v2.1

Tool Open Source Intelligence (OSINT) berbasis Golang untuk menganalisis nomor
telepon secara global: metadata negara, tipe nomor, carrier, timezone, deep-link
WhatsApp, info profil WhatsApp via RapidAPI, hingga pengecekan kebocoran data.

Catatan v2.1: tool punya dua mode provider yang bisa dipilih, yaitu mode RAPID
(RapidAPI whatsapp-osint) dan mode FREE (kumpulan API gratis). Metadata nomor
(negara, tipe, carrier, timezone) dihitung offline memakai libphonenumber,
sehingga tool selalu menghasilkan output berguna walau semua API mati atau
rate-limited.

---

## Tampilan

![WhatsApp OSINT - contoh tampilan terminal](whatsapp-osint-new-version.png)

Gambar: contoh keluaran WhatsApp-OSINT saat dijalankan di terminal.

---

## Fitur Utama

| Fitur | Keterangan | Butuh API? |
|---|---|---|
| Global Phone Intelligence | Negara, region, kode negara, tipe nomor, carrier, geolokasi, timezone, format E.164/Internasional/National/RFC3966 | Tidak (offline) |
| Flag dan nama negara | Emoji bendera + nama negara untuk 240+ wilayah | Tidak (offline) |
| WhatsApp Deep Link | https://wa.me/<number> siap klik | Tidak (offline) |
| WhatsApp OSINT (RapidAPI) | Info profil WhatsApp: ada/tidak, foto profil, status, privasi, device, business (mode RAPID) | Opsional |
| Phone Validation | Validitas, tipe jalur, carrier dari Veriphone / Numverify (gratis) | Opsional |
| Breach / Leak Check | Cek kebocoran via LeakCheck.io / endpoint kustom | Opsional |
| report.json | Laporan JSON lengkap dengan status tiap provider | Tidak |

---

## Pilihan Mode

Tool dapat dijalankan dengan salah satu dari dua mode provider:

| Mode | Provider yang dipakai | Cocok untuk |
|---|---|---|
| `rapid` | RapidAPI whatsapp-osint (inutil-default) | Ingin info profil/OSINT WhatsApp langsung |
| `free` | Veriphone, Numverify, LeakCheck.io | Tidak mau bayar / tanpa key RapidAPI |
| `auto` | Otomatis: pakai `rapid` bila RAPIDAPI_KEY tersedia, jika tidak `free` | Default, paling praktis |

Cara memilih mode:

- Lewat flag CLI: `go run . -n "+6281234567890" -mode rapid`
- Lewat .env: `MODE=free`

Prioritas: flag CLI > nilai `MODE` di .env > default `auto`. Bila `-mode rapid`
dipilih tetapi `RAPIDAPI_KEY` kosong, tool otomatis jatuh ke mode `free` dan
menampilkan peringatan (tidak berhenti).

---

## Provider API (Mode FREE, Gratis, Global)

Dipakai saat mode `free` / `auto` (fallback). Mobile, tanpa kartu kredit untuk
paket gratis:

| Provider | Fungsi | Free Tier | Daftar |
|---|---|---|---|
| Veriphone | Validitas, tipe jalur, carrier, negara | 1.000 validasi/bulan | https://veriphone.io/ |
| Numverify (apilayer) | Validitas, carrier, lokasi | 100 request/bulan | https://numverify.com/ |
| LeakCheck.io | Cek kebocoran data | Ada free tier | https://leakcheck.io/ |

Cakupan data global (240+ negara). Anda juga bisa memakai endpoint kustom sendiri
lewat PHONE_API_URL atau BREACH_API_URL.

---

## Provider API (Mode RAPID, RapidAPI)

Dipakai saat mode `rapid`. Host: `whatsapp-osint.p.rapidapi.com`
(publisher: inutil-default). API ini menyediakan endpoint OSINT WhatsApp yang
lengkap, dan punya paket gratis (BASIC).

| Endpoint | Fungsi |
|---|---|
| `GET /wspic/dck` | OSINT lengkap: keberadaan akun, foto profil, last seen, status, privasi, device, business |
| `GET /about` | Status/limit key |
| `GET /devices` | Pemetaan kode device |
| `GET /privacy` | Pemetaan kode privasi |
| `POST /bizos` | Verifikasi akun business (body JSON `{"phone":"..."}`) |
| `GET /wspic/b64` | Foto profil dalam base64 |

Cara mengaktifkan:

1. Daftar / login di https://rapidapi.com/inutil-inutil-default/api/whatsapp-osint
2. Pilih paket BASIC (gratis), lalu salin `X-RapidAPI-Key`.
3. Set `RAPIDAPI_KEY=<key>` di .env (atau ekspor sebagai env var).

Catatan: parameter `phone` dikirim sebagai digit saja (tanpa `+`, spasi, atau
simbol). Tool otomatis menormalkan E.164 menjadi angka saja.

---

## Arsitektur (Modular)

```
WhatsApp-OSINT/
├── main.go          Entrypoint dan orkestrasi alur
├── config.go        Load konfigurasi dan daftar provider
├── httpclient.go    HTTP client: retry, backoff, timeout, klasifikasi error
├── enrich.go        Enrichment offline (libphonenumber, global)
├── countries.go     Database nama negara (ISO-3166)
├── osint.go         Orkestrator provider dan normalisasi hasil
├── osint_test.go    Unit test normalisasi provider
├── ui.go            Tampilan terminal (warna, banner, pretty JSON)
├── go.mod / go.sum
├── .env-example
└── README.md
```

---

## Menjalankan

```bash
go mod tidy
go run .
```

Atau dengan nomor langsung dan region default:

```bash
# Mode default (auto)
go run . -n "+6281234567890"

# Paksa memakai RapidAPI whatsapp-osint
go run . -n "+6281234567890" -mode rapid

# Paksa memakai free tier
go run . -n "+6281234567890" -mode free

# Ganti region default
go run . -n "+14155552671" -region US
```

Contoh output (mode offline, tanpa API key):

```
[+] Mode: AUTO

[+] Phone Intelligence (Offline Global Metadata)
    country_flag   : (emoji bendera negara)
    country_name   : Indonesia
    region_code    : ID
    country_code   : +62
    number_type    : MOBILE
    carrier        : Telkomsel
    e164           : +6281234567890
    international  : +62 812-3456-7890
    whatsapp_link  : https://wa.me/6281234567890
    timezones      : Asia/Jakarta
[OK] Nomor VALID menurut metadata global

[+] Phone Validation & Carrier (Online)
[!] Tidak ada provider validasi dikonfigurasi (set VERIPHONE_API_KEY atau NUMVERIFY_API_KEY)

[+] Phone Breach / Leak Check
[!] Tidak ada provider breach dikonfigurasi (set LEAKCHECK_API_KEY)
```

Contoh output (mode RAPID, dengan RAPIDAPI_KEY):

```
[+] Mode: RAPID API (whatsapp-osint.rapidapi.com)

[+] WhatsApp OSINT (RapidAPI)
[OK] Data diperoleh dari provider: rapidapi:whatsapp-osint.p.rapidapi.com/wspic/dck
    {
      "exists": true,
      "profile_picture": "...",
      "about": "..."
    }
```

---

## Konfigurasi .env

Salin .env-example menjadi .env. Semua nilai opsional; bila kosong, tool
otomatis berjalan dalam mode offline.

```env
# Umum
DEFAULT_REGION=ID
HTTP_TIMEOUT_SECONDS=25
MAX_RETRIES=3
RETRY_BASE_DELAY_MS=1200
OUTPUT_FILE=report.json

# Pilihan mode: auto | free | rapid
MODE=auto

# RapidAPI whatsapp-osint (untuk mode rapid)
RAPIDAPI_KEY=

# Validasi nomor (gratis, global)
VERIPHONE_API_KEY=
NUMVERIFY_API_KEY=

# Breach / leak check
LEAKCHECK_API_KEY=
```

Endpoint kustom (opsional):

```env
PHONE_API_URL=https://contoh.example/v1/validate/{e164}
PHONE_API_BEARER=your-token
BREACH_API_URL=https://contoh.example/v1/breach/{e164}
BREACH_API_BEARER=your-token
WHATSAPP_API_URL=https://contoh.example/v1/whatsapp?phone={digits}
WHATSAPP_API_BEARER=your-token
```

Placeholder URL yang didukung: `{e164}` (format E.164, di-encode), `{phone}`
(nomor input apa adanya), dan `{digits}` (hanya angka, tanpa `+` — dipakai
endpoint WhatsApp).

---

## Desain Anti-Error

Masalah pada versi lama dan solusinya:

| Masalah lama | Solusi v2.1 |
|---|---|
| Error WhatsApp API: <nil> (err nil tapi status bukan 200) | Klasifikasi error eksplisit: HTTP, rate-limit, network, parse |
| Too many requests merusak laporan | Retry dengan exponential backoff + deteksi rate-limit dari body JSON, bukan hanya status 429 |
| Endpoint mati dilaporkan sukses atau "AMAN" | Deteksi pesan endpoint mati (doesn't exist, deprecated, not subscribed) menjadi status UNAVAILABLE, bukan false-negative |
| API mati membuat tool berhenti atau output kosong | Setiap provider gagal dicatat pada attempts, alur tetap lanjut |
| Mode rapid tanpa key membuat error | Fallback otomatis ke mode free + peringatan |
| report.json menulis null | Status jelas: OK / SKIPPED / UNAVAILABLE + reason |
| os.WriteFile bisa korup | Penulisan atomic (tulis .tmp lalu rename) |

Contoh report.json saat seluruh API mati:

```json
{
  "meta": { "tool": "WhatsApp-OSINT", "version": "2.1", "mode": "free", "input": "+62812..." },
  "intelligence": { "country_name": "Indonesia", "number_type": "MOBILE" },
  "validation": {
    "status": "UNAVAILABLE",
    "reason": "Semua provider gagal / tidak aktif / rate-limited",
    "attempts": [ { "provider": "veriphone.io", "status": 401, "ok": false } ]
  },
  "breach": {
    "status": "UNAVAILABLE",
    "reason": "Semua provider gagal / tidak aktif / rate-limited",
    "attempts": [ { "provider": "leakcheck.io", "status": 429, "ok": false, "rate_limited": true } ]
  }
}
```

---

## Struktur report.json

```json
{
  "meta":         { "tool", "version", "mode", "generated_at", "input", "default_region" },
  "intelligence": { "country_name", "number_type", "carrier", "timezones" },
  "whatsapp":     { "status", "provider", "summary", "data", "attempts" },
  "validation":   { "status", "provider", "summary", "data", "attempts" },
  "breach":       { "status", "<provider>": { "leaked", "count", "breaches" }, "attempts" }
}
```

---

## Build Binary

```bash
# Static Linux binary (tanpa dependency libc)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o whatsapp-osint

# Build lokal
go build -o whatsapp-osint
chmod +x whatsapp-osint
./whatsapp-osint
```

Jalankan test:

```bash
go test ./...
```

---

## Dependensi

- github.com/joho/godotenv: loader .env
- github.com/nyaruka/phonenumbers: port Go dari Google libphonenumber (metadata
  global, offline)

---

## Disclaimer

Tool ini dibuat hanya untuk edukasi dan OSINT legal. Developer tidak bertanggung
jawab atas penyalahgunaan atau penggunaan yang melanggar hukum. Gunakan dengan
etika dan sesuai peraturan yang berlaku.

---

## Credits

- Google libphonenumber / nyaruka/phonenumbers
- Veriphone, Numverify, LeakCheck.io
- Komunitas OSINT dan Golang
