package jeepay

import (
	"bytes"
	"encoding/json"
	"errors"
)

const (
	CodeSuccess     = 0
	CodeCustomFail  = 9999
	CodeSystemError = 10
	CodeParamsError = 11
	CodeDBError     = 12
)

type APIResponse struct {
	Code int     `json:"code"`
	Msg  string  `json:"msg"`
	Data any     `json:"data"`
	Sign *string `json:"sign"`
}

func OK(data any) APIResponse {
	return APIResponse{Code: CodeSuccess, Msg: "SUCCESS", Data: data}
}

// OKWithSign signs the serialized data object, not the outer response envelope.
func OKWithSign(data any, secret string) (APIResponse, error) {
	response := OK(data)
	if data == nil {
		return response, nil
	}
	fields, err := objectFields(data)
	if err != nil {
		return APIResponse{}, err
	}
	sign, err := Sign(fields, secret)
	if err != nil {
		return APIResponse{}, err
	}
	response.Sign = &sign
	return response, nil
}

func CustomFail(message string) APIResponse {
	return APIResponse{Code: CodeCustomFail, Msg: message, Data: nil, Sign: nil}
}

func Fail(code int, message string) APIResponse {
	return APIResponse{Code: code, Msg: message, Data: nil, Sign: nil}
}

func objectFields(value any) (map[string]any, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var fields map[string]any
	if err := decoder.Decode(&fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, errors.New("Jeepay signed response data must be a JSON object")
	}
	return fields, nil
}
