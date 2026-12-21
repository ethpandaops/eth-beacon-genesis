# eth-beacon-genesis

A tool for generating Ethereum consensus layer (beacon chain) genesis states for development and testing networks.

## Features

- Generate beacon chain genesis states from execution layer genesis and validator configurations
- Support for all forks up to Izar (consensus-specs v1.7.0)
- Support for the `pq` fork of the consensus-specs `pq-orbit` branch on top of Izar (`PQ_FORK_EPOCH: 0`), with the attesting sets (core and orbit) of the first two epochs
- leanXMSS public keys and VRF roots for the validators and builders of an Izar genesis, derived from mnemonics or read from precomputed key files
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
- `--xmss-pubkey-cache`: Directory caching leanXMSS public keys and VRF roots derived from mnemonics (see [Izar Genesis](#izar-genesis))
- `--xmss-pubkey-url`: Base URL to fetch precomputed leanXMSS public keys and VRF roots from
- `--xmss-leaves`: Leaves the leanXMSS keys of the network are built over (`first:last` or `full`)
- `--vrf-slots`: Slots the VRF keys of the network are built over (`first:last` or `full`)
- `--seed-pq-registrations`: Give a Heze genesis the PQ registrations its validators and builders need to stay active through the upgrade to Izar (see [PQ Registrations](#pq-registrations))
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

`--balance-tiers 1000-2000:1,32-100:2` gives the genesis validators balances from ranges of ETH, both ends included. The validators (not builders) are walked in the order they are loaded, mnemonics first in file order and then `--additional-validators`, in chunks of `--balance-tier-chunk` validators. The chunks go to the tiers in turn, each tier taking as many consecutive chunks as its weight: with the example and chunks of 25, validators 0-24 get 1000-2000 ETH, 25-74 get 32-100 ETH, 75-99 get 1000-2000 ETH and so on. Each validator gets a uniformly drawn multiple of `EFFECTIVE_BALANCE_INCREMENT` in its tier's range, from a PRNG seeded with `--balance-seed`, so the balances are reproducible. Tiers apply before `--shuffle-validators`, so every key range of a mnemonic gets both kinds. Balances given in `--additional-validators` are kept, balances of mnemonic entries are replaced. A tier that reaches above the max effective balance of a validator it applies to (`MAX_EFFECTIVE_BALANCE_ELECTRA` for `0x02` credentials once Electra is active, `MAX_EFFECTIVE_BALANCE` otherwise; from Izar on the sweep threshold of its credentials, see [Izar Genesis](#izar-genesis)) is refused. A tier that starts below `MIN_ACTIVATION_BALANCE` is allowed with a warning: its validators below it are not active at genesis.

#### Izar Genesis

With `IZAR_FORK_EPOCH: 0` the genesis state is the Izar `BeaconState` of consensus-specs v1.7.0. Izar replaces BLS signatures with leanXMSS (EIP-8530), so the state differs from a Heze genesis in more than its fork version:

- Validators and builders are identified by a 40-byte leanXMSS public key, and each validator has a 40-byte VRF root. There are no sync committees.
- A validator is the record `get_validator_from_deposit` creates for a deposit of its balance. It has no withdrawal credentials: its `execution_address` is the address in the credentials, and its `max_effective_balance` is its sweep threshold (EIP-8148). The threshold is read from bytes 1 and 2 of the credentials, a little-endian count of `EFFECTIVE_BALANCE_INCREMENT`: `0x012000...` asks for 32 ETH, `0x020008...` for 2,048 ETH. Credentials that leave these bytes zero, or name a threshold outside 32 to 8,192 ETH, get `MAX_EFFECTIVE_BALANCE_IZAR` (8,192 ETH), whatever their prefix. Set the bytes with `wd_prefix` in the mnemonics file (`wd_prefix: "0x012000"`) or in the credentials of `--additional-validators`.
- Izar creates no validators with BLS (`0x00`) withdrawal credentials. Such a genesis validator gets no execution address and a 32 ETH threshold, so its balance cannot be withdrawn. Use `0x01` or `0x02` credentials.
- Proposers and payload timeliness committees are weighted against `MAX_EFFECTIVE_BALANCE_IZAR`, and the committees have `PTC_SIZE_IZAR` members.

Keys from mnemonics follow [ERC-8517](https://github.com/ethereum/ERCs/blob/master/ERCS/erc-8517.md): the account seed is the key at `m/5326/3600/<chain_id>/<role>/<index>` of the BIP-39 seed (empty passphrase), with `chain_id` the `DEPOSIT_CHAIN_ID` of the consensus config and role `0` for validators, `1` for builders (mnemonic entries with the `0xB0` withdrawal prefix). The keys are those of [leanVM](https://github.com/leanEthereum/leanVM) `0.24.0`. Builders have no VRF root. No BLS keys are derived.

A key is built over a range, and a key over another range is another key, so the ranges are parameters of the network: `--xmss-leaves` is the range of leaves a leanXMSS key signs at, `--vrf-slots` the range of slots a VRF key proves, both `first:last` with both ends included, or `full`.

Deriving keys is slow for large ranges, so they are best precomputed with [`eth2-val-tools pq-keys`](https://github.com/ethpandaops/eth2-val-tools), whose key files this tool reads:

- `--xmss-pubkey-cache <dir>` reads and stores `<dir>/<mnemonic fingerprint>-<chain_id>-<role>.bin` (role `validator` or `builder`). The record of account `i` is the 80 bytes at offset `80*i`: the 40-byte public key, then the 40-byte VRF root (zero for builders). The fingerprint is the first 8 bytes of `sha256("leanxmss-erc8517-keys" || BIP-39 seed)` in hex.
- The `.json` file of the same name holds the leanVM release and the ranges of the keys, `{"leanvm":"0.24","xmss_leaves":"0:65535","vrf_slots":"0:1048575"}`. Key files of another leanVM release, or over other ranges than the given ones, are refused. A key file without this file is not used: in the cache directory it is refused, at the URL its keys are derived instead.
- `--xmss-pubkey-url <base url>` fetches the needed part of the same files from a remote location.
- Keys found in neither place are derived, which needs `--xmss-leaves` and for validators `--vrf-slots`, unless a parameters file names the ranges.

Validators from `--additional-validators` carry their keys in two extra columns, `<pubkey>:<withdrawal credentials>:[<balance>]:<xmss pubkey>:<vrf root>`; builders leave out the VRF root. The BLS public key column is still read but is not part of an Izar state.

#### PQ Genesis (`pq-orbit`)

With `PQ_FORK_EPOCH: 0` on top of `IZAR_FORK_EPOCH: 0` the genesis state is the `pq` fork's `BeaconState` of the unreleased consensus-specs [`pq-orbit`](https://github.com/ethereum/consensus-specs/tree/pq-orbit) branch (EIP-8558). The fork keeps everything of an [Izar genesis](#izar-genesis), including its keys and validator records, and adds the attesting sets:

- `attesting_sets` holds the sets of epochs `0` and `1` as `initialize_attesting_sets` computes them: a core of at most `CORE_SIZE` validators, the largest effective balances first, and an orbit of `ORBIT_SIZE` validators drawn from the other candidates. `CORE_SIZE` and `ORBIT_SIZE` are read from the config (spec defaults `7168` and `1024`). `core_entry_balance` is `0`.
- The payload timeliness committees are drawn from the committees of the attesting sets. Proposers are drawn from all active validators, as in Izar.
- Each attesting set needs at least `SLOTS_PER_EPOCH` validators.

#### PQ Registrations

The upgrade to Izar exits every validator and builder that has not registered a leanXMSS public key through the Heze predeploy contracts. A network that starts on Heze and schedules `IZAR_FORK_EPOCH` later can skip that step with `--seed-pq-registrations`, which writes the registrations into the genesis state as the contracts' requests would leave them:

- Every validator with `0x01` or `0x02` withdrawal credentials registers its leanXMSS public key and VRF root for itself, with a sweep threshold of 0: the upgrade then gives it the max effective balance of its credentials (32 ETH for `0x01`, 2,048 ETH for `0x02`). Every builder registers its leanXMSS public key.
- The registrations are written at slot 0, so they are finalized from genesis, as the upgrade requires.
- Validators with BLS (`0x00`) withdrawal credentials, exited validators and builders, and entries without PQ keys cannot register and are exited by the upgrade.
- The keys are loaded as for an [Izar genesis](#izar-genesis): mnemonic entries get both their BLS keys and their ERC-8517 keys, entries of `--additional-validators` carry the keys in the two extra columns.

The state takes the keys as given: the proof of possession the contracts check is not part of the consensus state. The flag is refused for a genesis fork other than Heze.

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
