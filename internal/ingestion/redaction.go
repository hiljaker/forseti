package ingestion

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode"
)

// redactedPayloadValue menggantikan nilai field PII pada raw payload yang
// disimpan. Field non-sensitif tetap dipertahankan untuk kebutuhan processing.
const redactedPayloadValue = "[REDACTED]"

var sensitivePayloadKeys = map[string]struct{}{
	"name":              {},
	"fullname":          {},
	"firstname":         {},
	"lastname":          {},
	"middlename":        {},
	"customername":      {},
	"cardholdername":    {},
	"accountholdername": {},
	"recipientname":     {},
	"sendername":        {},
	"buyername":         {},
	"birthdate":         {},
	"birthday":          {},
	"dateofbirth":       {},
	"dob":               {},
	"nik":               {},
	"ktp":               {},
	"npwp":              {},
	"passport":          {},
	"passportnumber":    {},
	"email":             {},
	"emailaddress":      {},
	"phone":             {},
	"phonenumber":       {},
	"mobile":            {},
	"mobilenumber":      {},
	"msisdn":            {},
	"whatsapp":          {},
	"address":           {},
	"streetaddress":     {},
	"bankaccountnumber": {},
	"accountnumber":     {},
	"cardnumber":        {},
	"pan":               {},
	"iban":              {},
	"taxid":             {},
	"nationalid":        {},
	"identitynumber":    {},
	"secret":            {},
	"token":             {},
	"password":          {},
	"authorization":     {},
	"apikey":            {},
}

var sensitivePayloadKeyFragments = []string{
	"email",
	"phone",
	"mobile",
	"msisdn",
	"whatsapp",
	"cardnumber",
	"accountnumber",
	"bankaccount",
	"creditcard",
	"passport",
	"nationalid",
	"identitynumber",
	"customername",
	"cardholder",
	"holdername",
	"recipientname",
	"birthdate",
	"birthday",
	"dateofbirth",
	"streetaddress",
	"postaladdress",
	"homeaddress",
	"secret",
	"password",
	"token",
	"authorization",
	"apikey",
}

// RedactPayload mengembalikan salinan payload JSON dengan field PII
// diredaksi. Payload kosong atau bukan JSON valid disimpan sebagai objek
// kosong agar data mentah sensitif tidak pernah tersimpan apa adanya.
func RedactPayload(payload json.RawMessage) json.RawMessage {
	if len(bytes.TrimSpace(payload)) == 0 {
		return json.RawMessage(`{}`)
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return json.RawMessage(`{}`)
	}
	redacted, err := json.Marshal(redactPayloadValue(decoded))
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return redacted
}

func redactPayloadValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		redacted := make(map[string]any, len(typed))
		for key, item := range typed {
			if isSensitivePayloadKey(key) {
				redacted[key] = redactedPayloadValue
				continue
			}
			redacted[key] = redactPayloadValue(item)
		}
		return redacted
	case []any:
		redacted := make([]any, len(typed))
		for index, item := range typed {
			redacted[index] = redactPayloadValue(item)
		}
		return redacted
	default:
		return value
	}
}

func isSensitivePayloadKey(key string) bool {
	normalized := strings.Map(func(r rune) rune {
		switch r {
		case '_', '-', ' ', '.', '/':
			return -1
		default:
			return unicode.ToLower(r)
		}
	}, key)
	if _, ok := sensitivePayloadKeys[normalized]; ok {
		return true
	}
	for _, fragment := range sensitivePayloadKeyFragments {
		if strings.Contains(normalized, fragment) {
			return true
		}
	}
	return false
}
