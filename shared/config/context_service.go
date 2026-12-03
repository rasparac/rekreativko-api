package config

import (
	"strings"
	"time"
)

type (
	IdentityServiceConfig struct {
		URL     string        `envconfig:"IDENTITY_SERVICE_URL" default:"http://localhost:8081"`
		Timeout time.Duration `envconfig:"IDENTITY_SERVICE_TIMEOUT" default:"30s"`
		Version string        `envconfig:"IDENTITY_SERVICE_VERSION" default:"1.0.0"`

		// A deleted account is erased (email, phone and password removed,
		// identity.account.erased raised) ErasureGrace after the deletion; 0
		// erases it on the next run. The erase job runs every ErasureInterval
		// (0 turns it off), ErasureBatch accounts per transaction.
		ErasureGrace    time.Duration `envconfig:"ACCOUNT_ERASURE_GRACE" default:"720h"`
		ErasureInterval time.Duration `envconfig:"ACCOUNT_ERASURE_INTERVAL" default:"1h"`
		ErasureBatch    int           `envconfig:"ACCOUNT_ERASURE_BATCH" default:"100"`

		// ErasureContexts are the bounded contexts that erase their own data
		// on identity.account.erased and confirm it with
		// <context>.account.erased (comma separated). An erasure some of them
		// have not confirmed ErasureIncompleteAfter after it started is
		// counted in identity_account_erasures_incomplete.
		ErasureContexts        string        `envconfig:"ACCOUNT_ERASURE_CONTEXTS" default:"account_profile,activity,notifications"`
		ErasureIncompleteAfter time.Duration `envconfig:"ACCOUNT_ERASURE_INCOMPLETE_AFTER" default:"168h"`
	}

	AccountProfileServiceConfig struct {
		URL     string        `envconfig:"ACCOUNT_PROFILE_SERVICE_URL" default:"http://localhost:8082"`
		Timeout time.Duration `envconfig:"ACCOUNT_PROFILE_SERVICE_TIMEOUT" default:"30s"`
		Version string        `envconfig:"ACCOUNT_PROFILE_SERVICE_VERSION" default:"1.0.0"`
	}

	ActivityServiceConfig struct {
		URL     string        `envconfig:"ACTIVITY_SERVICE_URL" default:"http://localhost:8084"`
		Timeout time.Duration `envconfig:"ACTIVITY_SERVICE_TIMEOUT" default:"30s"`
		Version string        `envconfig:"ACTIVITY_SERVICE_VERSION" default:"1.0.0"`

		// SessionExpiryInterval is how often the activity service completes
		// sessions whose end has passed (end time, or start + 3h without one).
		SessionExpiryInterval time.Duration `envconfig:"ACTIVITY_SESSION_EXPIRY_INTERVAL" default:"5m"`
	}

	NotificationsServiceConfig struct {
		URL     string        `envconfig:"NOTIFICATIONS_SERVICE_URL" default:"http://localhost:8083"`
		Timeout time.Duration `envconfig:"NOTIFICATIONS_SERVICE_TIMEOUT" default:"30s"`
		Version string        `envconfig:"NOTIFICATIONS_SERVICE_VERSION" default:"1.0.0"`

		// Retention keeps the feed small enough to list without pagination:
		// read notifications are deleted RetentionRead after they were created,
		// every notification after RetentionAll. The sweep runs every RetentionInterval.
		RetentionRead     time.Duration `envconfig:"NOTIFICATIONS_RETENTION_READ" default:"720h"`
		RetentionAll      time.Duration `envconfig:"NOTIFICATIONS_RETENTION_ALL" default:"2160h"`
		RetentionInterval time.Duration `envconfig:"NOTIFICATIONS_RETENTION_INTERVAL" default:"1h"`

		// ResendAPIKey sends email through Resend (a sending-only key restricted
		// to the domain). Empty: dev mode logs emails instead, and every other
		// environment refuses to start. EmailFrom is the sender, on a domain
		// verified in Resend ("Rekreativko <no-reply@mail.example.com>"); before
		// that, "Rekreativko <onboarding@resend.dev>" delivers only to the
		// Resend account owner's own address.
		ResendAPIKey string `envconfig:"RESEND_API_KEY"`
		EmailFrom    string `envconfig:"EMAIL_FROM"`

		// WelcomeEmailEnabled turns the welcome email sent when an address is
		// verified on or off; verification and password codes are unaffected.
		// Switch it off while the email plan is small (Resend free tier).
		WelcomeEmailEnabled bool `envconfig:"WELCOME_EMAIL_ENABLED" default:"true"`

		// PasswordChangedEmailEnabled turns the "your password was changed" email, sent after change-password or
		// reset-password, on or off; the reset and verification codes are unaffected, and so is the SMS for a phone
		// account. Off by default: it spends the email plan (Resend free tier). It is also a security alert, which
		// tells the real owner when someone else changed the password, so switch it on where the plan allows.
		PasswordChangedEmailEnabled bool `envconfig:"PASSWORD_CHANGED_EMAIL_ENABLED" default:"false"`
	}

	LocationServiceConfig struct {
		URL     string        `envconfig:"LOCATION_SERVICE_URL" default:"http://localhost:8085"`
		Timeout time.Duration `envconfig:"LOCATION_SERVICE_TIMEOUT" default:"30s"`
		Version string        `envconfig:"LOCATION_SERVICE_VERSION" default:"1.0.0"`
	}
)

// GetErasureContexts returns the configured erasure contexts, trimmed, without
// empty or repeated entries.
func (ic *IdentityServiceConfig) GetErasureContexts() []string {
	var (
		contexts = make([]string, 0)
		seen     = make(map[string]struct{})
	)
	for _, context := range strings.Split(ic.ErasureContexts, ",") {
		context = strings.TrimSpace(context)
		if _, ok := seen[context]; context == "" || ok {
			continue
		}
		seen[context] = struct{}{}
		contexts = append(contexts, context)
	}
	return contexts
}
