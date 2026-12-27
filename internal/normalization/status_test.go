package normalization

import (
	"errors"
	"testing"

	"github.com/hiljaker/forsetti/internal/domain"
)

func TestMapAlphaTransactionStatuses(t *testing.T) {
	tests := []struct {
		raw         string
		wantAuth    domain.AuthorizationStatus
		wantCapture domain.CaptureStatus
		wantSettle  domain.SettlementStatus
	}{
		{raw: "AUTHORISED", wantAuth: domain.AuthorizationStatusAuthorized},
		{raw: "AUTHORISATION_PENDING", wantAuth: domain.AuthorizationStatusPending},
		{raw: "CAPTURED", wantCapture: domain.CaptureStatusCaptured},
		{raw: "SETTLED", wantCapture: domain.CaptureStatusCaptured, wantSettle: domain.SettlementStatusSettled},
		{raw: "SETTLEMENT_REVERSED", wantSettle: domain.SettlementStatusReversed},
	}

	for _, test := range tests {
		t.Run(test.raw, func(t *testing.T) {
			patch, err := Map("alpha", test.raw)
			if err != nil {
				t.Fatalf("Map() error = %v", err)
			}
			if test.wantAuth != "" && (patch.Authorization == nil || *patch.Authorization != test.wantAuth) {
				t.Errorf("Authorization = %v, want %s", patch.Authorization, test.wantAuth)
			}
			if test.wantCapture != "" && (patch.Capture == nil || *patch.Capture != test.wantCapture) {
				t.Errorf("Capture = %v, want %s", patch.Capture, test.wantCapture)
			}
			if test.wantSettle != "" && (patch.Settlement == nil || *patch.Settlement != test.wantSettle) {
				t.Errorf("Settlement = %v, want %s", patch.Settlement, test.wantSettle)
			}
		})
	}
}

func TestMapBetaTransactionStatuses(t *testing.T) {
	patch, err := Map("beta", "SUCCEEDED")
	if err != nil {
		t.Fatalf("Map() error = %v", err)
	}
	if patch.Capture == nil || *patch.Capture != domain.CaptureStatusCaptured {
		t.Errorf("Capture = %v, want captured", patch.Capture)
	}
	if patch.Authorization != nil || patch.Settlement != nil {
		t.Errorf("unexpected axes: %+v", patch)
	}
}

func TestApplyStatusAxes(t *testing.T) {
	axes, err := Apply(Axes{}, Patch{
		Authorization: authorizationPtr(domain.AuthorizationStatusAuthorized),
	})
	if err != nil {
		t.Fatalf("Apply(authorization) error = %v", err)
	}
	if axes.Authorization != domain.AuthorizationStatusAuthorized {
		t.Errorf("Authorization = %q, want authorized", axes.Authorization)
	}
	if axes.Capture != domain.CaptureStatusNotCaptured || axes.Settlement != domain.SettlementStatusNotSettled {
		t.Errorf("other axes changed: %+v", axes)
	}

	axes, err = Apply(axes, Patch{Capture: capturePtr(domain.CaptureStatusCaptured)})
	if err != nil {
		t.Fatalf("Apply(capture) error = %v", err)
	}
	axes, err = Apply(axes, Patch{Settlement: settlementPtr(domain.SettlementStatusSettled)})
	if err != nil {
		t.Fatalf("Apply(settlement) error = %v", err)
	}
	if axes.Capture != domain.CaptureStatusCaptured || axes.Settlement != domain.SettlementStatusSettled {
		t.Errorf("axes = %+v", axes)
	}
}

func TestApplyReversalAndRegression(t *testing.T) {
	axes := Axes{
		Authorization: domain.AuthorizationStatusAuthorized,
		Capture:       domain.CaptureStatusCaptured,
		Settlement:    domain.SettlementStatusSettled,
	}

	reversed, err := Apply(axes, Patch{
		Capture:    capturePtr(domain.CaptureStatusReversed),
		Settlement: settlementPtr(domain.SettlementStatusReversed),
	})
	if err != nil {
		t.Fatalf("Apply(reversal) error = %v", err)
	}
	if reversed.Capture != domain.CaptureStatusReversed || reversed.Settlement != domain.SettlementStatusReversed {
		t.Errorf("reversed axes = %+v", reversed)
	}

	if _, err := Apply(reversed, Patch{Capture: capturePtr(domain.CaptureStatusCaptured)}); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("regression error = %v, want ErrInvalidTransition", err)
	}
	if _, err := Apply(axes, Patch{Settlement: settlementPtr(domain.SettlementStatusPending)}); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("out-of-order settlement error = %v, want ErrInvalidTransition", err)
	}
}

func TestMapUnknownStatus(t *testing.T) {
	if _, err := Map("unknown", "SETTLED"); !errors.Is(err, ErrUnknownProvider) {
		t.Errorf("unknown provider error = %v, want ErrUnknownProvider", err)
	}
	if _, err := Map("alpha", "SOMETHING_NEW"); !errors.Is(err, ErrUnknownStatus) {
		t.Errorf("unknown status error = %v, want ErrUnknownStatus", err)
	}
}

func TestMapModificationStatuses(t *testing.T) {
	for _, provider := range []string{"alpha", "beta"} {
		status, err := MapModification(provider, "succeeded")
		if err != nil {
			t.Fatalf("MapModification(%s) error = %v", provider, err)
		}
		if status != domain.ModificationStatusSucceeded {
			t.Errorf("status = %q, want succeeded", status)
		}
	}
	if _, err := MapModification("alpha", "unknown"); !errors.Is(err, ErrUnknownStatus) {
		t.Errorf("unknown modification error = %v, want ErrUnknownStatus", err)
	}
}

func TestMapRefundedLeavesAxesUnchanged(t *testing.T) {
	patch, err := Map("beta", "REFUNDED")
	if err != nil {
		t.Fatalf("Map() error = %v", err)
	}
	if patch.Authorization != nil || patch.Capture != nil || patch.Settlement != nil {
		t.Errorf("patch = %+v, want empty", patch)
	}
}
