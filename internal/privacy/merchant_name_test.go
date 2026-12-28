package privacy

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/zLdR89/omerta/internal/domain"
)

// The readable name holds the same personal data as the bank's text and must not get around the redaction.
func TestReadableNameStaysOutOfRedactedOutput(t *testing.T) {
	raw, err := json.Marshal(RedactTransaction(ModeStrict, domain.Transaction{CounterpartyName: "MAX MUSTERMANN", MerchantName: "Max Mustermann"}, ""))
	if err != nil || strings.Contains(strings.ToLower(string(raw)), "mustermann") {
		t.Fatalf("%s %v", raw, err)
	}
}
