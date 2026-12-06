package domain

import "errors"

var (
	ErrInvalidAmount          = errors.New("refund amounts must be non-negative and requested amount must be positive")
	ErrRefundExceedsAvailable = errors.New("refund amount exceeds available refundable amount")
)

// AvailableRefundAmount 计算当前仍可预留的退款金额。
// successful 和 reserved 均使用币种的最小货币单位表示。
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
