//go:build windows

package sandboxd

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows Filtering Platform (WFP) loopback containment. Windows Firewall rules
// do not filter loopback traffic, so offline/local sandbox roles need persistent
// WFP ALE_AUTH_CONNECT filters scoped to their account SID.

const (
	fwpEmpty                   = 0
	fwpmProviderFlagPersistent = 1
	fwpmSubLayerFlagPersistent = 1
	// WFP filter objects default to administrator-only access. Grant read access
	// to authenticated users so non-elevated readiness checks can verify the
	// persistent filters through FwpmFilterGetByKey0 without trusting a marker.
	wfpFilterReadSDDL = "D:(A;;0x000F07FF;;;BA)(A;;0x00000080;;;AU)"
	rpcCAuthNDefault  = 0xffffffff

	fwpEAlreadyExists  = 0x80320009
	fwpEFilterNotFound = 0x80320003
	fwpENotFound       = 0x80320008
)

var (
	fwpmLayerALEAuthConnectV4 = windows.GUID{Data1: 0xc38d57d1, Data2: 0x05a7, Data3: 0x4c33, Data4: [8]byte{0x90, 0x4f, 0x7f, 0xbc, 0xee, 0xe6, 0x0e, 0x82}}
	fwpmLayerALEAuthConnectV6 = windows.GUID{Data1: 0x4a72393b, Data2: 0x319f, Data3: 0x44bc, Data4: [8]byte{0x84, 0xc3, 0xba, 0x54, 0xdc, 0xb3, 0xb6, 0xb4}}
	fwpmConditionALEUserID    = windows.GUID{Data1: 0xaf043a0a, Data2: 0xb34d, Data3: 0x4f86, Data4: [8]byte{0x97, 0x9c, 0xc9, 0x03, 0x71, 0xaf, 0x6e, 0x66}}
	fwpmConditionFlags        = windows.GUID{Data1: 0x632ce23b, Data2: 0x5167, Data3: 0x435c, Data4: [8]byte{0x86, 0xd7, 0xe9, 0x03, 0x68, 0x4a, 0xa8, 0x0c}}
	fwpmMawamProviderKey      = wfpStableGUID("provider")
	fwpmMawamSubLayerKey      = wfpStableGUID("sublayer")
)

var (
	wfpDLL                       = windows.NewLazySystemDLL("fwpuclnt.dll")
	procFwpmEngineOpen0          = wfpDLL.NewProc("FwpmEngineOpen0")
	procFwpmEngineClose0         = wfpDLL.NewProc("FwpmEngineClose0")
	procFwpmTransactionBegin0    = wfpDLL.NewProc("FwpmTransactionBegin0")
	procFwpmTransactionCommit0   = wfpDLL.NewProc("FwpmTransactionCommit0")
	procFwpmTransactionAbort0    = wfpDLL.NewProc("FwpmTransactionAbort0")
	procFwpmProviderAdd0         = wfpDLL.NewProc("FwpmProviderAdd0")
	procFwpmSubLayerAdd0         = wfpDLL.NewProc("FwpmSubLayerAdd0")
	procFwpmFilterAdd0           = wfpDLL.NewProc("FwpmFilterAdd0")
	procFwpmFilterDeleteByKey0   = wfpDLL.NewProc("FwpmFilterDeleteByKey0")
	procFwpmFilterGetByKey0      = wfpDLL.NewProc("FwpmFilterGetByKey0")
	procFwpmFreeMemory0          = wfpDLL.NewProc("FwpmFreeMemory0")
	procGetSecurityDescriptorLen = windows.NewLazySystemDLL("advapi32.dll").NewProc("GetSecurityDescriptorLength")
)

type fwpmDisplayData0 struct {
	Name        *uint16
	Description *uint16
}

type fwpmSession0 struct {
	SessionKey         windows.GUID
	DisplayData        fwpmDisplayData0
	Flags              uint32
	TxnWaitTimeoutInMS uint32
	ProcessID          uint32
	SID                *windows.SID
	Username           *uint16
	KernelMode         int32
}

type fwpByteBlob struct {
	Size uint32
	Data *byte
}

type fwpmProvider0 struct {
	ProviderKey  windows.GUID
	DisplayData  fwpmDisplayData0
	Flags        uint32
	ProviderData fwpByteBlob
	ServiceName  *uint16
}

type fwpmSubLayer0 struct {
	SubLayerKey  windows.GUID
	DisplayData  fwpmDisplayData0
	Flags        uint16
	ProviderKey  *windows.GUID
	ProviderData fwpByteBlob
	Weight       uint16
}

type fwpValue0 struct {
	Type  uint32
	Value uint64
}

type fwpmAction0 struct {
	Type       uint32
	FilterType windows.GUID
}

type fwpmFilterCondition0 struct {
	FieldKey       windows.GUID
	MatchType      uint32
	ConditionValue fwpValue0
}

type fwpmFilter0 struct {
	FilterKey           windows.GUID
	DisplayData         fwpmDisplayData0
	Flags               uint32
	ProviderKey         *windows.GUID
	ProviderData        fwpByteBlob
	LayerKey            windows.GUID
	SubLayerKey         windows.GUID
	Weight              fwpValue0
	NumFilterConditions uint32
	FilterCondition     *fwpmFilterCondition0
	Action              fwpmAction0
	Context             [2]uint64
	Reserved            *windows.GUID
	FilterID            uint64
	EffectiveWeight     fwpValue0
}

func wfpStableGUID(name string) windows.GUID {
	sum := sha256.Sum256([]byte("MasihAwam.Workspace.WindowsSandbox.WFP." + name))
	return windows.GUID{
		Data1: binary.LittleEndian.Uint32(sum[0:4]),
		Data2: binary.LittleEndian.Uint16(sum[4:6]),
		Data3: binary.LittleEndian.Uint16(sum[6:8]),
		Data4: [8]byte{sum[8], sum[9], sum[10], sum[11], sum[12], sum[13], sum[14], sum[15]},
	}
}

func wfpRoleFilterKey(role, family string) windows.GUID {
	return wfpStableGUID("loopback-filter." + role + "." + family)
}

func wfpOpenEngine() (windows.Handle, error) {
	sessionName, err := windows.UTF16PtrFromString("Masih Awam Workspace Sandbox WFP")
	if err != nil {
		return 0, err
	}
	session := fwpmSession0{
		DisplayData:        fwpmDisplayData0{Name: sessionName},
		TxnWaitTimeoutInMS: 10_000,
	}
	var handle windows.Handle
	r1, _, _ := procFwpmEngineOpen0.Call(
		0, uintptr(rpcCAuthNDefault), 0,
		uintptr(unsafe.Pointer(&session)),
		uintptr(unsafe.Pointer(&handle)),
	)
	runtime.KeepAlive(sessionName)
	runtime.KeepAlive(&session)
	if uint32(r1) != 0 {
		return 0, fmt.Errorf("FwpmEngineOpen0 failed: 0x%08X", uint32(r1))
	}
	return handle, nil
}

func wfpCloseEngine(handle windows.Handle) {
	if handle != 0 {
		_, _, _ = procFwpmEngineClose0.Call(uintptr(handle))
	}
}

func wfpEnsureProviderAndSubLayer(engine windows.Handle) error {
	name, _ := windows.UTF16PtrFromString("Masih Awam Workspace Sandbox WFP")
	desc, _ := windows.UTF16PtrFromString("Mawam native Windows sandbox loopback containment")
	provider := fwpmProvider0{
		ProviderKey: fwpmMawamProviderKey,
		DisplayData: fwpmDisplayData0{Name: name, Description: desc},
		Flags:       fwpmProviderFlagPersistent,
	}
	r1, _, _ := procFwpmProviderAdd0.Call(uintptr(engine), uintptr(unsafe.Pointer(&provider)), 0)
	runtime.KeepAlive(name)
	runtime.KeepAlive(desc)
	runtime.KeepAlive(&provider)
	if code := uint32(r1); code != 0 && code != fwpEAlreadyExists {
		return fmt.Errorf("FwpmProviderAdd0 failed: 0x%08X", code)
	}
	providerKey := fwpmMawamProviderKey
	subLayer := fwpmSubLayer0{
		SubLayerKey: fwpmMawamSubLayerKey,
		DisplayData: fwpmDisplayData0{Name: name, Description: desc},
		Flags:       fwpmSubLayerFlagPersistent,
		ProviderKey: &providerKey,
		Weight:      0x8000,
	}
	r2, _, _ := procFwpmSubLayerAdd0.Call(uintptr(engine), uintptr(unsafe.Pointer(&subLayer)), 0)
	runtime.KeepAlive(name)
	runtime.KeepAlive(desc)
	runtime.KeepAlive(&providerKey)
	runtime.KeepAlive(&subLayer)
	if code := uint32(r2); code != 0 && code != fwpEAlreadyExists {
		return fmt.Errorf("FwpmSubLayerAdd0 failed: 0x%08X", code)
	}
	return nil
}

func wfpDeleteFilter(engine windows.Handle, key windows.GUID) error {
	r1, _, _ := procFwpmFilterDeleteByKey0.Call(uintptr(engine), uintptr(unsafe.Pointer(&key)))
	code := uint32(r1)
	if code == 0 || code == fwpEFilterNotFound || code == fwpENotFound {
		return nil
	}
	return fmt.Errorf("FwpmFilterDeleteByKey0(%s) failed: 0x%08X", key.String(), code)
}

func wfpUserMatchBlob(sids ...*windows.SID) (*windows.SECURITY_DESCRIPTOR, fwpByteBlob, error) {
	entries := make([]windows.EXPLICIT_ACCESS, 0, len(sids))
	for _, sid := range sids {
		if sid == nil {
			continue
		}
		entries = append(entries, windows.EXPLICIT_ACCESS{
			AccessPermissions: fwpActrlMatchFilter,
			AccessMode:        windows.GRANT_ACCESS,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_UNKNOWN,
				TrusteeValue: windows.TrusteeValueFromSID(sid),
			},
		})
	}
	if len(entries) == 0 {
		return nil, fwpByteBlob{}, errors.New("no WFP match SIDs")
	}
	sd, err := windows.BuildSecurityDescriptor(nil, nil, entries, nil, nil)
	if err != nil {
		return nil, fwpByteBlob{}, fmt.Errorf("build WFP user security descriptor: %w", err)
	}
	r1, _, _ := procGetSecurityDescriptorLen.Call(uintptr(unsafe.Pointer(sd)))
	if r1 == 0 {
		return nil, fwpByteBlob{}, errors.New("GetSecurityDescriptorLength returned 0")
	}
	blob := fwpByteBlob{Size: uint32(r1), Data: (*byte)(unsafe.Pointer(sd))}
	return sd, blob, nil
}

func wfpAddLoopbackFilter(engine windows.Handle, key windows.GUID, layer windows.GUID, accountSID, readCapSID *windows.SID) error {
	if err := wfpDeleteFilter(engine, key); err != nil {
		return err
	}
	sd, sdBlob, err := wfpUserMatchBlob(accountSID, readCapSID)
	if err != nil {
		return err
	}
	runtime.KeepAlive(sd)
	runtime.KeepAlive(sdBlob)
	name, _ := windows.UTF16PtrFromString("MawamSandboxBlockLoopback-" + key.String())
	desc, _ := windows.UTF16PtrFromString("Block sandbox account loopback connections")
	conditions := []fwpmFilterCondition0{
		{
			FieldKey:  fwpmConditionALEUserID,
			MatchType: fwpMatchEqual,
			ConditionValue: fwpValue0{
				Type:  fwpSecurityDescriptorType,
				Value: uint64(uintptr(unsafe.Pointer(&sdBlob))),
			},
		},
		{
			FieldKey:  fwpmConditionFlags,
			MatchType: fwpMatchFlagsAllSet,
			ConditionValue: fwpValue0{
				Type:  fwpUint32,
				Value: uint64(fwpConditionFlagLoopback),
			},
		},
	}
	providerKey := fwpmMawamProviderKey
	filter := fwpmFilter0{
		FilterKey:           key,
		DisplayData:         fwpmDisplayData0{Name: name, Description: desc},
		Flags:               fwpmFilterFlagPersistent,
		ProviderKey:         &providerKey,
		LayerKey:            layer,
		SubLayerKey:         fwpmMawamSubLayerKey,
		Weight:              fwpValue0{Type: fwpEmpty},
		NumFilterConditions: uint32(len(conditions)),
		FilterCondition:     &conditions[0],
		Action:              fwpmAction0{Type: fwpActionBlock},
		EffectiveWeight:     fwpValue0{Type: fwpEmpty},
	}
	filterSD, err := windows.SecurityDescriptorFromString(wfpFilterReadSDDL)
	if err != nil {
		return fmt.Errorf("build WFP filter security descriptor: %w", err)
	}
	var filterID uint64
	r1, _, _ := procFwpmFilterAdd0.Call(
		uintptr(engine),
		uintptr(unsafe.Pointer(&filter)),
		uintptr(unsafe.Pointer(filterSD)),
		uintptr(unsafe.Pointer(&filterID)),
	)
	runtime.KeepAlive(filterSD)
	runtime.KeepAlive(name)
	runtime.KeepAlive(desc)
	runtime.KeepAlive(&providerKey)
	runtime.KeepAlive(conditions)
	runtime.KeepAlive(sd)
	runtime.KeepAlive(sdBlob)
	runtime.KeepAlive(&filter)
	if code := uint32(r1); code != 0 {
		return fmt.Errorf("FwpmFilterAdd0(%s) failed: 0x%08X", key.String(), code)
	}
	return nil
}

// windowsInstallSandboxWFP replaces the loopback-block filters for the offline and
// local sandbox roles. It is called during sandbox-setup after account creation.
func windowsInstallSandboxWFP(accounts map[string]windowsSandboxAccount, readCapabilitySID string) error {
	readCapSID, err := windows.StringToSid(readCapabilitySID)
	if err != nil {
		return fmt.Errorf("invalid read capability SID for WFP policy: %w", err)
	}
	engine, err := wfpOpenEngine()
	if err != nil {
		return err
	}
	defer wfpCloseEngine(engine)
	if r1, _, _ := procFwpmTransactionBegin0.Call(uintptr(engine), 0); uint32(r1) != 0 {
		return fmt.Errorf("FwpmTransactionBegin0 failed: 0x%08X", uint32(r1))
	}
	committed := false
	defer func() {
		if !committed {
			_, _, _ = procFwpmTransactionAbort0.Call(uintptr(engine))
		}
	}()
	if err := wfpEnsureProviderAndSubLayer(engine); err != nil {
		return err
	}
	for _, role := range []string{roleOffline, roleLocal} {
		acct, ok := accounts[role]
		if !ok || strings.TrimSpace(acct.SID) == "" {
			return fmt.Errorf("WFP loopback policy is missing the %s sandbox account SID", role)
		}
		sid, err := windows.StringToSid(acct.SID)
		if err != nil {
			return fmt.Errorf("invalid %s sandbox account SID: %w", role, err)
		}
		if err := wfpAddLoopbackFilter(engine, wfpRoleFilterKey(role, "v4"), fwpmLayerALEAuthConnectV4, sid, readCapSID); err != nil {
			return err
		}
		if err := wfpAddLoopbackFilter(engine, wfpRoleFilterKey(role, "v6"), fwpmLayerALEAuthConnectV6, sid, readCapSID); err != nil {
			return err
		}
	}
	if r1, _, _ := procFwpmTransactionCommit0.Call(uintptr(engine)); uint32(r1) != 0 {
		return fmt.Errorf("FwpmTransactionCommit0 failed: 0x%08X", uint32(r1))
	}
	committed = true
	return nil
}

func wfpConditionDescriptorBytes(value uint64) ([]byte, error) {
	if value == 0 {
		return nil, errors.New("security descriptor condition value is null")
	}
	ptr := *(*unsafe.Pointer)(unsafe.Pointer(&value))
	if ptr == nil {
		return nil, errors.New("security descriptor condition blob is null")
	}
	blob := (*fwpByteBlob)(ptr)
	if blob.Data == nil || blob.Size == 0 {
		return nil, errors.New("security descriptor blob is empty")
	}
	if blob.Size > wfpMaxSecurityDescriptorSize {
		return nil, fmt.Errorf("security descriptor blob is too large: %d bytes", blob.Size)
	}
	raw := unsafe.Slice(blob.Data, int(blob.Size))
	return append([]byte(nil), raw...), nil
}

func wfpReadFilterSnapshot(ptr *fwpmFilter0) (wfpPolicySnapshot, error) {
	snap := wfpPolicySnapshot{
		FilterKey:        ptr.FilterKey.String(),
		LayerKey:         ptr.LayerKey.String(),
		SubLayerKey:      ptr.SubLayerKey.String(),
		Flags:            ptr.Flags,
		ActionType:       ptr.Action.Type,
		ActionFilterType: ptr.Action.FilterType.String(),
	}
	if ptr.ProviderKey != nil {
		snap.HasProvider = true
		snap.ProviderKey = ptr.ProviderKey.String()
	}
	if ptr.NumFilterConditions > wfpMaxFilterConditions {
		return snap, fmt.Errorf("unexpected condition count %d", ptr.NumFilterConditions)
	}
	if ptr.NumFilterConditions > 0 && ptr.FilterCondition == nil {
		return snap, errors.New("filter conditions pointer is nil")
	}
	if ptr.NumFilterConditions == 0 {
		return snap, nil
	}
	conditions := unsafe.Slice(ptr.FilterCondition, int(ptr.NumFilterConditions))
	for i, cond := range conditions {
		cs := wfpPolicyCondition{
			FieldKey:  cond.FieldKey.String(),
			MatchType: cond.MatchType,
			ValueType: cond.ConditionValue.Type,
		}
		switch cond.FieldKey {
		case fwpmConditionFlags:
			cs.Uint32Value = uint32(cond.ConditionValue.Value)
		case fwpmConditionALEUserID:
			if cond.ConditionValue.Type == fwpSecurityDescriptorType {
				raw, err := wfpConditionDescriptorBytes(cond.ConditionValue.Value)
				if err != nil {
					return snap, fmt.Errorf("condition %d: %w", i, err)
				}
				entries, err := parseWPFSecurityDescriptor(raw)
				if err != nil {
					return snap, fmt.Errorf("condition %d: %w", i, err)
				}
				cs.DescriptorEntries = entries
			}
		}
		snap.Conditions = append(snap.Conditions, cs)
	}
	return snap, nil
}

func wfpVerifyFilter(engine windows.Handle, key windows.GUID, layer windows.GUID, accountSID, readCapSID string) error {
	var ptr *fwpmFilter0
	r1, _, _ := procFwpmFilterGetByKey0.Call(
		uintptr(engine),
		uintptr(unsafe.Pointer(&key)),
		uintptr(unsafe.Pointer(&ptr)),
	)
	code := uint32(r1)
	if code != 0 {
		return fmt.Errorf("WFP loopback filter %s is missing (0x%08X)", key.String(), code)
	}
	if ptr == nil {
		return fmt.Errorf("WFP loopback filter %s returned nil", key.String())
	}
	defer func() {
		p := uintptr(unsafe.Pointer(ptr))
		_, _, _ = procFwpmFreeMemory0.Call(uintptr(unsafe.Pointer(&p)))
	}()
	snap, err := wfpReadFilterSnapshot(ptr)
	runtime.KeepAlive(ptr)
	if err != nil {
		return fmt.Errorf("WFP loopback filter %s readback failed: %w", key.String(), err)
	}
	expected := wfpPolicyExpectation{
		FilterKey:         key.String(),
		LayerKey:          layer.String(),
		SubLayerKey:       fwpmMawamSubLayerKey.String(),
		ProviderKey:       fwpmMawamProviderKey.String(),
		ActionFilterType:  (windows.GUID{}).String(),
		UserFieldKey:      fwpmConditionALEUserID.String(),
		FlagsFieldKey:     fwpmConditionFlags.String(),
		AccountSID:        accountSID,
		ReadCapabilitySID: readCapSID,
	}
	if err := validateWFPFilterPolicy(snap, expected); err != nil {
		return fmt.Errorf("WFP loopback filter %s policy mismatch: %w", key.String(), err)
	}
	return nil
}

// verifyWindowsSandboxWFP confirms the persistent loopback containment filters
// exist for both offline and local sandbox roles and still match the intended
// account, capability, layer, action, and condition policy.
func verifyWindowsSandboxWFP(m windowsSandboxMarker) error {
	for _, role := range []string{roleOffline, roleLocal} {
		acct, ok := m.Accounts[role]
		if !ok || acct.SID == "" {
			return fmt.Errorf("Windows sandbox marker is missing the %s account SID for WFP verification", role)
		}
	}
	readCapSID, err := windows.StringToSid(strings.TrimSpace(m.ReadCapabilitySID))
	if err != nil {
		return fmt.Errorf("invalid read capability SID for WFP verification: %w", err)
	}
	engine, err := wfpOpenEngine()
	if err != nil {
		return err
	}
	defer wfpCloseEngine(engine)
	for _, role := range []string{roleOffline, roleLocal} {
		acctSID, err := windows.StringToSid(strings.TrimSpace(m.Accounts[role].SID))
		if err != nil {
			return fmt.Errorf("invalid %s account SID for WFP verification: %w", role, err)
		}
		if err := wfpVerifyFilter(engine, wfpRoleFilterKey(role, "v4"), fwpmLayerALEAuthConnectV4, acctSID.String(), readCapSID.String()); err != nil {
			return err
		}
		if err := wfpVerifyFilter(engine, wfpRoleFilterKey(role, "v6"), fwpmLayerALEAuthConnectV6, acctSID.String(), readCapSID.String()); err != nil {
			return err
		}
	}
	return nil
}
