package beaconutils

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/ethpandaops/eth-beacon-genesis/validators"
	"github.com/ethpandaops/go-eth2-client/spec/bellatrix"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
)

func TestGetGenesisValidators(t *testing.T) {
	tests := []struct {
		name                string
		preset              string
		configValues        map[string]interface{}
		validators          []*validators.Validator
		expectedRoot        string
		expectedValidators  int
		expectedActivations int
		expectedError       bool
	}{
		{
			name:   "default config",
			preset: "minimal",
			configValues: map[string]interface{}{
				"MAX_EFFECTIVE_BALANCE":    uint64(32_000_000_000),
				"FAR_FUTURE_EPOCH":         uint64(18446744073709551615),
				"VALIDATOR_REGISTRY_LIMIT": uint64(1099511627776),
				"ELECTRA_FORK_EPOCH":       uint64(18446744073709551615), // disabled
			},
			validators: []*validators.Validator{
				{
					PublicKey:             phase0.BLSPubKey(makeBytes(48, 1)),
					WithdrawalCredentials: makeBytes(32, 1),
					Balance:               nil, // should default to MAX_EFFECTIVE_BALANCE
				},
				{
					PublicKey:             phase0.BLSPubKey(makeBytes(48, 2)),
					WithdrawalCredentials: makeBytes(32, 2),
					Balance:               ptr(uint64(16_000_000_000)), // half balance, should not activate
				},
			},
			expectedRoot:        "bb3e018dcc2e297c4c9404a7c17334c7290bdbd11bc0cfbe0dad1410eac00162",
			expectedValidators:  2,
			expectedActivations: 1,
		},
		{
			name:   "electra enabled",
			preset: "minimal",
			configValues: map[string]interface{}{
				"MAX_EFFECTIVE_BALANCE":         uint64(32_000_000_000),
				"MAX_EFFECTIVE_BALANCE_ELECTRA": uint64(2_048_000_000_000),
				"FAR_FUTURE_EPOCH":              uint64(18446744073709551615),
				"VALIDATOR_REGISTRY_LIMIT":      uint64(1099511627776),
				"ELECTRA_FORK_EPOCH":            uint64(0),
			},
			validators: []*validators.Validator{
				{
					PublicKey:             phase0.BLSPubKey(makeBytes(48, 1)),
					WithdrawalCredentials: makeBytes(32, 1),
					Balance:               ptr(uint64(64_000_000_000)), // will be capped at MAX_EFFECTIVE_BALANCE
				},
				{
					PublicKey:             phase0.BLSPubKey(makeBytes(48, 2)),
					WithdrawalCredentials: makeBytes(32, 2),
					Balance:               ptr(uint64(2_049_000_000_000)), // will be allowed up to MAX_EFFECTIVE_BALANCE_ELECTRA
				},
			},
			expectedRoot:        "bd258b3ed92b57d323de641f587466174633109e6147fd3ae106d692c4ceb1fa",
			expectedValidators:  2,
			expectedActivations: 2,
		},
		{
			name:   "nil validator",
			preset: "minimal",
			configValues: map[string]interface{}{
				"MAX_EFFECTIVE_BALANCE":    uint64(32_000_000_000),
				"FAR_FUTURE_EPOCH":         uint64(18446744073709551615),
				"VALIDATOR_REGISTRY_LIMIT": uint64(1099511627776),
			},
			validators: []*validators.Validator{
				nil,
			},
			expectedError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := createTestConfig(t, tt.preset, tt.configValues)

			vals, root := GetGenesisValidators(cfg, tt.validators)

			if tt.expectedError {
				if vals != nil {
					t.Error("expected error but got validators")
				}

				return
			}

			// Check number of validators
			if len(vals) != tt.expectedValidators {
				t.Errorf("wrong number of validators: got %v, want %v", len(vals), tt.expectedValidators)
			}

			// Check root
			expectedRoot, err := hex.DecodeString(tt.expectedRoot)
			if err != nil {
				t.Fatalf("failed to decode expected root: %v", err)
			}

			if !bytes.Equal(root[:], expectedRoot) {
				t.Errorf("root mismatch: got %x, want %x", root, expectedRoot)
			}

			// Check activations
			activations := 0

			for _, v := range vals {
				if v.ActivationEpoch == 0 {
					activations++
				}
			}

			if activations != tt.expectedActivations {
				t.Errorf("wrong number of activations: got %v, want %v", activations, tt.expectedActivations)
			}
		})
	}
}

func TestGetGenesisBalances(t *testing.T) {
	tests := []struct {
		name          string
		preset        string
		configValues  map[string]interface{}
		validators    []*validators.Validator
		expectedGweis []uint64
		expectedError bool
	}{
		{
			name:   "default balances",
			preset: "minimal",
			configValues: map[string]interface{}{
				"MAX_EFFECTIVE_BALANCE": uint64(32_000_000_000),
			},
			validators: []*validators.Validator{
				{
					PublicKey:             phase0.BLSPubKey(makeBytes(48, 1)),
					WithdrawalCredentials: makeBytes(32, 1),
					Balance:               nil, // should default to MAX_EFFECTIVE_BALANCE
				},
				{
					PublicKey:             phase0.BLSPubKey(makeBytes(48, 2)),
					WithdrawalCredentials: makeBytes(32, 2),
					Balance:               ptr(uint64(16_000_000_000)),
				},
			},
			expectedGweis: []uint64{32_000_000_000, 16_000_000_000},
		},
		{
			name:   "negative balance",
			preset: "minimal",
			configValues: map[string]interface{}{
				"MAX_EFFECTIVE_BALANCE": uint64(32_000_000_000),
			},
			validators: []*validators.Validator{
				{
					PublicKey:             phase0.BLSPubKey(makeBytes(48, 1)),
					WithdrawalCredentials: makeBytes(32, 1),
					Balance:               ptr(uint64(0)), // Zero balance
				},
			},
			expectedGweis: []uint64{0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := createTestConfig(t, tt.preset, tt.configValues)

			balances := GetGenesisBalances(cfg, tt.validators)

			if len(balances) != len(tt.expectedGweis) {
				t.Fatalf("wrong number of balances: got %v, want %v", len(balances), len(tt.expectedGweis))
			}

			for i, balance := range balances {
				if uint64(balance) != tt.expectedGweis[i] {
					t.Errorf("balance mismatch at index %d: got %v, want %v", i, balance, tt.expectedGweis[i])
				}
			}
		})
	}
}

// Helper function to create pointer to uint64
func ptr(v uint64) *uint64 {
	return &v
}

func sha256Pair(left, right [32]byte) [32]byte {
	var buf [64]byte

	copy(buf[:32], left[:])
	copy(buf[32:], right[:])

	return sha256.Sum256(buf[:])
}

// merkleizeChunks computes the binary SSZ Merkle root of chunks padded to limit (a power of two).
func merkleizeChunks(chunks [][32]byte, limit int) [32]byte {
	if limit <= 1 {
		if len(chunks) == 0 {
			return [32]byte{}
		}

		return chunks[0]
	}

	layer := make([][32]byte, limit)
	copy(layer, chunks)

	for len(layer) > 1 {
		next := make([][32]byte, len(layer)/2)
		for i := range next {
			next[i] = sha256Pair(layer[2*i], layer[2*i+1])
		}

		layer = next
	}

	return layer[0]
}

// merkleizeProgressive computes the EIP-7916 progressive subtree root for chunks.
func merkleizeProgressive(chunks [][32]byte, numLeaves int) [32]byte {
	if len(chunks) == 0 {
		return [32]byte{}
	}

	split := min(len(chunks), numLeaves)
	left := merkleizeChunks(chunks[:split], numLeaves)
	right := merkleizeProgressive(chunks[split:], numLeaves*4)

	return sha256Pair(left, right)
}

func expectedProgressiveListRoot(t *testing.T, clVals []*phase0.Validator) phase0.Root {
	t.Helper()

	chunks := make([][32]byte, len(clVals))
	for i, v := range clVals {
		r, err := v.HashTreeRoot()
		if err != nil {
			t.Fatalf("validator[%d].HashTreeRoot failed: %v", i, err)
		}

		chunks[i] = r
	}

	var lenChunk [32]byte
	binary.LittleEndian.PutUint64(lenChunk[:8], uint64(len(clVals)))

	return phase0.Root(sha256Pair(merkleizeProgressive(chunks, 1), lenChunk))
}

func TestGetGenesisValidatorsProgressive(t *testing.T) {
	cfg := createTestConfig(t, "minimal", map[string]interface{}{
		"MAX_EFFECTIVE_BALANCE":         uint64(32_000_000_000),
		"MAX_EFFECTIVE_BALANCE_ELECTRA": uint64(2_048_000_000_000),
		"FAR_FUTURE_EPOCH":              uint64(18446744073709551615),
		"VALIDATOR_REGISTRY_LIMIT":      uint64(1099511627776),
		"ELECTRA_FORK_EPOCH":            uint64(0),
	})

	// EIP-7916 empty ProgressiveList root: sha256(zero32 || uint64_le(0) + zero24).
	const expectedEmptyProgressiveRootHex = "f5a5fd42d16a20302798ef6ed309979b43003d2320d9f0e8ea9831a92759fb4b"

	for _, count := range []int{0, 1, 2, 5, 32, 300} {
		t.Run(fmt.Sprintf("count_%d", count), func(t *testing.T) {
			inputVals := make([]*validators.Validator, count)
			for i := range count {
				pk := makeBytes(48, byte(i+1))
				pk[0] = byte(i >> 8)
				pk[1] = byte(i)

				creds := makeBytes(32, byte(i+1))
				creds[0] = 0x02

				inputVals[i] = &validators.Validator{
					PublicKey:             phase0.BLSPubKey(pk),
					WithdrawalCredentials: creds,
					Balance:               ptr(uint64(32_000_000_000)),
				}
			}

			clVals, progRoot, err := GetGenesisValidatorsProgressive(cfg, inputVals)
			if err != nil {
				t.Fatalf("GetGenesisValidatorsProgressive failed: %v", err)
			}

			if len(clVals) != count {
				t.Fatalf("len(clVals) = %d, want %d", len(clVals), count)
			}

			wantRoot := expectedProgressiveListRoot(t, clVals)
			if progRoot != wantRoot {
				t.Errorf("progressive validators root mismatch: got %x, want %x", progRoot, wantRoot)
			}

			if count == 0 && hex.EncodeToString(progRoot[:]) != expectedEmptyProgressiveRootHex {
				t.Errorf("empty progressive root = %x, want %s", progRoot, expectedEmptyProgressiveRootHex)
			}

			_, legacyRoot := GetGenesisValidators(cfg, inputVals)
			if progRoot == legacyRoot {
				t.Errorf("progressive root unexpectedly equals fixed-limit List root %x", progRoot)
			}
		})
	}

	t.Run("nil validator returns error", func(t *testing.T) {
		vals, _, err := GetGenesisValidatorsProgressive(cfg, []*validators.Validator{nil})
		if err == nil {
			t.Fatal("expected error for nil validator, got nil")
		}

		if vals != nil {
			t.Errorf("expected nil validators on error, got %d entries", len(vals))
		}
	})
}

const testFarFutureEpoch = phase0.Epoch(^uint64(0))

func newTestIzarValidator(prefix byte, thresholdIncrements uint16, balanceETH uint64) *validators.Validator {
	creds := make([]byte, 32)
	creds[0] = prefix
	binary.LittleEndian.PutUint16(creds[1:3], thresholdIncrements)

	for i := 12; i < 32; i++ {
		creds[i] = 0xaa
	}

	balance := balanceETH * 1_000_000_000

	keys := &validators.PQKeyMaterial{}
	keys.XMSSPublicKey[0] = 0x11
	keys.VRFRoot[0] = 0x22

	return &validators.Validator{WithdrawalCredentials: creds, Balance: &balance, PQKeys: keys}
}

func TestGetGenesisValidatorsIzar(t *testing.T) {
	cfg := createTestConfig(t, "minimal", map[string]any{})

	var address, noAddress bellatrix.ExecutionAddress
	for i := range address {
		address[i] = 0xaa
	}

	tests := []struct {
		name          string
		val           *validators.Validator
		status        validators.ValidatorStatus
		wantAddress   bellatrix.ExecutionAddress
		wantMax       uint64
		wantEffective uint64
		wantActive    bool
	}{
		{name: "0x01 without threshold gets the izar cap", val: newTestIzarValidator(0x01, 0, 100), wantAddress: address, wantMax: 8192, wantEffective: 100, wantActive: true},
		{name: "0x02 without threshold gets the izar cap", val: newTestIzarValidator(0x02, 0, 4096), wantAddress: address, wantMax: 8192, wantEffective: 4096, wantActive: true},
		{name: "balance above the izar cap", val: newTestIzarValidator(0x02, 0, 9000), wantAddress: address, wantMax: 8192, wantEffective: 8192, wantActive: true},
		{name: "threshold in the credentials caps the effective balance", val: newTestIzarValidator(0x01, 32, 100), wantAddress: address, wantMax: 32, wantEffective: 32, wantActive: true},
		{name: "threshold above the balance", val: newTestIzarValidator(0x02, 2048, 64), wantAddress: address, wantMax: 2048, wantEffective: 64, wantActive: true},
		{name: "threshold below the activation balance is ignored", val: newTestIzarValidator(0x01, 31, 64), wantAddress: address, wantMax: 8192, wantEffective: 64, wantActive: true},
		{name: "balance below the activation balance is not active", val: newTestIzarValidator(0x01, 0, 31), wantAddress: address, wantMax: 8192, wantEffective: 31},
		{name: "bls credentials get no address and a 32 ETH threshold", val: newTestIzarValidator(0x00, 2048, 100), wantAddress: noAddress, wantMax: 32, wantEffective: 32, wantActive: true},
		{name: "exited", val: newTestIzarValidator(0x01, 0, 32), status: validators.ValidatorStatusExited, wantAddress: address, wantMax: 8192, wantEffective: 32},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.val.Status = tc.status

			vals, root, err := GetGenesisValidatorsIzar(cfg, []*validators.Validator{tc.val})
			if err != nil {
				t.Fatalf("GetGenesisValidatorsIzar() failed: %v", err)
			}

			if root == (phase0.Root{}) {
				t.Error("validators root is zero")
			}

			got := vals[0]

			if got.ValidatorVersion != pqValidatorVersion || got.PublicKey[0] != 0x11 || got.VRFRoot[0] != 0x22 {
				t.Errorf("version or keys are wrong: %d %x %x", got.ValidatorVersion, got.PublicKey[:1], got.VRFRoot[:1])
			}

			if got.ExecutionAddress != tc.wantAddress {
				t.Errorf("execution address = %x, want %x", got.ExecutionAddress, tc.wantAddress)
			}

			if uint64(got.MaxEffectiveBalance) != tc.wantMax*1_000_000_000 {
				t.Errorf("max effective balance = %d, want %d ETH", got.MaxEffectiveBalance, tc.wantMax)
			}

			if uint64(got.EffectiveBalance) != tc.wantEffective*1_000_000_000 {
				t.Errorf("effective balance = %d, want %d ETH", got.EffectiveBalance, tc.wantEffective)
			}

			if active := got.ActivationEpoch == 0 && got.ExitEpoch == testFarFutureEpoch; active != tc.wantActive {
				t.Errorf("active = %v, want %v", active, tc.wantActive)
			}
		})
	}
}

func TestGetGenesisValidatorsIzarRoundsEffectiveBalance(t *testing.T) {
	val := newTestIzarValidator(0x01, 0, 40)
	*val.Balance += 999_999_999

	vals, _, err := GetGenesisValidatorsIzar(createTestConfig(t, "minimal", map[string]any{}), []*validators.Validator{val})
	if err != nil {
		t.Fatal(err)
	}

	if vals[0].EffectiveBalance != 40_000_000_000 {
		t.Errorf("effective balance = %d, want 40 ETH", vals[0].EffectiveBalance)
	}
}

func TestGetGenesisValidatorsIzarErrors(t *testing.T) {
	cfg := createTestConfig(t, "minimal", map[string]any{})

	noKeys := newTestIzarValidator(0x01, 0, 32)
	noKeys.PQKeys = nil

	shortCreds := newTestIzarValidator(0x01, 0, 32)
	shortCreds.WithdrawalCredentials = shortCreds.WithdrawalCredentials[:20]

	for name, val := range map[string]*validators.Validator{"nil": nil, "no keys": noKeys, "short credentials": shortCreds} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := GetGenesisValidatorsIzar(cfg, []*validators.Validator{val}); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestGetGenesisBuildersIzar(t *testing.T) {
	cfg := createTestConfig(t, "minimal", map[string]any{})

	builder := newTestIzarValidator(BuilderWithdrawalPrefix, 0, 5)

	builders, err := GetGenesisBuildersIzar(cfg, []*validators.Validator{builder})
	if err != nil {
		t.Fatalf("GetGenesisBuildersIzar() failed: %v", err)
	}

	got := builders[0]
	if got.PublicKey[0] != 0x11 || got.Balance != 5_000_000_000 || got.ExecutionAddress[0] != 0xaa || got.WithdrawableEpoch != testFarFutureEpoch {
		t.Errorf("unexpected builder record: %+v", got)
	}

	builder.PQKeys = nil

	if _, err = GetGenesisBuildersIzar(cfg, []*validators.Validator{builder}); err == nil {
		t.Fatal("expected a builder without a leanXMSS public key to be refused")
	}
}
