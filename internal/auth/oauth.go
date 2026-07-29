package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// OAuthUserInfo é o perfil normalizado devolvido por qualquer provedor,
// independente das particularidades de cada API (Google usa OpenID
// Connect; Twitch usa a Helix API com header Client-Id próprio).
type OAuthUserInfo struct {
	Email     string
	Nome      string
	AvatarURL string
}

// Provider abstrai um provedor OAuth2 (login social). Handlers HTTP
// dependem só desta interface, nunca de GoogleProvider/TwitchProvider
// diretamente — assim adicionar um terceiro provedor no futuro não muda
// nada em internal/handlers.
type Provider interface {
	AuthCodeURL(state string) string
	TrocarCodigo(ctx context.Context, code string) (*OAuthUserInfo, error)
}

// ---- Google -------------------------------------------------------------

type GoogleProvider struct {
	config *oauth2.Config
}

func NewGoogleProvider(clientID, clientSecret, redirectURL string) *GoogleProvider {
	return &GoogleProvider{config: &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirectURL,
		Scopes:       []string{"openid", "email", "profile"},
		Endpoint:     google.Endpoint,
	}}
}

func (p *GoogleProvider) AuthCodeURL(state string) string {
	return p.config.AuthCodeURL(state, oauth2.AccessTypeOnline)
}

func (p *GoogleProvider) TrocarCodigo(ctx context.Context, code string) (*OAuthUserInfo, error) {
	token, err := p.config.Exchange(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("oauth google: falha ao trocar código: %w", err)
	}

	resp, err := p.config.Client(ctx, token).Get("https://www.googleapis.com/oauth2/v3/userinfo")
	if err != nil {
		return nil, fmt.Errorf("oauth google: falha ao buscar perfil: %w", err)
	}
	defer resp.Body.Close()

	var perfil struct {
		Email   string `json:"email"`
		Name    string `json:"name"`
		Picture string `json:"picture"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&perfil); err != nil {
		return nil, fmt.Errorf("oauth google: resposta inesperada: %w", err)
	}
	if perfil.Email == "" {
		return nil, fmt.Errorf("oauth google: perfil sem email")
	}

	return &OAuthUserInfo{Email: perfil.Email, Nome: perfil.Name, AvatarURL: perfil.Picture}, nil
}

// ---- Twitch --------------------------------------------------------------

type TwitchProvider struct {
	config   *oauth2.Config
	clientID string
}

func NewTwitchProvider(clientID, clientSecret, redirectURL string) *TwitchProvider {
	return &TwitchProvider{
		clientID: clientID,
		config: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Scopes:       []string{"user:read:email"},
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://id.twitch.tv/oauth2/authorize",
				TokenURL: "https://id.twitch.tv/oauth2/token",
			},
		},
	}
}

func (p *TwitchProvider) AuthCodeURL(state string) string {
	return p.config.AuthCodeURL(state, oauth2.AccessTypeOnline)
}

func (p *TwitchProvider) TrocarCodigo(ctx context.Context, code string) (*OAuthUserInfo, error) {
	token, err := p.config.Exchange(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("oauth twitch: falha ao trocar código: %w", err)
	}

	// A Helix API (diferente da do Google) exige o header Client-Id em
	// toda chamada autenticada, além do Bearer token — por isso o
	// GET é montado manualmente em vez de usar p.config.Client(ctx, token).Get(...).
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.twitch.tv/helix/users", nil)
	if err != nil {
		return nil, fmt.Errorf("oauth twitch: falha ao montar requisição: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("Client-Id", p.clientID)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("oauth twitch: falha ao buscar perfil: %w", err)
	}
	defer resp.Body.Close()

	var corpo struct {
		Data []struct {
			Email           string `json:"email"`
			DisplayName     string `json:"display_name"`
			ProfileImageURL string `json:"profile_image_url"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&corpo); err != nil {
		return nil, fmt.Errorf("oauth twitch: resposta inesperada: %w", err)
	}
	if len(corpo.Data) == 0 || corpo.Data[0].Email == "" {
		return nil, fmt.Errorf("oauth twitch: perfil sem email (verifique o scope user:read:email)")
	}

	u := corpo.Data[0]
	return &OAuthUserInfo{Email: u.Email, Nome: u.DisplayName, AvatarURL: u.ProfileImageURL}, nil
}
