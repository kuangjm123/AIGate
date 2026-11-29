package httpx

// 稳定错误码，见 DESIGN.md §9.4。新增码只追加，不改已有值。
const (
	CodeAuthFailure           = "auth_failure"
	CodeModelNotFound         = "model_not_found"
	CodeQuotaExceeded         = "quota_exceeded"
	CodeRateLimited           = "rate_limited"
	CodeUnsupportedConversion = "unsupported_conversion"
	CodeProviderUnavailable   = "provider_unavailable"
	CodeConfigDrift           = "config_drift"
	CodeInvalidRequest        = "invalid_request"
	CodeInvalidCredentials    = "invalid_credentials"
	CodeInvalidToken          = "invalid_token"
	CodeInvalidRefreshToken   = "invalid_refresh_token"
	CodeForbidden             = "forbidden"
	CodeNotFound              = "not_found"
	CodeConflict              = "conflict"
	CodeLastOwner             = "last_owner"
	CodeInvitationInvalid     = "invitation_invalid"
	CodeEmailNotVerified      = "email_not_verified"
	CodeConsoleForbidden      = "console_forbidden"
	CodeEmailTaken            = "email_taken"
	CodeWeakPassword          = "weak_password"
	CodeNotImplemented        = "not_implemented"
	CodeInternal              = "internal_error"
)
