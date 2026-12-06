package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/auth"
	jeepay "github.com/ityuan/go-jeepay/pkg/compat/jeepay"
	"github.com/zeromicro/go-zero/rest"
)

// Handler 注册与原 Jeepay 前端兼容的运营及商户认证接口。
type Handler struct {
	service *auth.Service
}

func NewHandler(service *auth.Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Routes() []rest.Route {
	return []rest.Route{
		{Method: http.MethodGet, Path: "/api/anon/auth/vercode", Handler: h.vercode},
		{Method: http.MethodPost, Path: "/api/anon/auth/validate", Handler: h.validate},
		{Method: http.MethodGet, Path: "/api/current/user", Handler: h.currentUser},
	}
}

func (h *Handler) vercode(w http.ResponseWriter, r *http.Request) {
	result, err := h.service.GenerateCaptcha(r.Context())
	if err != nil {
		writeResponse(w, http.StatusOK, jeepay.Fail(jeepay.CodeSystemError, "系统繁忙，请稍后重试！"))
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(result))
}

func (h *Handler) validate(w http.ResponseWriter, r *http.Request) {
	var input auth.LoginInput
	if err := decodeLoginInput(r, &input); err != nil {
		writeResponse(w, http.StatusOK, jeepay.CustomFail("请求参数错误！"))
		return
	}
	token, err := h.service.Login(r.Context(), input)
	if err != nil {
		var businessError *auth.BusinessError
		if errors.As(err, &businessError) {
			writeResponse(w, http.StatusOK, jeepay.CustomFail(businessError.Message))
			return
		}
		writeResponse(w, http.StatusOK, jeepay.Fail(jeepay.CodeSystemError, "系统繁忙，请稍后重试！"))
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(map[string]string{"iToken": token}))
}

func (h *Handler) currentUser(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.Header.Get("iToken"))
	if token == "" {
		token = strings.TrimSpace(r.URL.Query().Get("iToken"))
	}
	session, err := h.service.AuthenticateToken(r.Context(), token)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	user, err := h.service.CurrentUser(r.Context(), session)
	if err != nil {
		writeResponse(w, http.StatusOK, jeepay.Fail(jeepay.CodeSystemError, "系统繁忙，请稍后重试！"))
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(user))
}

func decodeLoginInput(r *http.Request, input *auth.LoginInput) error {
	contentType := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(contentType, "application/x-www-form-urlencoded") ||
		strings.Contains(contentType, "multipart/form-data") {
		if err := r.ParseForm(); err != nil {
			return err
		}
		input.Account = r.Form.Get("ia")
		input.Password = r.Form.Get("ip")
		input.VerifyCode = r.Form.Get("vc")
		input.VerifyCodeKey = r.Form.Get("vt")
		return nil
	}
	decoder := json.NewDecoder(r.Body)
	return decoder.Decode(input)
}

func writeResponse(w http.ResponseWriter, status int, response jeepay.APIResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(response)
}
