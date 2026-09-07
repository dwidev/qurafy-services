package httpresponse

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"qurafy-services/pkg/apperror"
)

type Response struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func JSON(w http.ResponseWriter, status int, value any) {
	buf := &bytes.Buffer{}
	if err := json.NewEncoder(buf).Encode(value); err != nil {
		slog.Error("httpresponse: failed to encode response", "error", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"500","message":"internal error"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func ErrorJSON(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, Response{
		Code:    code,
		Message: message,
	})
}

func AppError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}

	appErr := apperror.As(err)
	if appErr.HTTPStatus >= 500 {
		slog.Error("http request error",
			"status", appErr.HTTPStatus,
			"code", appErr.Code,
			"message", appErr.Message,
			"error", err.Error(),
		)
	} else {
		slog.Warn("http client error",
			"status", appErr.HTTPStatus,
			"code", appErr.Code,
			"message", appErr.Message,
			"error", err.Error(),
		)
	}

	ErrorJSON(w, appErr.HTTPStatus, appErr.Code, appErr.Message)
}

func Respond(w http.ResponseWriter, status int, value any, err error) {
	if err != nil {
		AppError(w, err)
		return
	}

	Success(w, status, value)
}

func Success(w http.ResponseWriter, status int, data any) {
	JSON(w, status, Response{
		Code:    strconv.Itoa(status),
		Message: "success",
		Data:    data,
	})
}

func Message(w http.ResponseWriter, status int, message string) {
	JSON(w, status, Response{
		Code:    strconv.Itoa(status),
		Message: message,
	})
}

func NoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}
