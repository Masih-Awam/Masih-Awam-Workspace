package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"testing"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

type migrationRecoverySandbox struct {
	fakeSandbox
	mu             sync.Mutex
	ddlApplied     bool
	crashAfterDDL  bool
	applyCallCount int
}

type migrationFailureSandbox struct {
	fakeSandbox
	message string
}

func (m *migrationFailureSandbox) Data(_ context.Context, _ string, req projectdb.DataRequest) (projectdb.DataResult, error) {
	stmt := []projectdb.Statement{{Schema: "main", Action: "create table", SQL: `CREATE TABLE "orders" ("id" TEXT PRIMARY KEY)`}}
	if req.DryRun {
		return projectdb.DataResult{OK: true, Message: "1 statement ready.", Statements: stmt}, nil
	}
	return projectdb.DataResult{Message: m.message, Statements: stmt}, nil
}

func TestPublishStoresSanitizedSQLiteBeginFailureMessage(t *testing.T) {
	repo, _ := openMigrationTestRepo(t)
	const safeMessage = "The database did not start a transaction (SQLite error code 5: the database is busy)."
	e := newEnv(t, httpapi.Options{
		Sandbox:    &migrationFailureSandbox{message: safeMessage},
		Migrations: repo,
	})
	e.signedIn()
	seedProject(t, e, "mig-begin-failure", "backend", `{"kind":"backend","stackId":"nodejs","elements":[{"id":"e1","kind":"entity","name":"Orders","attributes":[{"id":"a1","name":"Title","dataType":"text"}]}]}`)

	dry := e.apiCall("POST", "/api/v1/projects/mig-begin-failure/publish", `{"dryRun":true}`, map[string]string{"Origin": issuer})
	if dry.StatusCode != http.StatusOK {
		t.Fatalf("dry run failed: %d %s", dry.StatusCode, readBody(dry))
	}
	var dryBody struct {
		PlanFingerprint string `json:"planFingerprint"`
	}
	if err := json.Unmarshal([]byte(readBody(dry)), &dryBody); err != nil || dryBody.PlanFingerprint == "" {
		t.Fatalf("missing dry-run fingerprint: %+v err=%v", dryBody, err)
	}

	response := e.apiCall("POST", "/api/v1/projects/mig-begin-failure/publish", `{"planFingerprint":"`+dryBody.PlanFingerprint+`"}`, map[string]string{"Origin": issuer})
	if response.StatusCode != http.StatusOK {
		t.Fatalf("failed migration should return its result: %d %s", response.StatusCode, readBody(response))
	}
	var body struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
		Journal struct {
			ErrorMessage string `json:"errorMessage"`
		} `json:"migration"`
	}
	if err := json.Unmarshal([]byte(readBody(response)), &body); err != nil {
		t.Fatal(err)
	}
	if body.OK || body.Message != safeMessage || body.Journal.ErrorMessage != safeMessage {
		t.Fatalf("safe BeginTx cause did not reach response and journal: %+v", body)
	}

	rows, err := repo.ListMigrations(context.Background(), "mig-begin-failure")
	if err != nil || len(rows) != 1 || rows[0].ErrorMessage != safeMessage || rows[0].Status != "failed" {
		t.Fatalf("safe BeginTx cause not persisted to migration journal: rows=%+v err=%v", rows, err)
	}
}

func (m *migrationRecoverySandbox) Data(_ context.Context, _ string, req projectdb.DataRequest) (projectdb.DataResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if req.DryRun {
		if m.ddlApplied {
			return projectdb.DataResult{OK: true, Applied: false, Message: "No changes.", Statements: []projectdb.Statement{}}, nil
		}
		return projectdb.DataResult{
			OK:      true,
			Applied: false,
			Message: "1 statement ready.",
			Statements: []projectdb.Statement{
				{Schema: "main", Action: "create table", SQL: `CREATE TABLE "orders" ("id" TEXT PRIMARY KEY)`},
			},
		}, nil
	}
	m.applyCallCount++
	m.ddlApplied = true
	if m.crashAfterDDL {
		m.crashAfterDDL = false
		return projectdb.DataResult{}, errors.Join(sandbox.ErrUnavailable, errors.New("simulated network drop after DDL"))
	}
	return projectdb.DataResult{
		OK:      true,
		Applied: true,
		Message: "Applied 1 statement.",
		Statements: []projectdb.Statement{
			{Schema: "main", Action: "create table", SQL: `CREATE TABLE "orders" ("id" TEXT PRIMARY KEY)`},
		},
	}, nil
}

func TestPublishMigrationPendingReconciliationConcurrencyAndFingerprint(t *testing.T) {
	repo, _ := openMigrationTestRepo(t)
	sb := &migrationRecoverySandbox{crashAfterDDL: true}
	e := newEnv(t, httpapi.Options{
		Sandbox:    sb,
		Migrations: repo,
	})
	e.signedIn()
	origin := map[string]string{"Origin": issuer}

	// Seed a backend project with one entity.
	const projData = `{"kind":"backend","stackId":"nodejs","elements":[{"id":"e1","kind":"entity","name":"Orders","attributes":[{"id":"a1","name":"Title","dataType":"text"}]}]}`
	seedProject(t, e, "mig-rec", "backend", projData)

	// 1. Dry-run returns planFingerprint; mismatched planFingerprint must fail with 409.
	rDry := e.apiCall("POST", "/api/v1/projects/mig-rec/publish", `{"dryRun":true}`, origin)
	if rDry.StatusCode != http.StatusOK {
		t.Fatalf("dryRun: %d %s", rDry.StatusCode, readBody(rDry))
	}
	var dryBody struct {
		PlanFingerprint string `json:"planFingerprint"`
	}
	_ = json.Unmarshal([]byte(readBody(rDry)), &dryBody)
	if dryBody.PlanFingerprint == "" {
		t.Fatalf("expected non-empty planFingerprint in dryRun response")
	}
	rStale := e.apiCall("POST", "/api/v1/projects/mig-rec/publish", `{"planFingerprint":"stale-fingerprint"}`, origin)
	if rStale.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 plan_changed for stale fingerprint, got %d (%s)", rStale.StatusCode, readBody(rStale))
	}

	// 2. Simulated failure AFTER external DDL: leaves pending journal row, returns 502/503.
	rCrash := e.apiCall("POST", "/api/v1/projects/mig-rec/publish", `{"planFingerprint":"`+dryBody.PlanFingerprint+`"}`, origin)
	if rCrash.StatusCode == http.StatusOK {
		t.Fatalf("expected failure when sandbox drops after DDL, got 200")
	}
	pending, err := repo.LatestPendingMigration(context.Background(), "mig-rec")
	if err != nil || pending.Version != 1 {
		t.Fatalf("expected pending v1 migration persisted before DDL, got %+v err=%v", pending, err)
	}

	// 3. Retry publish: reconciles pending -> applied WITHOUT re-applying DDL or incrementing version.
	rRetry := e.apiCall("POST", "/api/v1/projects/mig-rec/publish", `{}`, origin)
	if rRetry.StatusCode != http.StatusOK {
		t.Fatalf("reconcile publish failed: %d %s", rRetry.StatusCode, readBody(rRetry))
	}
	var retryResp struct {
		OK         bool `json:"ok"`
		Applied    bool `json:"applied"`
		Reconciled bool `json:"reconciled"`
	}
	_ = json.Unmarshal([]byte(readBody(rRetry)), &retryResp)
	if !retryResp.OK || !retryResp.Applied || !retryResp.Reconciled {
		t.Fatalf("expected reconciled=true applied=true, got %+v", retryResp)
	}
	if sb.applyCallCount != 1 {
		t.Fatalf("expected DDL apply to run only once, ran %d times", sb.applyCallCount)
	}
	list, err := repo.ListMigrations(context.Background(), "mig-rec")
	if err != nil || len(list) != 1 || list[0].Status != "applied" || list[0].Version != 1 {
		t.Fatalf("expected single reconciled v1 applied migration, got %+v (err=%v)", list, err)
	}

	// 4. Concurrent publishes on a fresh project serialize and never duplicate versions.
	sb2 := &migrationRecoverySandbox{}
	e2 := newEnv(t, httpapi.Options{Sandbox: sb2, Migrations: repo})
	e2.signedIn()
	seedProject(t, e2, "mig-conc", "backend", projData)

	rDry2 := e2.apiCall("POST", "/api/v1/projects/mig-conc/publish", `{"dryRun":true}`, map[string]string{"Origin": issuer})
	var dryBody2 struct {
		PlanFingerprint string `json:"planFingerprint"`
	}
	_ = json.Unmarshal([]byte(readBody(rDry2)), &dryBody2)
	concBody := `{"planFingerprint":"` + dryBody2.PlanFingerprint + `"}`

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = e2.apiCall("POST", "/api/v1/projects/mig-conc/publish", concBody, map[string]string{"Origin": issuer})
		}()
	}
	wg.Wait()
	concList, err := repo.ListMigrations(context.Background(), "mig-conc")
	if err != nil || len(concList) != 1 || concList[0].Version != 1 {
		t.Fatalf("expected serialized concurrent publishes to produce exactly 1 v1 migration, got %+v (err=%v)", concList, err)
	}

	// 5. Publish and rollback serialize on the same per-project lock without racing.
	var prWg sync.WaitGroup
	prWg.Add(2)
	go func() {
		defer prWg.Done()
		_ = e2.apiCall("POST", "/api/v1/projects/mig-conc/migrations/"+concList[0].ID+"/rollback", `{}`, map[string]string{"Origin": issuer})
	}()
	go func() {
		defer prWg.Done()
		_ = e2.apiCall("POST", "/api/v1/projects/mig-conc/publish", concBody, map[string]string{"Origin": issuer})
	}()
	prWg.Wait()
}

func openMigrationTestRepo(t *testing.T) (*store.Repo, func()) {
	t.Helper()
	db, err := store.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return store.NewRepo(db), func() {}
}
