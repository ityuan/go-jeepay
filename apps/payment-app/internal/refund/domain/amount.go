package domain

import "errors"

var (
	ErrInvalidAmount          = errors.New("refund amounts must be non-negative and requested amount must be positive")
	ErrRefundExceedsAvailable = errors.New("refund amount exceeds available refundable amount")
)

// AvailableRefundAmount computes the amount that can still be reserved.
// successful and reserved are both expressed in the currency's minor unit.
func AvailableRefundAmount(payment, successful, reserved int64) (int64, error) {
	if payment < 0 || successful < 0 || reserved < 0 || successful > payment || reserved > payment-successful {
		return 0, ErrInvalidAmount
	}
	return payment - successful - reserved, nil
}

func ValidateRefundReservation(payment, successful, reserved, requested int64) error {
	if requested <= 0 {
		return ErrInvalidAmount
	}
	available, err := AvailableRefundAmount(payment, successful, reserved)
	if err != nil {
		return err
	}
	if requested > available {
		return ErrRefundExceedsAvailable
	}
	return nil
}
