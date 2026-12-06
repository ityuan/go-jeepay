package money

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

var (
	ErrCurrencyMismatch = errors.New("currency mismatch")
	ErrOverflow         = errors.New("money arithmetic overflow")
	ErrInvalidCurrency  = errors.New("currency must be a three-letter ISO code")
)

// Money 使用币种的最小货币单位保存金额。
// Jeepay 原版 API 常使用小写币种代码（例如 cny）；New 会将其转为大写后再进行内部比较。
type Money struct {
	Minor    int64
	Currency string
}

func New(minor int64, currency string) (Money, error) {
	currency = strings.ToUpper(currency)
	if !validCurrency(currency) {
		return Money{}, ErrInvalidCurrency
	}
	return Money{Minor: minor, Currency: currency}, nil
}

func (m Money) Validate() error {
	if !validCurrency(m.Currency) {
		return ErrInvalidCurrency
	}
	return nil
}

func (m Money) Add(other Money) (Money, error) {
	if err := sameCurrency(m, other); err != nil {
		return Money{}, err
	}
	if (other.Minor > 0 && m.Minor > math.MaxInt64-other.Minor) ||
		(other.Minor < 0 && m.Minor < math.MinInt64-other.Minor) {
		return Money{}, ErrOverflow
	}
	return Money{Minor: m.Minor + other.Minor, Currency: m.Currency}, nil
}

func (m Money) Sub(other Money) (Money, error) {
	if err := sameCurrency(m, other); err != nil {
		return Money{}, err
	}
	if (other.Minor < 0 && m.Minor > math.MaxInt64+other.Minor) ||
		(other.Minor > 0 && m.Minor < math.MinInt64+other.Minor) {
		return Money{}, ErrOverflow
	}
	return Money{Minor: m.Minor - other.Minor, Currency: m.Currency}, nil
}

func (m Money) Equal(other Money) bool {
	return m.Currency == other.Currency && m.Minor == other.Minor
}

func sameCurrency(a, b Money) error {
	if err := a.Validate(); err != nil {
		return err
	}
	if err := b.Validate(); err != nil {
		return err
	}
	if a.Currency != b.Currency {
		return fmt.Errorf("%w: %s != %s", ErrCurrencyMismatch, a.Currency, b.Currency)
	}
	return nil
}

func validCurrency(currency string) bool {
	if len(currency) != 3 {
		return false
	}
	for _, r := range currency {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}
