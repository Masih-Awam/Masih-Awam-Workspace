package mysql

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func liveRequest(t *testing.T, prefix, engine string) (*Connector, projectdb.Request) {
	t.Helper()
	host := os.Getenv(prefix + "_HOST")
	if host == "" {
		t.Skipf("set %s_HOST to run live %s integration tests", prefix, engine)
	}
	port, _ := strconv.Atoi(os.Getenv(prefix + "_PORT"))
	if port == 0 {
		port = 3306
	}
	user := os.Getenv(prefix + "_USER")
	pass := os.Getenv(prefix + "_PASSWORD")
	db := os.Getenv(prefix + "_DB")
	return New(projectdb.Config{Hosts: []string{host}}, engine), projectdb.Request{
		Engine:   engine,
		Host:     host,
		Port:     port,
		Database: db,
		Username: user,
		Password: pass,
		SSL:      projectdb.SSL{Mode: "DISABLED"},
	}
}

func TestBuildSyncPlanCreateAlterAndIdempotent(t *testing.T) {
	live := LiveState{
		Tables: map[string]LiveTable{
			"Company": {
				Name: "Company",
				Columns: map[string]LiveColumn{
					"Id":        {Name: "Id", TypeSQL: "bigint(20)", Nullable: false},
					"Code":      {Name: "Code", TypeSQL: "varchar(20)", Nullable: false},
					"CreatedAt": {Name: "CreatedAt", TypeSQL: "datetime", Nullable: false, Default: "current_timestamp()", HasDef: true},
				},
				FKs: map[string]LiveFK{},
			},
		},
	}

	req := projectdb.DataRequest{
		Action: projectdb.ActionSync,
		Tables: []projectdb.Table{
			{
				Name: "Company",
				Columns: []projectdb.Column{
					{Name: "Code", Type: "text", Length: 20, Mandatory: true},
					{Name: "CreatedAt", Type: "dateTime", Mandatory: true, System: "audit"},
				},
			},
		},
	}

	plan, err := BuildSyncPlan(req, live)
	if err != nil {
		t.Fatalf("BuildSyncPlan failed: %v", err)
	}
	if len(plan) != 0 {
		t.Fatalf("expected 0 statements for matching live table, got %+v", plan)
	}
}

func runLiveSuite(t *testing.T, c *Connector, conn projectdb.Request, table string) {
	ctx := context.Background()

	// 1. Test connection.
	res := c.Test(ctx, conn)
	if !res.OK {
		t.Fatalf("Test failed: %+v", res)
	}

	tables := []projectdb.Table{
		{
			Name: table,
			Columns: []projectdb.Column{
				{Name: "Code", Type: "text", Length: 20, Mandatory: true},
				{Name: "Amount", Type: "integer", Default: "10"},
				{Name: "IsActive", Type: "boolean", Mandatory: true, Default: "True"},
				{Name: "CreatedAt", Type: "dateTime", Mandatory: true, System: "audit"},
			},
		},
	}
	t.Cleanup(func() {
		_ = c.Sync(ctx, projectdb.DataRequest{
			Action:         projectdb.ActionSync,
			Connection:     conn,
			PreviousTables: tables,
			Tables:         []projectdb.Table{},
		})
	})

	// 2. Sync create table, then verify 2nd dry-run is idempotent (0 statements).
	s1 := c.Sync(ctx, projectdb.DataRequest{Action: projectdb.ActionSync, Connection: conn, Tables: tables})
	if !s1.OK || !s1.Applied {
		t.Fatalf("Sync 1 failed: %+v", s1)
	}
	s2 := c.Sync(ctx, projectdb.DataRequest{Action: projectdb.ActionSync, Connection: conn, Tables: tables, DryRun: true})
	if !s2.OK || len(s2.Statements) != 0 {
		t.Fatalf("expected idempotent 0 statements on Sync 2, got: %+v", s2)
	}

	// 3. CRUD via Data.
	ins := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionInsert,
		Connection: conn,
		Table:      table,
		Values:     map[string]string{"Code": "ACME", "IsActive": "True"},
	})
	if !ins.OK || ins.ID == "" {
		t.Fatalf("Insert failed: %+v", ins)
	}

	listed := c.Data(ctx, projectdb.DataRequest{Action: projectdb.ActionList, Connection: conn, Table: table})
	if !listed.OK || listed.Total != 1 || len(listed.Rows) != 1 {
		t.Fatalf("List failed: %+v", listed)
	}

	// 4. Query console (SELECT + ReadOnly block).
	qOK := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "SELECT `Code`, `Amount` FROM `" + table + "` LIMIT 5",
		ReadOnly:   true,
	})
	if !qOK.OK || len(qOK.Rows) != 1 || *qOK.Rows[0][0] != "ACME" {
		t.Fatalf("Query SELECT failed: %+v", qOK)
	}

	for _, blocked := range []string{
		"INSERT INTO `" + table + "` (`Code`, `IsActive`) VALUES ('NOPE', 1)",
		"UPDATE `" + table + "` SET `Code` = 'NOPE'",
		"DELETE FROM `" + table + "`",
		"CREATE TABLE `" + table + "_ro` (`Id` INT)",
		"DROP TABLE `" + table + "`",
		"ALTER TABLE `" + table + "` ADD COLUMN `Extra` INT",
	} {
		qRO := c.Data(ctx, projectdb.DataRequest{
			Action:     projectdb.ActionQuery,
			Connection: conn,
			SQL:        blocked,
			ReadOnly:   true,
		})
		msg := strings.ToLower(qRO.Message)
		if qRO.OK || (!strings.Contains(msg, "read only") && !strings.Contains(msg, "read-only")) {
			t.Fatalf("expected read-only error for %q, got: %+v", blocked, qRO)
		}
	}

	inj := "' OR '1'='1"
	qInj := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "SELECT `Code` FROM `" + table + "` WHERE `Code` = ?",
		Params:     []*string{&inj},
		ReadOnly:   true,
	})
	if !qInj.OK || len(qInj.Rows) != 0 {
		t.Fatalf("expected 0 rows for parameterized SQL injection payload, got: %+v", qInj)
	}

	// Verify schema and data remain unchanged after blocked read-only statements.
	qVerify := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "SELECT `Code` FROM `" + table + "`",
		ReadOnly:   true,
	})
	if !qVerify.OK || len(qVerify.Rows) != 1 || *qVerify.Rows[0][0] != "ACME" {
		t.Fatalf("expected table %s to remain unchanged with 1 row ACME, got: %+v", table, qVerify)
	}
	qNoROTable := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "SHOW TABLES LIKE '" + table + "_ro'",
		ReadOnly:   true,
	})
	if !qNoROTable.OK || len(qNoROTable.Rows) != 0 {
		t.Fatalf("expected %s_ro not to be created, got: %+v", table, qNoROTable)
	}

	// Verify allowed non-read-only write & cleanup succeed when ReadOnly=false.
	wIns := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "INSERT INTO `" + table + "` (`Code`, `IsActive`) VALUES ('ALLOW', 1)",
		ReadOnly:   false,
	})
	if !wIns.OK || wIns.RowsAffected != 1 {
		t.Fatalf("expected ReadOnly=false INSERT to succeed, got: %+v", wIns)
	}
	wDel := c.Data(ctx, projectdb.DataRequest{
		Action:     projectdb.ActionQuery,
		Connection: conn,
		SQL:        "DELETE FROM `" + table + "` WHERE `Code` = 'ALLOW'",
		ReadOnly:   false,
	})
	if !wDel.OK || wDel.RowsAffected != 1 {
		t.Fatalf("expected ReadOnly=false DELETE cleanup to succeed, got: %+v", wDel)
	}
}

func TestMySQLReadOnlyStatementGuard(t *testing.T) {
	allowed := []string{
		"SELECT 1",
		"  /* comment */ SELECT `Code` FROM `Users` WHERE `Name` = 'CREATE TABLE; DROP TABLE'",
		"SHOW TABLES",
		"EXPLAIN SELECT * FROM `Users`",
		"WITH cte AS (SELECT 1) SELECT * FROM cte;",
	}
	for _, q := range allowed {
		if !isReadOnlySQLStatement(q) {
			t.Fatalf("expected statement to be allowed in read-only mode: %q", q)
		}
	}

	blocked := []string{
		"CREATE TABLE `evil` (`id` INT)",
		"DROP TABLE `Users`",
		"ALTER TABLE `Users` ADD COLUMN `x` INT",
		"INSERT INTO `Users` (`Code`) VALUES ('x')",
		"UPDATE `Users` SET `Code` = 'x'",
		"DELETE FROM `Users`",
		"SELECT 1; DROP TABLE `Users`",
		"SELECT * FROM `Users` FOR UPDATE",
		"SELECT * FROM `Users` LOCK IN SHARE MODE",
		"SELECT * FROM `Users` INTO OUTFILE '/tmp/out.txt'",
	}
	for _, q := range blocked {
		if isReadOnlySQLStatement(q) {
			t.Fatalf("expected statement to be blocked in read-only mode: %q", q)
		}
	}
}

func TestLiveMySQL(t *testing.T) {
	c, conn := liveRequest(t, "TEST_MYSQL", "mysql")
	runLiveSuite(t, c, conn, "ItestMySQL")
}

func TestLiveMariaDB(t *testing.T) {
	c, conn := liveRequest(t, "TEST_MARIADB", "mariadb")
	runLiveSuite(t, c, conn, "ItestMariaDB")
}
