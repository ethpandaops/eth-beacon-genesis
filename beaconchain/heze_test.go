package beaconchain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethpandaops/go-eth2-client/http"
	"github.com/ethpandaops/go-eth2-client/spec"
	"github.com/ethpandaops/go-eth2-client/spec/altair"
	"github.com/ethpandaops/go-eth2-client/spec/gloas"
	"github.com/ethpandaops/go-eth2-client/spec/heze"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
	hbls "github.com/herumi/bls-eth-go-binary/bls"

	"github.com/ethpandaops/eth-beacon-genesis/beaconconfig"
	"github.com/ethpandaops/eth-beacon-genesis/beaconutils"
	"github.com/ethpandaops/eth-beacon-genesis/validators"
)

// expectedEmptyHezeExecutionRequestsRootHex is the SSZ hash_tree_root of an empty
// heze.ExecutionRequests EIP-7495 ProgressiveContainer (7 ProgressiveList fields:
// deposits, withdrawals, consolidations, builder_deposits, builder_exits,
// validator_pq_registrations, builder_pq_registrations; active_fields bitvector 0x7f).
// Because all 7 fields are ProgressiveLists, this root is preset-independent.
const expectedEmptyHezeExecutionRequestsRootHex = "0b80410cfa53bcf5287d3c0fe0a5aed81982300c242b365a7bb2ee5af2a5c661"

type progressiveValidatorsWrapper struct {
	Validators []*phase0.Validator `ssz-type:"progressive-list"`
}

var expectedHezeStateJSONKeys = []string{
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
	"current_sync_committee",
	"next_sync_committee",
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
	"validator_pq_registrations",
	"builder_pq_registrations",
}

var expectedExecutionPayloadBidJSONKeys = []string{
	"parent_block_hash",
	"parent_block_root",
	"block_hash",
	"prev_randao",
	"fee_recipient",
	"gas_limit",
	"builder_index",
	"slot",
	"value",
	"execution_payment",
	"blob_kzg_commitments",
	"execution_requests_root",
}

func newTestHezeConfig(t *testing.T, preset string) *beaconconfig.Config {
	t.Helper()

	cfgYAML := fmt.Sprintf(`PRESET_BASE: %q
CONFIG_NAME: "hegota-test"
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
`, preset)

	return loadTestConfig(t, cfgYAML)
}

func newTestGloasConfig(t *testing.T, preset string) *beaconconfig.Config {
	t.Helper()

	cfgYAML := fmt.Sprintf(`PRESET_BASE: %q
CONFIG_NAME: "gloas-test"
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
`, preset)

	return loadTestConfig(t, cfgYAML)
}

func loadTestConfig(t *testing.T, cfgYAML string) *beaconconfig.Config {
	t.Helper()

	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(cfgYAML), 0o600); err != nil {
		t.Fatalf("failed to write test config: %v", err)
	}

	cfg, err := beaconconfig.LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("failed to load test config: %v", err)
	}

	return cfg
}

func newTestELGenesis() *core.Genesis {
	return &core.Genesis{
		Config: &params.ChainConfig{
			ChainID: big.NewInt(1337),
		},
		Timestamp:  1700000000,
		GasLimit:   30_000_000,
		Difficulty: big.NewInt(0),
		ExtraData:  []byte("hegota-devnet-0"),
	}
}

func newTestBLSPubKey(t *testing.T, seed string) phase0.BLSPubKey {
	t.Helper()

	sum := sha256.Sum256([]byte(seed))

	var sk hbls.SecretKey
	if err := sk.SetLittleEndianMod(sum[:]); err != nil {
		t.Fatalf("failed to derive BLS secret key: %v", err)
	}

	var pubkey phase0.BLSPubKey

	copy(pubkey[:], sk.GetPublicKey().Serialize())

	return pubkey
}

func newTestValidators(t *testing.T, validatorCount, builderCount int) []*validators.Validator {
	t.Helper()

	result := make([]*validators.Validator, 0, validatorCount+builderCount)

	for i := range validatorCount {
		creds := make([]byte, 32)

		switch i % 3 {
		case 0:
			creds[0] = 0x02
		case 1:
			creds[0] = 0x01
		default:
			creds[0] = 0x00
		}

		creds[31] = byte(i + 1)
		balance := uint64(32_000_000_000)

		result = append(result, &validators.Validator{
			PublicKey:             newTestBLSPubKey(t, fmt.Sprintf("heze-validator-%d", i)),
			WithdrawalCredentials: creds,
			Balance:               &balance,
		})
	}

	for i := range builderCount {
		creds := make([]byte, 32)
		creds[0] = beaconutils.BuilderWithdrawalPrefix
		creds[31] = byte(i + 1)
		balance := uint64(32_000_000_000)

		result = append(result, &validators.Validator{
			PublicKey:             newTestBLSPubKey(t, fmt.Sprintf("heze-builder-%d", i)),
			WithdrawalCredentials: creds,
			Balance:               &balance,
		})
	}

	return result
}

func expectedProgressiveValidatorsRoot(
	t *testing.T,
	clConfig *beaconconfig.Config,
	clVals []*phase0.Validator,
) phase0.Root {
	t.Helper()

	dynSsz := beaconutils.GetDynSSZ(clConfig)

	root, err := dynSsz.HashTreeRoot(&progressiveValidatorsWrapper{Validators: clVals})
	if err != nil {
		t.Fatalf("failed to hash ProgressiveList[Validator]: %v", err)
	}

	return phase0.Root(root)
}

func assertExactJSONKeys(t *testing.T, label string, obj map[string]any, expected []string) {
	t.Helper()

	expectedSet := make(map[string]struct{}, len(expected))
	for _, key := range expected {
		expectedSet[key] = struct{}{}
	}

	var missing, unexpected []string

	for _, key := range expected {
		if _, ok := obj[key]; !ok {
			missing = append(missing, key)
		}
	}

	for key := range obj {
		if _, ok := expectedSet[key]; !ok {
			unexpected = append(unexpected, key)
		}
	}

	sort.Strings(missing)
	sort.Strings(unexpected)

	if len(missing) > 0 {
		t.Errorf("%s JSON missing expected keys: %v", label, missing)
	}

	if len(unexpected) > 0 {
		t.Errorf("%s JSON contains unexpected keys: %v", label, unexpected)
	}
}

func TestHezePresetConstants(t *testing.T) {
	for _, preset := range []string{"minimal", "mainnet"} {
		t.Run(preset, func(t *testing.T) {
			cfg := newTestHezeConfig(t, preset)

			valMax, ok := cfg.GetUint("MAX_VALIDATOR_PQ_REGISTRATION_REQUESTS_PER_PAYLOAD")
			if !ok || valMax != 1024 {
				t.Errorf("MAX_VALIDATOR_PQ_REGISTRATION_REQUESTS_PER_PAYLOAD: got (%d, %v), want (1024, true)", valMax, ok)
			}

			builderMax, ok := cfg.GetUint("MAX_BUILDER_PQ_REGISTRATION_REQUESTS_PER_PAYLOAD")
			if !ok || builderMax != 1024 {
				t.Errorf("MAX_BUILDER_PQ_REGISTRATION_REQUESTS_PER_PAYLOAD: got (%d, %v), want (1024, true)", builderMax, ok)
			}
		})
	}
}

func TestHezeGenesisState(t *testing.T) {
	const (
		validatorCount = 32
		builderCount   = 2
	)

	testVals := newTestValidators(t, validatorCount, builderCount)

	for _, preset := range []string{"minimal", "mainnet"} {
		t.Run(preset, func(t *testing.T) {
			clConfig := newTestHezeConfig(t, preset)
			elGenesis := newTestELGenesis()

			if got := GetGenesisForkVersion(clConfig); got != spec.DataVersionHeze {
				t.Fatalf("GetGenesisForkVersion() = %v, want %v", got, spec.DataVersionHeze)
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

			verifyHezeGenesisFields(t, clConfig, elGenesis, versionedState, preset, validatorCount, builderCount)

			wantRoot := verifyHezeSSZRoundTrip(t, builder, clConfig, versionedState, preset)
			verifyHezeJSONRoundTrip(t, builder, clConfig, versionedState, wantRoot)
		})
	}
}

func TestGloasGenesisState(t *testing.T) {
	const (
		validatorCount = 32
		builderCount   = 2
	)

	testVals := newTestValidators(t, validatorCount, builderCount)

	for _, preset := range []string{"minimal", "mainnet"} {
		t.Run(preset, func(t *testing.T) {
			clConfig := newTestGloasConfig(t, preset)
			elGenesis := newTestELGenesis()

			if got := GetGenesisForkVersion(clConfig); got != spec.DataVersionGloas {
				t.Fatalf("GetGenesisForkVersion() = %v, want %v", got, spec.DataVersionGloas)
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

			state := versionedState.Gloas
			if state == nil {
				t.Fatal("versionedState.Gloas is nil")
			}

			wantValsRoot := expectedProgressiveValidatorsRoot(t, clConfig, state.Validators)
			if state.GenesisValidatorsRoot != wantValsRoot {
				t.Errorf("Gloas GenesisValidatorsRoot = %x, want ProgressiveList root %x", state.GenesisValidatorsRoot, wantValsRoot)
			}

			verifyGloasGenesisNonNilEmptySlices(t, state)

			dynSsz := beaconutils.GetDynSSZ(clConfig)

			rootBefore, err := dynSsz.HashTreeRoot(state)
			if err != nil {
				t.Fatalf("HashTreeRoot(before) failed: %v", err)
			}

			sszBytes, err := builder.Serialize(versionedState, http.ContentTypeSSZ)
			if err != nil {
				t.Fatalf("Serialize(SSZ) failed: %v", err)
			}

			var decoded gloas.BeaconState
			if err := dynSsz.UnmarshalSSZ(&decoded, sszBytes); err != nil {
				t.Fatalf("UnmarshalSSZ failed: %v", err)
			}

			rootAfter, err := dynSsz.HashTreeRoot(&decoded)
			if err != nil {
				t.Fatalf("HashTreeRoot(after) failed: %v", err)
			}

			if rootBefore != rootAfter {
				t.Errorf("Gloas HashTreeRoot mismatch after SSZ round-trip: before=%x after=%x", rootBefore, rootAfter)
			}

			if preset == "mainnet" {
				genRoot, err := state.HashTreeRoot()
				if err != nil {
					t.Fatalf("mainnet generated Gloas HashTreeRoot() failed: %v", err)
				}

				if genRoot != rootBefore {
					t.Errorf("mainnet generated Gloas HashTreeRoot = %x, dynSsz = %x", genRoot, rootBefore)
				}
			}

			jsonBytes, err := builder.Serialize(versionedState, http.ContentTypeJSON)
			if err != nil {
				t.Fatalf("Serialize(JSON) failed: %v", err)
			}

			var fromJSON gloas.BeaconState
			if err := json.Unmarshal(jsonBytes, &fromJSON); err != nil {
				t.Fatalf("json.Unmarshal failed: %v", err)
			}

			jsonRoot, err := dynSsz.HashTreeRoot(&fromJSON)
			if err != nil {
				t.Fatalf("HashTreeRoot(fromJSON) failed: %v", err)
			}

			if jsonRoot != rootBefore {
				t.Errorf("Gloas HashTreeRoot mismatch after JSON round-trip: got %x, want %x", jsonRoot, rootBefore)
			}
		})
	}
}

func verifyHezeGenesisFields(
	t *testing.T,
	clConfig *beaconconfig.Config,
	elGenesis *core.Genesis,
	versionedState *spec.VersionedBeaconState,
	preset string,
	validatorCount int,
	builderCount int,
) {
	t.Helper()

	if versionedState.Version != spec.DataVersionHeze {
		t.Fatalf("version = %v, want %v", versionedState.Version, spec.DataVersionHeze)
	}

	state := versionedState.Heze
	if state == nil {
		t.Fatal("versionedState.Heze is nil")
	}

	if state.GenesisTime != 1700000600 {
		t.Errorf("GenesisTime = %d, want 1700000600", state.GenesisTime)
	}

	wantValsRoot := expectedProgressiveValidatorsRoot(t, clConfig, state.Validators)
	if state.GenesisValidatorsRoot != wantValsRoot {
		t.Errorf("GenesisValidatorsRoot = %x, want ProgressiveList root %x", state.GenesisValidatorsRoot, wantValsRoot)
	}

	if state.Fork == nil {
		t.Fatal("Fork is nil")
	}

	wantPrevVersion := phase0.Version{0x07, 0x00, 0x00, 0x00}
	wantCurrVersion := phase0.Version{0x08, 0x00, 0x00, 0x00}

	if state.Fork.PreviousVersion != wantPrevVersion || state.Fork.CurrentVersion != wantCurrVersion || state.Fork.Epoch != 0 {
		t.Errorf("Fork = %+v, want prev=%x curr=%x epoch=0", state.Fork, wantPrevVersion, wantCurrVersion)
	}

	genesisBlock := elGenesis.ToBlock()
	genesisBlockHash := phase0.Hash32(genesisBlock.Hash())

	if state.LatestBlockHash != genesisBlockHash {
		t.Errorf("LatestBlockHash = %x, want %x", state.LatestBlockHash, genesisBlockHash)
	}

	verifyHezeGenesisBidAndHeader(t, clConfig, state, preset, genesisBlockHash, genesisBlock.GasLimit())
	verifyHezeGenesisNonNilEmptySlices(t, state)

	if len(state.Validators) != validatorCount {
		t.Errorf("len(Validators) = %d, want %d", len(state.Validators), validatorCount)
	}

	if len(state.Builders) != builderCount {
		t.Errorf("len(Builders) = %d, want %d", len(state.Builders), builderCount)
	}

	for i, b := range state.Builders {
		if b.BuilderVersion != 0 {
			t.Errorf("Builders[%d].BuilderVersion = %d, want 0", i, b.BuilderVersion)
		}
	}

	slotsPerHistoricalRoot := clConfig.GetUintDefault("SLOTS_PER_HISTORICAL_ROOT", 8192)
	slotsPerEpoch := clConfig.GetUintDefault("SLOTS_PER_EPOCH", 32)
	syncCommitteeSize := clConfig.GetUintDefault("SYNC_COMMITTEE_SIZE", 512)
	ptcSize := clConfig.GetUintDefault("PTC_SIZE", 512)

	if uint64(len(state.BlockRoots)) != slotsPerHistoricalRoot {
		t.Errorf("len(BlockRoots) = %d, want %d", len(state.BlockRoots), slotsPerHistoricalRoot)
	}

	if uint64(len(state.BuilderPendingPayments)) != slotsPerEpoch*2 {
		t.Errorf("len(BuilderPendingPayments) = %d, want %d", len(state.BuilderPendingPayments), slotsPerEpoch*2)
	}

	if uint64(len(state.CurrentSyncCommittee.Pubkeys)) != syncCommitteeSize {
		t.Errorf("len(CurrentSyncCommittee.Pubkeys) = %d, want %d", len(state.CurrentSyncCommittee.Pubkeys), syncCommitteeSize)
	}

	if uint64(len(state.PTCWindow)) != slotsPerEpoch*3 {
		t.Fatalf("len(PTCWindow) = %d, want %d", len(state.PTCWindow), slotsPerEpoch*3)
	}

	if uint64(len(state.PTCWindow[0])) != ptcSize {
		t.Errorf("len(PTCWindow[0]) = %d, want %d", len(state.PTCWindow[0]), ptcSize)
	}
}

func verifyHezeGenesisNonNilEmptySlices(t *testing.T, state *heze.BeaconState) {
	t.Helper()

	if state.HistoricalRoots == nil || len(state.HistoricalRoots) != 0 {
		t.Errorf("HistoricalRoots = %#v, want non-nil empty slice", state.HistoricalRoots)
	}

	if state.HistoricalSummaries == nil || len(state.HistoricalSummaries) != 0 {
		t.Errorf("HistoricalSummaries = %#v, want non-nil empty slice", state.HistoricalSummaries)
	}

	if state.PendingDeposits == nil || len(state.PendingDeposits) != 0 {
		t.Errorf("PendingDeposits = %#v, want non-nil empty slice", state.PendingDeposits)
	}

	if state.PendingPartialWithdrawals == nil || len(state.PendingPartialWithdrawals) != 0 {
		t.Errorf("PendingPartialWithdrawals = %#v, want non-nil empty slice", state.PendingPartialWithdrawals)
	}

	if state.PendingConsolidations == nil || len(state.PendingConsolidations) != 0 {
		t.Errorf("PendingConsolidations = %#v, want non-nil empty slice", state.PendingConsolidations)
	}

	if state.BuilderPendingWithdrawals == nil || len(state.BuilderPendingWithdrawals) != 0 {
		t.Errorf("BuilderPendingWithdrawals = %#v, want non-nil empty slice", state.BuilderPendingWithdrawals)
	}

	if state.PayloadExpectedWithdrawals == nil || len(state.PayloadExpectedWithdrawals) != 0 {
		t.Errorf("PayloadExpectedWithdrawals = %#v, want non-nil empty slice", state.PayloadExpectedWithdrawals)
	}

	if state.ValidatorPQRegistrations == nil || len(state.ValidatorPQRegistrations) != 0 {
		t.Errorf("ValidatorPQRegistrations = %#v, want non-nil empty slice", state.ValidatorPQRegistrations)
	}

	if state.BuilderPQRegistrations == nil || len(state.BuilderPQRegistrations) != 0 {
		t.Errorf("BuilderPQRegistrations = %#v, want non-nil empty slice", state.BuilderPQRegistrations)
	}

	if state.LatestExecutionPayloadBid == nil {
		t.Fatal("LatestExecutionPayloadBid is nil")
	}

	if state.LatestExecutionPayloadBid.BlobKZGCommitments == nil || len(state.LatestExecutionPayloadBid.BlobKZGCommitments) != 0 {
		t.Errorf("LatestExecutionPayloadBid.BlobKZGCommitments = %#v, want non-nil empty slice", state.LatestExecutionPayloadBid.BlobKZGCommitments)
	}
}

func verifyGloasGenesisNonNilEmptySlices(t *testing.T, state *gloas.BeaconState) {
	t.Helper()

	if state.HistoricalRoots == nil || len(state.HistoricalRoots) != 0 {
		t.Errorf("HistoricalRoots = %#v, want non-nil empty slice", state.HistoricalRoots)
	}

	if state.ETH1DataVotes == nil || len(state.ETH1DataVotes) != 0 {
		t.Errorf("ETH1DataVotes = %#v, want non-nil empty slice", state.ETH1DataVotes)
	}

	if state.HistoricalSummaries == nil || len(state.HistoricalSummaries) != 0 {
		t.Errorf("HistoricalSummaries = %#v, want non-nil empty slice", state.HistoricalSummaries)
	}

	if state.PendingDeposits == nil || len(state.PendingDeposits) != 0 {
		t.Errorf("PendingDeposits = %#v, want non-nil empty slice", state.PendingDeposits)
	}

	if state.PendingPartialWithdrawals == nil || len(state.PendingPartialWithdrawals) != 0 {
		t.Errorf("PendingPartialWithdrawals = %#v, want non-nil empty slice", state.PendingPartialWithdrawals)
	}

	if state.PendingConsolidations == nil || len(state.PendingConsolidations) != 0 {
		t.Errorf("PendingConsolidations = %#v, want non-nil empty slice", state.PendingConsolidations)
	}

	if state.BuilderPendingWithdrawals == nil || len(state.BuilderPendingWithdrawals) != 0 {
		t.Errorf("BuilderPendingWithdrawals = %#v, want non-nil empty slice", state.BuilderPendingWithdrawals)
	}

	if state.PayloadExpectedWithdrawals == nil || len(state.PayloadExpectedWithdrawals) != 0 {
		t.Errorf("PayloadExpectedWithdrawals = %#v, want non-nil empty slice", state.PayloadExpectedWithdrawals)
	}

	if state.LatestExecutionPayloadBid == nil {
		t.Fatal("LatestExecutionPayloadBid is nil")
	}

	if state.LatestExecutionPayloadBid.BlobKZGCommitments == nil || len(state.LatestExecutionPayloadBid.BlobKZGCommitments) != 0 {
		t.Errorf("LatestExecutionPayloadBid.BlobKZGCommitments = %#v, want non-nil empty slice", state.LatestExecutionPayloadBid.BlobKZGCommitments)
	}
}

func verifyHezeGenesisBidAndHeader(
	t *testing.T,
	clConfig *beaconconfig.Config,
	state *heze.BeaconState,
	preset string,
	genesisBlockHash phase0.Hash32,
	gasLimit uint64,
) {
	t.Helper()

	dynSsz := beaconutils.GetDynSSZ(clConfig)

	emptyHezeReqs := &heze.ExecutionRequests{}

	emptyHezeReqsRoot, err := dynSsz.HashTreeRoot(emptyHezeReqs)
	if err != nil {
		t.Fatalf("failed to hash empty heze ExecutionRequests: %v", err)
	}

	if gotHex := hex.EncodeToString(emptyHezeReqsRoot[:]); gotHex != expectedEmptyHezeExecutionRequestsRootHex {
		t.Errorf("empty heze ExecutionRequests root = %s, want %s", gotHex, expectedEmptyHezeExecutionRequestsRootHex)
	}

	emptyGloasReqsRoot, err := dynSsz.HashTreeRoot(&gloas.ExecutionRequests{})
	if err != nil {
		t.Fatalf("failed to hash empty gloas ExecutionRequests: %v", err)
	}

	if emptyHezeReqsRoot == emptyGloasReqsRoot {
		t.Fatal("expected empty heze ExecutionRequests root to differ from gloas ExecutionRequests root")
	}

	bid := state.LatestExecutionPayloadBid
	if bid == nil {
		t.Fatal("LatestExecutionPayloadBid is nil")
	}

	if bid.ParentBlockHash != genesisBlockHash {
		t.Errorf("bid.ParentBlockHash = %x, want %x", bid.ParentBlockHash, genesisBlockHash)
	}

	if bid.BlockHash != (phase0.Hash32{}) {
		t.Errorf("bid.BlockHash = %x, want zero hash", bid.BlockHash)
	}

	if bid.GasLimit != gasLimit {
		t.Errorf("bid.GasLimit = %d, want %d", bid.GasLimit, gasLimit)
	}

	if bid.ExecutionRequestsRoot != emptyHezeReqsRoot {
		t.Errorf("bid.ExecutionRequestsRoot = %x, want %x", bid.ExecutionRequestsRoot, emptyHezeReqsRoot)
	}

	syncCommitteeSize := clConfig.GetUintDefault("SYNC_COMMITTEE_SIZE", 512)
	syncCommitteeMaskBytes := (syncCommitteeSize + 7) / 8

	expectedBody := &heze.BeaconBlockBody{
		SyncAggregate: &altair.SyncAggregate{
			SyncCommitteeBits: make([]byte, syncCommitteeMaskBytes),
		},
		SignedExecutionPayloadBid: &gloas.SignedExecutionPayloadBid{
			Message: &gloas.ExecutionPayloadBid{
				ParentBlockHash:       genesisBlockHash,
				GasLimit:              gasLimit,
				ExecutionRequestsRoot: emptyHezeReqsRoot,
			},
			Signature: phase0.BLSSignature(make([]byte, 96)),
		},
		ParentExecutionRequests: emptyHezeReqs,
	}

	expectedBodyRoot, err := dynSsz.HashTreeRoot(expectedBody)
	if err != nil {
		t.Fatalf("failed to hash expected genesis block body: %v", err)
	}

	if state.LatestBlockHeader == nil {
		t.Fatal("LatestBlockHeader is nil")
	}

	if state.LatestBlockHeader.BodyRoot != expectedBodyRoot {
		t.Errorf("LatestBlockHeader.BodyRoot = %x, want %x", state.LatestBlockHeader.BodyRoot, expectedBodyRoot)
	}

	if preset == "mainnet" {
		genBodyRoot, err := expectedBody.HashTreeRoot()
		if err != nil {
			t.Fatalf("mainnet generated BeaconBlockBody.HashTreeRoot() failed: %v", err)
		}

		if genBodyRoot != state.LatestBlockHeader.BodyRoot {
			t.Errorf("mainnet generated BeaconBlockBody.HashTreeRoot = %x, LatestBlockHeader.BodyRoot = %x", genBodyRoot, state.LatestBlockHeader.BodyRoot)
		}
	}
}

func verifyHezeSSZRoundTrip(
	t *testing.T,
	builder BeaconGenesisBuilder,
	clConfig *beaconconfig.Config,
	versionedState *spec.VersionedBeaconState,
	preset string,
) [32]byte {
	t.Helper()

	dynSsz := beaconutils.GetDynSSZ(clConfig)

	rootBefore, err := dynSsz.HashTreeRoot(versionedState.Heze)
	if err != nil {
		t.Fatalf("HashTreeRoot(before) failed: %v", err)
	}

	if rootBefore == ([32]byte{}) {
		t.Fatal("HashTreeRoot returned zero root")
	}

	sszBytes, err := builder.Serialize(versionedState, http.ContentTypeSSZ)
	if err != nil {
		t.Fatalf("Serialize(SSZ) failed: %v", err)
	}

	var decoded heze.BeaconState
	if err := dynSsz.UnmarshalSSZ(&decoded, sszBytes); err != nil {
		t.Fatalf("UnmarshalSSZ failed: %v", err)
	}

	remarshaled, err := dynSsz.MarshalSSZ(&decoded)
	if err != nil {
		t.Fatalf("re-MarshalSSZ failed: %v", err)
	}

	if !bytes.Equal(sszBytes, remarshaled) {
		t.Fatal("SSZ round-trip bytes mismatch")
	}

	rootAfter, err := dynSsz.HashTreeRoot(&decoded)
	if err != nil {
		t.Fatalf("HashTreeRoot(after) failed: %v", err)
	}

	if rootBefore != rootAfter {
		t.Errorf("HashTreeRoot mismatch after SSZ round-trip: before=%x after=%x", rootBefore, rootAfter)
	}

	if preset == "mainnet" {
		genRoot, err := versionedState.Heze.HashTreeRoot()
		if err != nil {
			t.Fatalf("mainnet generated SSZ HashTreeRoot() failed: %v", err)
		}

		if genRoot != rootBefore {
			t.Errorf("mainnet generated SSZ HashTreeRoot = %x, dynSsz HashTreeRoot = %x", genRoot, rootBefore)
		}

		var genDecoded heze.BeaconState
		if err := genDecoded.UnmarshalSSZ(sszBytes); err != nil {
			t.Fatalf("mainnet generated SSZ UnmarshalSSZ failed: %v", err)
		}

		genDecodedRoot, err := genDecoded.HashTreeRoot()
		if err != nil {
			t.Fatalf("mainnet generated SSZ decoded HashTreeRoot() failed: %v", err)
		}

		if genDecodedRoot != rootBefore {
			t.Errorf("mainnet generated SSZ decoded root = %x, want %x", genDecodedRoot, rootBefore)
		}
	}

	return rootBefore
}

func verifyHezeJSONRoundTrip(
	t *testing.T,
	builder BeaconGenesisBuilder,
	clConfig *beaconconfig.Config,
	versionedState *spec.VersionedBeaconState,
	wantRoot [32]byte,
) {
	t.Helper()

	jsonBytes, err := builder.Serialize(versionedState, http.ContentTypeJSON)
	if err != nil {
		t.Fatalf("Serialize(JSON) failed: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(jsonBytes, &decoded); err != nil {
		t.Fatalf("json.Unmarshal into map failed: %v", err)
	}

	assertExactJSONKeys(t, "heze BeaconState", decoded, expectedHezeStateJSONKeys)

	bid, ok := decoded["latest_execution_payload_bid"].(map[string]any)
	if !ok {
		t.Fatalf("latest_execution_payload_bid has type %T, want JSON object", decoded["latest_execution_payload_bid"])
	}

	assertExactJSONKeys(t, "heze LatestExecutionPayloadBid", bid, expectedExecutionPayloadBidJSONKeys)

	var fromJSON heze.BeaconState
	if err := json.Unmarshal(jsonBytes, &fromJSON); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}

	dynSsz := beaconutils.GetDynSSZ(clConfig)

	jsonRoot, err := dynSsz.HashTreeRoot(&fromJSON)
	if err != nil {
		t.Fatalf("HashTreeRoot(fromJSON) failed: %v", err)
	}

	if jsonRoot != wantRoot {
		t.Errorf("HashTreeRoot mismatch after JSON round-trip: got %x, want %x", jsonRoot, wantRoot)
	}
}

func TestHezeGenesisEdgeCases(t *testing.T) {
	t.Run("shadow fork block overrides EL genesis block", func(t *testing.T) {
		clConfig := newTestHezeConfig(t, "minimal")
		elGenesis := newTestELGenesis()
		testVals := newTestValidators(t, 16, 1)

		shadowBlock := types.NewBlockWithHeader(&types.Header{
			Number:     big.NewInt(42),
			Time:       1700001234,
			GasLimit:   60_000_000,
			Difficulty: big.NewInt(0),
			Extra:      []byte("shadow-fork"),
		})
		shadowHash := phase0.Hash32(shadowBlock.Hash())

		if shadowHash == phase0.Hash32(elGenesis.ToBlock().Hash()) {
			t.Fatal("shadow fork block hash unexpectedly matches EL genesis block hash")
		}

		builder := NewGenesisBuilder(elGenesis, clConfig)
		builder.AddValidators(testVals)
		builder.SetShadowForkBlock(shadowBlock)

		versionedState, err := builder.BuildState()
		if err != nil {
			t.Fatalf("BuildState() with shadow fork block failed: %v", err)
		}

		state := versionedState.Heze
		if state == nil {
			t.Fatal("versionedState.Heze is nil")
		}

		if state.LatestBlockHash != shadowHash {
			t.Errorf("LatestBlockHash = %x, want shadow fork hash %x", state.LatestBlockHash, shadowHash)
		}

		verifyHezeGenesisBidAndHeader(t, clConfig, state, "minimal", shadowHash, shadowBlock.GasLimit())
	})

	t.Run("extra data exceeding 32 bytes returns error", func(t *testing.T) {
		clConfig := newTestHezeConfig(t, "minimal")
		elGenesis := newTestELGenesis()
		elGenesis.ExtraData = bytes.Repeat([]byte{0xab}, 33)

		builder := NewGenesisBuilder(elGenesis, clConfig)
		builder.AddValidators(newTestValidators(t, 16, 0))

		if _, err := builder.BuildState(); err == nil {
			t.Fatal("expected error for extra data exceeding 32 bytes, got nil")
		}
	})

	t.Run("exited and slashed validators excluded from PTC window", func(t *testing.T) {
		clConfig := newTestHezeConfig(t, "minimal")
		elGenesis := newTestELGenesis()

		testVals := newTestValidators(t, 16, 1)
		testVals[0].Status = validators.ValidatorStatusExited
		testVals[1].Status = validators.ValidatorStatusSlashed

		builder := NewGenesisBuilder(elGenesis, clConfig)
		builder.AddValidators(testVals)

		versionedState, err := builder.BuildState()
		if err != nil {
			t.Fatalf("BuildState() failed: %v", err)
		}

		state := versionedState.Heze
		if state == nil {
			t.Fatal("versionedState.Heze is nil")
		}

		if state.Validators[0].Slashed || state.Validators[0].ExitEpoch != 0 || state.Validators[0].WithdrawableEpoch != 0 {
			t.Errorf("exited validator[0] = %+v, want Slashed=false ExitEpoch=0 WithdrawableEpoch=0", state.Validators[0])
		}

		if !state.Validators[1].Slashed || state.Validators[1].ExitEpoch != 0 || state.Validators[1].WithdrawableEpoch != 0 {
			t.Errorf("slashed validator[1] = %+v, want Slashed=true ExitEpoch=0 WithdrawableEpoch=0", state.Validators[1])
		}

		wantValsRoot := expectedProgressiveValidatorsRoot(t, clConfig, state.Validators)
		if state.GenesisValidatorsRoot != wantValsRoot {
			t.Errorf("GenesisValidatorsRoot = %x, want ProgressiveList root %x", state.GenesisValidatorsRoot, wantValsRoot)
		}

		slotsPerEpoch := clConfig.GetUintDefault("SLOTS_PER_EPOCH", 32)

		for slot := range slotsPerEpoch {
			for j, idx := range state.PTCWindow[slot] {
				if idx != 0 {
					t.Fatalf("PTCWindow[%d][%d] = %d, want 0 in previous-epoch placeholder", slot, j, idx)
				}
			}
		}

		for slot := slotsPerEpoch; slot < uint64(len(state.PTCWindow)); slot++ {
			for j, idx := range state.PTCWindow[slot] {
				if idx == 0 || idx == 1 {
					t.Fatalf("PTCWindow[%d][%d] selected inactive validator %d", slot, j, idx)
				}
			}
		}

		for slot, proposer := range state.ProposerLookahead {
			if proposer == 0 || proposer == 1 {
				t.Fatalf("ProposerLookahead[%d] selected inactive validator %d", slot, proposer)
			}
		}
	})

	t.Run("builders-only validator set returns no active validators error", func(t *testing.T) {
		clConfig := newTestHezeConfig(t, "minimal")
		elGenesis := newTestELGenesis()

		builder := NewGenesisBuilder(elGenesis, clConfig)
		builder.AddValidators(newTestValidators(t, 0, 2))

		_, err := builder.BuildState()
		if err == nil {
			t.Fatal("expected error for builders-only validator set, got nil")
		}

		if !strings.Contains(err.Error(), "no active validators") {
			t.Errorf("BuildState() error = %q, want substring %q", err.Error(), "no active validators")
		}
	})
}

func assertNoJSONNulls(t *testing.T, path string, value any) {
	t.Helper()

	if value == nil {
		t.Errorf("JSON field %s is null, expected non-null value", path)
		return
	}

	switch typed := value.(type) {
	case map[string]any:
		for key, elem := range typed {
			childPath := key
			if path != "" {
				childPath = path + "." + key
			}

			assertNoJSONNulls(t, childPath, elem)
		}
	case []any:
		for i, elem := range typed {
			assertNoJSONNulls(t, fmt.Sprintf("%s[%d]", path, i), elem)
		}
	}
}

func TestGenesisJSONNoNullArrayFields(t *testing.T) {
	commonArrayKeys := []string{
		"block_roots",
		"state_roots",
		"historical_roots",
		"validators",
		"balances",
		"randao_mixes",
		"slashings",
		"previous_epoch_participation",
		"current_epoch_participation",
		"inactivity_scores",
		"historical_summaries",
		"pending_deposits",
		"pending_partial_withdrawals",
		"pending_consolidations",
		"proposer_lookahead",
		"builders",
		"builder_pending_payments",
		"builder_pending_withdrawals",
		"payload_expected_withdrawals",
		"ptc_window",
	}

	forks := []struct {
		name              string
		newConfig         func(t *testing.T, preset string) *beaconconfig.Config
		extraArrayKeys    []string
		verifyStateSlices func(t *testing.T, state *spec.VersionedBeaconState)
	}{
		{
			name:           "gloas",
			newConfig:      newTestGloasConfig,
			extraArrayKeys: []string{"eth1_data_votes"},
			verifyStateSlices: func(t *testing.T, state *spec.VersionedBeaconState) {
				t.Helper()

				verifyGloasGenesisNonNilEmptySlices(t, state.Gloas)

				if state.Gloas.Builders == nil {
					t.Error("Gloas Builders is nil, want non-nil slice")
				}
			},
		},
		{
			name:           "heze",
			newConfig:      newTestHezeConfig,
			extraArrayKeys: []string{"validator_pq_registrations", "builder_pq_registrations"},
			verifyStateSlices: func(t *testing.T, state *spec.VersionedBeaconState) {
				t.Helper()

				verifyHezeGenesisNonNilEmptySlices(t, state.Heze)

				if state.Heze.Builders == nil {
					t.Error("Heze Builders is nil, want non-nil slice")
				}
			},
		},
	}

	for _, fork := range forks {
		for _, tc := range []struct {
			name         string
			builderCount int
		}{
			{name: "with builders", builderCount: 2},
			{name: "without builders", builderCount: 0},
		} {
			t.Run(fork.name+"/"+tc.name, func(t *testing.T) {
				clConfig := fork.newConfig(t, "minimal")
				elGenesis := newTestELGenesis()

				builder := NewGenesisBuilder(elGenesis, clConfig)
				builder.AddValidators(newTestValidators(t, 16, tc.builderCount))

				versionedState, err := builder.BuildState()
				if err != nil {
					t.Fatalf("BuildState() failed: %v", err)
				}

				fork.verifyStateSlices(t, versionedState)

				jsonBytes, err := builder.Serialize(versionedState, http.ContentTypeJSON)
				if err != nil {
					t.Fatalf("Serialize(JSON) failed: %v", err)
				}

				var decoded map[string]any
				if err := json.Unmarshal(jsonBytes, &decoded); err != nil {
					t.Fatalf("json.Unmarshal into map failed: %v", err)
				}

				assertNoJSONNulls(t, "", decoded)

				expectedArrayKeys := make([]string, 0, len(commonArrayKeys)+len(fork.extraArrayKeys))
				expectedArrayKeys = append(expectedArrayKeys, commonArrayKeys...)
				expectedArrayKeys = append(expectedArrayKeys, fork.extraArrayKeys...)

				for _, key := range expectedArrayKeys {
					val, ok := decoded[key]
					if !ok {
						t.Errorf("JSON state missing expected array key %q", key)
						continue
					}

					if _, isSlice := val.([]any); !isSlice {
						t.Errorf("JSON state field %q has type %T (%v), want JSON array", key, val, val)
					}
				}

				bid, ok := decoded["latest_execution_payload_bid"].(map[string]any)
				if !ok {
					t.Fatalf("latest_execution_payload_bid has type %T, want JSON object", decoded["latest_execution_payload_bid"])
				}

				commitments, ok := bid["blob_kzg_commitments"]
				if !ok {
					t.Fatal("latest_execution_payload_bid missing blob_kzg_commitments")
				}

				if _, isSlice := commitments.([]any); !isSlice {
					t.Errorf("latest_execution_payload_bid.blob_kzg_commitments has type %T (%v), want JSON array", commitments, commitments)
				}
			})
		}
	}
}
