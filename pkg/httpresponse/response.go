package httpresponse

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/i18n"
	"qurafy-services/pkg/pagination"
)

type Response struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type PaginatedResponse struct {
	Code       string          `json:"code"`
	Message    string          `json:"message"`
	Data       any             `json:"data"`
	Pagination pagination.Meta `json:"pagination"`
	// Summary membawa angka agregat opsional sebagai key sibling pagination
	// (mis. total/done porsi di papan giliran). Kosong → key hilang, sehingga
	// endpoint berpaginasi lain tak berubah.
	Summary any `json:"summary,omitempty"`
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
	logErrorWithCaller(context.Background(), appErr, err)

	message := appErr.Message
	if !appErr.CustomMessage {
		// The Language middleware mirrors the request locale here, so every
		// handler gets a localised sentinel message without threading the
		// request through its error path.
		locale := i18n.Resolve(w.Header().Get("Content-Language"))
		message = i18n.Error(locale, appErr.Code, appErr.Message)
	}

	JSON(w, appErr.HTTPStatus, errorBody{
		Code:    appErr.Code,
		Message: message,
		Data:    appErr.Data,
	})
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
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

func Paginated(w http.ResponseWriter, status int, data any, meta pagination.Meta) {
	JSON(w, status, PaginatedResponse{
		Code:       strconv.Itoa(status),
		Message:    "success",
		Data:       data,
		Pagination: meta,
	})
}

// PaginatedWithSummary sama seperti Paginated, tetapi menambahkan key sibling
// `summary` berisi angka agregat (mis. total/done porsi papan giliran). Dipakai
// endpoint yang butuh ringkasan lintas-halaman; endpoint lain tetap memakai
// Paginated sehingga tak membawa key ini.
func PaginatedWithSummary(w http.ResponseWriter, status int, data any, meta pagination.Meta, summary any) {
	JSON(w, status, PaginatedResponse{
		Code:       strconv.Itoa(status),
		Message:    "success",
		Data:       data,
		Pagination: meta,
		Summary:    summary,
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

func logErrorWithCaller(ctx context.Context, appErr *apperror.Error, rawErr error) {
	level := slog.LevelWarn
	msg := "http client error"
	if appErr.HTTPStatus >= 500 {
		level = slog.LevelError
		msg = "http request error"
	}

	logger := slog.Default()
	if !logger.Enabled(ctx, level) {
		return
	}

	pc, funcName := findCallerInfo()
	record := slog.NewRecord(time.Now(), level, msg, pc)
	record.Add(
		slog.Int("status", appErr.HTTPStatus),
		slog.String("code", appErr.Code),
		slog.String("message", appErr.Message),
		slog.String("caller", funcName),
		slog.Any("error", rawErr),
	)

	_ = logger.Handler().Handle(ctx, record)
}

func findCallerInfo() (uintptr, string) {
	var pcs [16]uintptr
	n := runtime.Callers(3, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])

	for {
		frame, more := frames.Next()
		if !strings.Contains(frame.File, "pkg/httpresponse") {
			return frame.PC, frame.Function
		}
		if !more {
			break
		}
	}

	return 0, ""
}
