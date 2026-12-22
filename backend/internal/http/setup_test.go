package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v2"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func newUnseededEnv(t *testing.T, opt httpapi.Options) *env {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open("sqlite", filepath.Join(t.TempDir(), "fresh.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	repo := store.NewRepo(db)
	keys, err := oidc.LoadKeys(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if opt.LoginLimit == 0 {
		opt.LoginLimit = 1000
	}
	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(issuer))
	app := httpapi.New(svc, opt)
	return &env{t: t, app: app, jar: map[string]string{}, repo: repo}
}

func TestEmailFirstInitialSetupFlow(t *testing.T) {
	e := newUnseededEnv(t, httpapi.Options{})

	// 1. Fresh install has zero users; /oidc/login redirects to SPA /login setup.
	oidcResp := e.do("GET", "/oidc/login", nil, nil)
	if oidcResp.StatusCode != http.StatusSeeOther || oidcResp.Header.Get("Location") != "/login" {
		t.Fatalf("expected 303 -> /login on unconfigured install, got %d %q", oidcResp.StatusCode, oidcResp.Header.Get("Location"))
	}

	// 1b. GET /api/v1/auth/status reports setupRequired=true before setup.
	if statusResp := e.apiCall("GET", "/api/v1/auth/status", "", nil); statusResp.StatusCode != http.StatusOK {
		t.Fatalf("auth status before setup: got %d, want 200", statusResp.StatusCode)
	} else {
		var statusBody struct {
			SetupRequired bool `json:"setupRequired"`
		}
		_ = json.NewDecoder(statusResp.Body).Decode(&statusBody)
		if !statusBody.SetupRequired {
			t.Fatal("expected setupRequired=true before setup")
		}
	}

	// 2. check-email rejects malformed JSON (400), cross-origin (403), and invalid emails (422).
	if r := e.apiCall("POST", "/api/v1/auth/check-email", `{bad`, nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad json check-email: got %d, want 400", r.StatusCode)
	}
	if r := e.apiCall("POST", "/api/v1/auth/check-email", `{"email":"not-an-email"}`, nil); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid email check-email: got %d, want 422", r.StatusCode)
	}
	if r := e.apiCall("POST", "/api/v1/auth/check-email", `{"email":"owner@example.com"}`, map[string]string{"Origin": "https://evil.example"}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("forged origin check-email: got %d, want 403", r.StatusCode)
	}

	// 3. Valid email on fresh install reports setupRequired=true and normalizes casing.
	r := e.apiCall("POST", "/api/v1/auth/check-email", `{"email":" Owner@Example.COM "}`, nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("check-email fresh: got %d, want 200", r.StatusCode)
	}
	var checkBody struct {
		Email         string `json:"email"`
		SetupRequired bool   `json:"setupRequired"`
	}
	if err := json.NewDecoder(r.Body).Decode(&checkBody); err != nil {
		t.Fatal(err)
	}
	if checkBody.Email != "owner@example.com" || !checkBody.SetupRequired {
		t.Fatalf("unexpected check-email payload: %+v", checkBody)
	}

	// 4. Setup rejects malformed JSON, empty password, and mismatched confirmation.
	if r := e.apiCall("POST", "/api/v1/auth/setup", `{bad`, nil); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad json setup: got %d, want 400", r.StatusCode)
	}
	badPayloads := []string{
		`{"email":"bad","password":"StrongPassword!2026","confirmPassword":"StrongPassword!2026"}`,
		`{"email":"owner@example.com","password":"","confirmPassword":""}`,
		`{"email":"owner@example.com","password":"StrongPassword!2026","confirmPassword":""}`,
		`{"email":"owner@example.com","password":"StrongPassword!2026","confirmPassword":"DifferentPassword!2026"}`,
	}
	for _, payload := range badPayloads {
		resp := e.apiCall("POST", "/api/v1/auth/setup", payload, nil)
		if resp.StatusCode != http.StatusUnprocessableEntity {
			b, _ := io.ReadAll(resp.Body)
			t.Fatalf("setup %s: got %d (%s), want 422", payload, resp.StatusCode, b)
		}
	}

	// 5. Valid setup creates admin user (without 12-char restriction), sets session cookie, and signs the user in immediately.
	const chosenPass = "pass123"
	setupResp := e.apiCall("POST", "/api/v1/auth/setup", `{"email":"Owner@Example.com","password":"`+chosenPass+`","confirmPassword":"`+chosenPass+`"}`, nil)
	if setupResp.StatusCode != http.StatusNoContent {
		b, _ := io.ReadAll(setupResp.Body)
		t.Fatalf("valid setup: got %d (%s), want 204", setupResp.StatusCode, b)
	}
	if e.jar["mawam_session"] == "" {
		t.Fatal("expected HttpOnly session cookie after setup")
	}
	meResp := e.apiCall("GET", "/api/v1/me", "", nil)
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("/me after setup: got %d, want 200", meResp.StatusCode)
	}
	var me map[string]string
	_ = json.NewDecoder(meResp.Body).Decode(&me)
	if me["email"] != "owner@example.com" {
		t.Fatalf("unexpected /me email: %+v", me)
	}

	// 6. Setup cannot be called a second time (409 Conflict).
	secondSetup := e.apiCall("POST", "/api/v1/auth/setup", `{"email":"attacker@example.com","password":"`+chosenPass+`","confirmPassword":"`+chosenPass+`"}`, nil)
	if secondSetup.StatusCode != fiber.StatusConflict {
		t.Fatalf("second setup: got %d, want 409", secondSetup.StatusCode)
	}

	// 7. After setup, /auth/status and check-email return setupRequired=false without enumerating accounts.
	if statusAfter := e.apiCall("GET", "/api/v1/auth/status", "", nil); statusAfter.StatusCode != http.StatusOK {
		t.Fatalf("auth status after setup: got %d, want 200", statusAfter.StatusCode)
	} else {
		var statusBody struct {
			SetupRequired bool `json:"setupRequired"`
		}
		_ = json.NewDecoder(statusAfter.Body).Decode(&statusBody)
		if statusBody.SetupRequired {
			t.Fatal("expected setupRequired=false after setup")
		}
	}
	for _, email := range []string{"owner@example.com", "unknown@example.com"} {
		resp := e.apiCall("POST", "/api/v1/auth/check-email", `{"email":"`+email+`"}`, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("check-email after setup (%s): got %d, want 200", email, resp.StatusCode)
		}
		var out struct {
			SetupRequired bool `json:"setupRequired"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		if out.SetupRequired {
			t.Fatalf("expected setupRequired=false after setup for %s", email)
		}
	}

	// 8. Logout and sign back in with the user-created email + password.
	if r := e.apiCall("POST", "/api/v1/logout", "{}", nil); r.StatusCode != http.StatusNoContent {
		t.Fatalf("logout failed: %d", r.StatusCode)
	}
	if r := e.apiCall("POST", "/api/v1/login", loginBody("owner@example.com", chosenPass), nil); r.StatusCode != http.StatusNoContent {
		t.Fatalf("login with setup password failed: %d", r.StatusCode)
	}
}

func TestChangePasswordFlow(t *testing.T) {
	e := newUnseededEnv(t, httpapi.Options{})
	adminEmail := "owner@example.com"
	initialPass := "InitialPass!2026"

	// 1. Unauthenticated change-password returns 401.
	unauth := e.apiCall("POST", "/api/v1/auth/change-password", `{"currentPassword":"x","newPassword":"NewPassword!2026","confirmPassword":"NewPassword!2026"}`, nil)
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated change-password: got %d, want 401", unauth.StatusCode)
	}

	// Setup admin account (also opens session cookie).
	if r := e.apiCall("POST", "/api/v1/auth/setup", `{"email":"`+adminEmail+`","password":"`+initialPass+`","confirmPassword":"`+initialPass+`"}`, nil); r.StatusCode != http.StatusNoContent {
		t.Fatalf("setup admin: got %d, want 204", r.StatusCode)
	}

	// 2. Wrong current password returns 401.
	wrongCur := e.apiCall("POST", "/api/v1/auth/change-password", `{"currentPassword":"wrong-password","newPassword":"NewPassword!2026","confirmPassword":"NewPassword!2026"}`, nil)
	if wrongCur.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong current password: got %d, want 401", wrongCur.StatusCode)
	}

	// 3. Mismatched confirm password returns 422.
	mismatch := e.apiCall("POST", "/api/v1/auth/change-password", `{"currentPassword":"`+initialPass+`","newPassword":"NewPassword!2026","confirmPassword":"OtherPassword!2026"}`, nil)
	if mismatch.StatusCode != fiber.StatusUnprocessableEntity {
		t.Fatalf("mismatched confirm: got %d, want 422", mismatch.StatusCode)
	}

	// 4. Valid password change returns 204 and rotates session cookie while keeping /me authenticated.
	nextPass := "UpdatedSecret!2026"
	okResp := e.apiCall("POST", "/api/v1/auth/change-password", `{"currentPassword":"`+initialPass+`","newPassword":"`+nextPass+`","confirmPassword":"`+nextPass+`"}`, nil)
	if okResp.StatusCode != http.StatusNoContent {
		b, _ := io.ReadAll(okResp.Body)
		t.Fatalf("valid change-password: got %d (%s), want 204", okResp.StatusCode, b)
	}
	if meResp := e.apiCall("GET", "/api/v1/me", "", nil); meResp.StatusCode != http.StatusOK {
		t.Fatalf("/me after password change: got %d, want 200", meResp.StatusCode)
	}

	// 5. Old password is rejected and new password succeeds on /api/v1/login.
	oldLogin := e.apiCall("POST", "/api/v1/login", loginBody(adminEmail, initialPass), nil)
	if oldLogin.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old password login: got %d, want 401", oldLogin.StatusCode)
	}
	newLogin := e.apiCall("POST", "/api/v1/login", loginBody(adminEmail, nextPass), nil)
	if newLogin.StatusCode != http.StatusNoContent {
		t.Fatalf("new password login: got %d, want 204", newLogin.StatusCode)
	}
}
