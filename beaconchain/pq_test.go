package beaconchain

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/ethpandaops/go-eth2-client/http"
	"github.com/ethpandaops/go-eth2-client/spec"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
	"github.com/ethpandaops/go-eth2-client/spec/pq"

	"github.com/ethpandaops/eth-beacon-genesis/beaconconfig"
	"github.com/ethpandaops/eth-beacon-genesis/validators"
)

func newTestPQConfig(t *testing.T, preset, extra string) *beaconconfig.Config {
	t.Helper()

	return loadTestConfig(t, extra+`PRESET_BASE: "`+preset+`"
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
IZAR_FORK_VERSION: 0x09000000
IZAR_FORK_EPOCH: 0
PQ_FORK_VERSION: 0xef000000
PQ_FORK_EPOCH: 0
`)
}

func newTestPQValidators(t *testing.T, validatorCount, builderCount int) []*validators.Validator {
	t.Helper()

	vals := newTestValidators(t, validatorCount, builderCount)
	for i, val := range vals {
		val.PQKeys = &validators.PQKeyMaterial{}
		val.PQKeys.XMSSPublicKey[0] = byte(i + 1)
		val.PQKeys.XMSSPublicKey[39] = 0xaa

		if val.WithdrawalCredentials[0] != validators.BuilderWithdrawalPrefix {
			val.PQKeys.VRFRoot[0] = byte(i + 1)
			val.PQKeys.VRFRoot[39] = 0xbb
		}

		if val.WithdrawalCredentials[0] == 0x02 {
			balance := uint64(32+i*7)*1_000_000_000 + 123_456_789
			val.Balance = &balance
		}
	}

	return vals
}

//nolint:gocyclo,maintidx // one pass over a whole genesis state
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
			cfg := newTestPQConfig(t, test.preset, "CORE_SIZE: 12\nORBIT_SIZE: 20\n")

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

			if state.Fork.CurrentVersion != [4]byte{0xef, 0, 0, 0} || state.Fork.PreviousVersion != [4]byte{0x09, 0, 0, 0} {
				t.Errorf("unexpected fork %+v: pq builds on izar", state.Fork)
			}

			if len(state.Validators) != 64 || len(state.Builders) != 2 {
				t.Fatalf("got %d validators and %d builders, want 64 and 2", len(state.Validators), len(state.Builders))
			}

			if state.Validators[3].PublicKey[0] != 4 || state.Validators[3].PublicKey[39] != 0xaa || state.Validators[3].VRFRoot[39] != 0xbb {
				t.Errorf("unexpected keys of validator 3: %x %x", state.Validators[3].PublicKey, state.Validators[3].VRFRoot)
			}

			if state.Builders[0].PublicKey[39] != 0xaa {
				t.Errorf("unexpected key of builder 0: %x", state.Builders[0].PublicKey)
			}

			slotsPerEpoch := int(cfg.GetUintDefault("SLOTS_PER_EPOCH", 32)) //nolint:gosec // small preset value
			if len(state.PTCWindow) != 3*slotsPerEpoch {
				t.Fatalf("unexpected ptc window length %d", len(state.PTCWindow))
			}

			for slot, ptc := range state.PTCWindow {
				if len(ptc) != test.ptcSize {
					t.Fatalf("ptc of window slot %d has %d members, want PTC_SIZE_IZAR %d", slot, len(ptc), test.ptcSize)
				}
			}

			for i, validator := range state.Validators {
				if uint64(validator.EffectiveBalance)%1_000_000_000 != 0 || uint64(validator.EffectiveBalance) > uint64(state.Balances[i]) {
					t.Fatalf("validator %d has effective balance %d for balance %d", i, validator.EffectiveBalance, state.Balances[i])
				}
			}

			if len(state.AttestingSets) != 3 || state.CoreEntryBalance != 0 {
				t.Fatalf("got %d attesting sets and core entry balance %d", len(state.AttestingSets), state.CoreEntryBalance)
			}

			for epoch, set := range state.AttestingSets[:2] {
				if set.Epoch != phase0.Epoch(epoch) || len(set.Core) != 12 || len(set.Orbit) != 20 || set.OrbitCandidateCount != 52 {
					t.Fatalf("unexpected attesting set %d: epoch %d, %d core, %d orbit, %d orbit candidates", epoch, set.Epoch, len(set.Core), len(set.Orbit), set.OrbitCandidateCount)
				}

				for i := 1; i < len(set.Core); i++ {
					if state.Validators[set.Core[i-1]].EffectiveBalance < state.Validators[set.Core[i]].EffectiveBalance {
						t.Fatalf("core of epoch %d is not ranked by effective balance", epoch)
					}
				}

				for i := 1; i < len(set.Orbit); i++ {
					if set.Orbit[i-1] >= set.Orbit[i] {
						t.Fatalf("orbit of epoch %d is not sorted", epoch)
					}
				}
			}

			if empty := state.AttestingSets[2]; empty.Epoch != 0 || len(empty.Core) != 0 || len(empty.Orbit) != 0 || empty.OrbitCandidateCount != 0 {
				t.Fatalf("expected the third attesting set to be empty")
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

			for _, added := range []string{"validator_preregistrations", "builder_preregistrations", "attesting_sets", "core_entry_balance"} {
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
	builder := NewGenesisBuilder(newTestELGenesis(), newTestPQConfig(t, "minimal", ""))
	builder.AddValidators(newTestValidators(t, 16, 0))

	if _, err := builder.BuildState(); err == nil {
		t.Fatal("expected validators without leanXMSS keys to be refused")
	}
}
