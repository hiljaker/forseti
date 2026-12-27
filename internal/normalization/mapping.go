package normalization

import "github.com/hiljaker/forsetti/internal/domain"

var alphaTransactionStatuses = map[string]Patch{
	"AUTHORISED": {
		Authorization: authorizationPtr(domain.AuthorizationStatusAuthorized),
	},
	"AUTHORISED_PENDING_CAPTURE": {
		Authorization: authorizationPtr(domain.AuthorizationStatusAuthorized),
		Capture:       capturePtr(domain.CaptureStatusPending),
	},
	"AUTHORISATION_PENDING": {
		Authorization: authorizationPtr(domain.AuthorizationStatusPending),
	},
	"AUTHORIZATION_PENDING": {
		Authorization: authorizationPtr(domain.AuthorizationStatusPending),
	},
	"REFUSED": {
		Authorization: authorizationPtr(domain.AuthorizationStatusFailed),
	},
	"CANCELLED": {
		Authorization: authorizationPtr(domain.AuthorizationStatusCanceled),
	},
	"CANCELED": {
		Authorization: authorizationPtr(domain.AuthorizationStatusCanceled),
	},
	"EXPIRED": {
		Authorization: authorizationPtr(domain.AuthorizationStatusExpired),
	},
	"CAPTURE_PENDING": {
		Capture: capturePtr(domain.CaptureStatusPending),
	},
	"CAPTURED": {
		Capture: capturePtr(domain.CaptureStatusCaptured),
	},
	"CAPTURE_FAILED": {
		Capture: capturePtr(domain.CaptureStatusFailed),
	},
	"CAPTURE_REFUSED": {
		Capture: capturePtr(domain.CaptureStatusFailed),
	},
	"SETTLEMENT_PENDING": {
		Settlement: settlementPtr(domain.SettlementStatusPending),
	},
	"SETTLED": {
		Capture:    capturePtr(domain.CaptureStatusCaptured),
		Settlement: settlementPtr(domain.SettlementStatusSettled),
	},
	"SETTLEMENT_REVERSED": {
		Settlement: settlementPtr(domain.SettlementStatusReversed),
	},
	"REVERSED": {
		Capture:    capturePtr(domain.CaptureStatusReversed),
		Settlement: settlementPtr(domain.SettlementStatusReversed),
	},
	"REFUNDED":            {},
	"CHARGEBACK":          {},
	"CHARGEBACK_REVERSED": {},
}

var betaTransactionStatuses = map[string]Patch{
	"PENDING": {
		Capture: capturePtr(domain.CaptureStatusPending),
	},
	"AUTHORIZED": {
		Authorization: authorizationPtr(domain.AuthorizationStatusAuthorized),
	},
	"AUTHORISED": {
		Authorization: authorizationPtr(domain.AuthorizationStatusAuthorized),
	},
	"CAPTURE_PENDING": {
		Capture: capturePtr(domain.CaptureStatusPending),
	},
	"SUCCEEDED": {
		Capture: capturePtr(domain.CaptureStatusCaptured),
	},
	"FAILED": {
		Capture: capturePtr(domain.CaptureStatusFailed),
	},
	"EXPIRED": {
		Authorization: authorizationPtr(domain.AuthorizationStatusExpired),
	},
	"SETTLED": {
		Capture:    capturePtr(domain.CaptureStatusCaptured),
		Settlement: settlementPtr(domain.SettlementStatusSettled),
	},
	"SETTLEMENT_PENDING": {
		Settlement: settlementPtr(domain.SettlementStatusPending),
	},
	"SETTLEMENT_REVERSED": {
		Settlement: settlementPtr(domain.SettlementStatusReversed),
	},
	"REVERSED": {
		Capture:    capturePtr(domain.CaptureStatusReversed),
		Settlement: settlementPtr(domain.SettlementStatusReversed),
	},
	"REFUNDED":   {},
	"CHARGEBACK": {},
}

var alphaModificationStatuses = map[string]domain.ModificationStatus{
	"PENDING":   domain.ModificationStatusPending,
	"SUCCEEDED": domain.ModificationStatusSucceeded,
	"FAILED":    domain.ModificationStatusFailed,
	"REVERSED":  domain.ModificationStatusReversed,
}

var betaModificationStatuses = map[string]domain.ModificationStatus{
	"PENDING":   domain.ModificationStatusPending,
	"SUCCEEDED": domain.ModificationStatusSucceeded,
	"FAILED":    domain.ModificationStatusFailed,
	"REVERSED":  domain.ModificationStatusReversed,
}

func authorizationPtr(value domain.AuthorizationStatus) *domain.AuthorizationStatus {
	return &value
}

func capturePtr(value domain.CaptureStatus) *domain.CaptureStatus {
	return &value
}

func settlementPtr(value domain.SettlementStatus) *domain.SettlementStatus {
	return &value
}
