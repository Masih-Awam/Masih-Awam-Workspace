package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

func TestSQLiteInMemoryAndAllRepoMethods(t *testing.T) {
	ctx := context.Background()
	db, err := Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	repo := NewRepo(db)

	// Users & ResetAdminPassword
	if _, err := repo.UserByID(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if err := ResetAdminPassword(ctx, repo, "missing@example.com", "new-password-12345"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	_, _, _ = SeedAdmin(ctx, repo, "admin@example.com", "initial-password-1234")
	u, err := repo.UserByEmail(ctx, "admin@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if u2, err := repo.UserByID(ctx, u.ID); err != nil || u2.Email != u.Email {
		t.Fatalf("UserByID failed: %v", err)
	}
	if err := ResetAdminPassword(ctx, repo, "admin@example.com", "updated-password-1234"); err != nil {
		t.Fatal(err)
	}
	u3, _ := repo.UserByID(ctx, u.ID)
	if !security.VerifyPassword(u3.PasswordHash, "updated-password-1234") {
		t.Fatal("ResetAdminPassword did not update hash")
	}

	// WriteBootstrapPasswordFile
	pwPath := filepath.Join(t.TempDir(), "sub", "bootstrap")
	if err := WriteBootstrapPasswordFile(pwPath, "generated-pw"); err != nil {
		t.Fatal(err)
	}
	rawPW, err := os.ReadFile(pwPath)
	if err != nil || strings.TrimSpace(string(rawPW)) != "generated-pw" {
		t.Fatalf("unexpected bootstrap file content: %q %v", string(rawPW), err)
	}

	// Sessions
	sess := &domain.Session{IDHash: "sh1", UserID: u.ID, CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}
	if err := repo.CreateSession(ctx, sess); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.SessionByHash(ctx, "sh1"); err != nil || got.UserID != u.ID {
		t.Fatalf("SessionByHash: %v", err)
	}
	if err := repo.DeleteSession(ctx, "sh1"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SessionByHash(ctx, "sh1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("deleted session must return ErrNotFound")
	}

	// AuthCodes & RefreshTokens
	ac := &domain.AuthCode{
		CodeHash: "ch1", ClientID: "c1", UserID: u.ID, RedirectURI: "https://a/cb",
		CodeChallenge: "chal", Scope: "openid", AuthTime: time.Now(), ExpiresAt: time.Now().Add(time.Minute),
	}
	if err := repo.CreateAuthCode(ctx, ac); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.ConsumeAuthCode(ctx, "ch1"); err != nil || got.ClientID != "c1" {
		t.Fatalf("ConsumeAuthCode: %v", err)
	}
	if got, err := repo.ConsumeAuthCode(ctx, "ch1"); !errors.Is(err, domain.ErrReused) || got == nil {
		t.Fatalf("expected ErrReused on second consume, got %+v %v", got, err)
	}
	if _, err := repo.ConsumeAuthCode(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("expected ErrNotFound")
	}

	rt := &domain.RefreshToken{
		TokenHash: "rt1", FamilyID: "fam1", ClientID: "c1", UserID: u.ID,
		Scope: "openid", AuthTime: time.Now(), ExpiresAt: time.Now().Add(time.Hour),
	}
	if err := repo.CreateRefreshToken(ctx, rt); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.ConsumeRefreshToken(ctx, "rt1"); err != nil || got.FamilyID != "fam1" {
		t.Fatalf("ConsumeRefreshToken: %v", err)
	}
	if got, err := repo.ConsumeRefreshToken(ctx, "rt1"); !errors.Is(err, domain.ErrReused) || got == nil {
		t.Fatalf("expected ErrReused on second consume, got %+v %v", got, err)
	}
	if err := repo.RevokeFamily(ctx, "fam1"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ConsumeRefreshToken(ctx, "rt1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("expected ErrNotFound after RevokeFamily")
	}

	// Signing keys
	if err := repo.CreateSigningKey(ctx, &domain.SigningKey{KID: "k1", PrivatePEM: "pem", Active: true}); err != nil {
		t.Fatal(err)
	}
	if keys, err := repo.SigningKeys(ctx); err != nil || len(keys) != 1 {
		t.Fatalf("SigningKeys: %+v %v", keys, err)
	}

	// PurgeExpired
	_ = repo.CreateSession(ctx, &domain.Session{IDHash: "old", UserID: u.ID, ExpiresAt: time.Now().Add(-time.Minute)})
	if err := repo.PurgeExpired(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SessionByHash(ctx, "old"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("expired session should be purged")
	}
}

func TestNexusLinksCRUDAndCAS(t *testing.T) {
	ctx := context.Background()
	repo, _ := openTemp(t)

	if _, err := repo.NexusLinkByUser(ctx, "u1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	link := &domain.NexusLink{
		UserID: "u1", Subject: "s1", Email: "u1@example.com",
		AccessSealed: "a1", RefreshSealed: "r1", AccessExpiresAt: time.Now().Add(time.Hour),
	}
	if err := repo.SaveNexusLinkIfGeneration(ctx, 1, link); !errors.Is(err, ErrNexusLinkConflict) {
		t.Fatalf("expected ErrNexusLinkConflict before generation row exists, got %v", err)
	}

	gen, err := repo.AdvanceNexusLinkGeneration(ctx, "u1")
	if err != nil || gen != 1 {
		t.Fatalf("AdvanceNexusLinkGeneration: gen=%d err=%v", gen, err)
	}
	if err := repo.SaveNexusLinkIfGeneration(ctx, gen+1, link); !errors.Is(err, ErrNexusLinkConflict) {
		t.Fatalf("expected ErrNexusLinkConflict on stale gen, got %v", err)
	}
	if err := repo.SaveNexusLinkIfGeneration(ctx, gen, link); err != nil || link.Version != 2 {
		t.Fatalf("SaveNexusLinkIfGeneration failed: version=%d err=%v", link.Version, err)
	}

	got, err := repo.NexusLinkByUser(ctx, "u1")
	if err != nil || got.Subject != "s1" {
		t.Fatalf("NexusLinkByUser: %+v %v", got, err)
	}

	got.AccessSealed = "a2"
	if err := repo.CompareAndSwapNexusLink(ctx, 99, got); !errors.Is(err, ErrNexusLinkConflict) {
		t.Fatalf("expected CAS conflict on wrong version, got %v", err)
	}
	if err := repo.CompareAndSwapNexusLink(ctx, got.Version, got); err != nil || got.Version != 3 {
		t.Fatalf("CompareAndSwapNexusLink failed: v=%d err=%v", got.Version, err)
	}

	if err := repo.SaveNexusLink(ctx, got); err != nil || got.Version <= 3 {
		t.Fatalf("SaveNexusLink failed: v=%d err=%v", got.Version, err)
	}
	if err := repo.DeleteNexusLink(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.NexusLinkByUser(ctx, "u1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("deleted link must return ErrNotFound")
	}
}
