//go:build unit

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoginTurnstileScope(t *testing.T) {
	ctx := context.Background()
	const client = "192.0.2.17"
	values := map[string]string{SettingKeyTurnstileEnabled: "true", SettingKeyTurnstileSecretKey: "test", SettingKeyTurnstileLoginAllowlist: `["192.0.2.17"]`}
	repo := &settingRepoStub{values: values}
	spy := &turnstileVerifierSpy{}
	svc := newAuthServiceForCaptchaRepoTest(repo, true, spy, &tencentCaptchaVerifierStub{})
	require.NoError(t, svc.VerifyLoginCaptcha(ctx, CaptchaProof{TurnstileToken: "unused"}, client, client))
	require.Zero(t, spy.called)
	require.Equal(t, 1, repo.getMultipleCalls)
	require.ErrorIs(t, svc.VerifyCaptchaForRegister(ctx, CaptchaProof{}, client, ""), ErrTurnstileVerificationFailed)
	require.ErrorIs(t, svc.VerifyCaptcha(ctx, CaptchaProof{}, client), ErrTurnstileVerificationFailed)
	require.NoError(t, svc.VerifyLoginCaptcha(ctx, CaptchaProof{TurnstileToken: "verify"}, client, "192.0.2.18"))
	require.Equal(t, 1, spy.called)
	require.Equal(t, "verify", spy.lastToken)
	required, err := svc.LoginTurnstileRequired(ctx, client)
	require.NoError(t, err)
	require.False(t, required)
	for _, raw := range []string{"", "[]", "null", "{", `["192.0.2.17","bad"]`, `["::/0"]`} {
		values[SettingKeyTurnstileLoginAllowlist] = raw
		require.ErrorIs(t, svc.VerifyLoginCaptcha(ctx, CaptchaProof{}, client, client), ErrTurnstileVerificationFailed)
	}
	values[SettingKeyTurnstileLoginAllowlist] = `["192.0.2.17"]`
	values[SettingKeyTurnstileSecretKey] = ""
	require.ErrorIs(t, svc.VerifyLoginCaptcha(ctx, CaptchaProof{}, client, client), ErrTurnstileNotConfigured)
	values[SettingKeyTencentCaptchaEnabled] = "true"
	require.ErrorIs(t, svc.VerifyLoginCaptcha(ctx, CaptchaProof{}, client, client), ErrCaptchaProviderConflict)
	values[SettingKeyTurnstileEnabled] = "false"
	require.ErrorIs(t, svc.VerifyLoginCaptcha(ctx, CaptchaProof{}, client, client), ErrTencentCaptchaNotConfigured)
	repo.err = errors.New("unavailable")
	require.ErrorIs(t, svc.VerifyLoginCaptcha(ctx, CaptchaProof{}, client, client), ErrServiceUnavailable)
	required, err = svc.LoginTurnstileRequired(ctx, client)
	require.ErrorIs(t, err, ErrServiceUnavailable)
	require.True(t, required)
}
