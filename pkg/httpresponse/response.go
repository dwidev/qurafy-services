package httpresponse

import (
	"encoding/json"
	"net/http"

	"qurafy-services/pkg/apperror"
)

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func ErrorJSON(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, Error{Code: code, Message: message})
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
	JSON(w, status, value)
}
