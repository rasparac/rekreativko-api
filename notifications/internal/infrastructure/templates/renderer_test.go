package templates

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/rasparac/rekreativko-api/notifications/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderer_Render(t *testing.T) {
	r, err := NewRenderer()
	require.NoError(t, err)

	t.Run("verification email carries the code", func(t *testing.T) {
		got, err := r.Render(domain.Message{
			Kind:    domain.MessageVerificationCode,
			Channel: domain.ChannelEmail,
			Data:    map[string]string{"code": "482913"},
		})
		require.NoError(t, err)
		assert.Equal(t, "Rekreativ verification code", got.Subject)
		assert.Contains(t, got.Body, "Your verification code is: 482913")
	})

	t.Run("verification sms has no subject", func(t *testing.T) {
		got, err := r.Render(domain.Message{
			Kind:    domain.MessageVerificationCode,
			Channel: domain.ChannelSMS,
			Data:    map[string]string{"code": "482913"},
		})
		require.NoError(t, err)
		assert.Empty(t, got.Subject)
		assert.Equal(t, "Your Rekreativ verification code is: 482913", got.Body)
	})

	t.Run("every kind and channel the service sends has a template", func(t *testing.T) {
		for _, tc := range []struct {
			kind    domain.MessageKind
			channel domain.Channel
		}{
			{domain.MessageVerificationCode, domain.ChannelEmail},
			{domain.MessageVerificationCode, domain.ChannelSMS},
			{domain.MessageWelcome, domain.ChannelEmail},
			{domain.MessagePasswordChanged, domain.ChannelEmail},
			{domain.MessagePasswordChanged, domain.ChannelSMS},
			{domain.MessagePasswordReset, domain.ChannelEmail},
			{domain.MessagePasswordReset, domain.ChannelSMS},
		} {
			got, err := r.Render(domain.Message{
				Kind: tc.kind, Channel: tc.channel,
				Data: map[string]string{"code": "1"},
			})
			require.NoError(t, err, "%s/%s", tc.kind, tc.channel)
			assert.NotEmpty(t, got.Body)
			if tc.channel == domain.ChannelEmail {
				assert.NotEmpty(t, got.Subject)
			}
		}
	})

	t.Run("every template's kind says whether it respects the user's settings", func(t *testing.T) {
		// a new message must decide: always sent, or skipped when the user turned
		// its channel off (domain.settingsPolicies)
		require.NoError(t, fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			kind, _, _ := strings.Cut(d.Name(), ".")
			_, ok := domain.MessageKind(kind).SettingsPolicy()
			assert.True(t, ok, "%s: add its kind to domain.settingsPolicies", path)
			return nil
		}))
	})

	t.Run("no template uses the old product name", func(t *testing.T) {
		// The product is Rekreativ. A new template copied from an old one must not bring "Rekreativko" back
		// into what a person reads.
		require.NoError(t, fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			content, readErr := files.ReadFile(path)
			require.NoError(t, readErr)
			assert.NotContains(t, strings.ToLower(string(content)), "rekreativko", path)
			return nil
		}))
	})

	t.Run("an unknown locale falls back to the default", func(t *testing.T) {
		got, err := r.Render(domain.Message{
			Kind: domain.MessageWelcome, Channel: domain.ChannelEmail, Locale: "xx",
		})
		require.NoError(t, err)
		assert.Equal(t, "Welcome to Rekreativ!", got.Subject)
	})

	t.Run("a missing template is an error", func(t *testing.T) {
		_, err := r.Render(domain.Message{Kind: domain.MessageWelcome, Channel: domain.ChannelSMS})
		assert.Error(t, err)
	})

	t.Run("a missing value is an error, not an empty string", func(t *testing.T) {
		_, err := r.Render(domain.Message{Kind: domain.MessageVerificationCode, Channel: domain.ChannelSMS})
		assert.Error(t, err)
	})
}
