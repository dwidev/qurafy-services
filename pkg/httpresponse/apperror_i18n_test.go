package httpresponse

import (
	"net/http/httptest"
	"testing"

	"qurafy-services/pkg/apperror"
)

func TestAppError_TranslatesSentinelByResponseLanguage(t *testing.T) {
	recorder := httptest.NewRecorder()
	recorder.Header().Set("Content-Language", "en")

	AppError(recorder, apperror.ErrReminderTierRequired)

	body := decodeBody(t, recorder.Body.Bytes())
	if body["message"] != "this reminder requires Qurafy Pro" {
		t.Errorf("en message = %v", body["message"])
	}
}

func TestAppError_DefaultsToIndonesian(t *testing.T) {
	recorder := httptest.NewRecorder()

	AppError(recorder, apperror.ErrReminderTierRequired)

	body := decodeBody(t, recorder.Body.Bytes())
	if body["message"] != "pengingat ini membutuhkan Qurafy Pro" {
		t.Errorf("default message = %v", body["message"])
	}
}

// WithMessage carries detail the generic code wording cannot, so it must never
// be replaced by the catalogue.
func TestAppError_KeepsACustomMessage(t *testing.T) {
	recorder := httptest.NewRecorder()
	recorder.Header().Set("Content-Language", "id")

	AppError(recorder, apperror.WithMessage(apperror.ErrInvalidRequest, "weekOffset must be a valid number"))

	body := decodeBody(t, recorder.Body.Bytes())
	if body["message"] != "weekOffset must be a valid number" {
		t.Errorf("custom message = %v", body["message"])
	}
}
