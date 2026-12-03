package beaconutils

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethpandaops/go-eth2-client/spec/phase0"

	"github.com/ethpandaops/eth-beacon-genesis/beaconconfig"
)

func loadCommitteeTestConfig(t *testing.T, extra string) *beaconconfig.Config {
	t.Helper()

	data := "PRESET_BASE: mainnet\nSHUFFLE_ROUND_COUNT: 10\n" + extra
	if !strings.Contains(extra, "PQ_FORK_EPOCH") {
		data += "PQ_FORK_EPOCH: 0\n"
	}

	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil { //nolint:gosec // test file
		t.Fatalf("failed to write config: %v", err)
	}

	clConfig, err := beaconconfig.LoadConfig(path)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	return clConfig
}

func committeeTestValidators(count int) []*phase0.Validator {
	validators := make([]*phase0.Validator, count)
	for i := range validators {
		validators[i] = &phase0.Validator{
			ActivationEpoch:  0,
			ExitEpoch:        phase0.Epoch(18446744073709551615),
			EffectiveBalance: phase0.Gwei(32_000_000_000),
		}
	}

	return validators
}

func TestCommitteeCountPerSlotPQ(t *testing.T) {
	tests := []struct {
		name     string
		config   string
		active   uint64
		expected map[uint64]uint64
	}{
		{"static", "", 65536, map[uint64]uint64{0: 16, 8: 16, 40: 16}},
		{"static capped", "X_MAX_COMMITTEE_COUNT_PER_SLOT: 4\n", 65536, map[uint64]uint64{0: 4}},
		{"static small set", "", 10000, map[uint64]uint64{0: 2}},
		{"empty list", "X_COMMITTEE_COUNTS: []\n", 65536, map[uint64]uint64{0: 16, 9: 16}},
		{
			"rotation", "X_COMMITTEE_COUNTS: [16, 8, 4, 2, 1]\n", 65536,
			map[uint64]uint64{0: 16, 7: 16, 8: 8, 16: 4, 24: 2, 32: 1, 39: 1, 40: 16},
		},
		{"rotation of strings", "X_COMMITTEE_COUNTS: [\"2\", \"1\"]\n", 8192, map[uint64]uint64{0: 2, 8: 1, 16: 2}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			clConfig := loadCommitteeTestConfig(t, test.config)

			if err := validateCommitteeCountsPQ(clConfig, test.active); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			for epoch, expected := range test.expected {
				if count := getCommitteeCountPerSlotPQ(clConfig, test.active, epoch); count != expected {
					t.Errorf("epoch %d: expected %d committees, got %d", epoch, expected, count)
				}
			}
		})
	}
}

func TestValidateCommitteeCountsPQ(t *testing.T) {
	tests := []struct {
		name   string
		config string
		active uint64
		errMsg string
	}{
		{"not a power of two", "X_COMMITTEE_COUNTS: [3, 2, 1]\n", 65536, "not a power of two"},
		{"zero", "X_COMMITTEE_COUNTS: [2, 0]\n", 65536, "not a power of two"},
		{"repeated", "X_COMMITTEE_COUNTS: [2, 2]\n", 65536, "repeated"},
		{"above the static count", "X_COMMITTEE_COUNTS: [16, 8]\n", 12288, "above the 3 committees"},
		{"above the cap", "X_MAX_COMMITTEE_COUNT_PER_SLOT: 4\nX_COMMITTEE_COUNTS: [8, 4]\n", 65536, "above the 4 committees"},
		{"committee too large", "X_COMMITTEE_COUNTS: [2, 1]\n", 131072, "above MAX_VALIDATORS_PER_COMMITTEE"},
		{"not from genesis", "PQ_FORK_EPOCH: 5\nX_COMMITTEE_COUNTS: [2, 1]\n", 65536, "PQ_FORK_EPOCH 0"},
		{"not a list of integers", "X_COMMITTEE_COUNTS: [a, b]\n", 65536, "not a list of integers"},
		{"cap above the preset", "X_MAX_COMMITTEE_COUNT_PER_SLOT: 32\n", 65536, "outside [1, 16]"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			clConfig := loadCommitteeTestConfig(t, test.config)

			err := validateCommitteeCountsPQ(clConfig, test.active)
			if err == nil || !strings.Contains(err.Error(), test.errMsg) {
				t.Fatalf("expected an error containing %q, got %v", test.errMsg, err)
			}
		})
	}
}

func TestGenesisAggregationCommitteeWindowRotation(t *testing.T) {
	validators := committeeTestValidators(8192)
	genesisBlockHash := phase0.Hash32{0x01, 0x02, 0x03}

	static, err := GetGenesisAggregationCommitteeWindow(loadCommitteeTestConfig(t, ""), validators, genesisBlockHash)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	sameFirstStage, err := GetGenesisAggregationCommitteeWindow(
		loadCommitteeTestConfig(t, "X_COMMITTEE_COUNTS: [2, 1]\n"), validators, genesisBlockHash,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	otherFirstStage, err := GetGenesisAggregationCommitteeWindow(
		loadCommitteeTestConfig(t, "X_COMMITTEE_COUNTS: [1, 2]\n"), validators, genesisBlockHash,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	slot := len(static) - 1
	if len(static[slot]) != 2 || len(sameFirstStage[slot]) != 2 || len(otherFirstStage[slot]) != 1 {
		t.Fatalf("unexpected committees per slot: %d, %d, %d", len(static[slot]), len(sameFirstStage[slot]), len(otherFirstStage[slot]))
	}

	for i := range static {
		for j := range static[i] {
			for k := range static[i][j] {
				if static[i][j][k] != sameFirstStage[i][j][k] {
					t.Fatalf("slot %d committee %d differs between the static count and a list starting with it", i, j)
				}
			}
		}
	}

	if _, err := GetGenesisAggregationCommitteeWindow(
		loadCommitteeTestConfig(t, "X_COMMITTEE_COUNTS: [4, 2]\n"), validators, genesisBlockHash,
	); err == nil {
		t.Fatal("expected a list above the static count to be refused")
	}
}
