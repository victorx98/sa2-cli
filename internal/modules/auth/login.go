package auth

import (
	"context"

	"github.com/victorx98/sa2-cli/internal/platform/api"
)

func login(ctx context.Context, c api.Client, origin, email string, password []byte) (api.Result, error) {
	return c.Exchange(ctx, origin+"/api/auth/login", struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}{Email: email, Password: string(password)})
}

func feishuLogin(ctx context.Context, c api.Client, origin, code, redirectURL string) (api.Result, error) {
	return c.Exchange(ctx, origin+"/api/auth/feishu/login", struct {
		TempAuthCode string `json:"tempAuthCode"`
		RedirectURL  string `json:"redirectUrl"`
	}{TempAuthCode: code, RedirectURL: redirectURL})
}
