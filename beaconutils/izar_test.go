package beaconutils

import (
	"encoding/binary"
	"testing"

	"github.com/ethpandaops/go-eth2-client/spec/phase0"

	"github.com/ethpandaops/eth-beacon-genesis/validators"
)

// TestGetGenesisValidatorsIzarMatchesPyspec checks the records against Izar's
// get_validator_from_deposit; the expected values come from the pyspec at consensus-specs
// pq-orbit 9fbec5e4.
func TestGetGenesisValidatorsIzarMatchesPyspec(t *testing.T) {
	clConfig := createTestConfig(t, "minimal", map[string]interface{}{})

	tests := []struct {
		name                string
		prefix              byte
		increments          uint16
		amount              uint64
		maxEffectiveBalance phase0.Gwei
		effectiveBalance    phase0.Gwei
		active              bool
	}{
		{"zero threshold bytes", 0x02, 0, 100_500_000_000, 8_192_000_000_000, 100_000_000_000, true},
		{"threshold 48 ETH", 0x02, 48, 100_000_000_000, 48_000_000_000, 48_000_000_000, true},
		{"threshold below MIN_ACTIVATION_BALANCE", 0x02, 16, 40_000_000_000, 8_192_000_000_000, 40_000_000_000, true},
		{"threshold above the cap", 0x02, 9000, 9_000_000_000_000, 8_192_000_000_000, 8_192_000_000_000, true},
		{"threshold at the cap", 0x02, 8192, 32_000_000_000, 8_192_000_000_000, 32_000_000_000, true},
		{"threshold at MIN_ACTIVATION_BALANCE", 0x02, 32, 32_900_000_000, 32_000_000_000, 32_000_000_000, true},
		{"0x01 below MIN_ACTIVATION_BALANCE", 0x01, 0, 31_900_000_000, 8_192_000_000_000, 31_000_000_000, false},
		{"0x01 threshold 40 ETH", 0x01, 40, 50_000_000_000, 40_000_000_000, 40_000_000_000, true},
		{"0x00 credentials with an in-range threshold", 0x00, 64, 70_300_000_000, 64_000_000_000, 64_000_000_000, true},
	}

	vals := make([]*validators.Validator, len(tests))
	for i, test := range tests {
		credentials := make([]byte, 32)
		credentials[0] = test.prefix
		binary.LittleEndian.PutUint16(credentials[1:3], test.increments)

		for b := range 20 {
			credentials[12+b] = byte(b + 1)
		}

		amount := test.amount
		vals[i] = &validators.Validator{WithdrawalCredentials: credentials, Balance: &amount, Status: validators.ValidatorStatusActive}
	}

	records, err := GetGenesisValidatorsIzar(clConfig, vals)
	if err != nil {
		t.Fatalf("GetGenesisValidatorsIzar failed: %v", err)
	}

	for i, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			record := records[i]
			if record.MaxEffectiveBalance != test.maxEffectiveBalance {
				t.Errorf("max effective balance %d, want %d", record.MaxEffectiveBalance, test.maxEffectiveBalance)
			}

			if record.EffectiveBalance != test.effectiveBalance {
				t.Errorf("effective balance %d, want %d", record.EffectiveBalance, test.effectiveBalance)
			}

			if active := record.ActivationEpoch == 0; active != test.active {
				t.Errorf("active at genesis: %v, want %v", active, test.active)
			}
		})
	}
}

// TestIzarSelectionCap checks that the pq path weighs proposers against
// MAX_EFFECTIVE_BALANCE_IZAR. A registry of 2,048 ETH validators always passes Electra's
// acceptance test, so the electra lookahead is the shuffled order itself; against the Izar
// cap a quarter of the weight remains, so some candidates are skipped.
func TestIzarSelectionCap(t *testing.T) {
	clConfig := createTestConfig(t, "minimal", map[string]interface{}{})

	registry := make([]*phase0.Validator, 64)
	for i := range registry {
		registry[i] = &phase0.Validator{
			ActivationEpoch:  0,
			ExitEpoch:        phase0.Epoch(18446744073709551615),
			EffectiveBalance: 2_048_000_000_000,
		}
	}

	electra, err := GetGenesisProposers(clConfig, registry, phase0.Hash32{0x01})
	if err != nil {
		t.Fatalf("GetGenesisProposers failed: %v", err)
	}

	izar, err := GetGenesisProposersIzar(clConfig, registry, phase0.Hash32{0x01})
	if err != nil {
		t.Fatalf("GetGenesisProposersIzar failed: %v", err)
	}

	differ := false

	for slot := range electra {
		if electra[slot] != izar[slot] {
			differ = true
		}
	}

	if !differ {
		t.Fatalf("the Izar cap drew the same lookahead as Electra's: %v", izar)
	}
}
