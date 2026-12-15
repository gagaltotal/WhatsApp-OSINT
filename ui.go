package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

/*
============================================================
	UI / TAMPILAN TERMINAL
============================================================
*/

const (
	Green  = "\033[32m"
	Cyan   = "\033[36m"
	Yellow = "\033[33m"
	Red    = "\033[31m"
	Bold   = "\033[1m"
	Reset  = "\033[0m"
)

const banner = `
 ██╗    ██╗██╗  ██╗ █████╗ ████████╗███████╗ █████╗ ██████╗ ██████╗      ██████╗ ███████╗██╗███╗   ██╗████████╗
 ██║    ██║██║  ██║██╔══██╗╚══██╔══╝██╔════╝██╔══██╗██╔══██╗██╔══██╗    ██╔═══██╗██╔════╝██║████╗  ██║╚══██╔══╝
 ██║ █╗ ██║███████║███████║   ██║   ███████╗███████║██████╔╝██████╔╝    ██║   ██║███████╗██║██╔██╗ ██║   ██║
 ██║███╗██║██╔══██║██╔══██║   ██║   ╚════██║██╔══██║██╔═══╝ ██╔═══╝     ██║   ██║╚════██║██║██║╚██╗██║   ██║
 ╚███╔███╔╝██║  ██║██║  ██║   ██║   ███████║██║  ██║██║     ██║         ╚██████╔╝███████║██║██║ ╚████║   ██║
  ╚══╝╚══╝ ╚═╝  ╚═╝╚═╝  ╚═╝   ╚═╝   ╚══════╝╚═╝  ╚═╝╚═╝     ╚═╝          ╚═════╝ ╚══════╝╚═╝╚═╝  ╚═══╝   ╚═╝
      WhatsApp OSINT - Phone Number Intelligence & Global Breach Lookup (Golang)
`

func printBanner() {
	fmt.Println(Green + banner + Reset)
}

// section mencetak judul bagian.
func section(title string) {
	fmt.Printf("\n%s%s[+] %s%s\n", Bold, Green, title, Reset)
}

// subSection mencetak sub-judul.
func subSection(title string) {
	fmt.Printf("%s    > %s%s\n", Cyan, title, Reset)
}

// ok / warn / err / info
func ok(msg string)   { fmt.Printf("%s[OK] %s%s\n", Green, msg, Reset) }
func warn(msg string) { fmt.Printf("%s[!] %s%s\n", Yellow, msg, Reset) }
func errf(msg string) { fmt.Printf("%s[X] %s%s\n", Red, msg, Reset) }
func info(msg string) { fmt.Printf("%s    %s%s\n", Cyan, msg, Reset) }

// printJSONColored menampilkan JSON (map/slice) berwarna dengan urutan kunci stabil.
func printJSONColored(data interface{}, level int) {
	indent := strings.Repeat("    ", level)

	switch v := data.(type) {
	case map[string]interface{}:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, key := range keys {
			val := v[key]
			// Nilai scalar dicetak sebaris, map/slice dicetak berblok.
			switch val.(type) {
			case map[string]interface{}, []interface{}:
				fmt.Printf("%s%s%s:\n", indent, Cyan, key)
				printJSONColored(val, level+1)
			default:
				fmt.Printf("%s%s%s: %s%v%s\n", indent, Cyan, key, Yellow, val, Reset)
			}
		}
	case []interface{}:
		if len(v) == 0 {
			fmt.Printf("%s%s(empty)%s\n", indent, Yellow, Reset)
			return
		}
		for i, item := range v {
			switch item.(type) {
			case map[string]interface{}, []interface{}:
				fmt.Printf("%s%s[%d]%s\n", indent, Cyan, i, Reset)
				printJSONColored(item, level+1)
			default:
				fmt.Printf("%s%s- %v%s\n", indent, Yellow, item, Reset)
			}
		}
	default:
		fmt.Printf("%s%s%v%s\n", indent, Yellow, v, Reset)
	}
}

// prettyJSON mengembalikan string JSON terindentasi (untuk log/berkas).
func prettyJSON(v interface{}) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}
