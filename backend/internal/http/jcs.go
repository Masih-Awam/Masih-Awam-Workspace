package httpapi

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

var (
	errInvalidUTF8    = errors.New("jcs: invalid UTF-8 in string")
	errLoneSurrogate  = errors.New("jcs: lone surrogate code point is forbidden by RFC 8785")
	errNonFiniteFloat = errors.New("jcs: NaN and Infinity are not valid JSON numbers")
)

// ExactCoverageEvidence records exact covered/total counts for low-code verification.
type ExactCoverageEvidence struct {
	TargetsCovered  int    `json:"targets_covered"`
	TargetsTotal    int    `json:"targets_total"`
	NodesCovered    int    `json:"nodes_covered"`
	NodesTotal      int    `json:"nodes_total"`
	BranchesCovered int    `json:"branches_covered"`
	BranchesTotal   int    `json:"branches_total"`
	Status          string `json:"status"`
}

// VerificationReceipt is the unified v2 revision-bound verification wire contract shared across Go and TypeScript.
type VerificationReceipt struct {
	SchemaVersion           int                    `json:"schema_version"`
	AccountID               string                 `json:"account_id"`
	ProjectID               string                 `json:"project_id"`
	ContractRevision        int                    `json:"contract_revision"`
	ContractDigest          string                 `json:"contract_digest"`
	BaseRevision            string                 `json:"base_revision"`
	AppliedRevision         string                 `json:"applied_revision"`
	CandidateDigest         string                 `json:"candidate_digest"`
	GenerationRunID         string                 `json:"generation_run_id"`
	RunID                   string                 `json:"run_id"`
	IssuedAt                string                 `json:"issued_at"`
	Status                  string                 `json:"status"`
	Applied                 bool                   `json:"applied"`
	RequirementResults      map[string]string      `json:"requirement_results"`
	CompilerDiagnostics     []string               `json:"compiler_diagnostics"`
	CompilerWarnings        int                    `json:"compiler_warnings"`
	TestsPassed             bool                   `json:"tests_passed"`
	CoveragePercent         float64                `json:"coverage_percent"`
	ExactCoverage           *ExactCoverageEvidence `json:"exact_coverage,omitempty"`
	MeaningfulAssertions    int                    `json:"meaningful_assertions"`
	UnavailableCapabilities []string               `json:"unavailable_capabilities,omitempty"`
	BrowserVerified         bool                   `json:"browser_verified"`
	BrowserErrors           []string               `json:"browser_errors"`
	Viewports               []string               `json:"viewports"`
	ToolchainAvailable      bool                   `json:"toolchain_available"`
	Signature               string                 `json:"signature,omitempty"`
}

func validateInputValue(v any) error {
	if v == nil {
		return nil
	}
	return validateReflectValue(reflect.ValueOf(v))
}

func validateReflectValue(rv reflect.Value) error {
	for rv.Kind() == reflect.Interface || rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	switch rv.Kind() {
	case reflect.String:
		return validateJCSString(rv.String())
	case reflect.Slice, reflect.Array:
		for i := 0; i < rv.Len(); i++ {
			if err := validateReflectValue(rv.Index(i)); err != nil {
				return err
			}
		}
	case reflect.Map:
		for _, key := range rv.MapKeys() {
			if err := validateReflectValue(key); err != nil {
				return err
			}
			if err := validateReflectValue(rv.MapIndex(key)); err != nil {
				return err
			}
		}
	case reflect.Struct:
		for i := 0; i < rv.NumField(); i++ {
			if rv.Type().Field(i).PkgPath != "" {
				continue
			}
			if err := validateReflectValue(rv.Field(i)); err != nil {
				return err
			}
		}
	}
	return nil
}

// CanonicalJSON serializes an arbitrary Go value according to RFC 8785 (JCS),
// rejecting invalid UTF-8, lone surrogates (U+D800..U+DFFF), and non-finite numbers.
func CanonicalJSON(v any) ([]byte, error) {
	if err := validateInputValue(v); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := writeJCS(&buf, parsed); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func validateJCSString(s string) error {
	if !utf8.ValidString(s) {
		return errInvalidUTF8
	}
	for _, r := range s {
		if r >= 0xD800 && r <= 0xDFFF {
			return errLoneSurrogate
		}
	}
	return nil
}

func writeJCSString(buf *bytes.Buffer, s string) error {
	if err := validateJCSString(s); err != nil {
		return err
	}
	buf.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			buf.WriteString(`\"`)
		case '\\':
			buf.WriteString(`\\`)
		case '\b':
			buf.WriteString(`\b`)
		case '\f':
			buf.WriteString(`\f`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(buf, `\u%04x`, r)
			} else {
				buf.WriteRune(r)
			}
		}
	}
	buf.WriteByte('"')
	return nil
}

func compareUTF16(a, b string) int {
	ua := utf16.Encode([]rune(a))
	ub := utf16.Encode([]rune(b))
	n := len(ua)
	if len(ub) < n {
		n = len(ub)
	}
	for i := 0; i < n; i++ {
		if ua[i] < ub[i] {
			return -1
		}
		if ua[i] > ub[i] {
			return 1
		}
	}
	if len(ua) < len(ub) {
		return -1
	}
	if len(ua) > len(ub) {
		return 1
	}
	return 0
}

func writeJCS(buf *bytes.Buffer, v any) error {
	switch val := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if val {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case string:
		return writeJCSString(buf, val)
	case json.Number:
		f, err := val.Float64()
		if err != nil {
			return err
		}
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return errNonFiniteFloat
		}
		if f == 0 {
			buf.WriteByte('0')
			return nil
		}
		abs := math.Abs(f)
		// Match RFC 8785 §3.2.2.3 / Appendix B ECMAScript Number.toString().
		if f == math.Trunc(f) && abs <= 9007199254740991 {
			buf.WriteString(strconv.FormatInt(int64(f), 10))
		} else if abs >= 1e-6 && abs < 1e21 {
			buf.WriteString(strconv.FormatFloat(f, 'f', -1, 64))
		} else {
			buf.WriteString(formatECMAExponential(f))
		}
	case []any:
		buf.WriteByte('[')
		for i, item := range val {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeJCS(buf, item); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(val))
		for k := range val {
			if err := validateJCSString(k); err != nil {
				return err
			}
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			return compareUTF16(keys[i], keys[j]) < 0
		})
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeJCSString(buf, k); err != nil {
				return err
			}
			buf.WriteByte(':')
			if err := writeJCS(buf, val[k]); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	default:
		return fmt.Errorf("jcs: unsupported type %T", v)
	}
	return nil
}

func formatECMAExponential(f float64) string {
	s := strconv.FormatFloat(f, 'e', -1, 64)
	idx := strings.IndexByte(s, 'e')
	if idx < 0 || idx+2 >= len(s) {
		return s
	}
	mantissa := s[:idx+2] // includes 'e' and '+' or '-'
	exp := strings.TrimLeft(s[idx+2:], "0")
	if exp == "" {
		exp = "0"
	}
	return mantissa + exp
}

func normalizeReceiptForSigning(r VerificationReceipt) VerificationReceipt {
	r.Signature = ""
	if r.RequirementResults == nil {
		r.RequirementResults = map[string]string{}
	}
	if r.CompilerDiagnostics == nil {
		r.CompilerDiagnostics = []string{}
	}
	if r.BrowserErrors == nil {
		r.BrowserErrors = []string{}
	}
	if r.Viewports == nil {
		r.Viewports = []string{}
	}
	return r
}

// SignVerificationReceipt computes an HMAC-SHA256 signature over the RFC 8785 JCS canonical bytes
// of the unsigned receipt payload and returns the signed receipt with Signature embedded.
func SignVerificationReceipt(r VerificationReceipt, secret []byte) (VerificationReceipt, error) {
	clean := normalizeReceiptForSigning(r)
	canonical, err := CanonicalJSON(clean)
	if err != nil {
		return VerificationReceipt{}, err
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(canonical)
	clean.Signature = hex.EncodeToString(mac.Sum(nil))
	return clean, nil
}

// VerifyVerificationReceipt checks an embedded HMAC-SHA256 receipt signature in constant time.
func VerifyVerificationReceipt(r VerificationReceipt, secret []byte) (bool, error) {
	sigHex := r.Signature
	signed, err := SignVerificationReceipt(r, secret)
	if err != nil {
		return false, err
	}
	expectedBytes, err := hex.DecodeString(signed.Signature)
	if err != nil {
		return false, err
	}
	actualBytes, err := hex.DecodeString(sigHex)
	if err != nil {
		return false, err
	}
	return hmac.Equal(expectedBytes, actualBytes), nil
}

// ServerReceiptInput holds authoritative server-side verification results (never untrusted client claims).
type ServerReceiptInput struct {
	AccountID            string
	ProjectID            string
	ContractRevision     int
	ContractDigest       string
	BaseRevision         string
	AppliedRevision      string
	CandidateDigest      string
	GenerationRunID      string
	RunID                string
	IssuedAt             string
	Verified             bool
	ToolchainAvailable   bool
	CompilerDiagnostics  []string
	TestsPassed          bool
	ExactCoverage        *ExactCoverageEvidence
	MeaningfulAssertions int
	BrowserVerified      bool
	BrowserErrors        []string
	Viewports            []string
	RequirementIDs       []string
}

func sanitizeReceiptMessages(items []string, maxItems, maxLen int) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if len(trimmed) > maxLen {
			trimmed = trimmed[:maxLen-3] + "..."
		}
		out = append(out, trimmed)
		if len(out) >= maxItems {
			break
		}
	}
	return out
}

// BuildServerVerifiedReceipt constructs and signs a v2 VerificationReceipt exclusively from
// server-owned execution results (never from untrusted client-supplied verification claims).
func BuildServerVerifiedReceipt(in ServerReceiptInput, secret []byte) (VerificationReceipt, error) {
	compilerDiagnostics := sanitizeReceiptMessages(in.CompilerDiagnostics, 100, 1900)
	browserErrors := sanitizeReceiptMessages(in.BrowserErrors, 50, 1900)
	status := "failed"
	if !in.ToolchainAvailable {
		status = "blocked"
	} else if in.Verified && in.TestsPassed && len(compilerDiagnostics) == 0 {
		status = "passed"
	}
	reqResults := make(map[string]string, len(in.RequirementIDs))
	for _, id := range in.RequirementIDs {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		switch {
		case !in.ToolchainAvailable:
			reqResults[trimmed] = "blocked"
		case status == "passed" && in.BrowserVerified:
			reqResults[trimmed] = "passed"
		case status == "failed":
			reqResults[trimmed] = "failed"
		default:
			reqResults[trimmed] = "skipped"
		}
	}
	covPct := 0.0
	if in.ExactCoverage != nil && in.ExactCoverage.TargetsTotal > 0 {
		covPct = float64(in.ExactCoverage.TargetsCovered) * 100 / float64(in.ExactCoverage.TargetsTotal)
	}
	return SignVerificationReceipt(VerificationReceipt{
		SchemaVersion:        2,
		AccountID:            in.AccountID,
		ProjectID:            in.ProjectID,
		ContractRevision:     in.ContractRevision,
		ContractDigest:       in.ContractDigest,
		BaseRevision:         in.BaseRevision,
		AppliedRevision:      in.AppliedRevision,
		CandidateDigest:      in.CandidateDigest,
		GenerationRunID:      in.GenerationRunID,
		RunID:                in.RunID,
		IssuedAt:             in.IssuedAt,
		Status:               status,
		Applied:              true,
		RequirementResults:   reqResults,
		CompilerDiagnostics:  compilerDiagnostics,
		CompilerWarnings:     0,
		TestsPassed:          in.TestsPassed && in.ToolchainAvailable,
		CoveragePercent:      covPct,
		ExactCoverage:        in.ExactCoverage,
		MeaningfulAssertions: in.MeaningfulAssertions,
		BrowserVerified:      in.BrowserVerified,
		BrowserErrors:        browserErrors,
		Viewports:            in.Viewports,
		ToolchainAvailable:   in.ToolchainAvailable,
	}, secret)
}
