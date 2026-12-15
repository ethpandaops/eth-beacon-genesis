package beaconutils

import (
	"reflect"
	"testing"

	"github.com/ethpandaops/go-eth2-client/spec/phase0"
)

const testFarFutureEpoch = phase0.Epoch(18446744073709551615)

func newTestAttestingSetValidators() []*phase0.Validator {
	validators := make([]*phase0.Validator, 40)

	for i := range validators {
		validators[i] = &phase0.Validator{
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

func TestGetGenesisAttestingSetsMatchesPyspec(t *testing.T) {
	clConfig := createTestConfig(t, "minimal", map[string]interface{}{
		"CORE_SIZE":  uint64(10),
		"ORBIT_SIZE": uint64(6),
	})

	sets, err := GetGenesisAttestingSets(clConfig, newTestAttestingSetValidators(), phase0.Hash32{0x01, 0x02, 0x03})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	core := []phase0.ValidatorIndex{14, 21, 28, 35, 13, 20, 27, 34, 12, 19}
	expected := []*AttestingSet{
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
	clConfig := createTestConfig(t, "minimal", map[string]interface{}{})

	validators := newTestAttestingSetValidators()

	sets, err := GetGenesisAttestingSets(clConfig, validators, phase0.Hash32{0x01})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(sets[0].Core) != 37 || len(sets[0].Orbit) != 1 || sets[0].Orbit[0] != 7 || sets[0].OrbitCandidateCount != 1 {
		t.Fatalf("unexpected attesting set of epoch 0: %+v", *sets[0])
	}

	if len(sets[1].Core) != 37 || len(sets[1].Orbit) != 0 || sets[1].OrbitCandidateCount != 0 {
		t.Fatalf("unexpected attesting set of epoch 1: %+v", *sets[1])
	}

	ptcWindow, err := GetGenesisPTCWindowPQ(clConfig, validators, phase0.Hash32{0x01}, sets)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for slot, ptc := range ptcWindow {
		if len(ptc) != 8 {
			t.Fatalf("ptc of window slot %d has %d members, want 8", slot, len(ptc))
		}
	}

	member := make(map[phase0.ValidatorIndex]bool)
	for _, index := range sets[1].ActiveIndices() {
		member[index] = true
	}

	for slot := 16; slot < 24; slot++ {
		for _, index := range ptcWindow[slot] {
			if !member[index] {
				t.Fatalf("ptc member %d of slot %d is not in the attesting set of epoch 1", index, slot-8)
			}
		}
	}
}

func TestGetGenesisAttestingSetsRefusals(t *testing.T) {
	validators := newTestAttestingSetValidators()

	tooLarge := createTestConfig(t, "minimal", map[string]interface{}{
		"CORE_SIZE":  uint64(16000),
		"ORBIT_SIZE": uint64(1000),
	})

	if _, err := GetGenesisAttestingSets(tooLarge, validators, phase0.Hash32{}); err == nil {
		t.Fatal("expected CORE_SIZE + ORBIT_SIZE above ATTESTING_SET_LIMIT to be refused")
	}

	clConfig := createTestConfig(t, "minimal", map[string]interface{}{})

	if _, err := GetGenesisAttestingSets(clConfig, validators[:7], phase0.Hash32{}); err == nil {
		t.Fatal("expected fewer attesting candidates than SLOTS_PER_EPOCH to be refused")
	}
}
