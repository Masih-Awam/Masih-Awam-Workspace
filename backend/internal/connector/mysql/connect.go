package mysql

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

const connectTimeout = 5 * time.Second

// Connector tests, syncs, and queries MySQL and MariaDB databases.
type Connector struct {
	cfg    projectdb.Config
	engine string // "mysql" or "mariadb"
}

func New(cfg projectdb.Config, engine string) *Connector {
	if engine != "mariadb" {
		engine = "mysql"
	}
	return &Connector{cfg: cfg, engine: engine}
}

func fail(format string, args ...any) projectdb.Result { return projectdb.Fail(format, args...) }

var mysqlModes = []string{"DISABLED", "PREFERRED", "REQUIRED", "VERIFY_CA", "VERIFY_IDENTITY"}
var tlsSeq atomic.Uint64

func parseCerts(mode string, ssl projectdb.SSL, host string) (tlsName string, encrypted bool, problem string) {
	hasCA := strings.TrimSpace(ssl.CA) != ""
	hasCert := strings.TrimSpace(ssl.Cert) != ""
	hasKey := strings.TrimSpace(ssl.Key) != ""
	if hasCert != hasKey {
		return "", false, "Both a client certificate and a client key are required together."
	}
	if (mode == "VERIFY_CA" || mode == "VERIFY_IDENTITY") && !hasCA {
		return "", false, "This encryption mode requires a CA certificate."
	}
	switch mode {
	case "DISABLED":
		return "false", false, ""
	case "PREFERRED":
		if !hasCert {
			return "preferred", false, ""
		}
	case "REQUIRED":
		if !hasCert {
			return "skip-verify", true, ""
		}
	}

	tlsCfg := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: mode != "VERIFY_IDENTITY",
	}
	if mode == "VERIFY_IDENTITY" {
		tlsCfg.ServerName = host
	}
	if hasCA {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(ssl.CA)) {
			return "", false, "The CA certificate could not be read as PEM."
		}
		tlsCfg.RootCAs = pool
		if mode == "VERIFY_CA" {
			// Verify chain against RootCAs without hostname check.
			tlsCfg.InsecureSkipVerify = true
			tlsCfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
				if len(rawCerts) == 0 {
					return errors.New("server presented no certificates")
				}
				certs := make([]*x509.Certificate, len(rawCerts))
				for i, raw := range rawCerts {
					c, err := x509.ParseCertificate(raw)
					if err != nil {
						return err
					}
					certs[i] = c
				}
				opts := x509.VerifyOptions{
					Roots:         pool,
					Intermediates: x509.NewCertPool(),
				}
				for _, ic := range certs[1:] {
					opts.Intermediates.AddCert(ic)
				}
				_, err := certs[0].Verify(opts)
				return err
			}
		}
	}
	if hasCert {
		cert, err := tls.X509KeyPair([]byte(ssl.Cert), []byte(ssl.Key))
		if err != nil {
			return "", false, "The client certificate or private key could not be read as PEM."
		}
		tlsCfg.Certificates = []tls.Certificate{cert}
	}

	name := fmt.Sprintf("mawam_%d", tlsSeq.Add(1))
	if err := mysqldriver.RegisterTLSConfig(name, tlsCfg); err != nil {
		return "", false, "The TLS configuration could not be registered."
	}
	return name, mode != "DISABLED" && mode != "PREFERRED", ""
}

var sqlOpen = sql.Open

func (c *Connector) dial(ctx context.Context, req projectdb.Request, multiStatements bool) (*sql.DB, bool, *projectdb.Result) {
	bad := func(r projectdb.Result) (*sql.DB, bool, *projectdb.Result) { return nil, false, &r }
	if req.Engine != "" && req.Engine != "mysql" && req.Engine != "mariadb" {
		return bad(fail("This connector only works with MySQL and MariaDB."))
	}
	if r := projectdb.CheckHost(c.cfg, req.Host); r != nil {
		return bad(*r)
	}
	switch {
	case req.Port < 1 || req.Port > 65535:
		return bad(fail("Enter a port between 1 and 65535."))
	case strings.TrimSpace(req.Database) == "" || len(req.Database) > projectdb.MaxField || projectdb.HasControl(req.Database):
		return bad(fail("Enter the database name."))
	case strings.TrimSpace(req.Username) == "" || len(req.Username) > projectdb.MaxField || projectdb.HasControl(req.Username):
		return bad(fail("Enter the user name."))
	case len(req.Password) > projectdb.MaxPassword:
		return bad(fail("The password is too long."))
	}

	mode := strings.ToUpper(strings.TrimSpace(req.SSL.Mode))
	if mode == "" {
		mode = "PREFERRED"
	}
	if !slices.Contains(mysqlModes, mode) {
		return bad(fail("Unknown encryption mode."))
	}
	host := strings.ToLower(strings.TrimSpace(req.Host))
	tlsName, encrypted, problem := parseCerts(mode, req.SSL, host)
	if problem != "" {
		return bad(fail("%s", problem))
	}

	cfg := mysqldriver.NewConfig()
	cfg.Net = "tcp"
	cfg.Addr = fmt.Sprintf("%s:%d", host, req.Port)
	cfg.User = req.Username
	cfg.Passwd = req.Password
	cfg.DBName = req.Database
	cfg.TLSConfig = tlsName
	cfg.Timeout = connectTimeout
	cfg.ReadTimeout = 20 * time.Second
	cfg.WriteTimeout = 20 * time.Second
	cfg.MultiStatements = multiStatements
	cfg.InterpolateParams = true

	db, err := sqlOpen("mysql", cfg.FormatDSN())
	if err != nil {
		return bad(fail("These settings cannot be used."))
	}
	db.SetMaxOpenConns(1)

	pingCtx, cancel := context.WithTimeout(ctx, connectTimeout+2*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return bad(fail("%s", describeMySQLError(err, host, req.Port)))
	}
	return db, encrypted, nil
}

func describeMySQLError(err error, host string, port int) string {
	var myErr *mysqldriver.MySQLError
	if errors.As(err, &myErr) {
		switch myErr.Number {
		case 1045:
			return "Authentication failed. Check the user name and password."
		case 1049:
			return "That database does not exist on the server."
		}
		return fmt.Sprintf("Database error (%d): %s", myErr.Number, strings.TrimSpace(myErr.Message))
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Sprintf("Connection to database server at %s:%d timed out. Make sure the server is running and accessible on the network.", host, port)
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) || errors.As(err, &netErr) || strings.Contains(strings.ToLower(err.Error()), "connection refused") {
		return fmt.Sprintf("Cannot reach database server at %s:%d. Make sure the server is running and accessible on the network.", host, port)
	}
	return "Unable to connect to the database server. Check your connection settings and try again."
}

// Test connects and reads the server version.
func (c *Connector) Test(ctx context.Context, req projectdb.Request) projectdb.Result {
	db, encrypted, failed := c.dial(ctx, req, false)
	if failed != nil {
		return *failed
	}
	defer func() { _ = db.Close() }()

	var version string
	_ = db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&version)
	label := "MySQL"
	if c.engine == "mariadb" || strings.Contains(strings.ToLower(version), "mariadb") {
		label = "MariaDB"
	}
	verPart := ""
	if v := strings.Fields(version); len(v) > 0 {
		verPart = " " + strings.SplitN(v[0], "-", 2)[0]
	}
	return projectdb.Result{
		OK:        true,
		Message:   fmt.Sprintf("Connected to %s%s.", label, verPart),
		Encrypted: encrypted,
	}
}
