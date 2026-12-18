# eth-beacon-genesis

A tool for generating Ethereum consensus layer (beacon chain) genesis states for development and testing networks.

## Features

- Generate beacon chain genesis states from execution layer genesis and validator configurations
- Support for all forks up to Heze
- Support for the consensus-specs `pq` feature fork (`PQ_FORK_EPOCH: 0`), with leanXMSS public keys and VRF roots for genesis validators and builders and the attesting sets (core and orbit) of the first two epochs
- Support for validator onboarding via mnemonics or direct key imports
- Configurable genesis parameters
- Output in both SSZ and JSON formats

## Installation

```
go install github.com/ethpandaops/eth-beacon-genesis@latest
```

Or build from source:
```
git clone https://github.com/ethpandaops/eth-beacon-genesis
cd eth-beacon-genesis
make
```
## Usage

Basic usage to generate a beaconchain genesis state:

```
eth-genesis-state-generator beaconchain \
  --eth1-config genesis.json \
  --config config.yaml \
  --mnemonics mnemonics.yaml \
  --state-output genesis.ssz
```

### Command Line Options

- `--eth1-config`: Path to execution layer genesis config (required)
- `--config`: Path to consensus layer config (required) 
- `--mnemonics`: Path to file containing validator mnemonics
- `--additional-validators`: Path to file with additional genesis validators
- `--state-output`: Output path for SSZ genesis state
- `--json-output`: Output path for JSON genesis state
- `--shuffle-validators`: Shuffle the validator set block-wise to add variance to the validator ordering
- `--xmss-pubkey-cache`: Directory caching leanXMSS public keys and VRF roots derived from mnemonics
- `--xmss-pubkey-url`: Base URL to fetch precomputed leanXMSS public keys and VRF roots from
- `--xmss-leaves`: Leaves the leanXMSS keys of the network are built over (`first:last` or `full`)
- `--vrf-slots`: Slots the VRF keys of the network are built over (`first:last` or `full`)
- `--seed-pq-registrations`: Seed a Heze genesis that schedules `PQ_FORK_EPOCH` later with a finalized PQ registration for each validator and builder (see [Upgrading to `pq` after genesis](#upgrading-to-pq-after-genesis))
- `--shuffle-seed`: Seed for the block-wise validator shuffle (defaults to the genesis fork version; only used with `--shuffle-validators`)
- `--balance-tiers`: Genesis balance tiers in ETH, `<min>-<max>[:<weight>],...` (see [Balance Tiers](#balance-tiers))
- `--balance-tier-chunk`: Number of consecutive validators that get balances from the same tier (default `25`)
- `--balance-seed`: Seed for the balances drawn from the tiers (defaults to the genesis fork version)
- `--validators-mapping-output`: Output path for the validator mapping (state index ranges to source key ranges) in YAML format
- `--quiet`: Suppress output

### Configuration Files

#### Execution Layer Genesis (genesis.json)
```json
    {
      "config": {
        "chainId": 1337,
        "homesteadBlock": 0
      },
      "nonce": "0x0",
      "timestamp": "0x0",
      "extraData": "0x",
      "gasLimit": "0x1c9c380",
      "difficulty": "0x0",
      "mixHash": "0x0000000000000000000000000000000000000000000000000000000000000000",
      "coinbase": "0x0000000000000000000000000000000000000000",
      "alloc": {}
    }
```

#### Consensus Layer Config (config.yaml)
```yaml
    PRESET_BASE: "mainnet"
    CONFIG_NAME: "devnet"

    # Genesis
    MIN_GENESIS_ACTIVE_VALIDATOR_COUNT: 64
    MIN_GENESIS_TIME: 1606824000
    GENESIS_FORK_VERSION: 0x00000000
    GENESIS_DELAY: 604800

    # Forking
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
```

#### Validator Mnemonics File
```yaml
- mnemonic: ""                                             # a 24 word BIP 39 mnemonic
  name: ""                                                 # optional source name used in the validator mapping (defaults to mnemonic-<index>)
  start: 0                                                 # account index to start from
  count: 100                                               # number of validators to generate
  balance: 32000000000                                     # effective balance
  wd_address: "0x1234567890123456789012345678901234567890" # withdrawal address
  wd_prefix: "0x02"                                        # withdrawal credentials prefix
  status: 0                                                # validator status: 0=active, 1=slashed, 2=exited
```

#### Balance Tiers

`--balance-tiers 1000-2000:1,32-100:2` gives the genesis validators balances from ranges of ETH, both ends included. The validators (not builders) are walked in the order they are loaded, mnemonics first in file order and then `--additional-validators`, in chunks of `--balance-tier-chunk` validators. The chunks go to the tiers in turn, each tier taking as many consecutive chunks as its weight: with the example and chunks of 25, validators 0-24 get 1000-2000 ETH, 25-74 get 32-100 ETH, 75-99 get 1000-2000 ETH and so on. Each validator gets a uniformly drawn multiple of `EFFECTIVE_BALANCE_INCREMENT` in its tier's range, from a PRNG seeded with `--balance-seed`, so the balances are reproducible. Tiers apply before `--shuffle-validators`, so every key range of a mnemonic gets both kinds. Balances given in `--additional-validators` are kept, balances of mnemonic entries are replaced. A tier that reaches above the max effective balance of a validator it applies to (`MAX_EFFECTIVE_BALANCE_ELECTRA` for `0x02` credentials once Electra is active, `MAX_EFFECTIVE_BALANCE` otherwise, and on a `pq` genesis the Izar sweep threshold its credentials carry) is refused. A tier that starts below `MIN_ACTIVATION_BALANCE` is allowed with a warning: its validators below it are not active at genesis.

#### Post-Quantum Genesis (`pq` fork)

- With `PQ_FORK_EPOCH: 0` the genesis state is the `pq` fork's `BeaconState` of consensus-specs `pq-orbit` (commit `9fbec5e4`): validators and builders are identified by a 40-byte leanXMSS public key, validators carry a 40-byte VRF root, and there are no sync committees. `pq` builds on Izar, which builds on Heze, so both are at epoch `0` as well and `IZAR_FORK_VERSION`, which the config must set, is the previous fork version of the state.
- Validator records are Izar's (`get_validator_from_deposit`): a version byte, the keys, the execution address from the withdrawal credentials and a `max_effective_balance`, the sweep threshold that credential bytes 1 and 2 carry as a little-endian count of `EFFECTIVE_BALANCE_INCREMENT`. A count below `MIN_ACTIVATION_BALANCE` or above `MAX_EFFECTIVE_BALANCE_IZAR` (8,192 ETH) gives `MAX_EFFECTIVE_BALANCE_IZAR`, so an ordinary `0x01` or `0x02` credential, which leaves those bytes zero, gets 8,192 ETH. The effective balance is the balance rounded down to the increment, capped at that threshold.
- `attesting_sets` holds the sets of epochs `0` and `1` as `initialize_attesting_sets` computes them: a core of at most `CORE_SIZE` validators, the largest effective balances first, and an orbit of `ORBIT_SIZE` validators drawn from the other candidates. `CORE_SIZE` and `ORBIT_SIZE` are read from the config (spec defaults `7168` and `1024`). `core_entry_balance` is `0`. The PTC window (`PTC_SIZE_IZAR` members a slot) is drawn from the committees of the attesting sets and the proposer lookahead from all attesting candidates, both weighted against `MAX_EFFECTIVE_BALANCE_IZAR`, as is the core rank.
- Keys from mnemonics follow [ERC-8517](https://github.com/ethereum/ERCs/blob/master/ERCS/erc-8517.md): the account seed is the key at `m/5326/3600/<chain_id>/<role>/<index>`, with `chain_id` the `DEPOSIT_CHAIN_ID` of the consensus config, role `0` for validators and `1` for builders (mnemonic entries with the `0xB0` withdrawal prefix), and the BIP-39 seed of the mnemonic with an empty passphrase. The keys are those of [leanVM](https://github.com/leanEthereum/leanVM) `0.24.0`. Builders have no VRF root.
- Validators from `--additional-validators` carry their keys in two extra columns: `<pubkey>:<withdrawal credentials>:[<balance>]:<xmss pubkey>:<vrf root>`; builders leave out the VRF root.
- A key is built over a range: `--xmss-leaves` is the range of leaves a leanXMSS key signs at, `--vrf-slots` the range of slots a VRF key proves, both `first:last` with both ends included, or `full`. A key over another range is another key, so the ranges are parameters of the network.
- Keys are best precomputed with [`eth2-val-tools pq-keys`](https://github.com/ethpandaops/eth2-val-tools), whose key files this tool reads. `--xmss-pubkey-cache <dir>` reads and stores them in `<dir>/<mnemonic fingerprint>-<chain_id>-<role>.bin` (role `validator` or `builder`), where the record of account `i` is the 80 bytes at offset `80*i` (40-byte public key, then 40-byte VRF root, zero for builders) and the fingerprint is the first 8 bytes of `sha256("leanxmss-erc8517-keys" || BIP-39 seed)`, in hex. The `.json` file of the same name holds the leanVM release and the ranges of the keys, `{"leanvm":"0.24","xmss_leaves":"0:65535","vrf_slots":"0:1048575"}`. `--xmss-pubkey-url <base url>` fetches the needed range of the same file from a remote location. What is still missing is derived, which needs `--xmss-leaves` and for validators `--vrf-slots`, unless a parameters file names the ranges. Key files of another leanVM release or over other ranges than the given ones are refused.

#### Upgrading to `pq` after genesis

The upgrade to `pq` (Izar's `compute_validators` and `compute_builders`) exits every validator and builder without a finalized PQ registration, so a network with a Heze genesis and a later `PQ_FORK_EPOCH` loses its whole validator set at the upgrade unless the validators register first, through the EIP-8483 contracts. `--seed-pq-registrations` writes those registrations into the genesis state instead, at slot `0`, so they count as finalized from the start. It rehearses the upgrade from a Heze genesis; a network that starts before Heze (orb-devnet-1 starts on Gloas) has no registration lists at genesis and still needs its validators to register through the contracts.

- Each validator with execution (`0x01` or `0x02`) withdrawal credentials registers itself (`target_index` is its own index) with its leanXMSS public key and VRF root as `pq_data`, and `sweep_threshold` `0`. The upgrade (`get_upgrade_sweep_threshold`) reads `0` as out of range, so the validator keeps Heze's maximum effective balance for its credentials as its threshold: 2,048 ETH for `0x02`, 32 ETH for `0x01`. Validators with `0x00` credentials have no withdrawal address to register from and are left out: the upgrade exits them.
- Each builder registers its leanXMSS public key.
- The keys come from the same sources as on a `pq` genesis (mnemonics, `--xmss-pubkey-cache`/`--xmss-pubkey-url`, the extra columns of `--additional-validators`), and the BLS keys are derived as well, since the validators sign with BLS until the upgrade. A validator without PQ keys is not registered.
- The genesis fork must be Heze and `PQ_FORK_EPOCH` must schedule the upgrade after genesis, else the flag is refused.

## Development

### Requirements

- Go 1.26+
- Make

### Building

    make build

### Testing

    make test

## License

Apache License 2.0
