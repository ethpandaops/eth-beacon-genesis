package beaconchain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/ethpandaops/go-eth2-client/http"
	"github.com/ethpandaops/go-eth2-client/spec"
	"github.com/ethpandaops/go-eth2-client/spec/izar"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
	"github.com/ethpandaops/go-eth2-client/spec/pq"

	"github.com/ethpandaops/eth-beacon-genesis/beaconconfig"
	"github.com/ethpandaops/eth-beacon-genesis/beaconutils"
	"github.com/ethpandaops/eth-beacon-genesis/validators"
)

// newTestPQConfig returns a config that starts on the pq fork. extra is appended to it.
func newTestPQConfig(t *testing.T, preset, extra string) *beaconconfig.Config {
	t.Helper()

	cfgYAML := fmt.Sprintf(`PRESET_BASE: %q
CONFIG_NAME: "pq-test"
MIN_GENESIS_ACTIVE_VALIDATOR_COUNT: 16
MIN_GENESIS_TIME: 1700000000
GENESIS_FORK_VERSION: 0x00000000
GENESIS_DELAY: 600
ALTAIR_FORK_VERSION: 0x01000000
ALTAIR_FORK_EPOCH: 0
BELLATRIX_FORK_VERSION: 0x02000000
BELLATRIX_FORK_EPOCH: 0
CAPELLA_FORK_VERSION: 0x03000000
CAPELLA_FORK_EPOCH: 0
DENEB_FORK_VERSION: 0x04000000
DENEB_FORK_EPOCH: 0
ELECTRA_FORK_VERSION: 0x05000000
ELECTRA_FORK_EPOCH: 0
FULU_FORK_VERSION: 0x06000000
FULU_FORK_EPOCH: 0
GLOAS_FORK_VERSION: 0x07000000
GLOAS_FORK_EPOCH: 0
HEZE_FORK_VERSION: 0x08000000
HEZE_FORK_EPOCH: 0
IZAR_FORK_VERSION: 0x09000000
IZAR_FORK_EPOCH: 0
PQ_FORK_VERSION: 0xef000000
PQ_FORK_EPOCH: 0
%s`, preset, extra)

	return loadTestConfig(t, cfgYAML)
}

func TestPQPresetConstants(t *testing.T) {
	tests := []struct {
		preset string
		name   string
		want   uint64
	}{
		{"mainnet", "ATTESTING_SET_EPOCHS", 3},
		{"mainnet", "ATTESTING_SET_LIMIT", 16384},
		{"mainnet", "MAX_ATTESTATIONS_PQ", 16},
		{"mainnet", "MAX_ATTESTATION_SIGNATURES_PER_BLOCK", 1024},
		{"mainnet", "MAX_ATTESTER_SLASHING_SIGNATURES_PER_BLOCK", 128},
		{"mainnet", "MAX_ORBIT_ATTESTATION_SIGNATURES_PER_BLOCK", 128},
		{"mainnet", "MAX_ATTESTER_SLASHINGS_PQ", 64},
		{"minimal", "ATTESTING_SET_EPOCHS", 3},
		{"minimal", "ATTESTING_SET_LIMIT", 16384},
		{"minimal", "MAX_ATTESTATIONS_PQ", 16},
		{"minimal", "MAX_ATTESTATION_SIGNATURES_PER_BLOCK", 128},
		{"minimal", "MAX_ATTESTER_SLASHING_SIGNATURES_PER_BLOCK", 64},
		{"minimal", "MAX_ORBIT_ATTESTATION_SIGNATURES_PER_BLOCK", 16},
		{"minimal", "MAX_ATTESTER_SLASHINGS_PQ", 32},
	}

	configs := map[string]*beaconconfig.Config{
		"mainnet": newTestPQConfig(t, "mainnet", ""),
		"minimal": newTestPQConfig(t, "minimal", ""),
	}

	for _, tc := range tests {
		if got, ok := configs[tc.preset].GetUint(tc.name); !ok || got != tc.want {
			t.Errorf("%s %s: got (%d, %v), want (%d, true)", tc.preset, tc.name, got, ok, tc.want)
		}
	}
}

func TestPQGenesisState(t *testing.T) {
	const (
		validatorCount = 64
		builderCount   = 2
	)

	testVals := newTestIzarValidators(validatorCount, builderCount)

	for _, preset := range []string{"minimal", "mainnet"} {
		t.Run(preset, func(t *testing.T) {
			// A core and an orbit smaller than the validator set, so that both are used.
			clConfig := newTestPQConfig(t, preset, "CORE_SIZE: 40\nORBIT_SIZE: 8\n")
			elGenesis := newTestELGenesis()

			if got := GetGenesisForkVersion(clConfig); got != spec.DataVersionPQ {
				t.Fatalf("GetGenesisForkVersion() = %v, want %v", got, spec.DataVersionPQ)
			}

			if !GenesisUsesPQKeys(clConfig) {
				t.Fatal("GenesisUsesPQKeys() = false for a pq genesis")
			}

			builder := NewGenesisBuilder(elGenesis, clConfig)
			builder.AddValidators(testVals)

			versionedState, err := builder.BuildState()
			if err != nil {
				t.Fatalf("BuildState() failed: %v", err)
			}

			if versionedState.Version != spec.DataVersionPQ || versionedState.PQ == nil {
				t.Fatalf("state has version %v, want a pq state", versionedState.Version)
			}

			state := versionedState.PQ

			if state.Fork.PreviousVersion != (phase0.Version{0x09, 0, 0, 0}) || state.Fork.CurrentVersion != (phase0.Version{0xef, 0, 0, 0}) {
				t.Errorf("fork = %x -> %x, want izar -> pq", state.Fork.PreviousVersion, state.Fork.CurrentVersion)
			}

			verifyPQMatchesIzar(t, clConfig, testVals, state)
			verifyPQAttestingSets(t, clConfig, elGenesis.ToBlock().Hash(), state)
			verifyPQRoundTrips(t, builder, clConfig, versionedState, preset)
		})
	}
}

// verifyPQMatchesIzar checks that the pq state has the validators, builders, proposers and
// bid of the Izar state of the same validators: pq changes none of them.
func verifyPQMatchesIzar(t *testing.T, clConfig *beaconconfig.Config, testVals []*validators.Validator, state *pq.BeaconState) {
	t.Helper()

	izarBuilder := NewIzarBuilder(newTestELGenesis(), clConfig)
	izarBuilder.AddValidators(testVals)

	izarVersioned, err := izarBuilder.BuildState()
	if err != nil {
		t.Fatalf("izar BuildState() failed: %v", err)
	}

	izarState := izarVersioned.Izar
	dynSsz := beaconutils.GetDynSSZ(clConfig)

	if state.GenesisValidatorsRoot != izarState.GenesisValidatorsRoot {
		t.Error("the genesis validators root differs from the izar one")
	}

	for name, pair := range map[string][2]any{
		"validators":                   {beaconutils.ProgressiveIzarValidatorList(state.Validators), beaconutils.ProgressiveIzarValidatorList(izarState.Validators)},
		"latest_execution_payload_bid": {state.LatestExecutionPayloadBid, izarState.LatestExecutionPayloadBid},
	} {
		got, gotErr := dynSsz.HashTreeRoot(pair[0])
		want, wantErr := dynSsz.HashTreeRoot(pair[1])

		if gotErr != nil || wantErr != nil || got != want {
			t.Errorf("%s differs from the izar state: %x (%v) != %x (%v)", name, got, gotErr, want, wantErr)
		}
	}

	if len(state.Builders) != len(izarState.Builders) || *state.Builders[0] != *izarState.Builders[0] {
		t.Error("the builders differ from the izar ones")
	}

	if fmt.Sprint(state.ProposerLookahead) != fmt.Sprint(izarState.ProposerLookahead) {
		t.Error("the proposer lookahead differs from the izar one")
	}

	// No attestations or slashings in the genesis body, so its root is the izar one.
	if state.LatestBlockHeader.BodyRoot != izarState.LatestBlockHeader.BodyRoot {
		t.Error("the genesis block body root differs from the izar one")
	}

	if state.CoreEntryBalance != 0 {
		t.Errorf("core entry balance = %d, want 0", state.CoreEntryBalance)
	}
}

func verifyPQAttestingSets(t *testing.T, clConfig *beaconconfig.Config, blockHash [32]byte, state *pq.BeaconState) {
	t.Helper()

	if len(state.AttestingSets) != 3 {
		t.Fatalf("got %d attesting sets, want ATTESTING_SET_EPOCHS = 3", len(state.AttestingSets))
	}

	for epoch, set := range state.AttestingSets[:2] {
		if set.Epoch != phase0.Epoch(epoch) {
			t.Errorf("attesting set %d is of epoch %d", epoch, set.Epoch)
		}

		if len(set.Core) != 40 || len(set.Orbit) != 8 || set.OrbitCandidateCount != 24 {
			t.Errorf("attesting set of epoch %d: %d core, %d orbit of %d candidates, want 40, 8 of 24", epoch, len(set.Core), len(set.Orbit), set.OrbitCandidateCount)
		}

		seen := make(map[phase0.ValidatorIndex]bool, 48)
		for _, index := range append(append([]phase0.ValidatorIndex{}, set.Core...), set.Orbit...) {
			if seen[index] {
				t.Errorf("validator %d is twice in the attesting set of epoch %d", index, epoch)
			}

			seen[index] = true
		}
	}

	// The core is the largest effective balances first: the 16 validators with 4,096 ETH
	// lead it, and the 0x00 validators capped at 32 ETH rank with the other 32 ETH ones.
	for rank, index := range state.AttestingSets[0].Core[:11] {
		if state.Validators[index].EffectiveBalance != 4_096_000_000_000 {
			t.Errorf("core rank %d is validator %d with effective balance %d", rank, index, state.Validators[index].EffectiveBalance)
		}
	}

	if last := state.AttestingSets[2]; last.Epoch != 0 || len(last.Core) != 0 || len(last.Orbit) != 0 || last.OrbitCandidateCount != 0 {
		t.Errorf("the unused attesting set is not empty: %+v", *last)
	}

	wantWindow, err := beaconutils.GetGenesisPTCWindowPQ(clConfig, state.Validators, phase0.Hash32(blockHash), state.AttestingSets)
	if err != nil {
		t.Fatalf("GetGenesisPTCWindowPQ() failed: %v", err)
	}

	if fmt.Sprint(state.PTCWindow) != fmt.Sprint(wantWindow) {
		t.Error("the ptc window is not drawn from the attesting sets")
	}
}

func verifyPQRoundTrips(t *testing.T, builder BeaconGenesisBuilder, clConfig *beaconconfig.Config, versionedState *spec.VersionedBeaconState, preset string) {
	t.Helper()

	dynSsz := beaconutils.GetDynSSZ(clConfig)

	wantRoot, err := dynSsz.HashTreeRoot(versionedState.PQ)
	if err != nil {
		t.Fatalf("HashTreeRoot failed: %v", err)
	}

	sszBytes, err := builder.Serialize(versionedState, http.ContentTypeSSZ)
	if err != nil {
		t.Fatalf("Serialize(SSZ) failed: %v", err)
	}

	var decoded pq.BeaconState
	if err = dynSsz.UnmarshalSSZ(&decoded, sszBytes); err != nil {
		t.Fatalf("UnmarshalSSZ failed: %v", err)
	}

	remarshaled, err := dynSsz.MarshalSSZ(&decoded)
	if err != nil {
		t.Fatalf("re-MarshalSSZ failed: %v", err)
	}

	if !bytes.Equal(sszBytes, remarshaled) {
		t.Fatal("SSZ round-trip bytes mismatch")
	}

	if root, rootErr := dynSsz.HashTreeRoot(&decoded); rootErr != nil || root != wantRoot {
		t.Errorf("root after SSZ round-trip = %x (%v), want %x", root, rootErr, wantRoot)
	}

	if preset == "mainnet" {
		if root, rootErr := versionedState.PQ.HashTreeRoot(); rootErr != nil || root != wantRoot {
			t.Errorf("generated SSZ root = %x (%v), want %x", root, rootErr, wantRoot)
		}
	}

	jsonBytes, err := builder.Serialize(versionedState, http.ContentTypeJSON)
	if err != nil {
		t.Fatalf("Serialize(JSON) failed: %v", err)
	}

	var fields map[string]any
	if err = json.Unmarshal(jsonBytes, &fields); err != nil {
		t.Fatalf("json.Unmarshal into map failed: %v", err)
	}

	wantKeys := append(append([]string{}, expectedIzarStateJSONKeys...), "attesting_sets", "core_entry_balance")
	assertExactJSONKeys(t, "pq BeaconState", fields, wantKeys)

	var fromJSON pq.BeaconState
	if err = json.Unmarshal(jsonBytes, &fromJSON); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}

	if root, rootErr := dynSsz.HashTreeRoot(&fromJSON); rootErr != nil || root != wantRoot {
		t.Errorf("root after JSON round-trip = %x (%v), want %x", root, rootErr, wantRoot)
	}
}

func TestPQGenesisErrors(t *testing.T) {
	t.Run("validator without keys", func(t *testing.T) {
		vals := newTestIzarValidators(32, 1)
		vals[3].PQKeys = nil

		builder := NewGenesisBuilder(newTestELGenesis(), newTestPQConfig(t, "minimal", ""))
		builder.AddValidators(vals)

		if _, err := builder.BuildState(); err == nil || !strings.Contains(err.Error(), "validator at index 3 has no leanXMSS public key") {
			t.Fatalf("BuildState() error = %v, want a missing key error", err)
		}
	})

	t.Run("attesting set smaller than an epoch", func(t *testing.T) {
		builder := NewGenesisBuilder(newTestELGenesis(), newTestPQConfig(t, "minimal", ""))
		builder.AddValidators(newTestIzarValidators(4, 0))

		if _, err := builder.BuildState(); err == nil || !strings.Contains(err.Error(), "attesting set") {
			t.Fatalf("BuildState() error = %v, want an attesting set error", err)
		}
	})

	t.Run("other state version", func(t *testing.T) {
		builder := NewPQBuilder(newTestELGenesis(), newTestPQConfig(t, "minimal", ""))

		if _, err := builder.Serialize(&spec.VersionedBeaconState{Version: spec.DataVersionIzar, Izar: &izar.BeaconState{}}, http.ContentTypeSSZ); err == nil {
			t.Fatal("expected an izar state to be refused")
		}
	})
}
