package main

import "testing"

func TestNormalizeValidation(t *testing.T) {
	// Veriphone response shape
	vp := map[string]interface{}{
		"status":               "success",
		"phone":                "6281234567890",
		"phone_valid":          true,
		"phone_type":           "mobile",
		"carrier":              "Telkomsel",
		"country":              "Indonesia",
		"country_code":         "ID",
		"e164":                 "+6281234567890",
		"international_number": "+62 812-3456-7890",
		"local_number":         "0812-3456-7890",
		"is_prepaid":           "true",
	}
	got := normalizeValidation("veriphone.io", vp)
	if got == nil {
		t.Fatal("veriphone summary nil")
	}
	if got["valid"] != true || got["carrier"] != "Telkomsel" || got["region"] != "ID" {
		t.Errorf("veriphone summary salah: %#v", got)
	}

	// Numverify response shape
	nv := map[string]interface{}{
		"valid":                true,
		"number":               "6281234567890",
		"line_type":            "mobile",
		"carrier":              "Telkomsel",
		"country_name":         "Indonesia",
		"country_code":         "ID",
		"international_format": "+6281234567890",
		"location":             "Indonesia",
	}
	got2 := normalizeValidation("numverify.com", nv)
	if got2 == nil || got2["valid"] != true || got2["line_type"] != "mobile" {
		t.Errorf("numverify summary salah: %#v", got2)
	}

	// Dead endpoint must NOT produce a summary
	dead := map[string]interface{}{"message": "API doesn't exists"}
	if normalizeValidation("veriphone.io", dead) != nil {
		t.Error("dead endpoint tidak boleh menghasilkan summary")
	}
}

func TestDeadEndpointMessage(t *testing.T) {
	cases := map[string]bool{
		"API doesn't exists":      true,
		"This API does not exist": true,
		"Endpoint deprecated":     true,
		"Too many requests":       false,
		"Phone number not found":  false,
		"success":                 false,
	}
	for msg, want := range cases {
		got := deadEndpointMessage(map[string]interface{}{"message": msg})
		if got != want {
			t.Errorf("deadEndpointMessage(%q) = %v, want %v", msg, got, want)
		}
	}
}
