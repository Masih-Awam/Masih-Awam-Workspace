package oidcclient

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
)

func (c *Client) verifyIdentity(ctx context.Context, doc *DiscoveryDoc, accessToken, rawIDToken string) (*AuthSession, error) {
	var idClaims map[string]any
	if rawIDToken != "" {
		claims, err := c.verifyIDToken(ctx, doc, rawIDToken)
		if err != nil {
			return nil, err
		}
		idClaims = claims
	}
	ui, err := c.fetchUserinfo(ctx, doc.UserinfoEndpoint, accessToken)
	if err != nil {
		return nil, err
	}
	uiSub := stringClaim(ui, "sub")
	if uiSub == "" {
		return nil, errors.New("userinfo missing sub")
	}
	if altID := stringClaim(ui, "id"); altID != "" && altID != uiSub {
		return nil, errors.New("userinfo id does not match sub")
	}
	if idClaims != nil {
		if idSub := stringClaim(idClaims, "sub"); idSub == "" || idSub != uiSub {
			return nil, errors.New("userinfo sub does not match id token sub")
		}
	}

	email := stringClaim(ui, "email")
	emailVerified, hasUIVerified := ui["email_verified"].(bool)
	if ui["email_verified"] != nil && !hasUIVerified {
		return nil, errors.New("userinfo email_verified is not boolean")
	}
	name := stringClaim(ui, "name")
	if idClaims != nil {
		idEmail := stringClaim(idClaims, "email")
		if email == "" {
			email = idEmail
		} else if idEmail != "" && idEmail != email {
			return nil, errors.New("email mismatch between id token and userinfo")
		}
		if v, ok := idClaims["email_verified"].(bool); ok {
			if idClaims["email_verified"] != nil && !v {
				return nil, errors.New("unverified email")
			}
			if !hasUIVerified {
				emailVerified = v
			}
		}
		if name == "" {
			name = stringClaim(idClaims, "name")
		}
	}
	if hasUIVerified && !emailVerified {
		return nil, errors.New("unverified email")
	}
	if email == "" {
		return nil, errors.New("identity missing email")
	}
	if name == "" {
		name = email
	}
	return &AuthSession{
		User: AuthUser{
			Sub:           uiSub,
			Name:          name,
			Email:         email,
			EmailVerified: emailVerified,
		},
		Issuer:     c.cfg.Issuer,
		Provenance: SessionProvenanceDevice,
		ExpiresAt:  c.nowUTC().Add(SessionLifetime),
		IDToken:    rawIDToken,
	}, nil
}

func (c *Client) fetchUserinfo(ctx context.Context, endpoint, accessToken string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("userinfo returned HTTP %d", resp.StatusCode)
	}
	data, err := readLimited(resp.Body, maxUserinfoBytes)
	if err != nil {
		return nil, err
	}
	var claims map[string]any
	if err := json.Unmarshal(data, &claims); err != nil || claims == nil {
		return nil, errors.New("invalid userinfo JSON")
	}
	return claims, nil
}

func (c *Client) verifyIDToken(ctx context.Context, doc *DiscoveryDoc, rawJWT string) (map[string]any, error) {
	parts := strings.Split(rawJWT, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed JWT")
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, err
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(hdrBytes, &header); err != nil {
		return nil, err
	}
	if header.Alg != "RS256" && header.Alg != "ES256" {
		return nil, errors.New("unsupported JWS alg")
	}
	if header.Typ != "" && !strings.EqualFold(header.Typ, "JWT") && !strings.EqualFold(header.Typ, "at+jwt") {
		return nil, errors.New("unsupported JWS typ")
	}
	if len(header.Kid) > 256 {
		return nil, errors.New("oversized kid")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, err
	}
	pub, err := c.resolveKey(ctx, doc.JWKSURI, header.Kid, header.Alg)
	if err != nil {
		return nil, err
	}
	signingInput := []byte(parts[0] + "." + parts[1])
	if err := verifySignature(header.Alg, pub, signingInput, sig); err != nil {
		return nil, err
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var claims map[string]any
	if err := json.Unmarshal(payloadBytes, &claims); err != nil || claims == nil {
		return nil, errors.New("invalid JWT claims")
	}
	if stringClaim(claims, "iss") != doc.Issuer {
		return nil, errors.New("id_token issuer mismatch")
	}
	if !audienceMatches(claims["aud"], ClientID) {
		return nil, errors.New("id_token audience mismatch")
	}
	if azp := stringClaim(claims, "azp"); azp != "" && azp != ClientID {
		return nil, errors.New("id_token azp mismatch")
	}
	if aud, ok := claims["aud"].([]any); ok && len(aud) > 1 {
		if stringClaim(claims, "azp") != ClientID {
			return nil, errors.New("id_token azp required for multiple audiences")
		}
	}
	now := c.nowUTC().Unix()
	exp, ok := floatClaim(claims, "exp")
	if !ok || now >= int64(exp) {
		return nil, errors.New("id_token expired")
	}
	iat, ok := floatClaim(claims, "iat")
	if !ok || int64(iat) > now+60 {
		return nil, errors.New("id_token invalid iat")
	}
	if int64(iat) > int64(exp) {
		return nil, errors.New("id_token iat after exp")
	}
	if nbf, ok := floatClaim(claims, "nbf"); ok && now+60 < int64(nbf) {
		return nil, errors.New("id_token not yet valid")
	}
	if stringClaim(claims, "sub") == "" {
		return nil, errors.New("id_token missing sub")
	}
	return claims, nil
}

func (c *Client) resolveKey(ctx context.Context, jwksURI, kid, alg string) (crypto.PublicKey, error) {
	c.mu.RLock()
	pub := c.jwks[kid]
	c.mu.RUnlock()
	if pub != nil {
		return pub, nil
	}
	if err := c.refreshJWKS(ctx, jwksURI); err != nil {
		return nil, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if kid != "" {
		pub = c.jwks[kid]
		if pub == nil {
			return nil, errors.New("matching signing key not found in JWKS")
		}
		return pub, nil
	}
	if len(c.jwks) == 1 {
		for _, k := range c.jwks {
			return k, nil
		}
	}
	return nil, errors.New("matching signing key not found in JWKS")
}

func (c *Client) refreshJWKS(ctx context.Context, jwksURI string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURI, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("JWKS endpoint returned HTTP %d", resp.StatusCode)
	}
	data, err := readLimited(resp.Body, maxJWKSBytes)
	if err != nil {
		return err
	}
	var body jwksResponse
	if err := json.Unmarshal(data, &body); err != nil {
		return err
	}
	if len(body.Keys) == 0 || len(body.Keys) > 64 {
		return errors.New("invalid JWKS key count")
	}
	parsed := make(map[string]crypto.PublicKey, len(body.Keys))
	for _, k := range body.Keys {
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		if pub, err := parseJWK(k); err == nil {
			parsed[k.Kid] = pub
		}
	}
	if len(parsed) == 0 {
		return errors.New("no usable signing keys in JWKS")
	}
	c.mu.Lock()
	c.jwks = parsed
	c.mu.Unlock()
	return nil
}

func parseJWK(k jwkKey) (crypto.PublicKey, error) {
	switch k.Kty {
	case "RSA":
		nb, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			return nil, err
		}
		eb, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			return nil, err
		}
		n := new(big.Int).SetBytes(nb)
		e := int(new(big.Int).SetBytes(eb).Int64())
		if n.BitLen() < 2048 || e < 3 || e%2 == 0 {
			return nil, errors.New("invalid RSA JWK")
		}
		return &rsa.PublicKey{N: n, E: e}, nil
	case "EC":
		if k.Crv != "P-256" {
			return nil, errors.New("unsupported EC curve")
		}
		xb, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil {
			return nil, err
		}
		yb, err := base64.RawURLEncoding.DecodeString(k.Y)
		if err != nil {
			return nil, err
		}
		if len(xb) > 32 || len(yb) > 32 {
			return nil, errors.New("invalid P-256 coordinate length")
		}
		uncompressed := make([]byte, 65)
		uncompressed[0] = 0x04
		copy(uncompressed[1+32-len(xb):33], xb)
		copy(uncompressed[33+32-len(yb):65], yb)
		return ecdsa.ParseUncompressedPublicKey(elliptic.P256(), uncompressed)
	default:
		return nil, errors.New("unsupported JWK key type")
	}
}

func verifySignature(alg string, pub crypto.PublicKey, signingInput, sig []byte) error {
	switch alg {
	case "RS256":
		rsaPub, ok := pub.(*rsa.PublicKey)
		if !ok {
			return errors.New("key type mismatch for RS256")
		}
		sum := sha256.Sum256(signingInput)
		return rsa.VerifyPKCS1v15(rsaPub, crypto.SHA256, sum[:], sig)
	case "ES256":
		ecPub, ok := pub.(*ecdsa.PublicKey)
		if !ok || len(sig) != 64 {
			return errors.New("key or signature mismatch for ES256")
		}
		sum := sha256.Sum256(signingInput)
		r := new(big.Int).SetBytes(sig[:32])
		s := new(big.Int).SetBytes(sig[32:])
		if !ecdsa.Verify(ecPub, sum[:], r, s) {
			return errors.New("invalid ES256 signature")
		}
		return nil
	default:
		return fmt.Errorf("unsupported JWS alg %q", alg)
	}
}

func audienceMatches(aud any, clientID string) bool {
	switch v := aud.(type) {
	case string:
		return v == clientID
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == clientID {
				return true
			}
		}
	}
	return false
}

func stringClaim(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func floatClaim(m map[string]any, key string) (float64, bool) {
	v, ok := m[key].(float64)
	return v, ok
}
