package domain

import (
	"errors"
	"testing"
)

func TestValidateRefundReservation(t *testing.T) {
	if err := ValidateRefundReservation(10000, 3000, 2000, 5000); err != nil {
		t.Fatalf("valid reservation rejected: %v", err)
	}
	if err := ValidateRefundReservation(10000, 3000, 2000, 5001); !errors.Is(err, ErrRefundExceedsAvailable) {
		t.Fatalf("expected over-reservation error, got %v", err)
	}
}

func TestAvailableRefundAmountRejectsInvalidTotals(t *testing.T) {
	if _, err := AvailableRefundAmount(100, 90, 20); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("expected invalid amount error, got %v", err)
	}
}
