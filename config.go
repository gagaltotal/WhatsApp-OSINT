package main

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

/*
============================================================
	CONFIGURATION
	Semua konfigurasi dibaca dari .env (opsional).
	Tool tetap berjalan (mode offline) walau tidak ada API key.
============================================================
*/

// Mode menentukan provider mana yang dipakai saat runtime.
type Mode string

const (
	// ModeRapid memakai provider RapidAPI whatsapp-osint (inutil-default).
	ModeRapid Mode = "rapid"
	// ModeFree memakai kumpulan free tier (Veriphone, Numverify, LeakCheck.io).
	ModeFree Mode = "free"
	// ModeAuto (default) memakai provider yang API key-nya tersedia.
	ModeAuto Mode = "auto"
)

// Config menampung seluruh pengaturan runtime.
type Config struct {
	Mode                Mode
	DefaultRegion       string
	Timeout             time.Duration
	MaxRetries          int
	RetryBaseDelay      time.Duration
	OutputFile          string
	WhatsAppProviders   []Provider
	ValidationProviders []Provider
	BreachProviders     []Provider
	Notes               []string
}

// Provider adalah definisi generik sebuah endpoint HTTP.
type Provider struct {
	Kind    string // "whatsapp" | "breach"
	Name    string
	Method  string
	URL     string            // URL template; boleh memakai {phone} / {e164}
	Headers map[string]string // header statis (mis. API key)
	Params  map[string]string // query params tambahan (opsional)
	NoAuth  bool              // provider publik tanpa key
}

// loadConfig memuat konfigurasi. Bila .env tidak ada, tidak fatal:
// env dari shell tetap dipakai dan tool berjalan dalam mode offline.
func loadConfig(modeOverride string) *Config {
	// Tidak fatal bila .env tidak ditemukan.
	_ = godotenv.Load(".env")

	cfg := &Config{
		DefaultRegion:  getenvDefault("DEFAULT_REGION", "ID"),
		Timeout:        time.Duration(getenvInt("HTTP_TIMEOUT_SECONDS", 25)) * time.Second,
		MaxRetries:     getenvInt("MAX_RETRIES", 3),
		RetryBaseDelay: time.Duration(getenvInt("RETRY_BASE_DELAY_MS", 1200)) * time.Millisecond,
		OutputFile:     getenvDefault("OUTPUT_FILE", "report.json"),
	}

	// Tentukan mode: flag CLI > env > default (auto).
	rm := firstNonEmpty(modeOverride, getenv("MODE"))
	valid := func(m string) bool {
		return m == "auto" || m == "free" || m == "rapid"
	}
	if !valid(rm) {
		if rm != "" {
			cfg.Notes = append(cfg.Notes, "Mode \""+rm+"\" tidak dikenal, memakai AUTO")
		}
		rm = "auto"
	}
	cfg.Mode = Mode(rm)

	// Susun kandidat provider lalu saring sesuai mode.
	rapidWA, rapidBreach := buildRapidProviders()
	freeWA, freeValid, freeBreach := buildFreeProviders()

	useRapid := false
	if cfg.Mode == ModeRapid {
		useRapid = true
	} else if cfg.Mode == ModeFree {
		useRapid = false
	} else { // auto
		useRapid = len(rapidWA) > 0 || len(rapidBreach) > 0
	}

	if useRapid {
		if len(rapidWA) == 0 && len(rapidBreach) == 0 {
			cfg.Notes = append(cfg.Notes,
				"Mode RAPID dipilih tetapi RAPIDAPI_KEY kosong, memakai mode FREE")
			cfg.Mode = ModeFree
			cfg.WhatsAppProviders = freeWA
			cfg.ValidationProviders = freeValid
			cfg.BreachProviders = freeBreach
		} else {
			cfg.Mode = ModeRapid
			cfg.WhatsAppProviders = rapidWA
			// Bila path breach RapidAPI tidak didefinisikan, pakai provider breach gratis.
			if len(rapidBreach) > 0 {
				cfg.BreachProviders = rapidBreach
			} else {
				cfg.BreachProviders = freeBreach
			}
		}
	} else {
		cfg.Mode = ModeFree
		cfg.WhatsAppProviders = freeWA
		cfg.ValidationProviders = freeValid
		cfg.BreachProviders = freeBreach
	}

	return cfg
}

// buildRapidProviders menyusun provider RapidAPI whatsapp-osint (inutil-default).
// Host: whatsapp-osint.p.rapidapi.com — endpoint /wspic/dck (OSINT lengkap:
// profil, last seen, status, privasi, device, business).
// Param `phone` memakai digit saja (tanpa '+' / spasi) -> placeholder {digits}.
func buildRapidProviders() (wa, breach []Provider) {
	key := getenv("RAPIDAPI_KEY")
	host := getenvDefault("RAPIDAPI_WHATSAPP_HOST", "whatsapp-osint.p.rapidapi.com")
	path := getenvDefault("RAPIDAPI_WHATSAPP_PATH", "/wspic/dck")
	if key == "" {
		return nil, nil
	}

	base := "https://" + host
	wa = append(wa, Provider{
		Kind:   "whatsapp",
		Name:   "rapidapi:" + host + path,
		Method: "GET",
		URL:    base + path + "?phone={digits}",
		Headers: map[string]string{
			"x-rapidapi-key":  key,
			"x-rapidapi-host": host,
			"Accept":          "application/json",
		},
	})

	// Provider breach kustom opsional pada host RapidAPI yang sama,
	// HANYA bila pengguna mendefinisikan path-nya sendiri.
	if bpath := getenv("RAPIDAPI_BREACH_PATH"); bpath != "" {
		breach = append(breach, Provider{
			Kind:   "breach",
			Name:   "rapidapi:" + host + bpath,
			Method: "GET",
			URL:    base + bpath + "?phone={digits}",
			Headers: map[string]string{
				"x-rapidapi-key":  key,
				"x-rapidapi-host": host,
				"Accept":          "application/json",
			},
		})
	}
	return wa, breach
}

// buildFreeProviders menyusun provider free tier (Veriphone, Numverify, LeakCheck.io).
func buildFreeProviders() (wa, validation, breach []Provider) {
	// 1) Info WhatsApp / nomor via endpoint kustom gratis (opsional).
	if custom := getenv("WHATSAPP_API_URL"); custom != "" {
		headers := map[string]string{}
		if bearer := getenv("WHATSAPP_API_BEARER"); bearer != "" {
			headers["Authorization"] = "Bearer " + bearer
		}
		wa = append(wa, Provider{
			Kind:    "whatsapp",
			Name:    "custom-whatsapp",
			Method:  "GET",
			URL:     custom,
			Headers: headers,
		})
	}

	// 2) Veriphone — validitas, tipe jalur, carrier, negara.
	// Free tier 1.000 validasi/bulan, tanpa kartu kredit. https://veriphone.io/
	if key := getenv("VERIPHONE_API_KEY"); key != "" {
		validation = append(validation, Provider{
			Kind:   "validation",
			Name:   "veriphone.io",
			Method: "GET",
			URL:    "https://api.veriphone.io/v2/verify?phone={e164}&key=" + key,
			Headers: map[string]string{
				"Accept": "application/json",
			},
		})
	}

	// 3) Numverify (apilayer) — validitas + carrier. Free tier 100/bulan.
	if key := getenv("NUMVERIFY_API_KEY"); key != "" {
		validation = append(validation, Provider{
			Kind:   "validation",
			Name:   "numverify.com",
			Method: "GET",
			URL:    "https://apilayer.net/api/validate?access_key=" + key + "&number={phone}&format=1",
			Headers: map[string]string{
				"Accept": "application/json",
			},
		})
	}

	// 4) Endpoint validasi kustom generik (opsional).
	if custom := getenv("PHONE_API_URL"); custom != "" {
		headers := map[string]string{}
		if bearer := getenv("PHONE_API_BEARER"); bearer != "" {
			headers["Authorization"] = "Bearer " + bearer
		}
		validation = append(validation, Provider{
			Kind:    "validation",
			Name:    "custom",
			Method:  "GET",
			URL:     custom,
			Headers: headers,
		})
	}

	// 5) LeakCheck.io public API (free tier, cakupan global).
	if key := getenv("LEAKCHECK_API_KEY"); key != "" {
		breach = append(breach, Provider{
			Kind:   "breach",
			Name:   "leakcheck.io",
			Method: "GET",
			URL:    "https://leakcheck.io/api/public?key=" + key + "&check={e164}&type=phone",
			Headers: map[string]string{
				"Accept": "application/json",
			},
		})
	}

	// 6) Endpoint breach kustom generik (opsional).
	if custom := getenv("BREACH_API_URL"); custom != "" {
		headers := map[string]string{}
		if bearer := getenv("BREACH_API_BEARER"); bearer != "" {
			headers["Authorization"] = "Bearer " + bearer
		}
		breach = append(breach, Provider{
			Kind:    "breach",
			Name:    "custom-breach",
			Method:  "GET",
			URL:     custom,
			Headers: headers,
		})
	}

	return wa, validation, breach
}

// digitsOnly membuang semua karakter non-digit (format yang diminta Meta/WhatsApp).
func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

/* ----------------------------- helpers ----------------------------- */

func getenv(key string) string {
	return strings.TrimSpace(os.Getenv(key))
}

func getenvDefault(key, def string) string {
	if v := getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	if v := getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getenvBool(key string, def bool) bool {
	if v := getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
