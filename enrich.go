package main

import (
	"fmt"
	"strings"

	"github.com/nyaruka/phonenumbers"
)

/*
============================================================
	OFFLINE ENRICHMENT (Global Country Metadata)
	Memakai libphonenumber (offline) sehingga SELALU tersedia
	walau seluruh API pihak ketiga mati.
============================================================
*/

// enrichNumber menghasilkan metadata lengkap dari sebuah nomor:
// negara, region, tipe, carrier, timezone, format E.164, dll.
func enrichNumber(input string, defaultRegion string) map[string]interface{} {
	out := map[string]interface{}{
		"input": input,
	}

	num, err := phonenumbers.Parse(input, defaultRegion)
	if err != nil {
		out["valid"] = false
		out["parse_error"] = err.Error()
		return out
	}

	valid := phonenumbers.IsValidNumber(num)
	possible := phonenumbers.IsPossibleNumber(num)

	regionCode := phonenumbers.GetRegionCodeForNumber(num)
	countryCode := num.GetCountryCode()

	out["valid"] = valid
	out["possible"] = possible
	out["country_code"] = fmt.Sprintf("+%d", countryCode)
	out["region_code"] = regionCode
	out["country_name"] = countryName(regionCode)
	out["country_flag"] = flagEmoji(regionCode)
	out["number_type"] = numberTypeString(phonenumbers.GetNumberType(num))
	out["e164"] = phonenumbers.Format(num, phonenumbers.E164)
	out["international"] = phonenumbers.Format(num, phonenumbers.INTERNATIONAL)
	out["national"] = phonenumbers.Format(num, phonenumbers.NATIONAL)
	out["rfc3966"] = phonenumbers.Format(num, phonenumbers.RFC3966)

	// Nomor telepon + kontak WhatsApp (deep link) & cek nomor publik.
	out["whatsapp_link"] = "https://wa.me/" + strings.TrimPrefix(
		phonenumbers.Format(num, phonenumbers.E164), "+")

	// Carrier (perkiraan; portabilitas nomor bisa membuat tidak akurat).
	if carrier, cerr := phonenumbers.GetCarrierForNumber(num, "en"); cerr == nil && carrier != "" {
		out["carrier"] = carrier
	}

	// Wilayah geografis perkiraan asal nomor.
	if geo, gerr := phonenumbers.GetGeocodingForNumber(num, "en"); gerr == nil && geo != "" {
		out["location"] = geo
	}

	// Timezone yang mungkin.
	if tz, terr := phonenumbers.GetTimezonesForNumber(num); terr == nil && len(tz) > 0 {
		out["timezones"] = tz
	}

	// Tipe-tipe nomor valid untuk region ini (mobilitas, portabilitas).
	out["mobile_portable"] = phonenumbers.IsMobileNumberPortableRegion(regionCode)

	return out
}

/* ------------------------- helpers ------------------------- */

func numberTypeString(t phonenumbers.PhoneNumberType) string {
	switch t {
	case phonenumbers.FIXED_LINE:
		return "FIXED_LINE"
	case phonenumbers.MOBILE:
		return "MOBILE"
	case phonenumbers.FIXED_LINE_OR_MOBILE:
		return "FIXED_LINE_OR_MOBILE"
	case phonenumbers.TOLL_FREE:
		return "TOLL_FREE"
	case phonenumbers.PREMIUM_RATE:
		return "PREMIUM_RATE"
	case phonenumbers.SHARED_COST:
		return "SHARED_COST"
	case phonenumbers.VOIP:
		return "VOIP"
	case phonenumbers.PERSONAL_NUMBER:
		return "PERSONAL_NUMBER"
	case phonenumbers.PAGER:
		return "PAGER"
	case phonenumbers.UAN:
		return "UAN"
	case phonenumbers.VOICEMAIL:
		return "VOICEMAIL"
	default:
		return "UNKNOWN"
	}
}

// countryName memetakan kode region ISO-3166 ke nama negara.
func countryName(region string) string {
	name, ok := countryNames[region]
	if !ok || name == "" {
		if region == "" || region == "ZZ" {
			return "Unknown"
		}
		return region
	}
	return name
}

// flagEmoji menghasilkan emoji bendera dari kode region 2 huruf.
func flagEmoji(region string) string {
	if len(region) != 2 {
		return ""
	}
	const base = 0x1F1E6 // Regional Indicator Symbol Letter A
	var sb strings.Builder
	for _, r := range strings.ToUpper(region) {
		if r < 'A' || r > 'Z' {
			return ""
		}
		sb.WriteRune(rune(base + int(r-'A')))
	}
	return sb.String()
}
