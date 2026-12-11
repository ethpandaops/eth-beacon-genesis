package beaconchain

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/ethpandaops/go-eth2-client/http"
	"github.com/ethpandaops/go-eth2-client/spec"
	"github.com/ethpandaops/go-eth2-client/spec/pq"

	"github.com/ethpandaops/eth-beacon-genesis/beaconconfig"
	"github.com/ethpandaops/eth-beacon-genesis/validators"
)

func newTestPQConfig(t *testing.T, preset string) *beaconconfig.Config {
	t.Helper()

	return loadTestConfig(t, `PRESET_BASE: "`+preset+`"
CONFIG_NAME: "pq-test"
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
PQ_FORK_VERSION: 0xe0000000
PQ_FORK_EPOCH: 0
`)
}

func newTestPQValidators(t *testing.T, validatorCount, builderCount int) []*validators.Validator {
	t.Helper()

	vals := newTestValidators(t, validatorCount, builderCount)
	for i, val := range vals {
		val.PQKeys = &validators.PQKeyMaterial{}
		val.PQKeys.XMSSPublicKey[0] = byte(i + 1)
		val.PQKeys.XMSSPublicKey[35] = 0xaa

		if val.WithdrawalCredentials[0] != validators.BuilderWithdrawalPrefix {
			val.PQKeys.VRFRoot[0] = byte(i + 1)
			val.PQKeys.VRFRoot[35] = 0xbb
		}
	}

	return vals
}

//nolint:gocyclo // one pass over a whole genesis state
func TestPQGenesisState(t *testing.T) {
	tests := []struct {
		preset  string
		ptcSize int
	}{
		{preset: "mainnet", ptcSize: 32},
		{preset: "minimal", ptcSize: 8},
	}

	for _, test := range tests {
		t.Run(test.preset, func(t *testing.T) {
			cfg := newTestPQConfig(t, test.preset)

			if version := GetGenesisForkVersion(cfg); version != spec.DataVersionPQ {
				t.Fatalf("genesis fork is %s, want pq", version)
			}

			elGenesis := newTestELGenesis()
			builder := NewGenesisBuilder(elGenesis, cfg)
			builder.AddValidators(newTestPQValidators(t, 64, 2))

			versioned, err := builder.BuildState()
			if err != nil {
				t.Fatalf("failed to build state: %v", err)
			}

			state := versioned.PQ
			if versioned.Version != spec.DataVersionPQ || state == nil {
				t.Fatalf("unexpected state version %s", versioned.Version)
			}

			if state.Fork.CurrentVersion != [4]byte{0xe0, 0, 0, 0} || state.Fork.PreviousVersion != [4]byte{0x08, 0, 0, 0} {
				t.Errorf("unexpected fork %+v: pq builds on heze", state.Fork)
			}

			if len(state.Validators) != 64 || len(state.Builders) != 2 {
				t.Fatalf("got %d validators and %d builders, want 64 and 2", len(state.Validators), len(state.Builders))
			}

			if state.Validators[3].PublicKey[0] != 4 || state.Validators[3].PublicKey[35] != 0xaa || state.Validators[3].VRFRoot[35] != 0xbb {
				t.Errorf("unexpected keys of validator 3: %x %x", state.Validators[3].PublicKey, state.Validators[3].VRFRoot)
			}

			if state.Builders[0].PublicKey[35] != 0xaa {
				t.Errorf("unexpected key of builder 0: %x", state.Builders[0].PublicKey)
			}

			slotsPerEpoch := int(cfg.GetUintDefault("SLOTS_PER_EPOCH", 32)) //nolint:gosec // small preset value
			if len(state.PTCWindow) != 3*slotsPerEpoch || len(state.AggregationCommitteeWindow) != 3*slotsPerEpoch {
				t.Fatalf("unexpected window lengths %d and %d", len(state.PTCWindow), len(state.AggregationCommitteeWindow))
			}

			for slot, ptc := range state.PTCWindow {
				if len(ptc) != test.ptcSize {
					t.Fatalf("ptc of window slot %d has %d members, want PTC_SIZE_PQ %d", slot, len(ptc), test.ptcSize)
				}
			}

			for slot, committees := range state.AggregationCommitteeWindow {
				if (slot < slotsPerEpoch) != (len(committees) == 0) {
					t.Fatalf("window slot %d has %d aggregation committees", slot, len(committees))
				}
			}

			elBlock := elGenesis.ToBlock()
			bid := state.LatestExecutionPayloadBid

			if bid.ParentBlockHash != [32]byte(elBlock.Hash()) || state.LatestBlockHash != bid.ParentBlockHash {
				t.Errorf("genesis bid does not build on the execution genesis block")
			}

			if bid.GasLimit != elBlock.GasLimit() {
				t.Errorf("genesis bid gas limit %d, want %d", bid.GasLimit, elBlock.GasLimit())
			}

			dynSsz := builder.(*pqBuilder).dynSsz //nolint:errcheck // the pq config gives a pq builder

			requestsRoot, err := dynSsz.HashTreeRoot(&pq.ExecutionRequests{})
			if err != nil {
				t.Fatalf("failed to hash empty execution requests: %v", err)
			}

			if bid.ExecutionRequestsRoot != requestsRoot {
				t.Errorf("genesis bid commits to %x, want the empty pq execution requests %x", bid.ExecutionRequestsRoot, requestsRoot)
			}

			bodyRoot, err := dynSsz.HashTreeRoot(&pq.BeaconBlockBody{
				SignedExecutionPayloadBid: &pq.SignedExecutionPayloadBid{Message: bid},
				ParentExecutionRequests:   &pq.ExecutionRequests{},
			})
			if err != nil {
				t.Fatalf("failed to hash the genesis block body: %v", err)
			}

			if state.LatestBlockHeader.BodyRoot != bodyRoot {
				t.Errorf("latest block header commits to body %x, want %x", state.LatestBlockHeader.BodyRoot, bodyRoot)
			}

			validatorsRoot, err := dynSsz.HashTreeRoot(&struct {
				Validators []*pq.Validator `ssz-type:"progressive-list"`
			}{state.Validators})
			if err != nil {
				t.Fatalf("failed to hash the validators: %v", err)
			}

			if state.GenesisValidatorsRoot != validatorsRoot {
				t.Errorf("genesis validators root %x, want %x", state.GenesisValidatorsRoot, validatorsRoot)
			}

			stateRoot, err := dynSsz.HashTreeRoot(state)
			if err != nil {
				t.Fatalf("failed to hash the state: %v", err)
			}

			sszData, err := builder.Serialize(versioned, http.ContentTypeSSZ)
			if err != nil {
				t.Fatalf("failed to serialize the state: %v", err)
			}

			decoded := &pq.BeaconState{}
			if err := dynSsz.UnmarshalSSZ(decoded, sszData); err != nil {
				t.Fatalf("failed to decode the state: %v", err)
			}

			if decodedRoot, err := dynSsz.HashTreeRoot(decoded); err != nil || decodedRoot != stateRoot {
				t.Fatalf("decoded state has root %x (%v), want %x", decodedRoot, err, stateRoot)
			}

			jsonData, err := builder.Serialize(versioned, http.ContentTypeJSON)
			if err != nil {
				t.Fatalf("failed to serialize the state as json: %v", err)
			}

			var fields map[string]json.RawMessage
			if err := json.Unmarshal(jsonData, &fields); err != nil {
				t.Fatalf("failed to decode the state json: %v", err)
			}

			for _, removed := range []string{
				"eth1_data", "eth1_data_votes", "eth1_deposit_index", "deposit_requests_start_index",
				"current_sync_committee", "next_sync_committee",
				"validator_pq_registrations", "builder_pq_registrations",
			} {
				if _, ok := fields[removed]; ok {
					t.Errorf("state json has the field %s, which pq removes", removed)
				}
			}

			for _, added := range []string{"validator_preregistrations", "builder_preregistrations", "aggregation_committee_window"} {
				if _, ok := fields[added]; !ok {
					t.Errorf("state json lacks the pq field %s", added)
				}
			}

			if !bytes.Contains(fields["validators"], []byte(`"vrf_root"`)) {
				t.Errorf("validators json lacks vrf roots")
			}
		})
	}
}

func TestPQGenesisStateNeedsPQKeys(t *testing.T) {
	builder := NewGenesisBuilder(newTestELGenesis(), newTestPQConfig(t, "minimal"))
	builder.AddValidators(newTestValidators(t, 16, 0))

	if _, err := builder.BuildState(); err == nil {
		t.Fatal("expected validators without leanXMSS keys to be refused")
	}
}
