package merchants

import (
	"net"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func TestMatchRecognisesMerchantsButNotPeople(t *testing.T) {
	cases := map[string]string{
		"AMAZON PAYMENTS EUROPE S.C.A.":       "amazon",
		"Amazon.de":                           "amazon",
		"AMZN Mktp DE":                        "amazon",
		"PayPal Europe S.a.r.l. et Cie S.C.A": "paypal",
		"PAYPAL *NETFLIX":                     "netflix",
		"Netflix.com":                         "netflix",
		"eBay Kleinanzeigen":                  "kleinanzeigen",
		"ebay":                                "ebay",
		"EDEKA Center Mueller":                "edeka",
		"ALDI SUED":                           "aldisud",
		"Aldi Nord":                           "aldi",
		"dm-drogerie markt":                   "dm",
		"DB Fernverkehr AG":                   "deutschebahn",
		"OTTO GmbH & Co KG":                   "otto",
		"Penny Markt 1234":                    "penny",
		"Shell Station 081":                   "shell",
		"Hetzner Online GmbH":                 "hetzner",
		"Telefonica Germany GmbH + Co":        "o2",
	}
	for in, want := range cases {
		m := Match(in)
		if m == nil || m.Key != want {
			got := "<nil>"
			if m != nil {
				got = m.Key
			}
			t.Errorf("Match(%q) = %s, want %s", in, got, want)
		}
	}
	for _, in := range []string{"Otto Becker", "Zara Hoffmann", "Penny Schmidt", "", "Max Mustermann", "Entega Vertrieb", "Bundeskasse"} {
		if m := Match(in); m != nil {
			t.Errorf("Match(%q) = %s, want none", in, m.Key)
		}
	}
}

func TestCatalogIsConsistent(t *testing.T) {
	seen := map[string]bool{}
	safePath := regexp.MustCompile(`^[0-9A-Za-z .,\-]+$`)
	for _, m := range All() {
		if m.Key == "" || seen[m.Key] {
			t.Fatalf("bad or duplicate key %q", m.Key)
		}
		seen[m.Key] = true
		if m.Icon == "" && m.Domain == "" {
			t.Errorf("%s has neither a brand mark nor a domain", m.Name)
		}
		if m.Icon != "" {
			svg, ok := SVG(m)
			if !ok {
				t.Errorf("%s: icon %q missing", m.Name, m.Icon)
				continue
			}
			if !safePath.MatchString(icons[m.Icon].Path) || !regexp.MustCompile(`^[0-9A-Fa-f]{6}$`).MatchString(icons[m.Icon].Hex) {
				t.Errorf("%s: unexpected characters in icon data", m.Name)
			}
			if !strings.HasPrefix(string(svg), "<svg") || LogoURL(m.Name) != "/api/v1/merchant-logos/"+m.Key+".svg" {
				t.Errorf("%s: bad svg or logo url %q", m.Name, LogoURL(m.Name))
			}
		}
		if m.Domain != "" && (strings.ContainsAny(m.Domain, "/:@ ") || !strings.Contains(m.Domain, ".")) {
			t.Errorf("%s: bad domain %q", m.Name, m.Domain)
		}
	}
}

func TestWebsiteIconsAreLinkedOnlyOnceStored(t *testing.T) {
	m := ByKey("amazon")
	if m == nil || m.Icon != "" {
		t.Fatal("amazon must be a website-icon brand")
	}
	if got := LogoURL("Amazon"); got != "" {
		t.Fatalf("unstored icon linked: %q", got)
	}
	SetFetched("amazon", true)
	defer SetFetched("amazon", false)
	if got := LogoURL("Amazon"); got != "/api/v1/merchant-logos/amazon" {
		t.Fatalf("LogoURL = %q", got)
	}
}

func TestIconLinksPicksLargestHTTPSRaster(t *testing.T) {
	base, _ := url.Parse("https://shop.example/")
	page := []byte(`<link rel="icon" href="/favicon.ico"><link rel="icon" type="image/png" sizes="32x32" href="/i32.png">
		<link rel='apple-touch-icon' href='https://cdn.example/touch.png'><link rel="icon" sizes="512x512" href="http://plain.example/big.png">
		<link rel="stylesheet" href="/a.css"><link rel="icon" href="/logo.svg">`)
	got := iconLinks(base, page)
	want := []string{"https://cdn.example/touch.png", "https://shop.example/i32.png"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("iconLinks = %v, want %v", got, want)
	}
}

func TestPublicIPRejectsInternalNetworks(t *testing.T) {
	for _, a := range []string{"127.0.0.1", "10.1.2.3", net.IPv4(192, 168, 7, 9).String(), "172.16.0.1", "169.254.169.254", "100.64.1.1", "::1", "fd00::1", "0.0.0.0"} {
		if publicIP(net.ParseIP(a)) {
			t.Errorf("%s must not be public", a)
		}
	}
	for _, a := range []string{"1.1.1.1", "2606:4700::1111"} {
		if !publicIP(net.ParseIP(a)) {
			t.Errorf("%s must be public", a)
		}
	}
}

func TestRasterTypeAndTinyPNG(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR"), 0, 0, 0, 16, 0, 0, 0, 16)
	if rasterType(png) != "image/png" || !tinyPNG(png) {
		t.Fatal("16px png must be recognised as tiny")
	}
	big := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR"), 0, 0, 0, 180, 0, 0, 0, 180)
	if tinyPNG(big) {
		t.Fatal("180px png is not tiny")
	}
	if rasterType([]byte("<svg")) != "" {
		t.Fatal("svg is not a raster")
	}
}

func TestCatalogCategoriesAreDefaults(t *testing.T) {
	defaults := map[string]bool{"Income": true, "Housing": true, "Utilities": true, "Groceries": true, "Dining": true, "Transport": true,
		"Subscriptions": true, "Insurance": true, "Telecom": true, "Health": true, "Shopping": true, "Taxes & Fees": true, "Transfer": true}
	n := 0
	for _, m := range All() {
		if m.Category == "" {
			continue
		}
		n++
		if !defaults[m.Category] || IsPaymentService(m) {
			t.Errorf("%s: category %q", m.Name, m.Category)
		}
	}
	if n < 90 {
		t.Errorf("only %d brands have a category", n)
	}
}
