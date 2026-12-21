package beaconutils

import (
	"github.com/ethpandaops/go-eth2-client/spec/heze"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"

	"github.com/ethpandaops/eth-beacon-genesis/validators"
)

// GetGenesisPQRegistrations returns the PQ registrations (EIP-8530) of the genesis
// validators and builders that carry PQ keys, as the registration requests of the Heze
// predeploy contracts would leave them in the state. They are written at slot 0, so they
// are finalized from genesis and the upgrade to Izar keeps the registered validators and
// builders with their leanXMSS public keys instead of exiting them.
//
// A validator registers for itself with a sweep threshold of 0, which the upgrade resolves
// to the max effective balance of its withdrawal credentials. As for requests, validators
// without execution (0x01 or 0x02) withdrawal credentials, exited or slashed validators
// and exited builders cannot register and are left out. vals and builders are the validators and
// builders of the state, in state order.
func GetGenesisPQRegistrations(vals, builders []*validators.Validator) ([]*heze.ValidatorPQRegistration, []*heze.BuilderPQRegistration) {
	validatorRegistrations := make([]*heze.ValidatorPQRegistration, 0, len(vals))

	for index, val := range vals {
		if val.PQKeys == nil || val.Status != validators.ValidatorStatusActive {
			continue
		}

		if prefix := val.WithdrawalCredentials[0]; prefix != 0x01 && prefix != 0x02 {
			continue
		}

		registration := &heze.ValidatorPQRegistration{
			ValidatorIndex: phase0.ValidatorIndex(index),
			TargetIndex:    phase0.ValidatorIndex(index),
		}

		copy(registration.PQData[:validators.XMSSPubkeySize], val.PQKeys.XMSSPublicKey[:])
		copy(registration.PQData[validators.XMSSPubkeySize:], val.PQKeys.VRFRoot[:])

		validatorRegistrations = append(validatorRegistrations, registration)
	}

	builderRegistrations := make([]*heze.BuilderPQRegistration, 0, len(builders))

	for _, builder := range builders {
		// Only an exited builder has a withdrawable epoch, see GetGenesisBuilders.
		if builder.PQKeys == nil || builder.Status == validators.ValidatorStatusExited {
			continue
		}

		builderRegistrations = append(builderRegistrations, &heze.BuilderPQRegistration{
			BuilderPubkey: builder.PublicKey,
			PQData:        builder.PQKeys.XMSSPublicKey,
		})
	}

	return validatorRegistrations, builderRegistrations
}
