package beaconutils

import (
	"reflect"
	"testing"

	"github.com/ethpandaops/go-eth2-client/spec/izar"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
	"github.com/ethpandaops/go-eth2-client/spec/pq"
)

// newTestAttestingSetValidators returns 40 validators with effective balances of 32 to 81
// ETH, of which one is slashed, one not activated and one exits at epoch 1.
func newTestAttestingSetValidators() []*izar.Validator {
	validators := make([]*izar.Validator, 40)

	for i := range validators {
		validators[i] = &izar.Validator{
			EffectiveBalance: phase0.Gwei(uint64(32+(i*7)%50) * 1_000_000_000),
			ExitEpoch:        testFarFutureEpoch,
		}
	}

	validators[5].Slashed = true
	validators[5].ExitEpoch = 0
	validators[6].ActivationEpoch = testFarFutureEpoch
	validators[7].ExitEpoch = 1

	return validators
}

// TestGetGenesisAttestingSetsMatchesPyspec compares the attesting sets with the ones
// initialize_attesting_sets of the consensus-specs pq-orbit pyspec computes for the same
// validators, with every randao mix set to the block hash.
func TestGetGenesisAttestingSetsMatchesPyspec(t *testing.T) {
	clConfig := createTestConfig(t, "minimal", map[string]any{
		"CORE_SIZE":  uint64(10),
		"ORBIT_SIZE": uint64(6),
	})

	sets, err := GetGenesisAttestingSets(clConfig, newTestAttestingSetValidators(), phase0.Hash32{0x01, 0x02, 0x03})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	core := []phase0.ValidatorIndex{14, 21, 28, 35, 13, 20, 27, 34, 12, 19}
	expected := []*pq.AttestingSet{
		{Epoch: 0, Core: core, Orbit: []phase0.ValidatorIndex{3, 9, 11, 18, 24, 25}, OrbitCandidateCount: 28},
		{Epoch: 1, Core: core, Orbit: []phase0.ValidatorIndex{0, 11, 25, 26, 33, 38}, OrbitCandidateCount: 27},
		{Epoch: 0, Core: []phase0.ValidatorIndex{}, Orbit: []phase0.ValidatorIndex{}, OrbitCandidateCount: 0},
	}

	if !reflect.DeepEqual(sets, expected) {
		for i := range sets {
			t.Errorf("attesting set %d: got %+v, want %+v", i, *sets[i], *expected[i])
		}
	}
}

func TestGetGenesisAttestingSetsSmallRegistry(t *testing.T) {
	clConfig := createTestConfig(t, "minimal", map[string]any{})

	sets, err := GetGenesisAttestingSets(clConfig, newTestAttestingSetValidators(), phase0.Hash32{0x01})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// All 37 candidates that do not exit fit in the core, the one exiting at epoch 1 is
	// the only orbit candidate of epoch 0.
	if len(sets[0].Core) != 37 || len(sets[0].Orbit) != 1 || sets[0].Orbit[0] != 7 || sets[0].OrbitCandidateCount != 1 {
		t.Fatalf("unexpected attesting set of epoch 0: %+v", *sets[0])
	}

	if len(sets[1].Core) != 37 || len(sets[1].Orbit) != 0 || sets[1].OrbitCandidateCount != 0 {
		t.Fatalf("unexpected attesting set of epoch 1: %+v", *sets[1])
	}
}

func TestGetGenesisAttestingSetsRefusals(t *testing.T) {
	validators := newTestAttestingSetValidators()

	tests := []struct {
		name       string
		config     map[string]any
		validators []*izar.Validator
	}{
		{name: "core above the list limit", config: map[string]any{"CORE_SIZE": uint64(16385)}, validators: validators},
		{name: "orbit above the list limit", config: map[string]any{"ORBIT_SIZE": uint64(16385)}, validators: validators},
		{name: "core and orbit above the list limit", config: map[string]any{"CORE_SIZE": uint64(12000), "ORBIT_SIZE": uint64(8000)}, validators: validators},
		{name: "one attesting set epoch", config: map[string]any{"ATTESTING_SET_EPOCHS": uint64(1)}, validators: validators},
		{name: "attesting set smaller than an epoch", config: map[string]any{}, validators: validators[:7]},
		{name: "core and orbit smaller than an epoch", config: map[string]any{"CORE_SIZE": uint64(4), "ORBIT_SIZE": uint64(3)}, validators: validators},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := GetGenesisAttestingSets(createTestConfig(t, "minimal", tc.config), tc.validators, phase0.Hash32{}); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
