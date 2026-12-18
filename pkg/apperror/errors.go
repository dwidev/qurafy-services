package apperror

import (
	"errors"
	"fmt"
)

type Error struct {
	Code       string
	Message    string
	HTTPStatus int
	// CustomMessage marks a message built for one request (WithMessage). The
	// central responder translates by code only when this is false, so a
	// specific message is never replaced by the code's generic wording.
	CustomMessage bool
	// Data carries optional machine-readable context for the client, e.g.
	// `nextAvailableAt` on a quota error. It is nil for most errors.
	Data map[string]any
}

func (e *Error) Error() string { return e.Message }

func (e *Error) Unwrap() error { return nil }

func New(code, message string, status int) *Error {
	return &Error{Code: code, Message: message, HTTPStatus: status}
}

var (
	ErrInvalidRequest      = New("INVALID_REQUEST", "request is invalid", 400)
	ErrGoogleTokenRequired = New("INVALID_GOOGLE_TOKEN", "Google ID token is required", 400)
	ErrGoogleTokenInvalid  = New("INVALID_GOOGLE_TOKEN", "Google ID token is invalid", 401)
	ErrGoogleTokenExpired  = New("EXPIRED_GOOGLE_TOKEN", "Google ID token has expired", 401)
	ErrAccessTokenRequired = New("UNAUTHORIZED", "Bearer token is required", 401)
	ErrAccessTokenInvalid  = New("INVALID_ACCESS_TOKEN", "access token is invalid", 401)
	ErrAccessTokenExpired  = New("EXPIRED_ACCESS_TOKEN", "access token has expired", 401)
	ErrInvalidCredentials  = New("INVALID_CREDENTIALS", "invalid credentials", 401)
	ErrInvalidRefreshToken = New("INVALID_REFRESH_TOKEN", "refresh token is invalid", 401)
	ErrUnauthorized        = New("UNAUTHORIZED", "authentication is required", 401)
	ErrTokenRevoked        = New("TOKEN_REVOKED", "access token has been revoked", 401)
	ErrUserMismatch        = New("TOKEN_USER_MISMATCH", "token does not belong to the authenticated user", 403)
	ErrLogoutFailed        = New("LOGOUT_FAILED", "could not logout", 500)
	ErrAccountDeleteFailed = New("ACCOUNT_DELETE_FAILED", "could not delete account", 500)
	ErrInternal            = New("INTERNAL_SERVER_ERROR", "internal server error", 500)
	ErrDatabaseUnavailable = New("DATABASE_UNAVAILABLE", "database is unavailable", 503)
	ErrRedisUnavailable    = New("REDIS_UNAVAILABLE", "redis is unavailable", 503)

	ErrReminderKindInvalid               = New("REMINDER_KIND_INVALID", "reminder kind is not recognised", 400)
	ErrReminderSendHourInvalid           = New("REMINDER_SEND_HOUR_INVALID", "sendHour must be a whole hour between 0 and 23", 400)
	ErrReminderBehindHourInvalid         = New("REMINDER_BEHIND_HOUR_INVALID", "behindSendHour must be a whole hour between 0 and 23 and later than sendHour", 400)
	ErrReminderTimezoneInvalid           = New("REMINDER_TIMEZONE_INVALID", "timezone must be a valid IANA name", 400)
	ErrReminderQuietHoursInvalid         = New("REMINDER_QUIET_HOURS_INVALID", "quiet hours are invalid", 400)
	ErrReminderQuietHoursTooLong         = New("REMINDER_QUIET_HOURS_TOO_LONG", "quiet hours must leave at least 4 hours free each day", 422)
	ErrReminderSendHourConflict          = New("REMINDER_SEND_HOUR_CONFLICTS_QUIET_HOURS", "sendHour falls inside quiet hours with no allowed time within 2 hours", 422)
	ErrReminderTierRequired              = New("REMINDER_TIER_REQUIRED", "this reminder requires Qurafy Pro", 422)
	ErrReminderDailyLimitExceeded        = New("REMINDER_DAILY_LIMIT_EXCEEDED", "reminder limit for this package is exceeded", 422)
	ErrReminderDeviceLimitExceeded       = New("REMINDER_DEVICE_LIMIT_EXCEEDED", "device limit reached", 422)
	ErrReminderPlanRequired              = New("REMINDER_PLAN_REQUIRED", "a khatam plan is required before reminders can be enabled", 409)
	ErrReminderCustomSendHourProRequired = New("REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED", "custom reminder send hour requires Qurafy Pro", 422)
	ErrArchiveExportProRequired          = New("ARCHIVE_EXPORT_PRO_REQUIRED", "exporting khatam archive CSV requires Qurafy Pro", 422)
	ErrArchiveShareProRequired           = New("ARCHIVE_SHARE_PRO_REQUIRED", "sharing khatam archive summary requires Qurafy Pro", 422)
	ErrAnalyticsProRequired              = New("ANALYTICS_PRO_REQUIRED", "historical analytics requires Qurafy Pro", 422)
	ErrWeeklyRecapProRequired            = New("WEEKLY_RECAP_PRO_REQUIRED", "weekly recap requires Qurafy Pro", 422)
	ErrMushafThemeProRequired            = New("MUSHAF_THEME_PRO_REQUIRED", "this mushaf theme requires Qurafy Pro", 422)

	// Khatam Groups (Khatam Bareng). Kode diselaraskan dengan mapping error UI
	// mobile (docs/features/khatam-group.md §7). Sentinel legacy di bawah
	// (ErrGroupKhatamHostProRequired, ErrGroupMemberLimitExceeded,
	// ErrGroupInvitationExpired, ErrGroupInvitationInvalid) TIDAK dipakai lagi
	// dan digantikan kode-kode ini; disimpan demi kompatibilitas.
	ErrGroupNotFound       = New("GROUP_NOT_FOUND", "group not found", 404)
	ErrGroupNotMember      = New("GROUP_NOT_MEMBER", "you are not a member of this group", 403)
	ErrGroupHostOnly       = New("GROUP_HOST_ONLY", "only the host can perform this action", 403)
	ErrNotGroupParticipant = New("NOT_GROUP_PARTICIPANT", "this group is not part of your history", 403)
	ErrGroupAlreadyStarted = New("GROUP_ALREADY_STARTED", "group has already started", 409)
	// ErrGroupNotActive: grup sudah completed/archived. Aksi tulis dan keluar
	// grup hanya berlaku selama grup masih aktif (D3/D4).
	ErrGroupNotActive         = New("GROUP_NOT_ACTIVE", "group is no longer active", 409)
	ErrGroupNotArchived       = New("GROUP_NOT_ARCHIVED", "group is not archived", 409)
	ErrGroupNameRequired      = New("GROUP_NAME_REQUIRED", "group name is required", 422)
	ErrGroupTargetDateInvalid = New("GROUP_TARGET_DATE_INVALID", "target date must be in the future", 422)
	// ErrGroupStartDateInvalid: startDate yang dipilih di masa lampau, atau tidak
	// lebih awal dari targetDate.
	ErrGroupStartDateInvalid = New("GROUP_START_DATE_INVALID", "start date must be today or later and before the target date", 422)
	// ErrGroupStartLocked: grup dijadwalkan mulai otomatis pada startDate yang
	// masih di depan, jadi host tak boleh memulai manual — kecuali mengirim
	// `startNow:true` untuk membatalkan jadwal itu (§6.5).
	ErrGroupStartLocked     = New("GROUP_START_LOCKED", "group is scheduled to start at a future date; send startNow:true to start it now", 409)
	ErrGroupModeUnsupported = New("GROUP_MODE_UNSUPPORTED", "only the estafet mode is supported", 422)
	// ErrGroupTimezoneInvalid: timezone wajib nama IANA (mis. "Asia/Jakarta").
	// Singkatan seperti "WIB"/"WIT" atau offset "GMT+7" ditolak — dulu diterima
	// lalu DIAM-DIAM jadi UTC, menggeser seluruh jadwal grup tanpa peringatan.
	ErrGroupTimezoneInvalid = New("GROUP_TIMEZONE_INVALID", "timezone must be an IANA name such as Asia/Jakarta", 422)
	// ErrGroupRangeInvalid: titik mulai bacaan grup di luar batas — juz maks 29,
	// surah maks 78 (An-Naba), atau kedua field diisi bersamaan.
	ErrGroupRangeInvalid      = New("GROUP_RANGE_INVALID", "reading range start is invalid", 422)
	ErrGroupEmpty             = New("GROUP_EMPTY", "a group needs at least one member before it can start", 422)
	ErrGroupHostLimitExceeded = New("GROUP_HOST_LIMIT_EXCEEDED", "your package limits how many groups you can host", 422)
	ErrGroupFull              = New("GROUP_FULL", "group has reached its member capacity", 409)
	ErrInviteCodeNotFound     = New("INVITE_CODE_NOT_FOUND", "invitation code is invalid or has expired", 404)
	ErrInviteClosed           = New("INVITE_CLOSED", "invitations for this group are closed", 409)
	ErrInviteWindowExpired    = New("INVITE_WINDOW_EXPIRED", "the join window for this group has expired", 409)
	// ErrInvitationNotFound: tak ada undangan pending untuk pemanggil di grup
	// itu (belum pernah diundang, sudah diterima/ditolak, atau kedaluwarsa).
	ErrInvitationNotFound    = New("INVITATION_NOT_FOUND", "no pending invitation for this group", 404)
	ErrAlreadyInActiveGroup  = New("ALREADY_IN_ACTIVE_GROUP", "you are already an active member of another group", 409)
	ErrPauseQuotaExceeded    = New("PAUSE_QUOTA_EXCEEDED", "pausing your personal plan would exceed your package's pause quota", 422)
	ErrInviteAlreadyClosed   = New("INVITE_ALREADY_CLOSED", "invitations are already closed", 409)
	ErrRelaySlotAlreadyTaken = New("RELAY_SLOT_ALREADY_TAKEN", "this portion has already been taken", 409)
	ErrRelaySlotNotOpen      = New("RELAY_SLOT_NOT_OPEN", "this portion is not open for relay", 409)
	ErrRelaySlotNotFound     = New("RELAY_SLOT_NOT_FOUND", "portion not found", 404)
	// ErrNotYourSlot: pemanggil mencoba mencatat sesi pada porsi milik anggota
	// lain. Sesi baca grup hanya boleh ditulis pemegang porsinya.
	ErrNotYourSlot = New("NOT_YOUR_SLOT", "this portion belongs to another member", 403) // ErrRelaySlotAlreadyDone: porsi sudah tuntas; tak ada ayat tersisa untuk
	// dicatat. Klien sebaiknya memuat ulang papan.
	ErrRelaySlotAlreadyDone = New("RELAY_SLOT_ALREADY_DONE", "this portion is already complete", 409)
	// ErrGroupNotStarted: grup masih di ruang tunggu (isStarted:false), belum ada
	// porsi untuk dibaca.
	ErrGroupNotStarted = New("GROUP_NOT_STARTED", "group has not started yet", 409)
	// ErrMaxSessionsExceeded: terlalu banyak sesi pada satu porsi.
	ErrMaxSessionsExceeded = New("GROUP_MAX_SESSIONS_EXCEEDED", "maximum reading sessions reached for this portion", 422)
	// ErrGroupMembersPending: masih ada anggota yang diundang tapi belum menekan
	// Terima (ACC) saat host memulai grup. Data memuat daftar `pendingMembers`.
	// Host dapat mengulang dengan force=true untuk menjatuhkan (hapus permanen)
	// mereka lalu tetap memulai.
	ErrGroupMembersPending = New("GROUP_MEMBERS_PENDING", "some invited members have not accepted yet", 409)
	// ErrRelaySlotRangeUnavailable: porsi ada dan boleh dibaca pemanggil, tapi
	// rentang ayatnya belum terisi (grup belum mulai / porsi belum dibagi), jadi
	// tak ada ayat yang bisa disajikan. Dibedakan dari 404 supaya klien bisa
	// menampilkan "belum waktunya" alih-alih "tidak ditemukan".
	ErrRelaySlotRangeUnavailable = New("RELAY_SLOT_RANGE_UNAVAILABLE", "this portion has no verse range yet", 409)

	// Deprecated legacy group sentinels, superseded by the codes above.
	ErrGroupKhatamHostProRequired = New("GROUP_KHATAM_HOST_PRO_REQUIRED", "hosting a khatam group requires Qurafy Pro", 422)
	ErrGroupMemberLimitExceeded   = New("GROUP_MEMBER_LIMIT_EXCEEDED", "group has reached maximum capacity of 50 members", 422)
	ErrGroupInvitationExpired     = New("GROUP_INVITATION_EXPIRED", "invitation token has expired or been revoked", 410)
	ErrGroupInvitationInvalid     = New("GROUP_INVITATION_INVALID", "invitation token is invalid", 404)

	// Habit Tracker (docs/features/habit.md). Prayer needs no not-found code:
	// the catalogue is fixed, so an unknown prayer key is an invalid request.
	ErrHabitNotFound        = New("HABIT_NOT_FOUND", "habit not found", 404)
	ErrHabitDerivedReadOnly = New("HABIT_DERIVED_READ_ONLY", "derived habit can only be archived or pinned", 422)
	ErrHabitDuplicate       = New("HABIT_DUPLICATE", "habit already exists", 422)

	// Inspiration catalogue. The catalog is embedded; an unknown slug is a
	// client asking for a card that does not exist.
	ErrInspirationCategoryNotFound = New("INSPIRATION_CATEGORY_NOT_FOUND", "inspiration category not found", 404)

	// Notification centre. There is deliberately no NOTIFICATION_NOT_FOUND:
	// mark-read answers 204 unconditionally so the endpoint cannot be used to
	// probe for another reader's notification ids.
	ErrNotificationCategoryInvalid = New("NOTIFICATION_CATEGORY_INVALID", "notification category is not recognised", 400)

	// Tafsir. Sumber yang tidak dikenal ditolak sebelum menyentuh jaringan;
	// sumber luar yang tidak punya tafsir untuk ayat tertentu bukan error server.
	ErrTafsirSourceInvalid = New("TAFSIR_SOURCE_INVALID", "tafsir source is not recognised", 400)
	ErrTafsirNotFound      = New("TAFSIR_NOT_FOUND", "tafsir is not available for this verse", 404)

	// Calendar.
	ErrInvalidDateRange     = New("INVALID_DATE_RANGE", "date range is invalid", 400)
	ErrCalendarRangeTooWide = New("CALENDAR_RANGE_TOO_WIDE", "calendar range must not exceed 42 days", 400)

	// Audio player (full-surah murottal). A reciter that exists but has no
	// chapter audio is not an error; only an unknown reciter is.
	ErrReciterNotFound    = New("RECITER_NOT_FOUND", "reciter not found", 404)
	ErrAudioTrackNotFound = New("AUDIO_TRACK_NOT_FOUND", "audio track not found", 404)
	// ErrAyahAudioNotAvailable: qari ini hanya punya audio full-surah, jadi
	// permintaan audio per ayat ditolak alih-alih memutar suara qari lain.
	ErrAyahAudioNotAvailable = New("AYAH_AUDIO_NOT_AVAILABLE", "per-ayah audio is not available for this reciter", 404)

	// Subscription. A webhook that fails its signature check is rejected before
	// it can touch an entitlement.
	ErrSignatureInvalid         = New("SIGNATURE_INVALID", "notification signature is invalid", 401)
	ErrSubscriptionGrantInvalid = New("SUBSCRIPTION_GRANT_INVALID", "grant request is invalid", 400)

	// In-app purchase verification. The verdict of a client receipt check:
	// a rejected receipt (422) is the reader's payload being wrong; an
	// unavailable store (503) is the server's problem, not theirs.
	ErrPurchaseReceiptInvalid = New("PURCHASE_RECEIPT_INVALID", "purchase receipt could not be verified", 422)
	ErrPurchaseProductUnknown = New("PURCHASE_PRODUCT_UNKNOWN", "purchase product is not recognised", 422)
	// ErrPurchaseAlreadyLinked refuses to move a store purchase to another
	// account: the entitlement stays with the reader who bought it.
	ErrPurchaseAlreadyLinked       = New("PURCHASE_ALREADY_LINKED", "purchase is already linked to another account", 409)
	ErrPurchaseAccountMismatch     = New("PURCHASE_ACCOUNT_MISMATCH", "purchase belongs to a different account", 409)
	ErrPurchaseProviderUnavailable = New("PURCHASE_PROVIDER_UNAVAILABLE", "purchase provider is not available", 503)
)

func WithMessage(base *Error, message string) *Error {
	return &Error{Code: base.Code, Message: message, HTTPStatus: base.HTTPStatus, CustomMessage: true, Data: base.Data}
}

func WithData(base *Error, data map[string]any) *Error {
	return &Error{Code: base.Code, Message: base.Message, HTTPStatus: base.HTTPStatus, Data: data}
}

func As(err error) *Error {
	if err == nil {
		return nil
	}

	if appErr, ok := errors.AsType[*Error](err); ok {
		return appErr
	}

	return ErrInternal
}

func Wrap(base *Error, err error) error {
	if err == nil {
		return base
	}
	return fmt.Errorf("%w: %v", base, err)
}
