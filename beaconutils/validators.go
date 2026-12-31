package beaconutils

import (
	"fmt"

	"github.com/ethpandaops/go-eth2-client/spec/bellatrix"
	"github.com/ethpandaops/go-eth2-client/spec/gloas"
	"github.com/ethpandaops/go-eth2-client/spec/izar"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
	"github.com/pk910/dynamic-ssz/sszutils"
	"github.com/sirupsen/logrus"

	"github.com/ethpandaops/eth-beacon-genesis/beaconconfig"
	"github.com/ethpandaops/eth-beacon-genesis/validators"
)

// BuilderWithdrawalPrefix is the withdrawal credential prefix identifying a builder
// (BUILDER_WITHDRAWAL_PREFIX, consensus-specs v1.7.0-alpha.12+).
const BuilderWithdrawalPrefix = validators.BuilderWithdrawalPrefix

// blsWithdrawalPrefix is the withdrawal credential prefix of a BLS withdrawal key
// (BLS_WITHDRAWAL_PREFIX).
const blsWithdrawalPrefix = 0x00

// pqValidatorVersion is PQ_VALIDATOR_VERSION, of validators with an XMSS key.
const pqValidatorVersion = 3

// payloadBuilderVersion is the version assigned to execution payload builders in the
// builder registry (PAYLOAD_BUILDER_VERSION).
const payloadBuilderVersion = 0

// ValidatorList is a slice of consensus validators annotated as an SSZ
// List[Validator] for Phase 0 till Fulu.
type ValidatorList []*phase0.Validator

var _ = sszutils.Annotate[ValidatorList](`ssz-max:"1099511627776" dynssz-max:"VALIDATOR_REGISTRY_LIMIT"`)

// ProgressiveValidatorList is a slice of consensus validators annotated as an SSZ
// ProgressiveList[Validator] (EIP-7688 / EIP-7916) for Gloas and later forks.
type ProgressiveValidatorList []*phase0.Validator

var _ = sszutils.Annotate[ProgressiveValidatorList](`ssz-type:"progressive-list"`)

// ProgressiveIzarValidatorList is a slice of Izar validators annotated as an SSZ
// ProgressiveList[Validator], the type of the validators field of the Izar state.
type ProgressiveIzarValidatorList []*izar.Validator

var _ = sszutils.Annotate[ProgressiveIzarValidatorList](`ssz-type:"progressive-list"`)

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

	dynSsz := GetDynSSZ(cfg)

	validatorsRoot, err := dynSsz.HashTreeRoot(ValidatorList(clValidators))
	if err != nil {
		return nil, phase0.Root{}
	}

	return clValidators, validatorsRoot
}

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

	for _, val := range vals {
		builders = append(builders, genesisBuilder(cfg, val))
	}

	return builders
}

// genesisBuilder returns the builder registry record of a genesis builder.
func genesisBuilder(cfg *beaconconfig.Config, val *validators.Validator) *gloas.Builder {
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
		builder.Balance = phase0.Gwei(cfg.GetUintDefault("MAX_EFFECTIVE_BALANCE", 32_000_000_000))
	}

	if val.Status == validators.ValidatorStatusExited {
		builder.WithdrawableEpoch = phase0.Epoch(0)
	}

	return builder
}

// GetSweepThresholdLimits returns the config values the sweep threshold of an Izar
// validator is derived from.
func GetSweepThresholdLimits(cfg *beaconconfig.Config) validators.SweepThresholdLimits {
	return validators.SweepThresholdLimits{
		EffectiveBalanceIncrement: cfg.GetUintDefault("EFFECTIVE_BALANCE_INCREMENT", 1_000_000_000),
		MinActivationBalance:      cfg.GetUintDefault("MIN_ACTIVATION_BALANCE", 32_000_000_000),
		MaxEffectiveBalanceIzar:   cfg.GetUintDefault("MAX_EFFECTIVE_BALANCE_IZAR", 8_192_000_000_000),
	}
}

// GetGenesisValidatorsIzar converts input validators to Izar validators and computes the
// hash tree root of their ProgressiveList[Validator].
//
// A validator is the record Izar's get_validator_from_deposit creates for a deposit of its
// balance: the execution address and the sweep threshold (max_effective_balance) come from
// its withdrawal credentials, and the effective balance is the balance rounded down to
// EFFECTIVE_BALANCE_INCREMENT and capped by that threshold.
//
// Izar creates no validator with BLS (0x00) withdrawal credentials. Such a validator gets
// what the upgrade to Izar gives one instead: no execution address, so its balance cannot
// be withdrawn, and a MIN_ACTIVATION_BALANCE threshold.
func GetGenesisValidatorsIzar(cfg *beaconconfig.Config, vals []*validators.Validator) ([]*izar.Validator, phase0.Root, error) {
	limits := GetSweepThresholdLimits(cfg)
	defaultBalance := cfg.GetUintDefault("MAX_EFFECTIVE_BALANCE", 32_000_000_000)
	farFutureEpoch := phase0.Epoch(cfg.GetUintDefault("FAR_FUTURE_EPOCH", 18446744073709551615))

	clValidators := make([]*izar.Validator, 0, len(vals))
	blsCredentials := 0

	for i, val := range vals {
		if val == nil {
			return nil, phase0.Root{}, fmt.Errorf("validator at index %d is nil", i)
		}

		if val.PQKeys == nil {
			return nil, phase0.Root{}, fmt.Errorf("validator at index %d has no leanXMSS public key and VRF root", i)
		}

		if len(val.WithdrawalCredentials) != 32 {
			return nil, phase0.Root{}, fmt.Errorf("validator at index %d has %d bytes of withdrawal credentials, expected 32", i, len(val.WithdrawalCredentials))
		}

		balance := defaultBalance
		if val.Balance != nil {
			balance = *val.Balance
		}

		var executionAddress bellatrix.ExecutionAddress

		maxEffectiveBalance := limits.MinActivationBalance

		if val.WithdrawalCredentials[0] == blsWithdrawalPrefix {
			blsCredentials++
		} else {
			copy(executionAddress[:], val.WithdrawalCredentials[12:])
			maxEffectiveBalance = validators.SweepThreshold(val.WithdrawalCredentials, limits)
		}

		effectiveBalance := min(balance-balance%limits.EffectiveBalanceIncrement, maxEffectiveBalance)

		validator := &izar.Validator{
			ValidatorVersion:           pqValidatorVersion,
			PublicKey:                  izar.XMSSPubKey(val.PQKeys.XMSSPublicKey),
			VRFRoot:                    izar.VRFRoot(val.PQKeys.VRFRoot),
			ExecutionAddress:           executionAddress,
			MaxEffectiveBalance:        phase0.Gwei(maxEffectiveBalance),
			EffectiveBalance:           phase0.Gwei(effectiveBalance),
			ActivationEligibilityEpoch: farFutureEpoch,
			ActivationEpoch:            farFutureEpoch,
			ExitEpoch:                  farFutureEpoch,
			WithdrawableEpoch:          farFutureEpoch,
		}

		switch val.Status {
		case validators.ValidatorStatusActive:
			if effectiveBalance >= limits.MinActivationBalance {
				validator.ActivationEligibilityEpoch = 0
				validator.ActivationEpoch = 0
			}
		case validators.ValidatorStatusSlashed, validators.ValidatorStatusExited:
			validator.Slashed = val.Status == validators.ValidatorStatusSlashed
			validator.ActivationEligibilityEpoch = 0
			validator.ActivationEpoch = 0
			validator.ExitEpoch = 0
			validator.WithdrawableEpoch = 0
		}

		clValidators = append(clValidators, validator)
	}

	if blsCredentials > 0 {
		logrus.Warnf("%d validators have BLS (0x00) withdrawal credentials: they get no execution address in izar, their balance cannot be withdrawn", blsCredentials)
	}

	validatorsRoot, err := GetDynSSZ(cfg).HashTreeRoot(ProgressiveIzarValidatorList(clValidators))
	if err != nil {
		return nil, phase0.Root{}, fmt.Errorf("failed to compute validators root: %w", err)
	}

	return clValidators, phase0.Root(validatorsRoot), nil
}

// GetGenesisBuildersIzar converts input builders to Izar builders, which are the Gloas
// builder records identified by their leanXMSS public keys.
func GetGenesisBuildersIzar(cfg *beaconconfig.Config, vals []*validators.Validator) ([]*izar.Builder, error) {
	builders := make([]*izar.Builder, 0, len(vals))

	for i, val := range vals {
		if val.PQKeys == nil {
			return nil, fmt.Errorf("builder at index %d has no leanXMSS public key", i)
		}

		builder := genesisBuilder(cfg, val)

		builders = append(builders, &izar.Builder{
			PublicKey:         izar.XMSSPubKey(val.PQKeys.XMSSPublicKey),
			BuilderVersion:    builder.BuilderVersion,
			ExecutionAddress:  builder.ExecutionAddress,
			Balance:           builder.Balance,
			DepositEpoch:      builder.DepositEpoch,
			WithdrawableEpoch: builder.WithdrawableEpoch,
		})
	}

	return builders, nil
}

// izarSelectionValidators returns the fields of Izar validators that the proposer and
// committee selection read, as the phase0 records the selection helpers take.
func izarSelectionValidators(vals []*izar.Validator) []*phase0.Validator {
	selection := make([]*phase0.Validator, len(vals))

	for i, val := range vals {
		selection[i] = &phase0.Validator{
			EffectiveBalance:           val.EffectiveBalance,
			Slashed:                    val.Slashed,
			ActivationEligibilityEpoch: val.ActivationEligibilityEpoch,
			ActivationEpoch:            val.ActivationEpoch,
			ExitEpoch:                  val.ExitEpoch,
			WithdrawableEpoch:          val.WithdrawableEpoch,
		}
	}

	return selection
}
