package beaconutils

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/ethpandaops/eth-beacon-genesis/validators"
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
