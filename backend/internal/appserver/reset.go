package appserver

import (
	"context"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"golang.org/x/term"
)

const maxPasswordInputBytes = 64 * 1024

// ResetOptions configures administrator password reset credential resolution and execution.
type ResetOptions struct {
	Config            *config.Config
	PasswordFile      string
	PasswordStdin     bool
	LegacyPasswordSet bool
	Stdin             io.Reader
	Stderr            io.Writer
	IsTTY             func() bool
	ReadPassword      func(prompt string) (string, error)
	ReadPasswordFD    func(fd int) ([]byte, error)
}

// ResetAdminPassword validates credential sources (rejecting retired --password and conflicting
// sources before touching the database), resolves and validates the new password, updates the
// administrator account, removes any legacy bootstrap file, and closes the DB cleanly.
func ResetAdminPassword(ctx context.Context, opts ResetOptions) (string, error) {
	password, err := resolveResetPassword(opts)
	if err != nil {
		return "", err
	}
	if err := config.ValidateAdminPassword(password); err != nil {
		return "", err
	}

	cfg := opts.Config
	if cfg == nil {
		cfg, err = config.Load()
		if err != nil {
			return "", err
		}
	}

	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = store.Close(db)
	}()

	if err := store.Migrate(db); err != nil {
		return "", err
	}
	repo := store.NewRepo(db)
	if err := store.ResetAdminPassword(ctx, repo, cfg.AdminEmail, password); err != nil {
		return "", fmt.Errorf("reset admin password: %w", err)
	}
	if cfg.AdminBootstrapFile != "" {
		_ = os.Remove(cfg.AdminBootstrapFile)
	}
	return cfg.AdminEmail, nil
}

func resolveResetPassword(opts ResetOptions) (string, error) {
	if opts.LegacyPasswordSet {
		return "", fmt.Errorf("the --password flag has been retired because CLI arguments are exposed in process listings (ps / /proc); use a hidden interactive prompt, --password-file, --password-stdin, or ADMIN_PASSWORD_FILE instead")
	}

	passwordFile := strings.TrimSpace(opts.PasswordFile)
	envPasswordFile := os.Getenv("ADMIN_PASSWORD_FILE")
	envPassword := os.Getenv("ADMIN_PASSWORD")

	var sources []string
	if passwordFile != "" {
		sources = append(sources, "--password-file")
	}
	if opts.PasswordStdin {
		sources = append(sources, "--password-stdin")
	}
	if envPasswordFile != "" {
		sources = append(sources, "ADMIN_PASSWORD_FILE")
	}
	if envPassword != "" {
		sources = append(sources, "ADMIN_PASSWORD")
	}
	if len(sources) > 1 {
		return "", fmt.Errorf("conflicting password sources (%s): specify only one of --password-file, --password-stdin, ADMIN_PASSWORD_FILE, or ADMIN_PASSWORD", strings.Join(sources, ", "))
	}

	switch {
	case passwordFile != "":
		return readStrictPasswordFile(passwordFile)
	case opts.PasswordStdin:
		in := opts.Stdin
		if in == nil {
			in = os.Stdin
		}
		b, err := io.ReadAll(io.LimitReader(in, maxPasswordInputBytes))
		if err != nil {
			return "", fmt.Errorf("read password from stdin: %w", err)
		}
		return trimSingleLineEnding(string(b)), nil
	case envPasswordFile != "":
		b, err := os.ReadFile(envPasswordFile)
		if err != nil {
			return "", fmt.Errorf("ADMIN_PASSWORD_FILE: %w", err)
		}
		return trimSingleLineEnding(string(b)), nil
	case envPassword != "":
		return envPassword, nil
	default:
		inFile := os.Stdin
		if f, ok := opts.Stdin.(*os.File); ok && f != nil {
			inFile = f
		}
		isTTY := opts.IsTTY
		if isTTY == nil {
			isTTY = func() bool {
				return isTerminalFile(inFile)
			}
		}
		if !isTTY() {
			return "", fmt.Errorf("no password source provided and stdin is not a TTY; run interactively in a terminal or provide --password-file, --password-stdin, ADMIN_PASSWORD_FILE, or ADMIN_PASSWORD")
		}
		readPW := opts.ReadPassword
		if readPW == nil {
			stderr := opts.Stderr
			if stderr == nil {
				stderr = os.Stderr
			}
			readPW = func(prompt string) (string, error) {
				return readHiddenTTYPassword(inFile, stderr, prompt, opts.ReadPasswordFD)
			}
		}
		first, err := readPW("New administrator password: ")
		if err != nil {
			return "", err
		}
		confirm, err := readPW("Confirm new administrator password: ")
		if err != nil {
			return "", err
		}
		if first != confirm {
			return "", fmt.Errorf("passwords do not match")
		}
		return first, nil
	}
}

func readStrictPasswordFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("--password-file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("--password-file %q must be a regular file", path)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("--password-file %q has overly permissive mode %04o; restrict access to owner only (e.g. chmod 600)", path, info.Mode().Perm())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("--password-file: %w", err)
	}
	return trimSingleLineEnding(string(b)), nil
}

func trimSingleLineEnding(s string) string {
	s = strings.TrimSuffix(s, "\n")
	s = strings.TrimSuffix(s, "\r")
	return s
}

func isTerminalFile(in *os.File) bool {
	if in == nil {
		return false
	}
	return term.IsTerminal(int(in.Fd()))
}

func readHiddenTTYPassword(in *os.File, out io.Writer, prompt string, readFD func(fd int) ([]byte, error)) (string, error) {
	if in == nil {
		return "", fmt.Errorf("cannot read password with terminal echo suppressed: stdin is unavailable; use --password-file, --password-stdin, or ADMIN_PASSWORD_FILE instead")
	}
	if readFD == nil {
		if !term.IsTerminal(int(in.Fd())) {
			return "", fmt.Errorf("cannot disable terminal echo because stdin is not a terminal; aborting without reading plaintext — use --password-file, --password-stdin, or ADMIN_PASSWORD_FILE instead")
		}
		readFD = term.ReadPassword
	}
	if _, err := fmt.Fprint(out, prompt); err != nil {
		return "", err
	}
	pwBytes, err := readFD(int(in.Fd()))
	_, _ = fmt.Fprintln(out)
	if err != nil {
		return "", fmt.Errorf("failed to read password with terminal echo suppressed (%w); aborting without reading plaintext — use --password-file, --password-stdin, or ADMIN_PASSWORD_FILE instead", err)
	}
	return trimSingleLineEnding(string(pwBytes)), nil
}
