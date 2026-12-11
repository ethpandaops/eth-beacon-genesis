package beaconutils

import (
	"fmt"

	"github.com/ethpandaops/go-eth2-client/spec/bellatrix"
	"github.com/ethpandaops/go-eth2-client/spec/gloas"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
	"github.com/pk910/dynamic-ssz/sszutils"

	"github.com/ethpandaops/eth-beacon-genesis/beaconconfig"
	"github.com/ethpandaops/eth-beacon-genesis/validators"
)

// BuilderWithdrawalPrefix is the withdrawal credential prefix identifying a builder
// (BUILDER_WITHDRAWAL_PREFIX, consensus-specs v1.7.0-alpha.12+).
const BuilderWithdrawalPrefix = validators.BuilderWithdrawalPrefix

// payloadBuilderVersion is the version assigned to execution payload builders in the
// builder registry (PAYLOAD_BUILDER_VERSION).
const payloadBuilderVersion = 0

func isBuilderWithdrawalCredential(withdrawalCredentials []byte) bool {
	return withdrawalCredentials[0] == BuilderWithdrawalPrefix
}

func SeparateBuildersFromValidators(vals []*validators.Validator) (builders, validatorList []*validators.Validator) {
	builders = make([]*validators.Validator, 0, len(vals))
	validatorList = make([]*validators.Validator, 0, len(vals))

	for _, val := range vals {
		if isBuilderWithdrawalCredential(val.WithdrawalCredentials) {
			builders = append(builders, val)
		} else {
			validatorList = append(validatorList, val)
		}
	}

	return builders, validatorList
}

func buildGenesisValidators(cfg *beaconconfig.Config, vals []*validators.Validator) ([]*phase0.Validator, error) {
	// Process activations
	maxEffectiveBalance := phase0.Gwei(cfg.GetUintDefault("MAX_EFFECTIVE_BALANCE", 32_000_000_000))
	maxEffectiveBalanceElectra := phase0.Gwei(cfg.GetUintDefault("MAX_EFFECTIVE_BALANCE_ELECTRA", 2_048_000_000_000))
	isElectraActive := false

	if electraActivationEpoch, ok := cfg.GetUint("ELECTRA_FORK_EPOCH"); ok && electraActivationEpoch == 0 {
		isElectraActive = true
	}

	clValidators := make([]*phase0.Validator, 0, len(vals))

	for i := 0; i < len(vals); i++ {
		val := vals[i]

		if val == nil {
			return nil, fmt.Errorf("validator at index %d is nil", i)
		}

		effectiveBalance := phase0.Gwei(0)
		if val.Balance != nil {
			effectiveBalance = phase0.Gwei(*val.Balance)
		} else {
			effectiveBalance = maxEffectiveBalance
		}

		if isElectraActive && val.WithdrawalCredentials[0] == 0x02 {
			// allow electra validators with 0x02 withdrawal credentials to have a higher max effective balance
			if effectiveBalance > maxEffectiveBalanceElectra {
				effectiveBalance = maxEffectiveBalanceElectra
			}
		} else if effectiveBalance > maxEffectiveBalance {
			effectiveBalance = maxEffectiveBalance
		}

		validator := &phase0.Validator{
			PublicKey:                  val.PublicKey,
			WithdrawalCredentials:      val.WithdrawalCredentials,
			EffectiveBalance:           effectiveBalance,
			ActivationEligibilityEpoch: phase0.Epoch(cfg.GetUintDefault("FAR_FUTURE_EPOCH", 18446744073709551615)),
			ActivationEpoch:            phase0.Epoch(cfg.GetUintDefault("FAR_FUTURE_EPOCH", 18446744073709551615)),
			ExitEpoch:                  phase0.Epoch(cfg.GetUintDefault("FAR_FUTURE_EPOCH", 18446744073709551615)),
			WithdrawableEpoch:          phase0.Epoch(cfg.GetUintDefault("FAR_FUTURE_EPOCH", 18446744073709551615)),
		}

		switch val.Status {
		case validators.ValidatorStatusActive:
			if effectiveBalance >= maxEffectiveBalance {
				validator.ActivationEligibilityEpoch = phase0.Epoch(0)
				validator.ActivationEpoch = phase0.Epoch(0)
			}
		case validators.ValidatorStatusSlashed, validators.ValidatorStatusExited:
			validator.Slashed = val.Status == validators.ValidatorStatusSlashed
			validator.ActivationEligibilityEpoch = phase0.Epoch(0)
			validator.ActivationEpoch = phase0.Epoch(0)
			validator.ExitEpoch = phase0.Epoch(0)
			validator.WithdrawableEpoch = phase0.Epoch(0)
		}

		clValidators = append(clValidators, validator)
	}

	return clValidators, nil
}

func GetGenesisValidators(cfg *beaconconfig.Config, vals []*validators.Validator) ([]*phase0.Validator, phase0.Root) {
	clValidators, err := buildGenesisValidators(cfg, vals)
	if err != nil {
		return nil, phase0.Root{}
	}

	maxValidators := cfg.GetUintDefault("VALIDATOR_REGISTRY_LIMIT", 1099511627776)

	validatorsRoot, err := HashWithFastSSZHasher(func(hh sszutils.HashWalker) error {
		for _, elem := range clValidators {
			if err := elem.HashTreeRootWith(hh); err != nil {
				return err
			}
		}

		hh.MerkleizeWithMixin(0, uint64(len(clValidators)), maxValidators)

		return nil
	})
	if err != nil {
		return nil, phase0.Root{}
	}

	return clValidators, validatorsRoot
}

// ProgressiveValidatorList is a slice of consensus validators annotated as an SSZ
// ProgressiveList[Validator] (EIP-7688 / EIP-7916) for Gloas and later forks.
type ProgressiveValidatorList []*phase0.Validator

var _ = sszutils.Annotate[ProgressiveValidatorList](`ssz-type:"progressive-list"`)

// GetGenesisValidatorsProgressive converts input validators to consensus layer validators and computes
// their SSZ ProgressiveList[Validator] hash tree root (EIP-7688 / EIP-7916) for Gloas and later forks.
func GetGenesisValidatorsProgressive(cfg *beaconconfig.Config, vals []*validators.Validator) ([]*phase0.Validator, phase0.Root, error) {
	clValidators, err := buildGenesisValidators(cfg, vals)
	if err != nil {
		return nil, phase0.Root{}, err
	}

	dynSsz := GetDynSSZ(cfg)

	validatorsRoot, err := dynSsz.HashTreeRoot(ProgressiveValidatorList(clValidators))
	if err != nil {
		return nil, phase0.Root{}, err
	}

	return clValidators, phase0.Root(validatorsRoot), nil
}

func GetGenesisBalances(cfg *beaconconfig.Config, vals []*validators.Validator) []phase0.Gwei {
	maxEffectiveBalance := phase0.Gwei(cfg.GetUintDefault("MAX_EFFECTIVE_BALANCE", 32_000_000_000))
	balances := make([]phase0.Gwei, len(vals))

	for i, validator := range vals {
		if validator.Balance != nil {
			balances[i] = phase0.Gwei(*validator.Balance)
		} else {
			balances[i] = maxEffectiveBalance
		}
	}

	return balances
}

func GetGenesisBuilders(cfg *beaconconfig.Config, vals []*validators.Validator) []*gloas.Builder {
	builders := make([]*gloas.Builder, 0, len(vals))
	defaultBalance := phase0.Gwei(cfg.GetUintDefault("MAX_EFFECTIVE_BALANCE", 32_000_000_000))

	for _, val := range vals {
		var executionAddress bellatrix.ExecutionAddress
		copy(executionAddress[:], val.WithdrawalCredentials[12:32])

		builder := &gloas.Builder{
			PublicKey:         val.PublicKey,
			BuilderVersion:    payloadBuilderVersion,
			ExecutionAddress:  executionAddress,
			DepositEpoch:      0,
			WithdrawableEpoch: phase0.Epoch(cfg.GetUintDefault("FAR_FUTURE_EPOCH", 18446744073709551615)),
		}

		if val.Balance != nil {
			builder.Balance = phase0.Gwei(*val.Balance)
		} else {
			builder.Balance = defaultBalance
		}

		if val.Status == validators.ValidatorStatusExited {
			builder.WithdrawableEpoch = phase0.Epoch(0)
		}

		builders = append(builders, builder)
	}

	return builders
}
