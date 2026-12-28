package merchants

import "testing"

func TestDisplayName(t *testing.T) {
	for in, want := range map[string]string{
		"SumUp  *BAECKEREI MUELLER":       "Baeckerei Mueller",
		"PAYPAL *CORNERSHOP 40221":        "Cornershop",
		"SQ *Coffee Corner":               "Coffee Corner",
		"BLUMEN SCHMIDT//KOELN/DE":        "Blumen Schmidt",
		"Parkhaus Mitte Filiale 0123":     "Parkhaus Mitte",
		"GASTHOF ZUR POST GMBH & CO. KG":  "Gasthof zur Post GmbH & Co KG",
		"STADTWERKE NORDHEIM AG 12/2026":  "Stadtwerke Nordheim AG",
		"BUCHLADEN SAGT DANKE 5512":       "Buchladen",
		"MAX MUSTERMANN":                  "Max Mustermann",
		"MEYER-LANDRUT, O'NEILL":          "Meyer-Landrut, O'neill",
		"NETFLIX.COM 866-579-7172":        "Netflix",
		"AMZN Mktp DE*2K3LX":              "Amazon",
		"Amazon Prime":                    "",
		"Max Mustermann":                  "",
		"Bäckerei Müller":                 "",
		"ADAC":                            "",
		"4711":                            "",
		"":                                "",
		"PayPal Europe S.a.r.l. et Cie S": "",
		"Haus 7":                          "Haus",
		"SumUp *4711":                     "",
	} {
		if got := DisplayName(in); got != want {
			t.Errorf("DisplayName(%q) = %q, want %q", in, got, want)
		}
	}
	for _, m := range All() {
		if got := DisplayName(m.Name); got != "" && !IsPaymentService(m) {
			t.Errorf("brand %q renamed to %q", m.Name, got)
		}
	}
}
