package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

/*
============================================================
	HTTP CLIENT (retry, timeout, backoff, klasifikasi error)
============================================================
*/

// HTTPResult adalah hasil pemanggilan endpoint.
type HTTPResult struct {
	Provider   string
	StatusCode int
	Body       []byte
	JSON       map[string]interface{}
	Err        error
	RateLimit  bool
}

// Client membungkus http.Client dengan kebijakan retry.
type Client struct {
	http *http.Client
	cfg  *Config
}

func newClient(cfg *Config) *Client {
	return &Client{
		http: &http.Client{Timeout: cfg.Timeout},
		cfg:  cfg,
	}
}

// buildURL mengganti placeholder pada template URL:
//   - {phone}  : nomor input apa adanya (path-escaped)
//   - {e164}   : nomor E.164 (query-escaped, mis. %2B628...)
//   - {digits} : hanya digit tanpa '+' (format Meta/WhatsApp, mis. 628123...)
func buildURL(tmpl, phone, e164 string) string {
	digits := digitsOnly(e164)
	if digits == "" {
		digits = digitsOnly(phone)
	}
	out := strings.ReplaceAll(tmpl, "{phone}", url.PathEscape(phone))
	out = strings.ReplaceAll(out, "{e164}", url.QueryEscape(e164))
	out = strings.ReplaceAll(out, "{digits}", digits)
	return out
}

// fetch menjalankan request dengan retry + exponential backoff.
// Mengembalikan HTTPResult yang selalu aman dipakai (tidak panic).
func (c *Client) fetch(p Provider, phone, e164 string) HTTPResult {
	res := HTTPResult{Provider: p.Name}

	reqURL := buildURL(p.URL, phone, e164)

	var lastErr error
	for attempt := 0; attempt <= c.cfg.MaxRetries; attempt++ {
		// Reset state tiap percobaan agar tidak ada flag bocor antar retry.
		res.RateLimit = false
		res.Err = nil
		res.JSON = nil

		if attempt > 0 {
			// Exponential backoff: base * 2^(attempt-1), dibatasi.
			delay := time.Duration(float64(c.cfg.RetryBaseDelay) * math.Pow(2, float64(attempt-1)))
			time.Sleep(delay)
		}

		req, err := http.NewRequest(p.Method, reqURL, nil)
		if err != nil {
			res.Err = fmt.Errorf("membuat request gagal: %w", err)
			return res
		}
		for k, v := range p.Headers {
			req.Header.Set(k, v)
		}
		req.Header.Set("User-Agent", "WhatsApp-OSINT/2.1 (+golang)")

		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("koneksi gagal: %w", err)
			continue // network error -> retry
		}

		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("membaca body gagal: %w", readErr)
			continue
		}

		res.StatusCode = resp.StatusCode
		res.Body = body

		// 429 / 5xx -> retry-able
		if resp.StatusCode == http.StatusTooManyRequests {
			res.RateLimit = true
			lastErr = errors.New("rate limited (429 Too Many Requests)")
			continue
		}
		if resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("server error (%d)", resp.StatusCode)
			continue
		}

		// Parse JSON (best-effort; body non-JSON tidak dianggap fatal).
		var parsed map[string]interface{}
		jsonOK := false
		if err := json.Unmarshal(body, &parsed); err == nil {
			res.JSON = parsed
			jsonOK = true
		} else {
			res.JSON = map[string]interface{}{"raw": strings.TrimSpace(string(body))}
		}

		// Deteksi rate-limit yang dikirim di dalam body (mis. "Too many requests").
		if bodyIndicatesRateLimit(res.JSON) {
			res.RateLimit = true
			lastErr = errors.New("rate limited (pesan: Too many requests)")
			continue
		}

		// Endpoint mati / dideprecate, mis. {"message":"API doesn't exists"}.
		// Ini BUKAN "not found/AMAN" dan bukan sukses -> klasifikasikan sebagai gagal.
		if deadEndpointMessage(res.JSON) {
			res.Err = fmt.Errorf("endpoint tidak aktif: %s", messageOf(res.JSON))
			return res
		}

		// 404 + body JSON terstruktur (mis. leakcheck "not found") BUKAN error fatal:
		// diteruskan ke pemanggil untuk dinormalisasi sebagai "tidak ditemukan/AMAN".
		if resp.StatusCode == http.StatusNotFound {
			if jsonOK && looksLikeStructuredResponse(res.JSON) {
				return res
			}
			res.Err = fmt.Errorf("endpoint merespons HTTP 404")
			return res
		}

		// 4xx selain 429 -> jangan retry.
		if resp.StatusCode >= 400 {
			res.Err = fmt.Errorf("endpoint merespons HTTP %d: %s", resp.StatusCode, messageOf(res.JSON))
		}
		return res
	}

	res.Err = lastErr
	if res.Err == nil {
		res.Err = errors.New("permintaan gagal tanpa detail")
	}
	return res
}

// bodyIndicatesRateLimit mengembalikan true bila body JSON memuat pesan
// pembatasan laju (rate limit) yang dikirim dengan HTTP 200.
func bodyIndicatesRateLimit(m map[string]interface{}) bool {
	if m == nil {
		return false
	}
	for _, key := range []string{"message", "error", "detail", "msg"} {
		if s, ok := m[key].(string); ok {
			ls := strings.ToLower(s)
			if strings.Contains(ls, "too many") || strings.Contains(ls, "rate limit") ||
				strings.Contains(ls, "quota") || strings.Contains(ls, "throttl") {
				return true
			}
		}
	}
	return false
}

// looksLikeStructuredResponse memeriksa apakah objek JSON memiliki kunci-kunci
// yang lazim pada respons API valid (bukan halaman HTML 404 biasa).
func looksLikeStructuredResponse(m map[string]interface{}) bool {
	if m == nil {
		return false
	}
	known := []string{"success", "error", "message", "found", "sources", "data", "status", "result"}
	for _, k := range known {
		if _, ok := m[k]; ok {
			return true
		}
	}
	return false
}

// deadEndpointMessage mendeteksi respons yang menandakan endpoint/API tidak ada
// (mis. {"message":"API doesn't exists"}) sehingga tidak salah dianggap sukses
// maupun "aman". Mengembalikan true hanya untuk pesan yang eksplisit soal itu.
func deadEndpointMessage(m map[string]interface{}) bool {
	if m == nil {
		return false
	}
	fragments := []string{
		"doesn't exist", "does not exist", "don't exist", "doesnt exist",
		"not exist", "api doesn't", "api does not", "no longer", "deprecated",
		"not subscribed", "not authorized", "invalid api", "endpoint not found",
	}
	for _, key := range []string{"message", "error", "detail", "msg"} {
		s, ok := m[key].(string)
		if !ok {
			continue
		}
		ls := strings.ToLower(s)
		for _, frag := range fragments {
			if strings.Contains(ls, frag) {
				return true
			}
		}
	}
	return false
}

// messageOf mengambil pesan singkat dari body JSON untuk konteks pesan error.
func messageOf(m map[string]interface{}) string {
	if m == nil {
		return "respons tidak valid"
	}
	for _, key := range []string{"message", "error", "detail", "msg"} {
		if s, ok := m[key].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return "respons tidak valid"
}
