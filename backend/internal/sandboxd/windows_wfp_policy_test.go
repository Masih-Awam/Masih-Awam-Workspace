package sandboxd

import (
	"encoding/binary"
	"testing"
)

const (
	testWFPAccountSID    = "S-1-5-21-111-222-333-1001"
	testWFPReadCapSID    = "S-1-5-21-111-222-333-1002"
	testWFPUnexpectedSID = "S-1-5-21-111-222-333-9999"
)

func testWFPSIDBytes(revision byte, authority uint64, subAuths ...uint32) []byte {
	b := make([]byte, 8+4*len(subAuths))
	b[0] = revision
	b[1] = byte(len(subAuths))
	for i := 0; i < 6; i++ {
		b[2+i] = byte(authority >> (8 * (5 - i)))
	}
	for i, sub := range subAuths {
		binary.LittleEndian.PutUint32(b[8+4*i:], sub)
	}
	return b
}

func testWFPAllowedACE(sid []byte, mask uint32) []byte {
	size := 8 + len(sid)
	ace := make([]byte, size)
	ace[0] = wfpAceTypeAllowed
	binary.LittleEndian.PutUint16(ace[2:4], uint16(size))
	binary.LittleEndian.PutUint32(ace[4:8], mask)
	copy(ace[8:], sid)
	return ace
}

func testWFPSecurityDescriptor(aces ...[]byte) []byte {
	aclSize := 8
	for _, ace := range aces {
		aclSize += len(ace)
	}
	raw := make([]byte, 20+aclSize)
	raw[0] = 1
	binary.LittleEndian.PutUint16(raw[2:4], seDaclPresent)
	binary.LittleEndian.PutUint32(raw[16:20], 20)
	acl := raw[20:]
	acl[0] = 2
	binary.LittleEndian.PutUint16(acl[2:4], uint16(aclSize))
	binary.LittleEndian.PutUint16(acl[4:6], uint16(len(aces)))
	pos := 8
	for _, ace := range aces {
		copy(acl[pos:], ace)
		pos += len(ace)
	}
	return raw
}

func testWFPValidDescriptor() []byte {
	return testWFPSecurityDescriptor(
		testWFPAllowedACE(testWFPSIDBytes(1, 5, 21, 111, 222, 333, 1001), fwpActrlMatchFilter),
		testWFPAllowedACE(testWFPSIDBytes(1, 5, 21, 111, 222, 333, 1002), fwpActrlMatchFilter),
	)
}

func testWFPValidSnapshot(t *testing.T) wfpPolicySnapshot {
	t.Helper()
	entries, err := parseWPFSecurityDescriptor(testWFPValidDescriptor())
	if err != nil {
		t.Fatalf("parse valid descriptor: %v", err)
	}
	return wfpPolicySnapshot{
		FilterKey:        "{11111111-1111-1111-1111-111111111111}",
		LayerKey:         "{22222222-2222-2222-2222-222222222222}",
		SubLayerKey:      "{33333333-3333-3333-3333-333333333333}",
		ProviderKey:      "{44444444-4444-4444-4444-444444444444}",
		HasProvider:      true,
		Flags:            fwpmFilterFlagPersistent,
		ActionType:       fwpActionBlock,
		ActionFilterType: "{00000000-0000-0000-0000-000000000000}",
		Conditions: []wfpPolicyCondition{
			{
				FieldKey:          "{55555555-5555-5555-5555-555555555555}",
				MatchType:         fwpMatchEqual,
				ValueType:         fwpSecurityDescriptorType,
				DescriptorEntries: entries,
			},
			{
				FieldKey:    "{66666666-6666-6666-6666-666666666666}",
				MatchType:   fwpMatchFlagsAllSet,
				ValueType:   fwpUint32,
				Uint32Value: fwpConditionFlagLoopback,
			},
		},
	}
}

func testWFPValidExpectation() wfpPolicyExpectation {
	return wfpPolicyExpectation{
		FilterKey:         "{11111111-1111-1111-1111-111111111111}",
		LayerKey:          "{22222222-2222-2222-2222-222222222222}",
		SubLayerKey:       "{33333333-3333-3333-3333-333333333333}",
		ProviderKey:       "{44444444-4444-4444-4444-444444444444}",
		ActionFilterType:  "{00000000-0000-0000-0000-000000000000}",
		UserFieldKey:      "{55555555-5555-5555-5555-555555555555}",
		FlagsFieldKey:     "{66666666-6666-6666-6666-666666666666}",
		AccountSID:        testWFPAccountSID,
		ReadCapabilitySID: testWFPReadCapSID,
	}
}

func TestWFPParseSecurityDescriptorValid(t *testing.T) {
	entries, err := parseWPFSecurityDescriptor(testWFPValidDescriptor())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("got %d ACEs, want 2", len(entries))
	}
	if entries[0].SID != testWFPAccountSID || entries[1].SID != testWFPReadCapSID {
		t.Fatalf("unexpected SIDs: %+v", entries)
	}
	for _, entry := range entries {
		if entry.AceType != wfpAceTypeAllowed || entry.Mask != fwpActrlMatchFilter {
			t.Fatalf("unexpected ACE metadata: %+v", entry)
		}
	}
}

func TestWFPParseSecurityDescriptorRejectsMalformed(t *testing.T) {
	valid := testWFPValidDescriptor()
	mutations := []struct {
		name   string
		mutate func([]byte) []byte
	}{
		{"truncated header", func(b []byte) []byte { return b[:12] }},
		{"bad revision", func(b []byte) []byte { b[0] = 2; return b }},
		{"missing DACL", func(b []byte) []byte { binary.LittleEndian.PutUint16(b[2:4], 0); return b }},
		{"null DACL", func(b []byte) []byte { binary.LittleEndian.PutUint32(b[16:20], 0); return b }},
		{"DACL offset out of bounds", func(b []byte) []byte { binary.LittleEndian.PutUint32(b[16:20], uint32(len(b)+4)); return b }},
		{"ACL size out of bounds", func(b []byte) []byte { binary.LittleEndian.PutUint16(b[22:24], 99); return b }},
		{"ACL revision unsupported", func(b []byte) []byte { b[20] = 1; return b }},
		{"no ACEs", func(b []byte) []byte { binary.LittleEndian.PutUint16(b[24:26], 0); return b }},
		{"too many ACEs", func(b []byte) []byte { binary.LittleEndian.PutUint16(b[24:26], wfpMaxACEs+1); return b }},
		{"ACE size too small", func(b []byte) []byte { binary.LittleEndian.PutUint16(b[30:32], 4); return b }},
		{"truncated ACE", func(b []byte) []byte { binary.LittleEndian.PutUint16(b[30:32], 200); return b }},
		{"allowed ACE too small for SID", func(b []byte) []byte {
			raw := testWFPSecurityDescriptor(testWFPAllowedACE(testWFPSIDBytes(1, 5, 21, 111, 222, 333, 1001), fwpActrlMatchFilter))
			binary.LittleEndian.PutUint16(raw[30:32], 14)
			binary.LittleEndian.PutUint16(raw[22:24], 8+14)
			return raw[:20+8+14]
		}},
		{"bad SID revision", func(b []byte) []byte { b[28+8] = 2; return b }},
		{"bad SID sub-authority count", func(b []byte) []byte { b[28+9] = 16; return b }},
		{"truncated SID", func(b []byte) []byte { b[28+8+1] = 8; return b }},
	}
	for _, tc := range mutations {
		t.Run(tc.name, func(t *testing.T) {
			raw := tc.mutate(append([]byte(nil), valid...))
			if _, err := parseWPFSecurityDescriptor(raw); err == nil {
				t.Fatalf("expected malformed descriptor to be rejected")
			}
		})
	}
}

func TestWFPValidateFilterPolicyRejectsMismatches(t *testing.T) {
	mutations := []struct {
		name   string
		mutate func(*wfpPolicySnapshot, *wfpPolicyExpectation)
	}{
		{"wrong filter key", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) {
			s.FilterKey = "{deadbeef-0000-0000-0000-000000000000}"
		}},
		{"wrong layer", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) {
			s.LayerKey = "{deadbeef-0000-0000-0000-000000000001}"
		}},
		{"wrong sublayer", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) {
			s.SubLayerKey = "{deadbeef-0000-0000-0000-000000000002}"
		}},
		{"missing provider", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) { s.HasProvider = false; s.ProviderKey = "" }},
		{"wrong provider", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) {
			s.ProviderKey = "{deadbeef-0000-0000-0000-000000000003}"
		}},
		{"not persistent", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) { s.Flags = 0 }},
		{"disabled filter", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) { s.Flags |= fwpmFilterFlagDisabled }},
		{"wrong action", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) { s.ActionType = 0x1002 }},
		{"wrong action filter type", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) {
			s.ActionFilterType = "{deadbeef-0000-0000-0000-000000000004}"
		}},
		{"missing condition", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) { s.Conditions = s.Conditions[:1] }},
		{"extra condition", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) {
			s.Conditions = append(s.Conditions, wfpPolicyCondition{FieldKey: "{deadbeef-0000-0000-0000-000000000005}"})
		}},
		{"duplicate user condition", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) {
			s.Conditions[1] = s.Conditions[0]
		}},
		{"missing user condition", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) {
			s.Conditions[0] = s.Conditions[1]
		}},
		{"unexpected condition field", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) {
			s.Conditions[0].FieldKey = "{deadbeef-0000-0000-0000-000000000006}"
		}},
		{"user match type wrong", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) { s.Conditions[0].MatchType = fwpMatchFlagsAllSet }},
		{"user value type wrong", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) { s.Conditions[0].ValueType = fwpUint32 }},
		{"user descriptor empty", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) { s.Conditions[0].DescriptorEntries = nil }},
		{"user ACE denied type", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) { s.Conditions[0].DescriptorEntries[0].AceType = 1 }},
		{"user ACE mask wrong", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) { s.Conditions[0].DescriptorEntries[0].Mask = 0x2 }},
		{"user ACE unexpected SID", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) {
			s.Conditions[0].DescriptorEntries[1].SID = testWFPUnexpectedSID
		}},
		{"user ACE missing expected SID", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) {
			s.Conditions[0].DescriptorEntries = s.Conditions[0].DescriptorEntries[:1]
		}},
		{"user ACE duplicate SID", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) {
			s.Conditions[0].DescriptorEntries[1].SID = testWFPAccountSID
		}},
		{"flags match type wrong", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) { s.Conditions[1].MatchType = fwpMatchEqual }},
		{"flags value type wrong", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) { s.Conditions[1].ValueType = 4 }},
		{"flags value wrong zero", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) { s.Conditions[1].Uint32Value = 0 }},
		{"flags value wrong extra bit", func(s *wfpPolicySnapshot, _ *wfpPolicyExpectation) { s.Conditions[1].Uint32Value = 3 }},
	}
	for _, tc := range mutations {
		t.Run(tc.name, func(t *testing.T) {
			snap := testWFPValidSnapshot(t)
			exp := testWFPValidExpectation()
			tc.mutate(&snap, &exp)
			if err := validateWFPFilterPolicy(snap, exp); err == nil {
				t.Fatalf("expected policy mismatch to be rejected")
			}
		})
	}
}

func TestWFPValidateFilterPolicyAcceptsReorderedConditions(t *testing.T) {
	snap := testWFPValidSnapshot(t)
	exp := testWFPValidExpectation()
	snap.Conditions[0], snap.Conditions[1] = snap.Conditions[1], snap.Conditions[0]
	if err := validateWFPFilterPolicy(snap, exp); err != nil {
		t.Fatalf("reordered conditions should still validate: %v", err)
	}
}

func TestWFPValidateFilterPolicyAcceptsReorderedACEs(t *testing.T) {
	raw := testWFPSecurityDescriptor(
		testWFPAllowedACE(testWFPSIDBytes(1, 5, 21, 111, 222, 333, 1002), fwpActrlMatchFilter),
		testWFPAllowedACE(testWFPSIDBytes(1, 5, 21, 111, 222, 333, 1001), fwpActrlMatchFilter),
	)
	entries, err := parseWPFSecurityDescriptor(raw)
	if err != nil {
		t.Fatalf("parse descriptor: %v", err)
	}
	snap := testWFPValidSnapshot(t)
	snap.Conditions[0].DescriptorEntries = entries
	if err := validateWFPFilterPolicy(snap, testWFPValidExpectation()); err != nil {
		t.Fatalf("reordered ACEs should still validate: %v", err)
	}
}

func TestWFPParseSecurityDescriptorRejectsUnexpectedACEType(t *testing.T) {
	ace := testWFPAllowedACE(testWFPSIDBytes(1, 5, 21, 111, 222, 333, 1001), fwpActrlMatchFilter)
	ace[0] = 1 // ACCESS_DENIED_ACE_TYPE
	raw := testWFPSecurityDescriptor(ace)
	entries, err := parseWPFSecurityDescriptor(raw)
	if err != nil {
		t.Fatalf("parse descriptor: %v", err)
	}
	snap := testWFPValidSnapshot(t)
	snap.Conditions[0].DescriptorEntries = entries
	if err := validateWFPFilterPolicy(snap, testWFPValidExpectation()); err == nil {
		t.Fatalf("expected unexpected ACE type to fail validation")
	}
}
