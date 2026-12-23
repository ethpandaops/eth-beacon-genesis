package beaconchain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/ethpandaops/go-eth2-client/http"
	"github.com/ethpandaops/go-eth2-client/spec"
	"github.com/ethpandaops/go-eth2-client/spec/izar"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"

	"github.com/ethpandaops/eth-beacon-genesis/beaconconfig"
	"github.com/ethpandaops/eth-beacon-genesis/beaconutils"
	"github.com/ethpandaops/eth-beacon-genesis/validators"
)

// expectedEmptyIzarExecutionRequestsRootHex is the hash_tree_root of an empty Izar
// ExecutionRequests (9 progressive lists, so it is preset-independent), as the
// consensus-specs v1.7.2 pyspec computes it.
const expectedEmptyIzarExecutionRequestsRootHex = "ab2025c5114a8062982fcb771df57ebd27ff240d14acaf543e6e5f356d1053c1"

// expectedIzarStateJSONKeys are the fields of the Izar BeaconState (consensus-specs
// v1.7.2): the Heze state without the sync committees and the PQ registrations, with the
// attesting sets.
var expectedIzarStateJSONKeys = []string{
	"genesis_time",
	"genesis_validators_root",
	"slot",
	"fork",
	"latest_block_header",
	"block_roots",
	"state_roots",
	"historical_roots",
	"validators",
	"balances",
	"randao_mixes",
	"slashings",
	"previous_epoch_participation",
	"current_epoch_participation",
	"justification_bits",
	"previous_justified_checkpoint",
	"current_justified_checkpoint",
	"finalized_checkpoint",
	"inactivity_scores",
	"latest_block_hash",
	"next_withdrawal_index",
	"next_withdrawal_validator_index",
	"historical_summaries",
	"deposit_balance_to_consume",
	"exit_balance_to_consume",
	"earliest_exit_epoch",
	"consolidation_balance_to_consume",
	"earliest_consolidation_epoch",
	"pending_deposits",
	"pending_partial_withdrawals",
	"pending_consolidations",
	"proposer_lookahead",
	"builders",
	"next_withdrawal_builder_index",
	"execution_payload_availability",
	"builder_pending_payments",
	"builder_pending_withdrawals",
	"latest_execution_payload_bid",
	"payload_expected_withdrawals",
	"ptc_window",
	"attesting_sets",
	"core_entry_balance",
}

var expectedIzarValidatorJSONKeys = []string{
	"version",
	"pubkey",
	"vrf_root",
	"execution_address",
	"max_effective_balance",
	"effective_balance",
	"slashed",
	"activation_eligibility_epoch",
	"activation_epoch",
	"exit_epoch",
	"withdrawable_epoch",
}

func newTestIzarConfig(t *testing.T, preset string) *beaconconfig.Config {
	t.Helper()

	return newTestIzarConfigWith(t, preset, "")
}

// newTestIzarConfigWith returns a config that starts on Izar. extra is appended to it.
func newTestIzarConfigWith(t *testing.T, preset, extra string) *beaconconfig.Config {
	t.Helper()

	cfgYAML := fmt.Sprintf(`PRESET_BASE: %q
CONFIG_NAME: "izar-test"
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
`, preset)

	return loadTestConfig(t, cfgYAML+extra)
}

// newTestPQKeys returns distinct, deterministic key material for a test validator.
func newTestPQKeys(seed string) *validators.PQKeyMaterial {
	keys := &validators.PQKeyMaterial{}

	pubkey := sha256.Sum256([]byte("xmss-" + seed))
	vrfRoot := sha256.Sum256([]byte("vrf-" + seed))

	copy(keys.XMSSPublicKey[:], pubkey[:])
	copy(keys.VRFRoot[:], vrfRoot[:])

	return keys
}

// newTestIzarValidators returns validators with 0x02, 0x01 and 0x00 credentials in turn
// and builders, all with PQ keys. Every fourth validator has 4,096 ETH, above the Electra
// cap of 2,048 ETH.
func newTestIzarValidators(validatorCount, builderCount int) []*validators.Validator {
	result := make([]*validators.Validator, 0, validatorCount+builderCount)

	for i := range validatorCount {
		creds := make([]byte, 32)
		creds[0] = byte(2 - i%3)
		creds[31] = byte(i + 1)

		balance := uint64(32_000_000_000)
		if i%4 == 0 {
			balance = 4_096_000_000_000
		}

		result = append(result, &validators.Validator{
			WithdrawalCredentials: creds,
			Balance:               &balance,
			PQKeys:                newTestPQKeys(fmt.Sprintf("validator-%d", i)),
		})
	}

	for i := range builderCount {
		creds := make([]byte, 32)
		creds[0] = beaconutils.BuilderWithdrawalPrefix
		creds[31] = byte(i + 1)
		balance := uint64(32_000_000_000)

		keys := newTestPQKeys(fmt.Sprintf("builder-%d", i))
		keys.VRFRoot = [validators.VRFRootSize]byte{}

		result = append(result, &validators.Validator{
			WithdrawalCredentials: creds,
			Balance:               &balance,
			PQKeys:                keys,
		})
	}

	return result
}

func TestIzarPresetConstants(t *testing.T) {
	type constant struct {
		name string
		want uint64
	}

	tests := map[string][]constant{
		"mainnet": {
			{"PTC_SIZE_IZAR", 32},
			{"MAX_EFFECTIVE_BALANCE_IZAR", 8_192_000_000_000},
			{"ATTESTING_SET_EPOCHS", 3},
			{"ATTESTING_SET_LIMIT", 16_384},
			{"MAX_ATTESTATIONS_IZAR", 16},
			{"MAX_ATTESTATION_SIGNATURES_PER_BLOCK", 1024},
			{"MAX_ATTESTER_SLASHING_SIGNATURES_PER_BLOCK", 128},
			{"MAX_ORBIT_ATTESTATION_SIGNATURES_PER_BLOCK", 128},
			{"MAX_ATTESTER_SLASHINGS_IZAR", 64},
			{"MAX_VOLUNTARY_EXIT_REQUESTS_PER_PAYLOAD", 16},
			{"MAX_SET_SWEEP_THRESHOLD_REQUESTS_PER_PAYLOAD", 16},
		},
		"minimal": {
			{"PTC_SIZE_IZAR", 8},
			{"MAX_EFFECTIVE_BALANCE_IZAR", 8_192_000_000_000},
			{"ATTESTING_SET_EPOCHS", 3},
			{"ATTESTING_SET_LIMIT", 16_384},
			{"MAX_ATTESTATIONS_IZAR", 16},
			{"MAX_ATTESTATION_SIGNATURES_PER_BLOCK", 128},
			{"MAX_ATTESTER_SLASHING_SIGNATURES_PER_BLOCK", 64},
			{"MAX_ORBIT_ATTESTATION_SIGNATURES_PER_BLOCK", 16},
			{"MAX_ATTESTER_SLASHINGS_IZAR", 32},
			{"MAX_VOLUNTARY_EXIT_REQUESTS_PER_PAYLOAD", 16},
			{"MAX_SET_SWEEP_THRESHOLD_REQUESTS_PER_PAYLOAD", 16},
		},
	}

	for preset, constants := range tests {
		t.Run(preset, func(t *testing.T) {
			cfg := newTestIzarConfig(t, preset)

			for _, c := range constants {
				if got, ok := cfg.GetUint(c.name); !ok || got != c.want {
					t.Errorf("%s: got (%d, %v), want (%d, true)", c.name, got, ok, c.want)
				}
			}
		})
	}
}

func TestIzarGenesisState(t *testing.T) {
	const (
		validatorCount = 64
		builderCount   = 2
	)

	testVals := newTestIzarValidators(validatorCount, builderCount)

	for _, preset := range []string{"minimal", "mainnet"} {
		t.Run(preset, func(t *testing.T) {
			clConfig := newTestIzarConfigWith(t, preset, "CORE_SIZE: 40\nORBIT_SIZE: 8\n")
			elGenesis := newTestELGenesis()

			if got := GetGenesisForkVersion(clConfig); got != spec.DataVersionIzar {
				t.Fatalf("GetGenesisForkVersion() = %v, want %v", got, spec.DataVersionIzar)
			}

			if !GenesisUsesPQKeys(clConfig) {
				t.Fatal("GenesisUsesPQKeys() = false for an izar genesis")
			}

			builder := NewGenesisBuilder(elGenesis, clConfig)
			if builder == nil {
				t.Fatal("NewGenesisBuilder returned nil")
			}

			builder.AddValidators(testVals)

			versionedState, err := builder.BuildState()
			if err != nil {
				t.Fatalf("BuildState() failed: %v", err)
			}

			if versionedState.Version != spec.DataVersionIzar || versionedState.Izar == nil {
				t.Fatalf("state has version %v, want an izar state", versionedState.Version)
			}

			state := versionedState.Izar

			verifyIzarGenesisFields(t, clConfig, state, validatorCount, builderCount)
			verifyIzarGenesisBidAndHeader(t, clConfig, elGenesis.ToBlock().Hash(), state)
			verifyIzarAttestingSets(t, clConfig, elGenesis.ToBlock().Hash(), state)
			verifyIzarRoundTrips(t, builder, clConfig, versionedState, preset)
		})
	}
}

func verifyIzarGenesisFields(t *testing.T, clConfig *beaconconfig.Config, state *izar.BeaconState, validatorCount, builderCount int) {
	t.Helper()

	if state.Fork.PreviousVersion != (phase0.Version{0x08, 0, 0, 0}) || state.Fork.CurrentVersion != (phase0.Version{0x09, 0, 0, 0}) {
		t.Errorf("fork = %x -> %x, want heze -> izar", state.Fork.PreviousVersion, state.Fork.CurrentVersion)
	}

	if state.GenesisTime != 1700000600 {
		t.Errorf("genesis time = %d, want 1700000600", state.GenesisTime)
	}

	if len(state.Validators) != validatorCount || len(state.Balances) != validatorCount {
		t.Fatalf("got %d validators and %d balances, want %d", len(state.Validators), len(state.Balances), validatorCount)
	}

	if len(state.Builders) != builderCount {
		t.Fatalf("got %d builders, want %d", len(state.Builders), builderCount)
	}

	if len(state.InactivityScores) != validatorCount ||
		len(state.PreviousEpochParticipation) != validatorCount ||
		len(state.CurrentEpochParticipation) != validatorCount {
		t.Error("per-validator lists do not match the validator count")
	}

	wantRoot, err := beaconutils.GetDynSSZ(clConfig).HashTreeRoot(beaconutils.ProgressiveIzarValidatorList(state.Validators))
	if err != nil {
		t.Fatalf("failed to hash validators: %v", err)
	}

	if state.GenesisValidatorsRoot != phase0.Root(wantRoot) {
		t.Errorf("genesis validators root = %x, want %x", state.GenesisValidatorsRoot, wantRoot)
	}

	for i, validator := range state.Validators {
		if validator.ActivationEpoch != 0 || validator.ExitEpoch != phase0.Epoch(^uint64(0)) {
			t.Errorf("validator %d is not active at genesis", i)
		}

		wantBalance := phase0.Gwei(32_000_000_000)
		if i%4 == 0 {
			wantBalance = 4_096_000_000_000
		}

		if state.Balances[i] != wantBalance {
			t.Errorf("validator %d has balance %d, want %d", i, state.Balances[i], wantBalance)
		}

		// 0x00 credentials keep a 32 ETH threshold, the others get the Izar cap.
		wantEffective := wantBalance
		if i%3 == 2 {
			wantEffective = 32_000_000_000
		}

		if validator.EffectiveBalance != wantEffective {
			t.Errorf("validator %d has effective balance %d, want %d", i, validator.EffectiveBalance, wantEffective)
		}
	}

	slotsPerEpoch := clConfig.GetUintDefault("SLOTS_PER_EPOCH", 32)
	ptcSize := clConfig.GetUintDefault("PTC_SIZE_IZAR", 0)

	if uint64(len(state.ProposerLookahead)) != 2*slotsPerEpoch {
		t.Errorf("proposer lookahead has %d entries, want %d", len(state.ProposerLookahead), 2*slotsPerEpoch)
	}

	for slot, proposer := range state.ProposerLookahead {
		if uint64(proposer) >= uint64(len(state.Validators)) {
			t.Errorf("proposer %d of slot %d is not a validator", proposer, slot)
		}
	}

	if uint64(len(state.PTCWindow)) != 3*slotsPerEpoch {
		t.Fatalf("ptc window has %d entries, want %d", len(state.PTCWindow), 3*slotsPerEpoch)
	}

	for slot, ptc := range state.PTCWindow {
		if uint64(len(ptc)) != ptcSize {
			t.Fatalf("ptc %d has %d members, want PTC_SIZE_IZAR = %d", slot, len(ptc), ptcSize)
		}
	}

	if uint64(len(state.BuilderPendingPayments)) != 2*slotsPerEpoch {
		t.Errorf("got %d builder pending payments, want %d", len(state.BuilderPendingPayments), 2*slotsPerEpoch)
	}
}

// verifyIzarAttestingSets checks the attesting sets of a state of newTestIzarValidators(64, 2)
// with a CORE_SIZE of 40 and an ORBIT_SIZE of 8.
func verifyIzarAttestingSets(t *testing.T, clConfig *beaconconfig.Config, blockHash [32]byte, state *izar.BeaconState) {
	t.Helper()

	if len(state.AttestingSets) != 3 {
		t.Fatalf("got %d attesting sets, want ATTESTING_SET_EPOCHS = 3", len(state.AttestingSets))
	}

	if state.CoreEntryBalance != 0 {
		t.Errorf("core entry balance = %d, want 0", state.CoreEntryBalance)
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

	// The core is the largest effective balances first: the validators with 4,096 ETH lead
	// it, and the 0x00 validators capped at 32 ETH rank with the other 32 ETH ones.
	for rank, index := range state.AttestingSets[0].Core[:11] {
		if state.Validators[index].EffectiveBalance != 4_096_000_000_000 {
			t.Errorf("core rank %d is validator %d with effective balance %d", rank, index, state.Validators[index].EffectiveBalance)
		}
	}

	if last := state.AttestingSets[2]; last.Epoch != 0 || len(last.Core) != 0 || len(last.Orbit) != 0 || last.OrbitCandidateCount != 0 {
		t.Errorf("the unused attesting set is not empty: %+v", *last)
	}

	wantWindow, err := beaconutils.GetGenesisPTCWindowIzar(clConfig, state.Validators, phase0.Hash32(blockHash), state.AttestingSets)
	if err != nil {
		t.Fatalf("GetGenesisPTCWindowIzar() failed: %v", err)
	}

	if fmt.Sprint(state.PTCWindow) != fmt.Sprint(wantWindow) {
		t.Error("the ptc window is not drawn from the attesting sets")
	}
}

func verifyIzarGenesisBidAndHeader(t *testing.T, clConfig *beaconconfig.Config, blockHash [32]byte, state *izar.BeaconState) {
	t.Helper()

	dynSsz := beaconutils.GetDynSSZ(clConfig)

	requestsRoot, err := dynSsz.HashTreeRoot(&izar.ExecutionRequests{})
	if err != nil {
		t.Fatalf("failed to hash empty execution requests: %v", err)
	}

	if got := hex.EncodeToString(requestsRoot[:]); got != expectedEmptyIzarExecutionRequestsRootHex {
		t.Errorf("empty execution requests root = %s, want %s", got, expectedEmptyIzarExecutionRequestsRootHex)
	}

	bid := state.LatestExecutionPayloadBid
	if bid.ExecutionRequestsRoot != phase0.Root(requestsRoot) {
		t.Errorf("bid execution requests root = %x, want %x", bid.ExecutionRequestsRoot, requestsRoot)
	}

	if bid.ParentBlockHash != phase0.Hash32(blockHash) || state.LatestBlockHash != phase0.Hash32(blockHash) {
		t.Error("the bid and the state do not point at the execution genesis block")
	}

	bodyRoot, err := dynSsz.HashTreeRoot(&izar.BeaconBlockBody{
		SignedExecutionPayloadBid: &izar.SignedExecutionPayloadBid{Message: bid},
		ParentExecutionRequests:   &izar.ExecutionRequests{},
	})
	if err != nil {
		t.Fatalf("failed to hash genesis block body: %v", err)
	}

	if state.LatestBlockHeader.BodyRoot != phase0.Root(bodyRoot) {
		t.Errorf("header body root = %x, want %x", state.LatestBlockHeader.BodyRoot, bodyRoot)
	}
}

func verifyIzarRoundTrips(t *testing.T, builder BeaconGenesisBuilder, clConfig *beaconconfig.Config, versionedState *spec.VersionedBeaconState, preset string) {
	t.Helper()

	dynSsz := beaconutils.GetDynSSZ(clConfig)

	wantRoot, err := dynSsz.HashTreeRoot(versionedState.Izar)
	if err != nil {
		t.Fatalf("HashTreeRoot failed: %v", err)
	}

	sszBytes, err := builder.Serialize(versionedState, http.ContentTypeSSZ)
	if err != nil {
		t.Fatalf("Serialize(SSZ) failed: %v", err)
	}

	var decoded izar.BeaconState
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
		if root, rootErr := versionedState.Izar.HashTreeRoot(); rootErr != nil || root != wantRoot {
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

	assertExactJSONKeys(t, "izar BeaconState", fields, expectedIzarStateJSONKeys)

	jsonValidators, ok := fields["validators"].([]any)
	if !ok || len(jsonValidators) == 0 {
		t.Fatalf("validators has type %T, want a non-empty JSON array", fields["validators"])
	}

	jsonValidator, ok := jsonValidators[0].(map[string]any)
	if !ok {
		t.Fatalf("validator has type %T, want JSON object", jsonValidators[0])
	}

	assertExactJSONKeys(t, "izar Validator", jsonValidator, expectedIzarValidatorJSONKeys)

	var fromJSON izar.BeaconState
	if err = json.Unmarshal(jsonBytes, &fromJSON); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}

	if root, rootErr := dynSsz.HashTreeRoot(&fromJSON); rootErr != nil || root != wantRoot {
		t.Errorf("root after JSON round-trip = %x (%v), want %x", root, rootErr, wantRoot)
	}
}

func TestIzarGenesisNeedsPQKeys(t *testing.T) {
	tests := []struct {
		name    string
		strip   int
		wantErr string
	}{
		{name: "validator without keys", strip: 3, wantErr: "validator at index 3 has no leanXMSS public key"},
		{name: "builder without keys", strip: 32, wantErr: "builder at index 0 has no leanXMSS public key"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			vals := newTestIzarValidators(32, 1)
			vals[tc.strip].PQKeys = nil

			builder := NewGenesisBuilder(newTestELGenesis(), newTestIzarConfig(t, "minimal"))
			builder.AddValidators(vals)

			if _, err := builder.BuildState(); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("BuildState() error = %v, want one containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestIzarGenesisNeedsAttestingSet(t *testing.T) {
	builder := NewGenesisBuilder(newTestELGenesis(), newTestIzarConfig(t, "minimal"))
	builder.AddValidators(newTestIzarValidators(4, 0))

	if _, err := builder.BuildState(); err == nil || !strings.Contains(err.Error(), "attesting set") {
		t.Fatalf("BuildState() error = %v, want an attesting set error", err)
	}
}

func TestIzarSerializeRejectsOtherVersions(t *testing.T) {
	builder := NewIzarBuilder(newTestELGenesis(), newTestIzarConfig(t, "minimal"))

	if _, err := builder.Serialize(&spec.VersionedBeaconState{Version: spec.DataVersionHeze}, http.ContentTypeSSZ); err == nil {
		t.Fatal("expected a heze state to be refused")
	}
}
