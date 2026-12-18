package fints

import "strings"

// BankEndpoint describes a public German FinTS 3.0 / HBCI endpoint for read-only discovery.
type BankEndpoint struct {
	Name      string `json:"name"`
	BLZ       string `json:"blz"`
	BIC       string `json:"bic"`
	FinTSURL  string `json:"fints_url"`
	SCAMethod string `json:"sca_method"`
	Notes     string `json:"notes"`
}

// GermanDirectory provides curated public FinTS 3.0 endpoints for major German banks.
var GermanDirectory = []BankEndpoint{
	{
		Name:      "ING (DE)",
		BLZ:       "50010517",
		BIC:       "INGDDEFFXXX",
		FinTSURL:  "https://fints.ing.de/fints/",
		SCAMethod: "appTAN / Decoupled",
		Notes:     "Use 10-digit Zugangsnummer as user_id. PIN is never stored by Omerta.",
	},
	{
		Name:      "DKB (Deutsche Kreditbank)",
		BLZ:       "12030000",
		BIC:       "BYLADEM1001",
		FinTSURL:  "https://fints.dkb.de/fints",
		SCAMethod: "DKB App / Decoupled",
		Notes:     "Use DKB Anmeldename as user_id. Supports read-only checking & savings fetch.",
	},
	{
		Name:      "Comdirect",
		BLZ:       "20041111",
		BIC:       "COBADEHDXXX",
		FinTSURL:  "https://fints.comdirect.de/fints",
		SCAMethod: "photoTAN / App",
		Notes:     "Use Zugangsnummer as user_id.",
	},
	{
		Name:      "Volksbank / Raiffeisenbank (Atruvia)",
		BLZ:       "60060000",
		BIC:       "GENODEF1XXX",
		FinTSURL:  "https://hbci11.fiducia.de/cgi-bin/hbciservlet",
		SCAMethod: "VR SecureGo plus",
		Notes:     "Replace BLZ with your local Volksbank/Raiffeisenbank 8-digit BLZ; use VR-NetKey or Alias.",
	},
	{
		Name:      "Sparkasse (Finanz Informatik)",
		BLZ:       "10050000",
		BIC:       "BELADEBEXXX",
		FinTSURL:  "https://banking-be1.s-fints-pt-be.de/fints30",
		SCAMethod: "S-pushTAN / chipTAN",
		Notes:     "Replace BLZ and regional Finanz Informatik FinTS URL for your local Sparkasse.",
	},
	{
		Name:      "GLS Bank",
		BLZ:       "43060967",
		BIC:       "GENODEM1GLS",
		FinTSURL:  "https://hbci11.fiducia.de/cgi-bin/hbciservlet",
		SCAMethod: "GLS SecureGo plus",
		Notes:     "Use GLS-NetKey or Alias as user_id.",
	},
	{
		Name:      "Consorsbank",
		BLZ:       "76030080",
		BIC:       "CSDBDE71XXX",
		FinTSURL:  "https://brokerage-hbci.consorsbank.de/hbci",
		SCAMethod: "SecurePlus App",
		Notes:     "Use Kontonummer as user_id.",
	},
	{
		Name:      "Postbank",
		BLZ:       "10010010",
		BIC:       "PBNKDEFFXXX",
		FinTSURL:  "https://hbci.postbank.de/banking/hbci.do",
		SCAMethod: "BestSign App",
		Notes:     "Use Postbank ID as user_id.",
	},
}

// SearchDirectory filters German FinTS endpoints by name, BLZ, or BIC.
func SearchDirectory(query string) []BankEndpoint {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return append([]BankEndpoint(nil), GermanDirectory...)
	}
	var out []BankEndpoint
	for _, b := range GermanDirectory {
		if strings.Contains(strings.ToLower(b.Name), q) ||
			strings.Contains(strings.ToLower(b.BLZ), q) ||
			strings.Contains(strings.ToLower(b.BIC), q) {
			out = append(out, b)
		}
	}
	return out
}
