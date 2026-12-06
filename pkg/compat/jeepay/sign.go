package jeepay

import (
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

var (
	ErrMissingField     = errors.New("missing required Jeepay request field")
	ErrInvalidSignature = errors.New("invalid Jeepay request signature")
	ErrEmptySecret      = errors.New("merchant app secret is empty")
)

// Sign implements the legacy Jeepay MD5 signature canonicalization.
// Fields passed here must match the JSON properties used by the Java DTO.
func Sign(fields map[string]any, secret string) (string, error) {
	if secret == "" {
		return "", ErrEmptySecret
	}
	pairs := make([]string, 0, len(fields))
	for key, raw := range fields {
		if raw == nil {
			continue
		}
		value, err := javaCompatibleString(raw)
		if err != nil {
			return "", fmt.Errorf("serialize signature field %q: %w", key, err)
		}
		if value == "" {
			continue
		}
		pairs = append(pairs, key+"="+value+"&")
	}
	sort.SliceStable(pairs, func(i, j int) bool {
		left, right := strings.ToLower(pairs[i]), strings.ToLower(pairs[j])
		if left == right {
			return pairs[i] < pairs[j]
		}
		return left < right
	})

	var canonical strings.Builder
	for _, pair := range pairs {
		canonical.WriteString(pair)
	}
	canonical.WriteString("key=")
	canonical.WriteString(secret)

	sum := md5.Sum([]byte(canonical.String()))
	return strings.ToUpper(hex.EncodeToString(sum[:])), nil
}

// Verify removes the sign field before applying the legacy signature algorithm.
func Verify(fields map[string]any, secret, provided string) error {
	if provided == "" {
		return ErrInvalidSignature
	}
	unsigned := make(map[string]any, len(fields))
	for key, value := range fields {
		if key != "sign" {
			unsigned[key] = value
		}
	}
	expected, err := Sign(unsigned, secret)
	if err != nil {
		return err
	}
	provided = strings.ToUpper(strings.TrimSpace(provided))
	if len(provided) != len(expected) ||
		subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) != 1 {
		return ErrInvalidSignature
	}
	return nil
}

// VerifyMerchantRequest checks the common required fields inherited by Jeepay
// merchant OpenAPI requests and verifies the app-secret signature. The legacy
// controller requires signType to be present but the shared signer always uses MD5.
func VerifyMerchantRequest(fields map[string]any, secret string) error {
	for _, name := range []string{"version", "signType", "reqTime", "sign", "mchNo", "appId"} {
		value, ok := fields[name].(string)
		if !ok || strings.TrimSpace(value) == "" {
			return fmt.Errorf("%w: %s", ErrMissingField, name)
		}
	}
	return Verify(fields, secret, fields["sign"].(string))
}

func javaCompatibleString(value any) (string, error) {
	switch typed := value.(type) {
	case string:
		return typed, nil
	case json.Number:
		return typed.String(), nil
	case bool:
		return strconv.FormatBool(typed), nil
	case int:
		return strconv.Itoa(typed), nil
	case int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return fmt.Sprint(typed), nil
	case float32:
		number := float64(typed)
		if math.IsNaN(number) || math.IsInf(number, 0) {
			return "", errors.New("non-finite number")
		}
		return strconv.FormatFloat(number, 'f', -1, 32), nil
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) {
			return "", errors.New("non-finite number")
		}
		return strconv.FormatFloat(typed, 'f', -1, 64), nil
	case json.RawMessage:
		return string(typed), nil
	default:
		encoded, err := json.Marshal(value)
		if err != nil {
			return "", err
		}
		return string(encoded), nil
	}
}
