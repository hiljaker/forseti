// Package normalization memetakan status mentah provider ke sumbu status
// kanonik. Satu status mentah bisa menyentuh lebih dari satu sumbu, dan status
// yang tidak dapat disimpulkan dibiarkan tidak berubah.
package normalization

import (
	"errors"
	"fmt"
	"strings"

	"github.com/hiljaker/forsetti/internal/domain"
)

var (
	ErrUnknownProvider   = errors.New("normalization: unknown provider")
	ErrUnknownStatus     = errors.New("normalization: unknown status")
	ErrInvalidTransition = errors.New("normalization: invalid status transition")
)

type Axes struct {
	Authorization domain.AuthorizationStatus
	Capture       domain.CaptureStatus
	Settlement    domain.SettlementStatus
}

type Patch struct {
	Authorization *domain.AuthorizationStatus
	Capture       *domain.CaptureStatus
	Settlement    *domain.SettlementStatus
}

func Map(providerCode, rawStatus string) (Patch, error) {
	provider := normalizeProvider(providerCode)
	status := normalizeStatus(rawStatus)

	var table map[string]Patch
	switch provider {
	case "alpha":
		table = alphaTransactionStatuses
	case "beta":
		table = betaTransactionStatuses
	default:
		return Patch{}, fmt.Errorf("%w: %q", ErrUnknownProvider, providerCode)
	}

	patch, ok := table[status]
	if !ok {
		return Patch{}, fmt.Errorf("%w: %s/%s", ErrUnknownStatus, provider, status)
	}
	return patch, nil
}

func MapModification(providerCode, rawStatus string) (domain.ModificationStatus, error) {
	provider := normalizeProvider(providerCode)
	status := normalizeStatus(rawStatus)

	var table map[string]domain.ModificationStatus
	switch provider {
	case "alpha":
		table = alphaModificationStatuses
	case "beta":
		table = betaModificationStatuses
	default:
		return "", fmt.Errorf("%w: %q", ErrUnknownProvider, providerCode)
	}

	mapped, ok := table[status]
	if !ok {
		return "", fmt.Errorf("%w: %s/%s", ErrUnknownStatus, provider, status)
	}
	return mapped, nil
}

func Apply(current Axes, patch Patch) (Axes, error) {
	next := current
	if next.Authorization == "" {
		next.Authorization = domain.AuthorizationStatusNotRequired
	}
	if next.Capture == "" {
		next.Capture = domain.CaptureStatusNotCaptured
	}
	if next.Settlement == "" {
		next.Settlement = domain.SettlementStatusNotSettled
	}

	if patch.Authorization != nil {
		if !canTransitionAuthorization(next.Authorization, *patch.Authorization) {
			return Axes{}, fmt.Errorf("%w: authorization %s -> %s", ErrInvalidTransition, next.Authorization, *patch.Authorization)
		}
		next.Authorization = *patch.Authorization
	}
	if patch.Capture != nil {
		if !canTransitionCapture(next.Capture, *patch.Capture) {
			return Axes{}, fmt.Errorf("%w: capture %s -> %s", ErrInvalidTransition, next.Capture, *patch.Capture)
		}
		next.Capture = *patch.Capture
	}
	if patch.Settlement != nil {
		if !canTransitionSettlement(next.Settlement, *patch.Settlement) {
			return Axes{}, fmt.Errorf("%w: settlement %s -> %s", ErrInvalidTransition, next.Settlement, *patch.Settlement)
		}
		next.Settlement = *patch.Settlement
	}
	return next, nil
}

func canTransitionAuthorization(from, to domain.AuthorizationStatus) bool {
	if from == to {
		return true
	}
	switch from {
	case domain.AuthorizationStatusNotRequired:
		return to == domain.AuthorizationStatusPending ||
			to == domain.AuthorizationStatusAuthorized ||
			to == domain.AuthorizationStatusFailed ||
			to == domain.AuthorizationStatusCanceled ||
			to == domain.AuthorizationStatusExpired
	case domain.AuthorizationStatusPending:
		return to == domain.AuthorizationStatusAuthorized ||
			to == domain.AuthorizationStatusPartiallyAuthorized ||
			to == domain.AuthorizationStatusFailed ||
			to == domain.AuthorizationStatusCanceled ||
			to == domain.AuthorizationStatusExpired
	case domain.AuthorizationStatusAuthorized:
		return to == domain.AuthorizationStatusPartiallyAuthorized
	case domain.AuthorizationStatusPartiallyAuthorized:
		return to == domain.AuthorizationStatusAuthorized
	default:
		return false
	}
}

func canTransitionCapture(from, to domain.CaptureStatus) bool {
	if from == to {
		return true
	}
	switch from {
	case domain.CaptureStatusNotCaptured:
		return to == domain.CaptureStatusPending ||
			to == domain.CaptureStatusCaptured ||
			to == domain.CaptureStatusPartiallyCaptured ||
			to == domain.CaptureStatusFailed
	case domain.CaptureStatusPending:
		return to == domain.CaptureStatusCaptured ||
			to == domain.CaptureStatusPartiallyCaptured ||
			to == domain.CaptureStatusFailed
	case domain.CaptureStatusPartiallyCaptured:
		return to == domain.CaptureStatusCaptured ||
			to == domain.CaptureStatusFailed ||
			to == domain.CaptureStatusReversed
	case domain.CaptureStatusCaptured:
		return to == domain.CaptureStatusReversed
	default:
		return false
	}
}

func canTransitionSettlement(from, to domain.SettlementStatus) bool {
	if from == to {
		return true
	}
	switch from {
	case domain.SettlementStatusNotSettled:
		return to == domain.SettlementStatusPending ||
			to == domain.SettlementStatusSettled ||
			to == domain.SettlementStatusReversed
	case domain.SettlementStatusPending:
		return to == domain.SettlementStatusSettled ||
			to == domain.SettlementStatusReversed
	case domain.SettlementStatusSettled:
		return to == domain.SettlementStatusReversed
	default:
		return false
	}
}

func normalizeProvider(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func normalizeStatus(value string) string {
	status := strings.ToUpper(strings.TrimSpace(value))
	status = strings.ReplaceAll(status, "-", "_")
	status = strings.ReplaceAll(status, " ", "_")
	return status
}
