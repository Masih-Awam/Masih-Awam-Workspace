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

// VerificationEvidence is the neutral revision-bound verification receipt aligned across Go and TypeScript.
type VerificationEvidence struct {
	SchemaVersion        int                    `json:"schema_version"`
	ProjectID            string                 `json:"project_id"`
	BaseRevision         string                 `json:"base_revision"`
	AppliedRevision      string                 `json:"applied_revision"`
	CandidateDigest      string                 `json:"candidate_digest"`
	Passed               bool                   `json:"passed"`
	CoveragePercent      float64                `json:"coverage_percent"`
	ExactCoverage        *ExactCoverageEvidence `json:"exact_coverage,omitempty"`
	MeaningfulAssertions int                    `json:"meaningful_assertions"`
	CompilerWarnings     int                    `json:"compiler_warnings"`
	IssuedAt             int64                  `json:"issued_at"`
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
		// Match RFC 8785 §3.2.2.3 / ECMAScript Number.toString() decimal vs exponential bounds.
		if f == math.Trunc(f) && abs <= 9007199254740991 {
			buf.WriteString(strconv.FormatInt(int64(f), 10))
		} else if abs >= 1e-6 && abs < 1e21 {
			buf.WriteString(strconv.FormatFloat(f, 'f', -1, 64))
		} else {
			buf.WriteString(strconv.FormatFloat(f, 'g', -1, 64))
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

// SignVerificationEvidence computes an HMAC-SHA256 signature over the RFC 8785 JCS canonical bytes.
func SignVerificationEvidence(ev VerificationEvidence, secret []byte) (string, error) {
	canonical, err := CanonicalJSON(ev)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(canonical)
	return hex.EncodeToString(mac.Sum(nil)), nil
}

// VerifyVerificationEvidence checks an HMAC-SHA256 signature in constant time.
func VerifyVerificationEvidence(ev VerificationEvidence, signatureHex string, secret []byte) (bool, error) {
	expectedHex, err := SignVerificationEvidence(ev, secret)
	if err != nil {
		return false, err
	}
	expectedBytes, err := hex.DecodeString(expectedHex)
	if err != nil {
		return false, err
	}
	actualBytes, err := hex.DecodeString(signatureHex)
	if err != nil {
		return false, err
	}
	return hmac.Equal(expectedBytes, actualBytes), nil
}
