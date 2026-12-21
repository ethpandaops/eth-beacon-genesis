package validators

import (
	"bytes"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ethpandaops/go-eth2-client/spec/phase0"
	hbls "github.com/herumi/bls-eth-go-binary/bls"
)

func createTestMnemonicsFile(t *testing.T, data string) string {
	t.Helper()
	dir := t.TempDir()

	mnemonicsFile, err := os.Create(filepath.Join(dir, "mnemonics.yaml"))
	if err != nil {
		t.Fatalf("failed to create mnemonics file: %v", err)
	}

	_, err = mnemonicsFile.WriteString(data)
	if err != nil {
		t.Fatalf("failed to write mnemonics data: %v", err)
	}

	return mnemonicsFile.Name()
}

func TestGenerateValidatorsByMnemonic_Valid(t *testing.T) {
	mnemonicsFile := createTestMnemonicsFile(t, `
- mnemonic: "rare observe fox place unfold bargain cannon direct title sorry rabbit juice body autumn quality decrease mixture transfer crisp unveil path depend brick scissors"
  start: 0
  count: 1
  balance: 32000000000
  wd_prefix: "0x00"
- mnemonic: "rare observe fox place unfold bargain cannon direct title sorry rabbit juice body autumn quality decrease mixture transfer crisp unveil path depend brick scissors"
  start: 1
  count: 1
  balance: 64000000000
  wd_prefix: "0x01"
  wd_address: "0x1234567890abcdef1234567890abcdef12345678"
- mnemonic: "rare observe fox place unfold bargain cannon direct title sorry rabbit juice body autumn quality decrease mixture transfer crisp unveil path depend brick scissors"
  start: 10
  count: 1
  wd_prefix: "0x02"
  wd_address: "0x1234567890abcdef1234567890abcdef12345678"
- mnemonic: "rare observe fox place unfold bargain cannon direct title sorry rabbit juice body autumn quality decrease mixture transfer crisp unveil path depend brick scissors"
  start: 20
  count: 1
  wd_prefix: "0xb0"
  wd_address: "0x1234567890abcdef1234567890abcdef12345678"
`)

	err := hbls.Init(hbls.BLS12_381)
	if err != nil {
		t.Fatalf("failed to initialize BLS12-381: %v", err)
	}

	err = hbls.SetETHmode(hbls.EthModeLatest)
	if err != nil {
		t.Fatalf("failed to set ETH mode: %v", err)
	}

	validators, err := GenerateValidatorsByMnemonic(mnemonicsFile, nil)
	if err != nil {
		t.Fatalf("failed to load validators from mnemonics: %v", err)
	}

	if len(validators) != 4 {
		t.Fatalf("expected 4 validators, got %d", len(validators))
	}

	// Validator 0
	if value, _ := hex.DecodeString("a72ce460a5ab6bea347e59b17ee349bebf6adfa0a240993ed70a5be0da9638b6e2dc7bbdd19e24a8292c1c7b30f23c9e"); !bytes.Equal(validators[0].PublicKey[:], value) {
		t.Fatalf("expected validator 0 to have pubkey 0xa72ce460a5ab6bea347e59b17ee349bebf6adfa0a240993ed70a5be0da9638b6e2dc7bbdd19e24a8292c1c7b30f23c9e, got %s", validators[0].PublicKey.String())
	}

	if value, _ := hex.DecodeString("00844164a875d32ab3dd1388fb80f3376542726289c4d0a3d4270783b415b9d2"); !bytes.Equal(validators[0].WithdrawalCredentials, value) {
		t.Fatalf("expected validator 0 to have withdrawal credentials 0x00844164a875d32ab3dd1388fb80f3376542726289c4d0a3d4270783b415b9d2, got 0x%x", validators[0].WithdrawalCredentials)
	}

	if validators[0].Balance == nil || *validators[0].Balance != 32000000000 {
		t.Fatalf("expected validator 0 to have balance 32000000000, got %d", validators[0].Balance)
	}

	// Validator 1
	if value, _ := hex.DecodeString("95300f69c73a64191af69b572724d3da8fa1dd62a0f9db32c2290ef358c2ab93006a50006d7fadffd8de583109a4446e"); !bytes.Equal(validators[1].PublicKey[:], value) {
		t.Fatalf("expected validator 1 to have pubkey 0x95300f69c73a64191af69b572724d3da8fa1dd62a0f9db32c2290ef358c2ab93006a50006d7fadffd8de583109a4446e, got %s", validators[1].PublicKey.String())
	}

	if value, _ := hex.DecodeString("0100000000000000000000001234567890abcdef1234567890abcdef12345678"); !bytes.Equal(validators[1].WithdrawalCredentials, value) {
		t.Fatalf("expected validator 1 to have withdrawal credentials 0x0100000000000000000000001234567890abcdef1234567890abcdef12345678, got 0x%x", validators[1].WithdrawalCredentials)
	}

	if validators[1].Balance == nil || *validators[1].Balance != 64000000000 {
		t.Fatalf("expected validator 1 to have balance 64000000000, got %d", validators[1].Balance)
	}

	// Validator 2
	if value, _ := hex.DecodeString("81d086791ed8538f023575b7af4cffbbf1cfa3cf017bab1aa8fb50a858a1554b269a169d9124953046b28fd5da0353aa"); !bytes.Equal(validators[2].PublicKey[:], value) {
		t.Fatalf("expected validator 2 to have pubkey 0x81d086791ed8538f023575b7af4cffbbf1cfa3cf017bab1aa8fb50a858a1554b269a169d9124953046b28fd5da0353aa, got %s", validators[2].PublicKey.String())
	}

	if value, _ := hex.DecodeString("0200000000000000000000001234567890abcdef1234567890abcdef12345678"); !bytes.Equal(validators[2].WithdrawalCredentials, value) {
		t.Fatalf("expected validator 2 to have withdrawal credentials 0x0200000000000000000000001234567890abcdef1234567890abcdef12345678, got %s", validators[2].WithdrawalCredentials)
	}

	if validators[2].Balance != nil {
		t.Fatalf("expected validator 2 to have no balance, got %d", validators[2].Balance)
	}

	// Validator 3
	if value, _ := hex.DecodeString("b000000000000000000000001234567890abcdef1234567890abcdef12345678"); !bytes.Equal(validators[3].WithdrawalCredentials, value) {
		t.Fatalf("expected validator 3 to have withdrawal credentials 0xb000000000000000000000001234567890abcdef1234567890abcdef12345678, got 0x%x", validators[3].WithdrawalCredentials)
	}

	if validators[3].Balance != nil {
		t.Fatalf("expected validator 3 to have no balance, got %d", validators[3].Balance)
	}
}

func TestGenerateValidatorsByMnemonic_InvalidFile(t *testing.T) {
	mnemonicsFile := createTestMnemonicsFile(t, ``)

	_, err := GenerateValidatorsByMnemonic(mnemonicsFile+"invalid", nil)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}

	if !strings.Contains(err.Error(), "no such file or directory") {
		t.Fatalf("expected error to contain 'no such file or directory', got %s", err)
	}
}

func TestGenerateValidatorsByMnemonic_InvalidYaml(t *testing.T) {
	mnemonicsFile := createTestMnemonicsFile(t, `
- mnemonic: "rare observe fox place unfold bargain cannon direct title sorry rabbit juice body autumn quality decrease mixture transfer crisp unveil path depend brick scissors"
  start: 0  _not yaml_
  count: 1
  balance: 32000000000
  wd_prefix: "0x00"
`)

	_, err := GenerateValidatorsByMnemonic(mnemonicsFile, nil)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}

	if !strings.Contains(err.Error(), "unmarshal errors:") {
		t.Fatalf("expected error to contain 'unmarshal errors:', got %s", err)
	}
}

func TestGenerateValidatorsByMnemonic_InvalidMnemonic(t *testing.T) {
	mnemonicsFile := createTestMnemonicsFile(t, `
- mnemonic: "rare observe invalid_word place unfold bargain cannon direct title sorry rabbit juice body autumn quality decrease mixture transfer crisp unveil path depend brick scissors"
  start: 0
  count: 1
  balance: 32000000000
  wd_prefix: "0x00"
`)

	_, err := GenerateValidatorsByMnemonic(mnemonicsFile, nil)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}

	if !strings.Contains(err.Error(), "mnemonic 0 is bad") {
		t.Fatalf("expected error to contain 'mnemonic 0 is bad', got %s", err)
	}
}

func TestGenerateValidatorsByMnemonic_InvalidWdAddress(t *testing.T) {
	mnemonicsFile := createTestMnemonicsFile(t, `
- mnemonic: "rare observe fox place unfold bargain cannon direct title sorry rabbit juice body autumn quality decrease mixture transfer crisp unveil path depend brick scissors"
  start: 0
  count: 1
  balance: 32000000000
  wd_prefix: "0x01"
  wd_address: "invalid_address"
`)

	_, err := GenerateValidatorsByMnemonic(mnemonicsFile, nil)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}

	if !strings.Contains(err.Error(), "failed to decode withdrawal address") {
		t.Fatalf("expected error to contain 'failed to decode withdrawal address', got %s", err)
	}
}

func TestGenerateValidatorsByMnemonic_InvalidWdPrefix(t *testing.T) {
	mnemonicsFile := createTestMnemonicsFile(t, `
- mnemonic: "rare observe fox place unfold bargain cannon direct title sorry rabbit juice body autumn quality decrease mixture transfer crisp unveil path depend brick scissors"
  start: 0
  count: 1
  balance: 32000000000
  wd_prefix: "invalid_prefix"
  wd_address: "0x1234567890abcdef1234567890abcdef12345678"
`)

	_, err := GenerateValidatorsByMnemonic(mnemonicsFile, nil)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}

	if !strings.Contains(err.Error(), "failed to decode withdrawal prefix") {
		t.Fatalf("expected error to contain 'failed to decode withdrawal prefix', got %s", err)
	}
}

func TestGenerateValidatorsByMnemonic_InvalidKeyIndex(t *testing.T) {
	mnemonicsFile := createTestMnemonicsFile(t, `
- mnemonic: "rare observe fox place unfold bargain cannon direct title sorry rabbit juice body autumn quality decrease mixture transfer crisp unveil path depend brick scissors"
  start: 9223372036854775807
  count: 2
  balance: 32000000000
  wd_prefix: "0x00"
  wd_address: "0x1234567890abcdef1234567890abcdef12345678"
`)

	_, err := GenerateValidatorsByMnemonic(mnemonicsFile, nil)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}

	if !strings.Contains(err.Error(), "invalid index") {
		t.Fatalf("expected error to contain 'invalid index', got %s", err)
	}
}

func TestGenerateValidatorsByMnemonic_InvalidWdKeyIndex(t *testing.T) {
	mnemonicsFile := createTestMnemonicsFile(t, `
- mnemonic: "rare observe fox place unfold bargain cannon direct title sorry rabbit juice body autumn quality decrease mixture transfer crisp unveil path depend brick scissors"
  start: 0
  count: 2
  balance: 32000000000
  wd_prefix: "0x00"
  wd_key_path: "invalid_key_path"
`)

	_, err := GenerateValidatorsByMnemonic(mnemonicsFile, nil)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestGenerateValidatorsByMnemonic_MassKeys(t *testing.T) {
	mnemonicsFile := createTestMnemonicsFile(t, `
- mnemonic: "rare observe fox place unfold bargain cannon direct title sorry rabbit juice body autumn quality decrease mixture transfer crisp unveil path depend brick scissors"
  start: 0
  count: 200
  balance: 32000000000
  wd_prefix: "0x00"
  wd_address: "0x1234567890abcdef1234567890abcdef12345678"
`)

	validators, err := GenerateValidatorsByMnemonic(mnemonicsFile, nil)
	if err != nil {
		t.Fatalf("expected no error, got %s", err)
	}

	if len(validators) != 200 {
		t.Fatalf("expected 200 validators, got %d", len(validators))
	}
}

//nolint:gocyclo // one scenario over cache, url and derivation
func TestGenerateValidatorsByMnemonic_PQKeys(t *testing.T) {
	mnemonicsFile := createTestMnemonicsFile(t, `
- mnemonic: "rare observe fox place unfold bargain cannon direct title sorry rabbit juice body autumn quality decrease mixture transfer crisp unveil path depend brick scissors"
  start: 5
  count: 2
`)

	err := hbls.Init(hbls.BLS12_381)
	if err != nil {
		t.Fatalf("failed to initialize BLS12-381: %v", err)
	}

	err = hbls.SetETHmode(hbls.EthModeLatest)
	if err != nil {
		t.Fatalf("failed to set ETH mode: %v", err)
	}

	cacheDir := t.TempDir()
	leaves, slots := &PQRange{First: 0, Last: 1023}, &PQRange{First: 0, Last: 4095}

	if _, err = GenerateValidatorsByMnemonic(mnemonicsFile, &XMSSPubkeySource{ChainID: 1337}); err == nil {
		t.Fatalf("expected keys that are not precomputed to need a range of leaves")
	}

	validators, err := GenerateValidatorsByMnemonic(mnemonicsFile, &XMSSPubkeySource{CacheDir: cacheDir, ChainID: 1337, XMSSLeaves: leaves, VRFSlots: slots})
	if err != nil {
		t.Fatalf("failed to load validators from mnemonics: %v", err)
	}

	for i, validator := range validators {
		if validator.PublicKey != (phase0.BLSPubKey{}) {
			t.Fatalf("expected validator %d to have no BLS public key on a pq genesis", i)
		}

		if validator.PQKeys == nil || validator.PQKeys.XMSSPublicKey == [XMSSPubkeySize]byte{} {
			t.Fatalf("expected validator %d to have an xmss public key", i)
		}

		if validator.PQKeys.VRFRoot == [VRFRootSize]byte{} {
			t.Fatalf("expected validator %d to have a vrf root", i)
		}
	}

	if value, _ := hex.DecodeString("650813970237b763f6d3336a5f758635603fc3c76fc0bd89376c469051a4104f83cf1679d62d3200"); !bytes.Equal(validators[0].PQKeys.XMSSPublicKey[:], value) {
		t.Fatalf("unexpected xmss public key for validator 0: %x", validators[0].PQKeys.XMSSPublicKey)
	}

	if value, _ := hex.DecodeString("f45a2e844ded8551890c692d5aaaf28ee029cf6b3fb0c94d0879decfa88a5f2de7dc5ecad351dc74"); !bytes.Equal(validators[0].PQKeys.VRFRoot[:], value) {
		t.Fatalf("unexpected vrf root for validator 0: %x", validators[0].PQKeys.VRFRoot)
	}

	cacheFiles, err := filepath.Glob(filepath.Join(cacheDir, "*.bin"))
	if err != nil || len(cacheFiles) != 1 {
		t.Fatalf("expected one cache file, got %v (%v)", cacheFiles, err)
	}

	cacheData, err := os.ReadFile(cacheFiles[0])
	if err != nil {
		t.Fatalf("failed to read xmss pubkey cache: %v", err)
	}

	if value, _ := hex.DecodeString("99d7d10373458edbb99767f8d33a052bef7a9d4e545bc3ce8e110849810eebed78f6e495e98a7516"); !bytes.Equal(validators[1].PQKeys.XMSSPublicKey[:], value) {
		t.Fatalf("unexpected xmss public key for validator 1: %x", validators[1].PQKeys.XMSSPublicKey)
	}

	if value, _ := hex.DecodeString("1221aa5e5e055616fbacec3a649739b65bf82efdc7a6e5c4cf51a686655318cb6ee897bdf908008a"); !bytes.Equal(validators[1].PQKeys.VRFRoot[:], value) {
		t.Fatalf("unexpected vrf root for validator 1: %x", validators[1].PQKeys.VRFRoot)
	}

	if len(cacheData) != 7*80 || !bytes.Equal(cacheData[5*80:5*80+40], validators[0].PQKeys.XMSSPublicKey[:]) || !bytes.Equal(cacheData[5*80+40:6*80], validators[0].PQKeys.VRFRoot[:]) || !bytes.Equal(cacheData[6*80:6*80+40], validators[1].PQKeys.XMSSPublicKey[:]) {
		t.Fatalf("unexpected xmss pubkey cache content")
	}

	paramsFile := strings.TrimSuffix(cacheFiles[0], ".bin") + ".json"

	paramsData, err := os.ReadFile(paramsFile)
	if err != nil || string(paramsData) != `{"leanvm":"0.24","xmss_leaves":"0:1023","vrf_slots":"0:4095"}`+"\n" {
		t.Fatalf("unexpected xmss key parameters %q (%v)", paramsData, err)
	}

	if _, err = GenerateValidatorsByMnemonic(mnemonicsFile, &XMSSPubkeySource{CacheDir: cacheDir, ChainID: 1337, XMSSLeaves: &PQRange{First: 0, Last: 2047}, VRFSlots: slots}); err == nil {
		t.Fatalf("expected a cache of keys over other leaves to be refused")
	}

	served := bytes.Clone(cacheData)
	served[6*80] ^= 0xff

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/keys/" + filepath.Base(cacheFiles[0]):
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(served))
		case "/keys/" + filepath.Base(paramsFile):
			if paramsData == nil {
				http.NotFound(w, r)

				return
			}

			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(paramsData))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	fromCache, err := GenerateValidatorsByMnemonic(mnemonicsFile, &XMSSPubkeySource{CacheDir: cacheDir, URL: server.URL + "/keys/", ChainID: 1337})
	if err != nil {
		t.Fatalf("failed to load validators from mnemonics: %v", err)
	}

	if fromCache[1].PQKeys.XMSSPublicKey != validators[1].PQKeys.XMSSPublicKey {
		t.Fatalf("expected the cache to take precedence over the url")
	}

	fetched, err := GenerateValidatorsByMnemonic(mnemonicsFile, &XMSSPubkeySource{URL: server.URL + "/keys", ChainID: 1337})
	if err != nil {
		t.Fatalf("failed to load validators from mnemonics: %v", err)
	}

	if fetched[0].PQKeys.XMSSPublicKey != validators[0].PQKeys.XMSSPublicKey || fetched[1].PQKeys.XMSSPublicKey[0] != served[6*80] || fetched[1].PQKeys.VRFRoot != validators[1].PQKeys.VRFRoot {
		t.Fatalf("expected xmss public keys to be fetched from the url")
	}

	if _, err = GenerateValidatorsByMnemonic(mnemonicsFile, &XMSSPubkeySource{URL: server.URL + "/keys", ChainID: 1337, XMSSLeaves: leaves, VRFSlots: &PQRange{First: 0, Last: 8191}}); err == nil {
		t.Fatalf("expected a url of keys over other slots to be refused")
	}

	served = served[:6*80]

	partial, err := GenerateValidatorsByMnemonic(mnemonicsFile, &XMSSPubkeySource{URL: server.URL + "/keys", ChainID: 1337})
	if err != nil {
		t.Fatalf("failed to load validators from mnemonics: %v", err)
	}

	if *partial[0].PQKeys != *validators[0].PQKeys || *partial[1].PQKeys != *validators[1].PQKeys {
		t.Fatalf("expected keys missing from the url to be derived")
	}

	oldParams := paramsData
	paramsData = []byte(`{"xmss_leaves":"0:1023","vrf_slots":"0:4095"}`)

	if _, err = GenerateValidatorsByMnemonic(mnemonicsFile, &XMSSPubkeySource{URL: server.URL + "/keys", ChainID: 1337}); err == nil {
		t.Fatalf("expected keys of an unnamed leanVM release to be refused")
	}

	for _, partial := range []string{`{"leanvm":"0.24"}`, `{"leanvm":"0.24","xmss_leaves":"0:1023"}`, `{"leanvm":"0.24","vrf_slots":"0:4095"}`} {
		paramsData = []byte(partial)

		if _, err = GenerateValidatorsByMnemonic(mnemonicsFile, &XMSSPubkeySource{URL: server.URL + "/keys", ChainID: 1337, XMSSLeaves: leaves, VRFSlots: slots}); err == nil {
			t.Fatalf("expected validator key parameters %s that do not name both ranges to be refused", partial)
		}
	}

	// Key files without a parameters file are of an unknown leanVM release and range.
	paramsData = nil
	served[5*80] ^= 0xff

	derived, err := GenerateValidatorsByMnemonic(mnemonicsFile, &XMSSPubkeySource{URL: server.URL + "/keys", ChainID: 1337, XMSSLeaves: leaves, VRFSlots: slots})
	if err != nil {
		t.Fatalf("failed to load validators from mnemonics: %v", err)
	}

	if *derived[0].PQKeys != *validators[0].PQKeys {
		t.Fatalf("expected keys of a url without key parameters to be derived instead of fetched")
	}

	paramsData = oldParams

	if err = os.Remove(paramsFile); err != nil {
		t.Fatalf("failed to remove the key parameters: %v", err)
	}

	if _, err = GenerateValidatorsByMnemonic(mnemonicsFile, &XMSSPubkeySource{CacheDir: cacheDir, ChainID: 1337, XMSSLeaves: leaves, VRFSlots: slots}); err == nil {
		t.Fatalf("expected a cache of keys without key parameters to be refused")
	}
}

func TestGenerateValidatorsByMnemonic_PQAndBLSKeys(t *testing.T) {
	mnemonicsFile := createTestMnemonicsFile(t, `
- mnemonic: "rare observe fox place unfold bargain cannon direct title sorry rabbit juice body autumn quality decrease mixture transfer crisp unveil path depend brick scissors"
  start: 5
  count: 2
`)

	if err := hbls.Init(hbls.BLS12_381); err != nil {
		t.Fatalf("failed to initialize BLS12-381: %v", err)
	}

	if err := hbls.SetETHmode(hbls.EthModeLatest); err != nil {
		t.Fatalf("failed to set ETH mode: %v", err)
	}

	blsOnly, err := GenerateValidatorsByMnemonic(mnemonicsFile, nil)
	if err != nil {
		t.Fatalf("failed to load validators from mnemonics: %v", err)
	}

	source := &XMSSPubkeySource{
		ChainID:       1337,
		XMSSLeaves:    &PQRange{First: 0, Last: 15},
		VRFSlots:      &PQRange{First: 0, Last: 15},
		DeriveBLSKeys: true,
	}

	both, err := GenerateValidatorsByMnemonic(mnemonicsFile, source)
	if err != nil {
		t.Fatalf("failed to load validators from mnemonics: %v", err)
	}

	for i, validator := range both {
		if validator.PublicKey != blsOnly[i].PublicKey || validator.PublicKey == (phase0.BLSPubKey{}) {
			t.Errorf("validator %d has BLS public key %s, want %s", i, validator.PublicKey, blsOnly[i].PublicKey)
		}

		if validator.PQKeys == nil || validator.PQKeys.XMSSPublicKey == [XMSSPubkeySize]byte{} || validator.PQKeys.VRFRoot == [VRFRootSize]byte{} {
			t.Errorf("validator %d has no pq keys", i)
		}
	}
}
