package sandboxd

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// Shared WFP policy constants and readback validation. The Windows-specific file
// builds a snapshot from FwpmFilterGetByKey0 and this file verifies that the
// stored filter still matches the intended loopback containment policy.

const (
	fwpActionBlock            = 0x1 | 0x1000
	fwpMatchEqual             = 0
	fwpMatchFlagsAllSet       = 6
	fwpUint32                 = 3
	fwpSecurityDescriptorType = 14
	fwpActrlMatchFilter       = 1
	fwpConditionFlagLoopback  = 1
	fwpmFilterFlagPersistent  = 1
	fwpmFilterFlagDisabled    = 0x20
	wfpAceTypeAllowed         = 0
	seDaclPresent             = 0x0004

	wfpMaxFilterConditions       = 8
	wfpMaxSecurityDescriptorSize = 64 * 1024
	wfpMaxACEs                   = 64
)

type wfpPolicyACE struct {
	AceType uint8
	Mask    uint32
	SID     string
}

type wfpPolicyCondition struct {
	FieldKey          string
	MatchType         uint32
	ValueType         uint32
	Uint32Value       uint32
	DescriptorEntries []wfpPolicyACE
}

type wfpPolicySnapshot struct {
	FilterKey        string
	LayerKey         string
	SubLayerKey      string
	ProviderKey      string
	HasProvider      bool
	Flags            uint32
	ActionType       uint32
	ActionFilterType string
	Conditions       []wfpPolicyCondition
}

type wfpPolicyExpectation struct {
	FilterKey         string
	LayerKey          string
	SubLayerKey       string
	ProviderKey       string
	ActionFilterType  string
	UserFieldKey      string
	FlagsFieldKey     string
	AccountSID        string
	ReadCapabilitySID string
}

func parseWFPSID(b []byte) (string, error) {
	if len(b) < 8 {
		return "", errors.New("truncated SID")
	}
	if b[0] != 1 {
		return "", fmt.Errorf("unsupported SID revision %d", b[0])
	}
	count := int(b[1])
	if count > 15 {
		return "", fmt.Errorf("invalid SID sub-authority count %d", count)
	}
	size := 8 + 4*count
	if len(b) < size {
		return "", errors.New("truncated SID sub-authorities")
	}
	authority := uint64(0)
	for i := 2; i < 8; i++ {
		authority = (authority << 8) | uint64(b[i])
	}
	var sb strings.Builder
	if authority <= 0xffffffff {
		fmt.Fprintf(&sb, "S-%d-%d", b[0], authority)
	} else {
		fmt.Fprintf(&sb, "S-%d-0x%012X", b[0], authority)
	}
	for i := 0; i < count; i++ {
		off := 8 + 4*i
		fmt.Fprintf(&sb, "-%d", binary.LittleEndian.Uint32(b[off:off+4]))
	}
	return sb.String(), nil
}

// parseWPFSecurityDescriptor parses a self-relative SECURITY_DESCRIPTOR blob
// returned by WFP for FWPM_CONDITION_ALE_USER_ID and extracts its DACL ACEs.
func parseWPFSecurityDescriptor(raw []byte) ([]wfpPolicyACE, error) {
	if len(raw) < 20 {
		return nil, errors.New("truncated security descriptor")
	}
	if raw[0] != 1 {
		return nil, fmt.Errorf("unsupported security descriptor revision %d", raw[0])
	}
	control := binary.LittleEndian.Uint16(raw[2:4])
	if control&seDaclPresent == 0 {
		return nil, errors.New("security descriptor has no DACL")
	}
	daclOffset := int(binary.LittleEndian.Uint32(raw[16:20]))
	if daclOffset == 0 {
		return nil, errors.New("security descriptor has a null DACL")
	}
	if daclOffset < 20 || daclOffset+8 > len(raw) {
		return nil, errors.New("security descriptor DACL offset is out of bounds")
	}
	acl := raw[daclOffset:]
	if acl[0] < 2 || acl[0] > 4 {
		return nil, fmt.Errorf("unsupported ACL revision %d", acl[0])
	}
	aclSize := int(binary.LittleEndian.Uint16(acl[2:4]))
	aceCount := int(binary.LittleEndian.Uint16(acl[4:6]))
	if aclSize < 8 || daclOffset+aclSize > len(raw) {
		return nil, errors.New("security descriptor ACL size is out of bounds")
	}
	if aceCount == 0 {
		return nil, errors.New("security descriptor DACL has no ACEs")
	}
	if aceCount > wfpMaxACEs {
		return nil, fmt.Errorf("security descriptor DACL has too many ACEs: %d", aceCount)
	}
	entries := make([]wfpPolicyACE, 0, aceCount)
	pos := 8
	for i := 0; i < aceCount; i++ {
		if pos+4 > aclSize {
			return nil, fmt.Errorf("ACE %d header is truncated", i)
		}
		aceType := acl[pos]
		aceSize := int(binary.LittleEndian.Uint16(acl[pos+2 : pos+4]))
		if aceSize < 8 || pos+aceSize > aclSize {
			return nil, fmt.Errorf("ACE %d size is out of bounds", i)
		}
		entry := wfpPolicyACE{AceType: aceType}
		if aceType == wfpAceTypeAllowed {
			if aceSize < 16 {
				return nil, fmt.Errorf("allowed ACE %d is too small for a SID", i)
			}
			entry.Mask = binary.LittleEndian.Uint32(acl[pos+4 : pos+8])
			sid, err := parseWFPSID(acl[pos+8 : pos+aceSize])
			if err != nil {
				return nil, fmt.Errorf("allowed ACE %d: %w", i, err)
			}
			entry.SID = sid
		}
		entries = append(entries, entry)
		pos += aceSize
	}
	return entries, nil
}

func validateWFPUserDescriptor(entries []wfpPolicyACE, accountSID, readCapSID string) error {
	expected := make(map[string]struct{}, 2)
	for _, sid := range []string{accountSID, readCapSID} {
		normalized := strings.ToUpper(strings.TrimSpace(sid))
		if normalized == "" {
			return errors.New("expected user condition SID is empty")
		}
		expected[normalized] = struct{}{}
	}
	if len(entries) == 0 {
		return errors.New("user condition security descriptor has no ACEs")
	}
	seen := make(map[string]struct{}, len(entries))
	for _, ace := range entries {
		if ace.AceType != wfpAceTypeAllowed {
			return fmt.Errorf("unexpected ACE type %d", ace.AceType)
		}
		if ace.Mask != fwpActrlMatchFilter {
			return fmt.Errorf("ACE mask 0x%X, want 0x%X", ace.Mask, fwpActrlMatchFilter)
		}
		sid := strings.ToUpper(strings.TrimSpace(ace.SID))
		if _, ok := expected[sid]; !ok {
			return fmt.Errorf("unexpected ACE SID %s", ace.SID)
		}
		if _, dup := seen[sid]; dup {
			return fmt.Errorf("duplicate ACE SID %s", ace.SID)
		}
		seen[sid] = struct{}{}
	}
	if len(seen) != len(expected) {
		return fmt.Errorf("user condition grants %d SID(s), want %d", len(seen), len(expected))
	}
	return nil
}

func validateWFPFilterPolicy(snap wfpPolicySnapshot, expected wfpPolicyExpectation) error {
	if snap.FilterKey != expected.FilterKey {
		return fmt.Errorf("filter key %q != expected %q", snap.FilterKey, expected.FilterKey)
	}
	if snap.LayerKey != expected.LayerKey {
		return fmt.Errorf("layer mismatch: got %s want %s", snap.LayerKey, expected.LayerKey)
	}
	if snap.SubLayerKey != expected.SubLayerKey {
		return fmt.Errorf("sublayer mismatch: got %s want %s", snap.SubLayerKey, expected.SubLayerKey)
	}
	if !snap.HasProvider || snap.ProviderKey != expected.ProviderKey {
		return fmt.Errorf("provider mismatch: got %q want %s", snap.ProviderKey, expected.ProviderKey)
	}
	if snap.Flags&fwpmFilterFlagPersistent == 0 {
		return errors.New("filter is not persistent")
	}
	if snap.Flags&fwpmFilterFlagDisabled != 0 {
		return errors.New("filter is disabled")
	}
	if snap.ActionType != fwpActionBlock {
		return fmt.Errorf("action type 0x%X, want block 0x%X", snap.ActionType, fwpActionBlock)
	}
	if snap.ActionFilterType != expected.ActionFilterType {
		return fmt.Errorf("action filter type %s, want %s", snap.ActionFilterType, expected.ActionFilterType)
	}
	if len(snap.Conditions) != 2 {
		return fmt.Errorf("condition count %d, want 2", len(snap.Conditions))
	}
	var sawUser, sawFlags bool
	for i, cond := range snap.Conditions {
		switch cond.FieldKey {
		case expected.UserFieldKey:
			if sawUser {
				return errors.New("duplicate user condition")
			}
			sawUser = true
			if cond.MatchType != fwpMatchEqual {
				return fmt.Errorf("user condition match type %d, want equal (%d)", cond.MatchType, fwpMatchEqual)
			}
			if cond.ValueType != fwpSecurityDescriptorType {
				return fmt.Errorf("user condition value type %d, want security descriptor (%d)", cond.ValueType, fwpSecurityDescriptorType)
			}
			if err := validateWFPUserDescriptor(cond.DescriptorEntries, expected.AccountSID, expected.ReadCapabilitySID); err != nil {
				return fmt.Errorf("user condition: %w", err)
			}
		case expected.FlagsFieldKey:
			if sawFlags {
				return errors.New("duplicate flags condition")
			}
			sawFlags = true
			if cond.MatchType != fwpMatchFlagsAllSet {
				return fmt.Errorf("flags condition match type %d, want flags-all-set (%d)", cond.MatchType, fwpMatchFlagsAllSet)
			}
			if cond.ValueType != fwpUint32 {
				return fmt.Errorf("flags condition value type %d, want uint32 (%d)", cond.ValueType, fwpUint32)
			}
			if cond.Uint32Value != fwpConditionFlagLoopback {
				return fmt.Errorf("flags condition value 0x%X, want loopback (0x%X)", cond.Uint32Value, fwpConditionFlagLoopback)
			}
		default:
			return fmt.Errorf("condition %d has unexpected field %s", i, cond.FieldKey)
		}
	}
	if !sawUser {
		return errors.New("missing user condition")
	}
	if !sawFlags {
		return errors.New("missing flags condition")
	}
	return nil
}
