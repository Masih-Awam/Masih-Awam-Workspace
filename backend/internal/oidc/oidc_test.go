package oidc

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

type memRepo struct {
	users      map[string]*domain.User
	clients    map[string]*domain.Client
	sessions   map[string]*domain.Session
	codes      map[string]*domain.AuthCode
	refreshes  map[string]*domain.RefreshToken
	mcpTokens  map[string]*domain.MCPToken
	revokedFam []string
	keys       []domain.SigningKey

	errSigningKeys error
	errCreateKey   error
	errUserByEmail error
	errUserByID    error
	errClientByID  error
	errCreateSess  error
	errCreateCode  error
	errConsumeCode error
	errCreateRef   error
	errConsumeRef  error
}

func newMemRepo() *memRepo {
	return &memRepo{
		users:     map[string]*domain.User{},
		clients:   map[string]*domain.Client{},
		sessions:  map[string]*domain.Session{},
		codes:     map[string]*domain.AuthCode{},
		refreshes: map[string]*domain.RefreshToken{},
		mcpTokens: map[string]*domain.MCPToken{},
	}
}

func (m *memRepo) SigningKeys(context.Context) ([]domain.SigningKey, error) {
	if m.errSigningKeys != nil {
		return nil, m.errSigningKeys
	}
	return m.keys, nil
}

func (m *memRepo) ActiveMCPTokenByUser(_ context.Context, userID string, now time.Time) (*domain.MCPToken, error) {
	var best *domain.MCPToken
	for _, t := range m.mcpTokens {
		if t.UserID == userID && t.RevokedAt == nil && now.Before(t.ExpiresAt) {
			if best == nil || t.CreatedAt.After(best.CreatedAt) {
				best = t
			}
		}
	}
	if best == nil {
		return nil, domain.ErrNotFound
	}
	return best, nil
}

func (m *memRepo) ListActiveMCPTokensByUser(_ context.Context, userID string, now time.Time) ([]domain.MCPToken, error) {
	var out []domain.MCPToken
	for _, t := range m.mcpTokens {
		if t.UserID == userID && t.RevokedAt == nil && now.Before(t.ExpiresAt) {
			out = append(out, *t)
		}
	}
	return out, nil
}

func (m *memRepo) CreateMCPToken(_ context.Context, tok *domain.MCPToken) error {
	m.mcpTokens[tok.TokenHash] = tok
	return nil
}

func (m *memRepo) MCPTokenByHash(_ context.Context, hash string) (*domain.MCPToken, error) {
	tok, ok := m.mcpTokens[hash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return tok, nil
}

func (m *memRepo) RevokeUserMCPTokens(_ context.Context, userID string, now time.Time) (int64, error) {
	var count int64
	for _, t := range m.mcpTokens {
		if t.UserID == userID && t.RevokedAt == nil {
			ts := now
			t.RevokedAt = &ts
			count++
		}
	}
	return count, nil
}

func (m *memRepo) TouchMCPTokenLastUsed(_ context.Context, id string, now time.Time) error {
	for _, t := range m.mcpTokens {
		if t.ID == id {
			ts := now
			t.LastUsedAt = &ts
		}
	}
	return nil
}

func (m *memRepo) CreateSigningKey(_ context.Context, k *domain.SigningKey) error {
	if m.errCreateKey != nil {
		return m.errCreateKey
	}
	m.keys = append(m.keys, *k)
	return nil
}

func (m *memRepo) UserByEmail(_ context.Context, email string) (*domain.User, error) {
	if m.errUserByEmail != nil {
		return nil, m.errUserByEmail
	}
	for _, u := range m.users {
		if u.Email == email {
			return u, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (m *memRepo) UserByID(_ context.Context, id string) (*domain.User, error) {
	if m.errUserByID != nil {
		return nil, m.errUserByID
	}
	u, ok := m.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return u, nil
}

func (m *memRepo) CountUsers(context.Context) (int64, error) {
	return int64(len(m.users)), nil
}

func (m *memRepo) CreateInitialUser(_ context.Context, u *domain.User) error {
	if len(m.users) > 0 {
		return domain.ErrConflict
	}
	cp := *u
	m.users[u.ID] = &cp
	return nil
}

func (m *memRepo) ClientByID(_ context.Context, id string) (*domain.Client, error) {
	if m.errClientByID != nil {
		return nil, m.errClientByID
	}
	c, ok := m.clients[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return c, nil
}

func (m *memRepo) CreateSession(_ context.Context, s *domain.Session) error {
	if m.errCreateSess != nil {
		return m.errCreateSess
	}
	m.sessions[s.IDHash] = s
	return nil
}

func (m *memRepo) SessionByHash(_ context.Context, hash string) (*domain.Session, error) {
	s, ok := m.sessions[hash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return s, nil
}

func (m *memRepo) DeleteSession(_ context.Context, hash string) error {
	delete(m.sessions, hash)
	return nil
}

func (m *memRepo) UpdateUserPasswordHash(_ context.Context, email, hash string) error {
	for _, u := range m.users {
		if u.Email == email {
			u.PasswordHash = hash
			return nil
		}
	}
	return domain.ErrNotFound
}

func (m *memRepo) DeleteUserSessions(_ context.Context, userID string) error {
	for k, s := range m.sessions {
		if s.UserID == userID {
			delete(m.sessions, k)
		}
	}
	return nil
}

func (m *memRepo) CreateAuthCode(_ context.Context, c *domain.AuthCode) error {
	if m.errCreateCode != nil {
		return m.errCreateCode
	}
	cp := *c
	m.codes[c.CodeHash] = &cp
	return nil
}

func (m *memRepo) ConsumeAuthCode(_ context.Context, hash string) (*domain.AuthCode, error) {
	if m.errConsumeCode != nil {
		return nil, m.errConsumeCode
	}
	c, ok := m.codes[hash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	if c.Used {
		return nil, domain.ErrReused
	}
	c.Used = true
	cp := *c
	return &cp, nil
}

func (m *memRepo) CreateRefreshToken(_ context.Context, t *domain.RefreshToken) error {
	if m.errCreateRef != nil {
		return m.errCreateRef
	}
	cp := *t
	m.refreshes[t.TokenHash] = &cp
	return nil
}

func (m *memRepo) ConsumeRefreshToken(_ context.Context, hash string) (*domain.RefreshToken, error) {
	if m.errConsumeRef != nil {
		return nil, m.errConsumeRef
	}
	t, ok := m.refreshes[hash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	if t.Used {
		cp := *t
		return &cp, domain.ErrReused
	}
	t.Used = true
	cp := *t
	return &cp, nil
}

func (m *memRepo) RevokeFamily(_ context.Context, familyID string) error {
	m.revokedFam = append(m.revokedFam, familyID)
	for _, t := range m.refreshes {
		if t.FamilyID == familyID {
			t.Used = true
		}
	}
	return nil
}

func s256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func TestLoadKeysAndVerify(t *testing.T) {
	ctx := context.Background()
	repo := newMemRepo()
	repo.errSigningKeys = errors.New("db fail")
	if _, err := LoadKeys(ctx, repo); err == nil {
		t.Fatal("expected SigningKeys error")
	}

	repo.errSigningKeys = nil
	repo.errCreateKey = errors.New("write fail")
	if _, err := LoadKeys(ctx, repo); err == nil {
		t.Fatal("expected CreateSigningKey error")
	}

	repo.errCreateKey = nil
	k, err := LoadKeys(ctx, repo)
	if err != nil || len(repo.keys) != 1 {
		t.Fatalf("LoadKeys fresh failed: %v", err)
	}

	// Reload from stored active key
	k2, err := LoadKeys(ctx, repo)
	if err != nil || len(k2.JWKS().Keys) != 1 {
		t.Fatalf("LoadKeys reload failed: %v", err)
	}

	// Sign and verify paths
	tok, err := k.Sign(typIDToken, jwt.Claims{Issuer: "https://op.example", Subject: "u1"})
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	var got jwt.Claims
	if err := k.Verify(tok, typIDToken, &got); err != nil || got.Subject != "u1" {
		t.Fatalf("Verify failed: %v %+v", err, got)
	}
	if err := k.Verify("not.a.jwt", typIDToken, &got); err == nil {
		t.Fatal("malformed token must fail")
	}
	if err := k.Verify(tok, typAccessToken, &got); err == nil {
		t.Fatal("wrong typ must fail")
	}
	emptyKeys := &Keys{public: map[string]*rsa.PublicKey{}}
	_ = emptyKeys
	kNoPub := &Keys{public: map[string]*rsa.PublicKey{}}
	if err := kNoPub.Verify(tok, typIDToken, &got); err == nil {
		t.Fatal("unknown kid must fail")
	}

	// Invalid PEM & non-RSA key
	repoBadPEM := newMemRepo()
	repoBadPEM.keys = []domain.SigningKey{{KID: "bad", PrivatePEM: "nope", Active: true}}
	if _, err := LoadKeys(ctx, repoBadPEM); err == nil {
		t.Fatal("bad PEM must fail")
	}
	repoBadDER := newMemRepo()
	repoBadDER.keys = []domain.SigningKey{{KID: "der", PrivatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("bad")})), Active: true}}
	if _, err := LoadKeys(ctx, repoBadDER); err == nil {
		t.Fatal("bad PKCS8 DER must fail")
	}
	ecKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ecDER, _ := x509.MarshalPKCS8PrivateKey(ecKey)
	repoEC := newMemRepo()
	repoEC.keys = []domain.SigningKey{{KID: "ec", PrivatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: ecDER})), Active: true}}
	if _, err := LoadKeys(ctx, repoEC); err == nil {
		t.Fatal("non-RSA key must fail")
	}
}

func TestAuthMethods(t *testing.T) {
	ctx := context.Background()
	repo := newMemRepo()
	k, _ := LoadKeys(ctx, repo)
	now := time.Unix(1700000000, 0).UTC()
	opt := DefaultOptions("https://op.example")
	opt.Now = func() time.Time { return now }
	svc := NewService(repo, k, opt)

	if svc.Issuer() != "https://op.example" || svc.Keys() != k {
		t.Fatal("unexpected Issuer or Keys")
	}

	hash, _ := security.HashPassword("correct-password")
	repo.users["u1"] = &domain.User{ID: "u1", Email: "admin@example.com", Name: "Admin", PasswordHash: hash}
	repo.clients["pub"] = &domain.Client{ID: "pub", Name: "Public App", RedirectURIs: []string{"https://app.example/cb"}}

	if u, err := svc.Authenticate(ctx, " ADMIN@example.com ", "correct-password"); err != nil || u.ID != "u1" {
		t.Fatalf("Authenticate failed: %v", err)
	}
	if _, err := svc.Authenticate(ctx, "admin@example.com", "wrong"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
	if _, err := svc.Authenticate(ctx, "missing@example.com", "wrong"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials for unknown email, got %v", err)
	}
	repo.errUserByEmail = errors.New("db down")
	if _, err := svc.Authenticate(ctx, "admin@example.com", "correct-password"); err == nil {
		t.Fatal("expected db error")
	}
	repo.errUserByEmail = nil

	if svc.ClientName(ctx, "") != "" || svc.ClientName(ctx, "missing") != "" || svc.ClientName(ctx, "pub") != "Public App" {
		t.Fatal("ClientName failed")
	}
	if u, err := svc.UserByID(ctx, "u1"); err != nil || u.Email != "admin@example.com" {
		t.Fatalf("UserByID failed: %v", err)
	}

	// Sessions
	if _, err := svc.SessionFor(ctx, ""); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("empty session cookie must return ErrNotFound")
	}
	if _, err := svc.SessionFor(ctx, "unknown"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("unknown session must return ErrNotFound")
	}
	repo.errCreateSess = errors.New("sess fail")
	if _, _, err := svc.CreateSession(ctx, "u1"); err == nil {
		t.Fatal("expected CreateSession failure")
	}
	repo.errCreateSess = nil

	rawSess, exp, err := svc.CreateSession(ctx, "u1")
	if err != nil || rawSess == "" || !exp.After(now) {
		t.Fatalf("CreateSession failed: %v", err)
	}
	if sess, err := svc.SessionFor(ctx, rawSess); err != nil || sess.UserID != "u1" {
		t.Fatalf("SessionFor failed: %v", err)
	}
	now = exp.Add(time.Minute)
	if _, err := svc.SessionFor(ctx, rawSess); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("expired session must return ErrNotFound")
	}
	if err := svc.EndSession(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if err := svc.EndSession(ctx, "anything"); err != nil {
		t.Fatal(err)
	}
}

func TestOIDCAuthorizeTokenUserInfoLogout(t *testing.T) {
	ctx := context.Background()
	repo := newMemRepo()
	k, _ := LoadKeys(ctx, repo)
	now := time.Unix(1700000000, 0).UTC()
	opt := DefaultOptions("https://op.example")
	opt.Now = func() time.Time { return now }
	svc := NewService(repo, k, opt)

	if disc := svc.Discovery(); disc["issuer"] != "https://op.example" {
		t.Fatalf("unexpected Discovery: %v", disc)
	}

	hash, _ := security.HashPassword("pw-1234567890")
	repo.users["u1"] = &domain.User{ID: "u1", Email: "u1@example.com", Name: "User One", PasswordHash: hash}
	repo.clients["pub"] = &domain.Client{
		ID:             "pub",
		Name:           "Pub",
		RedirectURIs:   []string{"https://app.example/cb"},
		PostLogoutURIs: []string{"https://app.example/bye"},
	}
	repo.clients["conf"] = &domain.Client{
		ID:           "conf",
		Name:         "Conf",
		SecretHash:   security.HashToken("super-secret-value-over-32-chars!!"),
		RedirectURIs: []string{"https://conf.example/cb"},
	}

	verifier := strings.Repeat("v", 43)
	challenge := s256(verifier)
	validParams := map[string]string{
		"client_id":             "pub",
		"redirect_uri":          "https://app.example/cb",
		"response_type":         "code",
		"state":                 "st-1",
		"nonce":                 "n-1",
		"scope":                 "openid profile email offline_access unknown_scope openid",
		"code_challenge":        challenge,
		"code_challenge_method": "S256",
	}
	qFrom := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}

	// Error cases for ParseAuthorize
	repo.errClientByID = errors.New("db fail")
	if _, ae := svc.ParseAuthorize(ctx, qFrom(validParams)); ae == nil || ae.Code != "server_error" || ae.Error() == "" {
		t.Fatal("expected server_error")
	}
	repo.errClientByID = nil
	badClient := map[string]string{"client_id": "missing"}
	if _, ae := svc.ParseAuthorize(ctx, qFrom(badClient)); ae == nil || ae.Redirect {
		t.Fatal("unknown client must not redirect")
	}
	for _, mut := range []func(map[string]string){
		func(m map[string]string) { m["redirect_uri"] = "https://evil/cb" },
		func(m map[string]string) { m["response_type"] = "token" },
		func(m map[string]string) { m["state"] = "" },
		func(m map[string]string) { m["scope"] = "profile" },
		func(m map[string]string) { m["code_challenge"] = "" },
		func(m map[string]string) { m["code_challenge_method"] = "plain" },
	} {
		cp := map[string]string{}
		for kk, vv := range validParams {
			cp[kk] = vv
		}
		mut(cp)
		if _, ae := svc.ParseAuthorize(ctx, qFrom(cp)); ae == nil {
			t.Fatal("expected ParseAuthorize error")
		}
	}

	authReq, ae := svc.ParseAuthorize(ctx, qFrom(validParams))
	if ae != nil || authReq.Scope != "openid profile email offline_access" {
		t.Fatalf("ParseAuthorize failed: %+v %v", authReq, ae)
	}

	rawSess, _, _ := svc.CreateSession(ctx, "u1")
	sess, _ := svc.SessionFor(ctx, rawSess)
	code, err := svc.IssueCode(ctx, authReq, sess)
	if err != nil || code == "" {
		t.Fatalf("IssueCode failed: %v", err)
	}

	// Token errors before happy path: bad grant type, client auth errors, invalid_request
	if _, oe := svc.Token(ctx, TokenRequest{ClientID: "pub", GrantType: "password"}); oe == nil || oe.Code != "unsupported_grant_type" || oe.Error() == "" {
		t.Fatal("expected unsupported_grant_type")
	}
	if _, oe := svc.Token(ctx, TokenRequest{ClientID: "missing", BasicAuth: true}); oe == nil || oe.Status != 401 {
		t.Fatal("expected 401 for missing basic auth client")
	}
	if _, oe := svc.Token(ctx, TokenRequest{ClientID: "pub", ClientSecret: "extra"}); oe == nil || oe.Status != 400 {
		t.Fatal("public client with secret must fail")
	}
	if _, oe := svc.Token(ctx, TokenRequest{ClientID: "conf", ClientSecret: "wrong"}); oe == nil || oe.Code != "invalid_client" {
		t.Fatal("confidential client wrong secret must fail")
	}
	repo.errClientByID = errors.New("db fail")
	if _, oe := svc.Token(ctx, TokenRequest{ClientID: "pub"}); oe == nil || oe.Status != 500 {
		t.Fatal("db failure must return 500")
	}
	repo.errClientByID = nil
	if _, oe := svc.Token(ctx, TokenRequest{ClientID: "pub", GrantType: "authorization_code"}); oe == nil || oe.Code != "invalid_request" {
		t.Fatal("missing code params must fail")
	}

	// Happy code exchange
	tokResp, oe := svc.Token(ctx, TokenRequest{
		GrantType:    "authorization_code",
		Code:         code,
		RedirectURI:  "https://app.example/cb",
		CodeVerifier: verifier,
		ClientID:     "pub",
	})
	if oe != nil || tokResp.AccessToken == "" || tokResp.IDToken == "" || tokResp.RefreshToken == "" {
		t.Fatalf("Token exchange failed: %+v %v", tokResp, oe)
	}

	// Replay code -> revokes family
	if _, oe := svc.Token(ctx, TokenRequest{
		GrantType:    "authorization_code",
		Code:         code,
		RedirectURI:  "https://app.example/cb",
		CodeVerifier: verifier,
		ClientID:     "pub",
	}); oe == nil || oe.Code != "invalid_grant" || len(repo.revokedFam) == 0 {
		t.Fatalf("reused code must fail and revoke family: %v", oe)
	}

	// Re-issue for edge checks (unknown, db err, expired, mismatch client/redirect, bad verifier, missing user)
	if _, oe := svc.Token(ctx, TokenRequest{GrantType: "authorization_code", Code: "nope", RedirectURI: "https://app.example/cb", CodeVerifier: verifier, ClientID: "pub"}); oe == nil {
		t.Fatal("unknown code must fail")
	}
	repo.errConsumeCode = errors.New("consume err")
	if _, oe := svc.Token(ctx, TokenRequest{GrantType: "authorization_code", Code: "x", RedirectURI: "https://app.example/cb", CodeVerifier: verifier, ClientID: "pub"}); oe == nil || oe.Status != 500 {
		t.Fatal("consume error must return 500")
	}
	repo.errConsumeCode = nil

	cExp, _ := svc.IssueCode(ctx, authReq, sess)
	now = now.Add(2 * time.Minute)
	if _, oe := svc.Token(ctx, TokenRequest{GrantType: "authorization_code", Code: cExp, RedirectURI: "https://app.example/cb", CodeVerifier: verifier, ClientID: "pub"}); oe == nil {
		t.Fatal("expired code must fail")
	}
	now = time.Unix(1700000000, 0).UTC()

	cMismatch, _ := svc.IssueCode(ctx, authReq, sess)
	if _, oe := svc.Token(ctx, TokenRequest{GrantType: "authorization_code", Code: cMismatch, RedirectURI: "https://other/cb", CodeVerifier: verifier, ClientID: "pub"}); oe == nil {
		t.Fatal("redirect mismatch must fail")
	}
	cBadVer, _ := svc.IssueCode(ctx, authReq, sess)
	if _, oe := svc.Token(ctx, TokenRequest{GrantType: "authorization_code", Code: cBadVer, RedirectURI: "https://app.example/cb", CodeVerifier: strings.Repeat("x", 43), ClientID: "pub"}); oe == nil {
		t.Fatal("bad verifier must fail")
	}
	cNoUser, _ := svc.IssueCode(ctx, authReq, sess)
	repo.errUserByID = domain.ErrNotFound
	if _, oe := svc.Token(ctx, TokenRequest{GrantType: "authorization_code", Code: cNoUser, RedirectURI: "https://app.example/cb", CodeVerifier: verifier, ClientID: "pub"}); oe == nil {
		t.Fatal("missing user must fail")
	}
	repo.errUserByID = nil

	// Refresh token grant: confidential client + fresh refresh + replay
	c2, _ := svc.IssueCode(ctx, authReq, sess)
	tok2, _ := svc.Token(ctx, TokenRequest{GrantType: "authorization_code", Code: c2, RedirectURI: "https://app.example/cb", CodeVerifier: verifier, ClientID: "pub"})

	if _, oe := svc.Token(ctx, TokenRequest{GrantType: "refresh_token", ClientID: "pub"}); oe == nil || oe.Code != "invalid_request" {
		t.Fatal("missing refresh_token must fail")
	}
	if _, oe := svc.Token(ctx, TokenRequest{GrantType: "refresh_token", RefreshToken: "missing", ClientID: "pub"}); oe == nil {
		t.Fatal("unknown refresh_token must fail")
	}
	repo.errConsumeRef = errors.New("ref db err")
	if _, oe := svc.Token(ctx, TokenRequest{GrantType: "refresh_token", RefreshToken: "x", ClientID: "pub"}); oe == nil || oe.Status != 500 {
		t.Fatal("refresh db err must return 500")
	}
	repo.errConsumeRef = nil

	refResp, oe := svc.Token(ctx, TokenRequest{GrantType: "refresh_token", RefreshToken: tok2.RefreshToken, ClientID: "pub"})
	if oe != nil || refResp.AccessToken == "" || refResp.RefreshToken == "" {
		t.Fatalf("refresh failed: %v", oe)
	}
	if _, oe := svc.Token(ctx, TokenRequest{GrantType: "refresh_token", RefreshToken: tok2.RefreshToken, ClientID: "pub"}); oe == nil {
		t.Fatal("reused refresh token must fail")
	}
	if _, oe := svc.Token(ctx, TokenRequest{GrantType: "refresh_token", RefreshToken: refResp.RefreshToken, ClientID: "conf", ClientSecret: "super-secret-value-over-32-chars!!"}); oe == nil {
		t.Fatal("wrong client for refresh token must fail")
	}

	// Refresh with missing user
	c3, _ := svc.IssueCode(ctx, authReq, sess)
	tok3, _ := svc.Token(ctx, TokenRequest{GrantType: "authorization_code", Code: c3, RedirectURI: "https://app.example/cb", CodeVerifier: verifier, ClientID: "pub"})
	repo.errUserByID = domain.ErrNotFound
	if _, oe := svc.Token(ctx, TokenRequest{GrantType: "refresh_token", RefreshToken: tok3.RefreshToken, ClientID: "pub"}); oe == nil {
		t.Fatal("refresh missing user must fail")
	}
	repo.errUserByID = nil

	// CreateRefreshToken failure
	c4, _ := svc.IssueCode(ctx, authReq, sess)
	repo.errCreateRef = errors.New("create ref err")
	if _, oe := svc.Token(ctx, TokenRequest{GrantType: "authorization_code", Code: c4, RedirectURI: "https://app.example/cb", CodeVerifier: verifier, ClientID: "pub"}); oe == nil || oe.Status != 500 {
		t.Fatal("CreateRefreshToken error must return 500")
	}
	repo.errCreateRef = nil

	// UserInfo
	ui, err := svc.UserInfo(ctx, tokResp.AccessToken)
	if err != nil || ui["email"] != "u1@example.com" || ui["name"] != "User One" {
		t.Fatalf("UserInfo failed: %v %+v", err, ui)
	}
	if _, err := svc.UserInfo(ctx, "bad"); err == nil {
		t.Fatal("bad token must fail UserInfo")
	}
	now = now.Add(24 * time.Hour)
	if _, err := svc.UserInfo(ctx, tokResp.AccessToken); err == nil {
		t.Fatal("expired token must fail UserInfo")
	}
	now = time.Unix(1700000000, 0).UTC()
	repo.errUserByID = domain.ErrNotFound
	if _, err := svc.UserInfo(ctx, tokResp.AccessToken); err == nil {
		t.Fatal("missing user must fail UserInfo")
	}
	repo.errUserByID = nil

	// ResolveLogout
	if got := svc.ResolveLogout(ctx, "", "", ""); got != "" {
		t.Fatal("empty postLogoutURI must return empty")
	}
	if got := svc.ResolveLogout(ctx, "bad-hint", "", "https://app.example/bye"); got != "" {
		t.Fatal("bad idTokenHint must return empty")
	}
	if got := svc.ResolveLogout(ctx, tokResp.IDToken, "other", "https://app.example/bye"); got != "" {
		t.Fatal("mismatched client_id must return empty")
	}
	if got := svc.ResolveLogout(ctx, "", "", "https://app.example/bye"); got != "" {
		t.Fatal("empty clientID must return empty")
	}
	if got := svc.ResolveLogout(ctx, tokResp.IDToken, "pub", "https://evil.example/bye"); got != "" {
		t.Fatal("unregistered postLogoutURI must return empty")
	}
	if got := svc.ResolveLogout(ctx, tokResp.IDToken, "", "https://app.example/bye"); got != "https://app.example/bye" {
		t.Fatalf("ResolveLogout failed: %q", got)
	}

	// NewService with nil Now uses UTC clock
	defaultSvc := NewService(repo, k, Options{Issuer: "https://op.example"})
	if defaultSvc.opt.Now().Location() != time.UTC {
		t.Fatal("expected UTC default Now")
	}

	// IssueCode CreateAuthCode error
	repo.errCreateCode = errors.New("code db err")
	if _, err := svc.IssueCode(ctx, authReq, sess); err == nil {
		t.Fatal("expected IssueCode error when CreateAuthCode fails")
	}
	repo.errCreateCode = nil

	// Refresh token expired branch
	c5, _ := svc.IssueCode(ctx, authReq, sess)
	tok5, _ := svc.Token(ctx, TokenRequest{GrantType: "authorization_code", Code: c5, RedirectURI: "https://app.example/cb", CodeVerifier: verifier, ClientID: "pub"})
	now = now.Add(31 * 24 * time.Hour)
	if _, oe := svc.Token(ctx, TokenRequest{GrantType: "refresh_token", RefreshToken: tok5.RefreshToken, ClientID: "pub"}); oe == nil || oe.Code != "invalid_grant" {
		t.Fatalf("expired refresh token must fail: %v", oe)
	}
	now = time.Unix(1700000000, 0).UTC()

	// CreateRefreshToken failure during exchangeRefresh
	c6, _ := svc.IssueCode(ctx, authReq, sess)
	tok6, _ := svc.Token(ctx, TokenRequest{GrantType: "authorization_code", Code: c6, RedirectURI: "https://app.example/cb", CodeVerifier: verifier, ClientID: "pub"})
	repo.errCreateRef = errors.New("ref write fail")
	if _, oe := svc.Token(ctx, TokenRequest{GrantType: "refresh_token", RefreshToken: tok6.RefreshToken, ClientID: "pub"}); oe == nil || oe.Status != 500 {
		t.Fatalf("CreateRefreshToken failure in exchangeRefresh must return 500: %v", oe)
	}
	repo.errCreateRef = nil

	// Signing with nil active key returns error in Sign and mintTokens
	nilKeySvc := NewService(repo, &Keys{public: map[string]*rsa.PublicKey{}}, opt)
	if _, err := nilKeySvc.keys.Sign(typAccessToken, map[string]any{"sub": "u1"}); err == nil {
		t.Fatal("expected Sign error with nil active key")
	}
	if _, oe := nilKeySvc.mintTokens(ctx, mint{client: repo.clients["pub"], user: repo.users["u1"], scope: "openid"}); oe == nil || oe.Status != 500 {
		t.Fatalf("expected 500 from mintTokens with nil active key, got %v", oe)
	}
}
