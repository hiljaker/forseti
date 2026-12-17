package seed

import (
	"strings"
	"testing"
)

func TestDemoExpectedSpecsAreConsistentAndSynthetic(t *testing.T) {
	specs := demoExpectedSpecs()
	if len(specs) != 20 {
		t.Fatalf("specs = %d, want 20", len(specs))
	}
	matched := 0
	seen := make(map[string]struct{}, len(specs))
	for _, spec := range specs {
		if spec.Amount <= 0 {
			t.Errorf("%s amount = %d, want > 0", spec.Reference, spec.Amount)
		}
		if strings.ContainsAny(spec.Reference, "@") || spec.AccountKey != "alpha" && spec.AccountKey != "beta" {
			t.Errorf("unexpected synthetic spec: %+v", spec)
		}
		if _, exists := seen[spec.Reference]; exists {
			t.Errorf("duplicate reference %s", spec.Reference)
		}
		seen[spec.Reference] = struct{}{}
		if spec.Matched {
			matched++
		}
	}
	if matched != 18 {
		t.Errorf("matched specs = %d, want 18 (90%% match rate)", matched)
	}
}
