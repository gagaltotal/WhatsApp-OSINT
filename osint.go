package main

import (
	"strings"
)

/*
============================================================
	OSINT ORCHESTRATOR
	Menjalankan seluruh provider secara defensif: provider yang
	mati / rate-limited TIDAK menghentikan proses dan selalu
	menghasilkan status yang jelas pada laporan.
============================================================
*/

// queryProviders mencoba seluruh provider berurutan sampai ada yang berhasil.
// Provider yang mati / rate-limited TIDAK menghentikan proses.
func queryProviders(client *Client, providers []Provider, phone, e164, skipReason string) map[string]interface{} {
	result := map[string]interface{}{}
	attempts := []interface{}{}

	if len(providers) == 0 {
		result["status"] = "SKIPPED"
		result["reason"] = skipReason
		return result
	}

	for _, p := range providers {
		res := client.fetch(p, phone, e164)
		attempt := map[string]interface{}{
			"provider": p.Name,
			"status":   res.StatusCode,
		}
		if res.Err != nil {
			attempt["ok"] = false
			attempt["error"] = res.Err.Error()
			if res.RateLimit {
				attempt["rate_limited"] = true
			}
			attempts = append(attempts, attempt)
			continue
		}
		attempt["ok"] = true
		attempts = append(attempts, attempt)

		result["status"] = "OK"
		result["provider"] = p.Name
		result["data"] = res.JSON
		if summary := normalizeValidation(p.Name, res.JSON); summary != nil {
			result["summary"] = summary
		}
		result["attempts"] = attempts
		return result
	}

	// Semua provider gagal -> tetap status jelas, bukan crash.
	result["status"] = "UNAVAILABLE"
	result["reason"] = "Semua provider gagal / tidak aktif / rate-limited"
	result["attempts"] = attempts
	return result
}

// normalizeValidation menyederhanakan respons provider validasi menjadi
// ringkasan seragam (valid, tipe jalur, carrier, negara, format).
func normalizeValidation(provider string, data map[string]interface{}) map[string]interface{} {
	if data == nil || deadEndpointMessage(data) {
		return nil
	}
	name := strings.ToLower(provider)
	switch {
	case strings.Contains(name, "veriphone"):
		return map[string]interface{}{
			"valid":         boolKey(data, "phone_valid"),
			"line_type":     firstValue(data, "phone_type", "line_type"),
			"carrier":       data["carrier"],
			"country":       data["country"],
			"region":        data["country_code"],
			"e164":          data["e164"],
			"international": data["international_number"],
			"local":         data["local_number"],
			"prepaid":       data["is_prepaid"],
		}
	case strings.Contains(name, "numverify"):
		return map[string]interface{}{
			"valid":     data["valid"],
			"line_type": data["line_type"],
			"carrier":   data["carrier"],
			"country":   data["country_name"],
			"region":    data["country_code"],
			"e164":      data["international_format"],
			"location":  data["location"],
		}
	}
	return nil
}

// boolKey mengembalikan nilai bool bila ada (atau nil).
func boolKey(m map[string]interface{}, key string) interface{} {
	if v, isBool := m[key].(bool); isBool {
		return v
	}
	return nil
}

// firstValue mengembalikan nilai non-kosong pertama dari daftar kunci.
func firstValue(m map[string]interface{}, keys ...string) interface{} {
	for _, k := range keys {
		if v, isOK := m[k]; isOK && v != nil && v != "" {
			return v
		}
	}
	return nil
}

// queryBreach mencoba seluruh provider kebocoran data dan menggabungkan hasil.
// Setiap provider dievaluasi independen.
func queryBreach(client *Client, cfg *Config, phone, e164 string) map[string]interface{} {
	result := map[string]interface{}{}
	attempts := []interface{}{}
	providersReport := map[string]interface{}{}

	if len(cfg.BreachProviders) == 0 {
		result["status"] = "SKIPPED"
		result["reason"] = "Tidak ada provider breach dikonfigurasi (set LEAKCHECK_API_KEY)"
		return result
	}

	anyOK := false
	for _, p := range cfg.BreachProviders {
		res := client.fetch(p, phone, e164)
		entry := map[string]interface{}{
			"provider": p.Name,
			"http":     res.StatusCode,
		}

		if res.Err != nil {
			entry["ok"] = false
			entry["error"] = res.Err.Error()
			if res.RateLimit {
				entry["rate_limited"] = true
			}
			attempts = append(attempts, entry)
			providersReport[p.Name] = entry
			continue
		}

		normalized := normalizeBreach(p.Name, res.JSON, res.StatusCode)
		entry["ok"] = true
		entry["found"] = normalized["found"]
		attempts = append(attempts, entry)
		providersReport[p.Name] = entry
		anyOK = true

		// Simpan hasil mentah ternormalisasi per provider.
		merged := map[string]interface{}{
			"leaked":      normalized["found"],
			"count":       normalized["count"],
			"breaches":    normalized["breaches"],
			"source":      p.Name,
			"description": normalized["description"],
		}
		result[p.Name] = merged
	}

	if !anyOK {
		result["status"] = "UNAVAILABLE"
		result["reason"] = "Semua provider breach gagal / tidak aktif / rate-limited"
	}
	result["attempts"] = attempts
	_ = providersReport
	return result
}

// normalizeBreach menyatukan format hasil dari berbagai provider.
func normalizeBreach(provider string, data map[string]interface{}, status int) map[string]interface{} {
	out := map[string]interface{}{
		"found":       false,
		"count":       0,
		"breaches":    []interface{}{},
		"description": "",
	}
	if data == nil {
		return out
	}

	// Endpoint mati/dideprecate -> JANGAN labeli "AMAN" (false negative).
	if deadEndpointMessage(data) {
		out["description"] = "Provider tidak aktif: " + messageOf(data)
		return out
	}

	// Pesan error/limit dari provider -> jangan dianggap found.
	msg := lowerStr(data["message"])
	errMsg := lowerStr(data["error"])
	if strings.Contains(msg, "too many") || strings.Contains(errMsg, "too many") {
		out["description"] = "Rate limited oleh provider"
		return out
	}

	// LeakCheck.io: { "success": true, "found": N, "sources": [...] }
	if v, ok := data["found"]; ok {
		switch n := v.(type) {
		case float64:
			if n > 0 {
				out["found"] = true
				out["count"] = int(n)
			}
		case bool:
			out["found"] = n
		}
	}
	if srcs, ok := data["sources"].([]interface{}); ok && len(srcs) > 0 {
		out["found"] = true
		out["breaches"] = srcs
		if c, ok := out["count"].(int); !ok || c == 0 {
			out["count"] = len(srcs)
		}
	}

	// Provider generik bergaya { success:bool, status:404, error:... }.
	if success, ok := data["success"].(bool); ok {
		if !success {
			out["found"] = false
			out["description"] = "Tidak ditemukan pada database kebocoran (AMAN)"
		} else {
			out["found"] = true
			if out["count"] == 0 {
				out["count"] = 1
			}
		}
	}
	if status == 404 && !out["found"].(bool) {
		out["description"] = "Tidak ditemukan pada database kebocoran (AMAN)"
	}

	// Beberapa provider mengembalikan array hasil langsung.
	if arr, ok := data["data"].([]interface{}); ok {
		out["breaches"] = arr
		if len(arr) > 0 {
			out["found"] = true
			out["count"] = len(arr)
		}
	}

	return out
}

func lowerStr(v interface{}) string {
	if s, ok := v.(string); ok {
		return strings.ToLower(s)
	}
	return ""
}
