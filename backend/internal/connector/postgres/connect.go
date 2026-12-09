package postgres

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

const connectTimeout = 5 * time.Second

// Connector tests and changes PostgreSQL databases.
type Connector struct{ cfg projectdb.Config }

func New(cfg projectdb.Config) *Connector { return &Connector{cfg: cfg} }

func fail(format string, args ...any) projectdb.Result { return projectdb.Fail(format, args...) }

var pgModes = []string{"disable", "allow", "prefer", "require", "verify-ca", "verify-full"}

// dial validates a PostgreSQL connection request and opens the connection. On failure the Result says what to fix.
// The caller closes the connection.
func (c *Connector) dial(ctx context.Context, req projectdb.Request) (conn *pgconn.PgConn, encrypted bool, failed *projectdb.Result) {
	bad := func(r projectdb.Result) (*pgconn.PgConn, bool, *projectdb.Result) { return nil, false, &r }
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
	mode := req.SSL.Mode
	if mode == "" {
		mode = "prefer"
	}
	if !contains(pgModes, mode) {
		return bad(fail("Unknown encryption mode."))
	}
	roots, clientCert, problem := parseCerts(mode, req.SSL)
	if problem != "" {
		return bad(fail("%s", problem))
	}

	host := strings.ToLower(strings.TrimSpace(req.Host))
	// host, port and sslmode are validated above, so building the string is safe. The free-text fields are set
	// on the config afterwards instead of going through the connection string.
	cfg, err := pgconn.ParseConfig(fmt.Sprintf("host=%s port=%d sslmode=%s", host, req.Port, mode))
	if err != nil {
		return bad(fail("These settings cannot be used."))
	}
	cfg.Database, cfg.User, cfg.Password = req.Database, req.Username, req.Password
	cfg.ConnectTimeout = connectTimeout
	patch := func(c *tls.Config) {
		if c == nil {
			return
		}
		if roots != nil {
			c.RootCAs = roots
		}
		if clientCert != nil {
			c.Certificates = []tls.Certificate{*clientCert}
		}
	}
	patch(cfg.TLSConfig)
	for _, fb := range cfg.Fallbacks {
		patch(fb.TLSConfig)
	}

	ctx, cancel := context.WithTimeout(ctx, connectTimeout+2*time.Second)
	defer cancel()
	conn, err = pgconn.ConnectConfig(ctx, cfg)
	if err != nil {
		return bad(fail("%s", describePgError(err, host, req.Port)))
	}
	_, encrypted = conn.Conn().(*tls.Conn)
	return conn, encrypted, nil
}

// Test connects, reads the server version and lists the schemas the user may use.
func (c *Connector) Test(ctx context.Context, req projectdb.Request) projectdb.Result {
	conn, encrypted, failed := c.dial(ctx, req)
	if failed != nil {
		return *failed
	}
	defer func() { _ = conn.Close(context.Background()) }()

	version := ""
	if rr := conn.ExecParams(ctx, "SHOW server_version", nil, nil, nil, nil).Read(); rr.Err == nil && len(rr.Rows) == 1 {
		version = " " + strings.Fields(string(rr.Rows[0][0]))[0]
	}
	schemas, err := listSchemas(ctx, conn)
	if err != nil {
		return fail("Connected, but the schemas could not be read.")
	}
	message := "Connected to PostgreSQL" + version + "."
	if len(schemas) == 0 {
		message = "Connected, but this user can use no schema."
	}
	return projectdb.Result{OK: true, Message: message, Encrypted: encrypted, Schemas: schemas}
}

// listSchemas returns the schemas the user may create tables in or read from. System schemas (pg_catalog,
// information_schema, pg_toast, temporary ones) are left out, and so is any schema without USAGE for this user.
func listSchemas(ctx context.Context, conn *pgconn.PgConn) ([]string, error) {
	rr := conn.ExecParams(ctx,
		"SELECT nspname FROM pg_catalog.pg_namespace "+
			"WHERE nspname NOT LIKE 'pg\\_%' AND nspname <> 'information_schema' "+
			"AND has_schema_privilege(current_user, oid, 'USAGE') ORDER BY nspname",
		nil, nil, nil, nil).Read()
	if rr.Err != nil {
		return nil, rr.Err
	}
	schemas := make([]string, 0, len(rr.Rows))
	for _, row := range rr.Rows {
		if len(row) == 1 {
			schemas = append(schemas, string(row[0]))
		}
	}
	return schemas, nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// parseCerts reads the PEM the user supplied. The last return value is a message for the user, or "".
func parseCerts(mode string, ssl projectdb.SSL) (*x509.CertPool, *tls.Certificate, string) {
	for _, pem := range []string{ssl.CA, ssl.Cert, ssl.Key} {
		if len(pem) > projectdb.MaxPEM {
			return nil, nil, "A certificate file is too large."
		}
	}
	var roots *x509.CertPool
	if ssl.CA != "" {
		roots = x509.NewCertPool()
		if !roots.AppendCertsFromPEM([]byte(ssl.CA)) {
			return nil, nil, "The CA certificate is not valid PEM."
		}
	}
	if (mode == "verify-ca" || mode == "verify-full") && roots == nil {
		return nil, nil, "Select the CA certificate to verify the server."
	}
	if (ssl.Cert == "") != (ssl.Key == "") {
		return nil, nil, "Select both the client certificate and its private key, or neither."
	}
	var clientCert *tls.Certificate
	if ssl.Cert != "" {
		pair, err := tls.X509KeyPair([]byte(ssl.Cert), []byte(ssl.Key))
		if err != nil {
			return nil, nil, "The client certificate and private key do not match or are not valid PEM."
		}
		clientCert = &pair
	}
	return roots, clientCert, ""
}

// describePgError turns a driver error into advice, without passing the raw text on.
func describePgError(err error, host string, port int) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "28P01", "28000":
			return "The user name or password was refused."
		case "3D000":
			return "The server is reachable, but that database does not exist."
		case "42501":
			return "That user is not allowed to connect to this database."
		case "53300":
			return "The server has too many connections right now."
		}
		return "The server refused the connection."
	}
	var certErr x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	var invalid x509.CertificateInvalidError
	switch {
	case errors.As(err, &certErr), errors.As(err, &invalid):
		return "The server certificate is not trusted by the CA you selected."
	case errors.As(err, &hostErr):
		return "The server certificate does not match the host name."
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Sprintf("Connection to database server at %s:%d timed out. Make sure the server is running and accessible on the network.", host, port)
	}
	var netErr net.Error
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) || errors.As(err, &netErr) {
		return fmt.Sprintf("Cannot reach database server at %s:%d. Make sure the server is running and accessible on the network.", host, port)
	}
	if strings.Contains(strings.ToLower(err.Error()), "tls") || strings.Contains(strings.ToLower(err.Error()), "ssl") {
		return "The encryption settings do not match what the server supports."
	}
	return "Unable to connect to the database server. Check your connection settings and try again."
}
