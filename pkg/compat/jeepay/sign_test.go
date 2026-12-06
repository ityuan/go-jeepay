package jeepay

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestSignMatchesLegacyCanonicalization(t *testing.T) {
	fields := map[string]any{
		"version":    "1.0",
		"signType":   "MD5",
		"reqTime":    "20261206021810",
		"mchNo":      "M1001",
		"appId":      "A001",
		"mchOrderNo": "order-1",
		"amount":     100,
		"currency":   "cny",
		"empty":      "",
		"ignored":    nil,
	}
	got, err := Sign(fields, "secret123")
	if err != nil {
		t.Fatal(err)
	}
	const want = "18A05812198DEC22040F9BAFC1506AEC"
	if got != want {
		t.Fatalf("Sign() = %s, want %s", got, want)
	}
}

func TestVerifyMerchantRequest(t *testing.T) {
	fields := map[string]any{
		"version":    "1.0",
		"signType":   "MD5",
		"reqTime":    "20261206021810",
		"mchNo":      "M1001",
		"appId":      "A001",
		"mchOrderNo": "order-1",
		"amount":     100,
		"currency":   "cny",
	}
	sign, err := Sign(fields, "secret123")
	if err != nil {
		t.Fatal(err)
	}
	fields["sign"] = sign
	if err := VerifyMerchantRequest(fields, "secret123"); err != nil {
		t.Fatalf("VerifyMerchantRequest() error = %v", err)
	}
	fields["amount"] = 101
	if err := VerifyMerchantRequest(fields, "secret123"); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("tampered request error = %v, want ErrInvalidSignature", err)
	}
}

func TestOKWithSignSignsDataOnly(t *testing.T) {
	response, err := OKWithSign(map[string]any{"payOrderId": "P001", "orderState": 0}, "secret123")
	if err != nil {
		t.Fatal(err)
	}
	if response.Code != CodeSuccess || response.Msg != "SUCCESS" || response.Sign == nil || *response.Sign == "" {
		t.Fatalf("unexpected response: %#v", response)
	}
}

func TestOKKeepsNullSignField(t *testing.T) {
	encoded, err := json.Marshal(OK(nil))
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `{"code":0,"msg":"SUCCESS","data":null,"sign":null}` {
		t.Fatalf("unexpected response JSON: %s", encoded)
	}
}
