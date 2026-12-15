package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

/*
============================================================
	MAIN ENTRYPOINT
============================================================
	Alur:
	  1. Muat konfigurasi (aman walau .env/API tidak ada).
	  2. Validasi & parsing nomor (offline, global, semua negara).
	  3. Enrichment metadata global (offline — selalu tersedia).
	  4. Query provider WhatsApp (HTTP, opsional, graceful).
	  5. Query provider breach (HTTP, opsional, graceful).
	  6. Tampilkan ringkasan berwarna + simpan report.json.
============================================================
*/

func main() {
	// Flag CLI: -n "+628xxx", -region ID, -mode auto|free|rapid.
	// Flag di-deklarasikan sebelum loadConfig agar mode bisa di-override.
	numberFlag := flag.String("n", "", "phone number (with country code)")
	regionFlag := flag.String("region", "", "default region code (ISO-3166 alpha-2)")
	modeFlag := flag.String("mode", "", "provider mode: auto | free | rapid")
	flag.Parse()

	cfg := loadConfig(*modeFlag)
	if *regionFlag == "" {
		*regionFlag = cfg.DefaultRegion
	}
	printBanner()
	printMode(cfg)

	number := strings.TrimSpace(*numberFlag)
	if number == "" {
		number = promptNumber()
	}
	if number == "" {
		errf("Nomor tidak valid / You must enter a valid phone number.")
		os.Exit(1)
	}

	report := map[string]interface{}{
		"meta": map[string]interface{}{
			"tool":           "WhatsApp-OSINT",
			"version":        "2.1",
			"mode":           string(cfg.Mode),
			"generated_at":   time.Now().Format(time.RFC3339),
			"input":          number,
			"default_region": *regionFlag,
		},
	}

	// --- 1) Offline global enrichment (selalu berhasil) ---
	section("Phone Intelligence (Offline Global Metadata)")
	enriched := enrichNumber(number, *regionFlag)
	report["intelligence"] = enriched
	printEnrichment(enriched)

	e164 := number
	if v, ok := enriched["e164"].(string); ok && v != "" {
		e164 = v
	}

	client := newClient(cfg)

	// --- 2) WhatsINFO via RapidAPI (mode RAPID) ---
	if len(cfg.WhatsAppProviders) > 0 {
		section("WhatsApp OSINT (RapidAPI)")
		wa := queryProviders(client, cfg.WhatsAppProviders, number, e164,
			"Tidak ada provider WhatsApp dikonfigurasi (set RAPIDAPI_KEY)")
		report["whatsapp"] = wa
		renderProviderResult(wa)
	}

	// --- 3) Validasi nomor & carrier (mode FREE) ---
	section("Phone Validation & Carrier (Online)")
	validSkip := "Tidak ada provider validasi dikonfigurasi (set VERIPHONE_API_KEY atau NUMVERIFY_API_KEY)"
	if cfg.Mode == ModeRapid {
		validSkip = "Mode RAPID aktif: validasi/carrier tidak disertakan (mode ini fokus WhatsApp OSINT)"
	}
	validation := queryProviders(client, cfg.ValidationProviders, number, e164, validSkip)
	report["validation"] = validation
	renderProviderResult(validation)

	// --- 4) Breach / leak check (opsional / graceful) ---
	section("Phone Breach / Leak Check")
	breach := queryBreach(client, cfg, number, e164)
	report["breach"] = breach
	renderBreachResult(breach)

	// --- 5) Simpan laporan ---
	if err := saveJSONReport(cfg.OutputFile, report); err != nil {
		errf("Gagal menulis " + cfg.OutputFile + ": " + err.Error())
		os.Exit(1)
	}
	fmt.Println()
	ok(fmt.Sprintf("Final report berhasil dibuat → %s", cfg.OutputFile))
}

/* ------------------------- helpers ------------------------- */

// printMode menampilkan mode aktif dan catatan (bila ada).
func printMode(cfg *Config) {
	label := map[Mode]string{
		ModeRapid: "RAPID API (whatsapp-osint.rapidapi.com)",
		ModeFree:  "FREE TIER (Veriphone / Numverify / LeakCheck.io)",
		ModeAuto:  "AUTO",
	}
	info(fmt.Sprintf("Mode: %s", label[cfg.Mode]))
	for _, n := range cfg.Notes {
		warn(n)
	}
}

func promptNumber() string {
	reader := bufio.NewReader(os.Stdin)
	fmt.Print(Cyan + "Enter phone number (with country code): " + Reset)
	line, _ := reader.ReadString('\n')
	return strings.TrimSpace(line)
}

func printEnrichment(e map[string]interface{}) {
	if v, ok := e["parse_error"]; ok {
		errf("Nomor tidak bisa diparse: " + fmt.Sprintf("%v", v))
		return
	}
	order := []string{
		"country_flag", "country_name", "region_code", "country_code",
		"number_type", "carrier", "location", "e164", "international",
		"national", "rfc3966", "whatsapp_link",
	}
	for _, k := range order {
		if v, ok := e[k]; ok {
			fmt.Printf("%s    %-14s%s : %s%v%s\n", Cyan, k, Reset, Yellow, v, Reset)
		}
	}
	if tz, ok := e["timezones"].([]string); ok && len(tz) > 0 {
		fmt.Printf("%s    %-14s%s : %s%s%s\n", Cyan, "timezones", Reset, Yellow, strings.Join(tz, ", "), Reset)
	}
	if isValid, isBool := e["valid"].(bool); isBool {
		if isValid {
			ok("Nomor VALID menurut metadata global")
		} else {
			warn("Nomor TIDAK valid menurut metadata global (format/length)")
		}
	}
}

func renderProviderResult(res map[string]interface{}) {
	status, _ := res["status"].(string)
	switch status {
	case "OK":
		ok("Data diperoleh dari provider: " + fmt.Sprintf("%v", res["provider"]))
		if summary, ok := res["summary"].(map[string]interface{}); ok {
			printJSONColored(summary, 1)
		}
		if data, ok := res["data"].(map[string]interface{}); ok {
			printJSONColored(data, 1)
		}
	case "SKIPPED":
		warn(fmt.Sprintf("%v", res["reason"]))
	case "UNAVAILABLE":
		warn(fmt.Sprintf("%v", res["reason"]))
		printAttempts(res["attempts"])
	default:
		info(prettyJSON(res))
	}
}

func renderBreachResult(res map[string]interface{}) {
	status, _ := res["status"].(string)
	if status == "SKIPPED" || status == "UNAVAILABLE" {
		warn(fmt.Sprintf("%v", res["reason"]))
		printAttempts(res["attempts"])
		return
	}
	// Tampilkan tiap provider yang berhasil.
	anyLeak := false
	for name, raw := range res {
		if name == "status" || name == "attempts" || name == "reason" {
			continue
		}
		entry, isMap := raw.(map[string]interface{})
		if !isMap {
			continue
		}
		if leaked, _ := entry["leaked"].(bool); leaked {
			anyLeak = true
			errf(fmt.Sprintf("BOCOR ditemukan via %s (%v entri)", name, entry["count"]))
			if b, ok := entry["breaches"].([]interface{}); ok && len(b) > 0 {
				printJSONColored(b, 1)
			}
		} else {
			ok(fmt.Sprintf("%s: tidak ditemukan pada kebocoran (relatif AMAN)", name))
		}
	}
	if !anyLeak {
		ok("Tidak ada indikasi kebocoran terdeteksi dari provider yang tersedia")
	}
}

func printAttempts(v interface{}) {
	attempts, ok := v.([]interface{})
	if !ok || len(attempts) == 0 {
		return
	}
	subSection("Detail percobaan provider:")
	printJSONColored(attempts, 1)
}

// saveJSONReport menulis laporan ke berkas secara aman (atomic-ish).
func saveJSONReport(filename string, report map[string]interface{}) error {
	file, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	tmp := filename + ".tmp"
	if err := os.WriteFile(tmp, file, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, filename)
}
