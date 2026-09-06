package httpresponse

import (
	"bytes"
	"encoding/json"
	"log"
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
		log.Printf("httpresponse: failed to encode response: %v", err)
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
	appErr := apperror.As(err)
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

func NoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}
