package beaconchain

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/ethpandaops/go-eth2-client/spec/phase0"

	"github.com/ethpandaops/eth-beacon-genesis/beaconconfig"
)

// newTestHezeConfigWithPQ is the heze test config with an upgrade to pq at pqEpoch.
func newTestHezeConfigWithPQ(t *testing.T, pqEpoch uint64) *beaconconfig.Config {
	t.Helper()

	return loadTestConfig(t, testHezeConfigYAML("minimal")+fmt.Sprintf(
		"IZAR_FORK_VERSION: 0x09000000\nIZAR_FORK_EPOCH: %d\nPQ_FORK_VERSION: 0xef000000\nPQ_FORK_EPOCH: %d\n", pqEpoch, pqEpoch))
}

func seedPQRegistrations(t *testing.T, builder BeaconGenesisBuilder) {
	t.Helper()

	seeder, ok := builder.(interface{ SeedPQRegistrations() })
	if !ok {
		t.Fatalf("the heze builder does not seed pq registrations")
	}

	seeder.SeedPQRegistrations()
}

func TestCheckPQRegistrationSeeding(t *testing.T) {
	if err := CheckPQRegistrationSeeding(newTestHezeConfig(t, "minimal")); err == nil || !strings.Contains(err.Error(), "PQ_FORK_EPOCH") {
		t.Fatalf("expected a heze genesis without a pq upgrade to be refused, got %v", err)
	}

	if err := CheckPQRegistrationSeeding(newTestPQConfig(t, "minimal", "")); err == nil || !strings.Contains(err.Error(), "heze genesis") {
		t.Fatalf("expected a pq genesis to be refused, got %v", err)
	}

	if err := CheckPQRegistrationSeeding(newTestGloasConfig(t, "minimal")); err == nil || !strings.Contains(err.Error(), "heze genesis") {
		t.Fatalf("expected a gloas genesis to be refused, got %v", err)
	}

	if err := CheckPQRegistrationSeeding(newTestHezeConfigWithPQ(t, 5)); err != nil {
		t.Fatalf("expected a heze genesis with pq at epoch 5 to be accepted, got %v", err)
	}
}

func TestHezeGenesisSeedsPQRegistrations(t *testing.T) {
	cfg := newTestHezeConfigWithPQ(t, 5)

	vals := newTestPQValidators(t, 24, 2)

	unseeded := NewGenesisBuilder(newTestELGenesis(), cfg)
	unseeded.AddValidators(vals)

	plain, err := unseeded.BuildState()
	if err != nil {
		t.Fatalf("failed to build state: %v", err)
	}

	if len(plain.Heze.ValidatorPQRegistrations) != 0 || len(plain.Heze.BuilderPQRegistrations) != 0 {
		t.Fatalf("a heze genesis holds registrations without SeedPQRegistrations")
	}

	builder := NewGenesisBuilder(newTestELGenesis(), cfg)
	builder.AddValidators(vals)
	seedPQRegistrations(t, builder)

	versioned, err := builder.BuildState()
	if err != nil {
		t.Fatalf("failed to build state: %v", err)
	}

	state := versioned.Heze

	// newTestValidators rotates 0x02, 0x01 and 0x00 credentials: the 8 with BLS credentials
	// cannot register.
	if len(state.ValidatorPQRegistrations) != 16 {
		t.Fatalf("got %d validator registrations, want 16", len(state.ValidatorPQRegistrations))
	}

	for _, registration := range state.ValidatorPQRegistrations {
		index := registration.ValidatorIndex
		val := vals[index]

		if val.WithdrawalCredentials[0] == 0x00 {
			t.Fatalf("validator %d with BLS credentials is registered", index)
		}

		if registration.TargetIndex != index || registration.SweepThreshold != 0 || registration.Slot != 0 {
			t.Fatalf("validator %d registers %+v, want itself, no threshold, slot 0", index, registration)
		}

		if !bytes.Equal(registration.PQData[:40], val.PQKeys.XMSSPublicKey[:]) || !bytes.Equal(registration.PQData[40:], val.PQKeys.VRFRoot[:]) {
			t.Fatalf("validator %d registers pq_data %x", index, registration.PQData)
		}

		if state.Validators[index].PublicKey != val.PublicKey {
			t.Fatalf("validator %d keeps no BLS key", index)
		}
	}

	if len(state.BuilderPQRegistrations) != 2 {
		t.Fatalf("got %d builder registrations, want 2", len(state.BuilderPQRegistrations))
	}

	for i, registration := range state.BuilderPQRegistrations {
		builder := vals[24+i]
		if registration.BuilderPubkey != builder.PublicKey || registration.Slot != 0 || !bytes.Equal(registration.PQData[:], builder.PQKeys.XMSSPublicKey[:]) {
			t.Fatalf("builder %d registers %+v", i, registration)
		}
	}

	if state.FinalizedCheckpoint.Epoch != 0 || state.Slot != phase0.Slot(0) {
		t.Fatalf("the registrations are not finalized at genesis")
	}

	// A validator without pq keys (one from a file without the extra columns) is left out.
	vals[0].PQKeys = nil
	builder = NewGenesisBuilder(newTestELGenesis(), cfg)
	builder.AddValidators(vals)
	seedPQRegistrations(t, builder)

	versioned, err = builder.BuildState()
	if err != nil {
		t.Fatalf("failed to build state: %v", err)
	}

	if len(versioned.Heze.ValidatorPQRegistrations) != 15 {
		t.Fatalf("got %d validator registrations, want 15 without validator 0's keys", len(versioned.Heze.ValidatorPQRegistrations))
	}
}
