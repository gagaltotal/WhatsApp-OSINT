package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

/*
===========================

	ANSI COLOR

===========================
*/
const (
	Green  = "\033[32m"
	Cyan   = "\033[36m"
	Yellow = "\033[33m"
	Red    = "\033[31m"
	Reset  = "\033[0m"
)

/*
===========================

	Load ENV

===========================
*/
func loadEnv() {
	if err := godotenv.Load(); err != nil {
		fmt.Println(Red + "Gagal load file .env" + Reset)
		os.Exit(1)
	}

	if os.Getenv("API_KEY") == "" || os.Getenv("API_HOST") == "" {
		fmt.Println(Red + "API_KEY atau API_HOST belum diset di .env" + Reset)
		os.Exit(1)
	}
}

/*
===========================

	Print JSON Berwarna

===========================
*/
func printJSONColored(data interface{}, level int) {
	indent := strings.Repeat("    ", level)

	switch v := data.(type) {
	case map[string]interface{}:
		for key, value := range v {
			fmt.Printf("%s%s%s: ", indent, Cyan, key)
			printJSONColored(value, level+1)
		}
	case []interface{}:
		for _, item := range v {
			printJSONColored(item, level)
		}
	default:
		fmt.Printf("%s%v%s\n", Yellow, v, Reset)
	}
}

/*
===========================

	HTTP REQUEST RAW

===========================
*/
func doRawRequest(url string) (map[string]interface{}, int, error) {
	apiKey := os.Getenv("API_KEY")
	apiHost := os.Getenv("API_HOST")

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, 0, err
	}

	req.Header.Add("x-rapidapi-key", apiKey)
	req.Header.Add("x-rapidapi-host", apiHost)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, resp.StatusCode, err
	}

	return result, resp.StatusCode, nil
}

/*
===========================

	Endpoint 1: WhatsApp Info

===========================
*/
func consultWhatsAppNumber(number string) map[string]interface{} {
	apiHost := os.Getenv("API_HOST")

	url := fmt.Sprintf(
		"https://%s/number/%s?base64=false&telegram=false&google=false&includeLeakCheckPro=true",
		apiHost,
		number,
	)

	fmt.Println(Green + "\n[+] WhatsApp Number Information\n" + Reset)

	data, status, err := doRawRequest(url)
	if err != nil || status != 200 {
		fmt.Println(Red+"Error WhatsApp API:"+Reset, err)
		return nil
	}

	printJSONColored(data, 0)
	return data
}

/*
===========================

	Endpoint 2: LeakCheck

===========================
*/
func consultLeakCheck(number string) map[string]interface{} {
	apiHost := os.Getenv("API_HOST")

	url := fmt.Sprintf(
		"https://%s/leakcheck/%s",
		apiHost,
		number,
	)

	fmt.Println(Green + "\n[+] Phone Breach / Leak Check\n" + Reset)

	data, status, err := doRawRequest(url)
	if err != nil {
		fmt.Println(Red+"Error LeakCheck:"+Reset, err)
		return nil
	}

	if status == 404 {
		data["leak_status"] = "SAFE"
	}

	printJSONColored(data, 0)
	return data
}

/*
===========================

	Save JSON Report

===========================
*/
func saveJSONReport(report map[string]interface{}) {
	file, _ := json.MarshalIndent(report, "", "  ")
	_ = os.WriteFile("report.json", file, 0644)
}

/*
===========================

	MAIN

===========================
*/
func main() {
	loadEnv()

	fmt.Println(Green + `
	██╗    ██╗██╗  ██╗ █████╗ ████████╗███████╗ █████╗ ██████╗ ██████╗      ██████╗ ███████╗██╗███╗   ██╗████████╗
	██║    ██║██║  ██║██╔══██╗╚══██╔══╝██╔════╝██╔══██╗██╔══██╗██╔══██╗    ██╔═══██╗██╔════╝██║████╗  ██║╚══██╔══╝
	██║ █╗ ██║███████║███████║   ██║   ███████╗███████║██████╔╝██████╔╝    ██║   ██║███████╗██║██╔██╗ ██║   ██║   
	██║███╗██║██╔══██║██╔══██║   ██║   ╚════██║██╔══██║██╔═══╝ ██╔═══╝     ██║   ██║╚════██║██║██║╚██╗██║   ██║   
	╚███╔███╔╝██║  ██║██║  ██║   ██║   ███████║██║  ██║██║     ██║         ╚██████╔╝███████║██║██║ ╚████║   ██║   
	 ╚══╝╚══╝ ╚═╝  ╚═╝╚═╝  ╚═╝   ╚═╝   ╚══════╝╚═╝  ╚═╝╚═╝     ╚═╝          ╚═════╝ ╚══════╝╚═╝╚═╝  ╚═══╝   ╚═╝   
                                                                                                              
        WhatsApp OSINT - Phone Number Information & Breach Lookup
` + Reset)

	reader := bufio.NewReader(os.Stdin)
	fmt.Print("Enter phone number (with country code): ")
	number, _ := reader.ReadString('\n')
	number = strings.TrimSpace(number)

	if number == "" {
		fmt.Println(Red + "Nomor tidak valid / You must enter a valid phone number." + Reset)
		return
	}

	report := make(map[string]interface{})
	report["whatsapp"] = consultWhatsAppNumber(number)
	report["leakcheck"] = consultLeakCheck(number)

	saveJSONReport(report)

	fmt.Println(Green + "\n[✓] Final report.json berhasil dibuat\n" + Reset)
}
