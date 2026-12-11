package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethpandaops/go-eth2-client/http"
	"github.com/ethpandaops/go-eth2-client/spec"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
	"github.com/sirupsen/logrus"
	"github.com/urfave/cli/v3"

	"github.com/ethpandaops/eth-beacon-genesis/beaconchain"
	"github.com/ethpandaops/eth-beacon-genesis/beaconconfig"
	"github.com/ethpandaops/eth-beacon-genesis/buildinfo"
	"github.com/ethpandaops/eth-beacon-genesis/eth1"
	"github.com/ethpandaops/eth-beacon-genesis/validators"
)

var (
	eth1ConfigFlag = &cli.StringFlag{
		Name:     "eth1-config",
		Usage:    "Path to execution genesis config (genesis.json)",
		Required: true,
	}
	configFlag = &cli.StringFlag{
		Name:     "config",
		Usage:    "Path to consensus genesis config (config.yaml)",
		Required: true,
	}
	mnemonicsFileFlag = &cli.StringFlag{
		Name:  "mnemonics",
		Usage: "Path to the file containing the mnemonics for genesis validators",
	}
	validatorsFileFlag = &cli.StringFlag{
		Name:  "additional-validators",
		Usage: "Path to the file with a list of additional genesis validators validators",
	}
	shadowForkBlockFlag = &cli.StringFlag{
		Name:  "shadow-fork-block",
		Usage: "Path to the file with a execution block to create a shadow fork from",
	}
	shadowForkRPCFlag = &cli.StringFlag{
		Name:  "shadow-fork-rpc",
		Usage: "Execution RPC URL to fetch the block to create a shadow fork from",
	}
	stateOutputFlag = &cli.StringFlag{
		Name:  "state-output",
		Usage: "Path to the file to write the genesis state to in SSZ format",
	}
	jsonOutputFlag = &cli.StringFlag{
		Name:  "json-output",
		Usage: "Path to the file to write the genesis state to in JSON format",
	}
	shuffleValidatorsFlag = &cli.BoolFlag{
		Name:  "shuffle-validators",
		Usage: "Shuffle the validator set block-wise to add variance to the validator ordering",
	}
	shuffleSeedFlag = &cli.Uint64Flag{
		Name:  "shuffle-seed",
		Usage: "Seed for the block-wise validator shuffle (defaults to the genesis fork version; only used with --shuffle-validators)",
	}
	validatorsMappingOutputFlag = &cli.StringFlag{
		Name:  "validators-mapping-output",
		Usage: "Path to write the validator mapping (state index ranges to source key ranges) in YAML format",
	}

	xmssPubkeyCacheFlag = &cli.StringFlag{
		Name:  "xmss-pubkey-cache",
		Usage: "Path to a directory caching the leanXMSS public keys and VRF roots derived from mnemonics (one <mnemonic fingerprint>-<chain id>-<role>.bin file per mnemonic, 72 bytes per key index, as eth2-val-tools pq-keys writes them)",
	}
	xmssPubkeyURLFlag = &cli.StringFlag{
		Name:  "xmss-pubkey-url",
		Usage: "Base URL to fetch precomputed leanXMSS public keys and VRF roots from (same file layout as the cache directory, fetched with a range request)",
	}
	xmssLeavesFlag = &cli.StringFlag{
		Name:  "xmss-leaves",
		Usage: "Leaves the leanXMSS keys of the network are built over: first:last, both included, or full. A key over another range is another key. Needed to derive keys that are not precomputed, and checked against the ranges of precomputed key files",
	}
	vrfSlotsFlag = &cli.StringFlag{
		Name:  "vrf-slots",
		Usage: "Slots the VRF keys of the validators of the network are built over: first:last, both included, or full. A key over another range has another root. Needed to derive VRF roots that are not precomputed, and checked against the ranges of precomputed key files",
	}

	quietFlag = &cli.BoolFlag{
		Name:    "quiet",
		Aliases: []string{"q"},
		Usage:   "Suppress output",
	}

	app = &cli.Command{
		Name:  "eth-genesis-state-generator",
		Usage: "Generate ethereum consensus layer genesis states for testnets",
		Commands: []*cli.Command{
			{
				Name:    "beaconchain",
				Usage:   "Generate a beaconchain genesis state",
				Aliases: []string{"bc", "beacon", "devnet"},
				Flags: []cli.Flag{
					eth1ConfigFlag, configFlag, mnemonicsFileFlag, validatorsFileFlag,
					shadowForkBlockFlag, shadowForkRPCFlag, stateOutputFlag, jsonOutputFlag,
					shuffleValidatorsFlag, shuffleSeedFlag, validatorsMappingOutputFlag,
					xmssPubkeyCacheFlag, xmssPubkeyURLFlag, xmssLeavesFlag, vrfSlotsFlag,
					quietFlag,
				},
				Action:    runDevnet,
				UsageText: "eth-beacon-genesis beaconchain [options]",
			},
			{
				Name:  "version",
				Usage: "Print the version of the application",
				Flags: []cli.Flag{},
				Action: func(_ context.Context, _ *cli.Command) error {
					fmt.Printf("eth-beacon-genesis version %s\n", buildinfo.GetBuildVersion())
					return nil
				},
			},
		},
		DefaultCommand: "help",
	}
)

func main() {
	if err := app.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}

//nolint:gocyclo // this is a complex function
func runDevnet(ctx context.Context, cmd *cli.Command) error {
	eth1Config := cmd.String(eth1ConfigFlag.Name)
	eth2Config := cmd.String(configFlag.Name)
	mnemonicsFile := cmd.String(mnemonicsFileFlag.Name)
	validatorsFile := cmd.String(validatorsFileFlag.Name)
	shadowForkBlock := cmd.String(shadowForkBlockFlag.Name)
	shadowForkRPC := cmd.String(shadowForkRPCFlag.Name)
	stateOutputFile := cmd.String(stateOutputFlag.Name)
	jsonOutputFile := cmd.String(jsonOutputFlag.Name)
	shuffleValidators := cmd.Bool(shuffleValidatorsFlag.Name)
	shuffleSeed := cmd.Uint64(shuffleSeedFlag.Name)
	validatorsMappingOutput := cmd.String(validatorsMappingOutputFlag.Name)
	quiet := cmd.Bool(quietFlag.Name)

	if quiet {
		logrus.SetLevel(logrus.PanicLevel)
	}

	if !quiet {
		logrus.Infof("eth-beacon-genesis version: %s", buildinfo.GetBuildVersion())
	}

	elGenesis, err := eth1.LoadEth1GenesisConfig(eth1Config)
	if err != nil {
		return fmt.Errorf("failed to load execution genesis: %w", err)
	}

	logrus.Infof("loaded execution genesis. chainid: %v", elGenesis.Config.ChainID.String())

	clConfig, err := beaconconfig.LoadConfig(eth2Config)
	if err != nil {
		return fmt.Errorf("failed to load consensus config: %w", err)
	}

	logrus.Infof("loaded consensus config. genesis fork version: 0x%x", clConfig.GetBytesDefault("GENESIS_FORK_VERSION", []byte{}))

	var xmssPubkeys *validators.XMSSPubkeySource

	withPQKeys := beaconchain.GetGenesisForkVersion(clConfig) == spec.DataVersionPQ
	if withPQKeys {
		chainID, ok := clConfig.GetUint("DEPOSIT_CHAIN_ID")
		if !ok {
			return fmt.Errorf("DEPOSIT_CHAIN_ID is missing from the consensus config")
		}

		xmssPubkeys = &validators.XMSSPubkeySource{
			CacheDir: cmd.String(xmssPubkeyCacheFlag.Name),
			URL:      cmd.String(xmssPubkeyURLFlag.Name),
			ChainID:  chainID,
		}

		if xmssPubkeys.XMSSLeaves, err = parsePQRangeFlag(cmd, xmssLeavesFlag.Name); err != nil {
			return err
		}

		if xmssPubkeys.VRFSlots, err = parsePQRangeFlag(cmd, vrfSlotsFlag.Name); err != nil {
			return err
		}

		logrus.Infof("genesis fork is pq, loading leanXMSS keys and VRF roots for mnemonic validators")
	}

	var clValidators []*validators.Validator

	if mnemonicsFile != "" {
		vals, err2 := validators.GenerateValidatorsByMnemonic(mnemonicsFile, xmssPubkeys)
		if err2 != nil {
			return fmt.Errorf("failed to load validators from mnemonics file: %w", err2)
		}

		if len(vals) > 0 {
			clValidators = vals
		}
	}

	if validatorsFile != "" {
		vals, err2 := validators.LoadValidatorsFromFile(validatorsFile)
		if err2 != nil {
			return fmt.Errorf("failed to load validators from file: %w", err2)
		}

		if len(vals) > 0 {
			clValidators = append(clValidators, vals...)
		}
	}

	if len(clValidators) == 0 {
		return fmt.Errorf("no validators found")
	}

	defaultBalance := clConfig.GetUintDefault("MAX_EFFECTIVE_BALANCE", 32_000_000_000)
	totalBalance := uint64(0)

	for _, val := range clValidators {
		if val.Balance != nil {
			totalBalance += *val.Balance
		} else {
			totalBalance += defaultBalance
		}
	}

	// check for duplicate public keys
	pubkeyMap := make(map[phase0.BLSPubKey]bool)

	for idx, val := range clValidators {
		if pubkeyMap[val.PublicKey] {
			return fmt.Errorf("duplicate public key in validator set: %s at index %d", val.PublicKey.String(), idx)
		}

		pubkeyMap[val.PublicKey] = true
	}

	xmssPubkeyMap := make(map[[validators.XMSSPubkeySize]byte]bool, len(clValidators))
	pqKeyCount := 0

	for idx, val := range clValidators {
		if val.PQKeys == nil {
			continue
		}

		if val.PQKeys.XMSSPublicKey == [validators.XMSSPubkeySize]byte{} {
			return fmt.Errorf("zero xmss public key in validator set at index %d", idx)
		}

		if xmssPubkeyMap[val.PQKeys.XMSSPublicKey] {
			return fmt.Errorf("duplicate xmss public key in validator set: 0x%x at index %d", val.PQKeys.XMSSPublicKey, idx)
		}

		xmssPubkeyMap[val.PQKeys.XMSSPublicKey] = true
		pqKeyCount++
	}

	if withPQKeys {
		logrus.Infof("%d of %d validators have post-quantum keys", pqKeyCount, len(clValidators))
	}

	logrus.Infof("loaded %d validators. total balance: %d ETH", len(clValidators), totalBalance/1_000_000_000)

	if shuffleValidators {
		if !cmd.IsSet(shuffleSeedFlag.Name) {
			shuffleSeed = validators.SeedFromForkVersion(clConfig.GetBytesDefault("GENESIS_FORK_VERSION", []byte{}))
		}

		validators.ShuffleValidators(clValidators, shuffleSeed)
		logrus.Infof("shuffled validator set block-wise (seed: %d)", shuffleSeed)
	}

	if validatorsMappingOutput != "" {
		if err := validators.WriteMappingFile(validatorsMappingOutput, clValidators); err != nil {
			return fmt.Errorf("failed to write validator mapping: %w", err)
		}

		logrus.Infof("wrote validator mapping to: %s", validatorsMappingOutput)
	}

	builder := beaconchain.NewGenesisBuilder(elGenesis, clConfig)
	builder.AddValidators(clValidators)

	if shadowForkBlock != "" || shadowForkRPC != "" {
		var gensisBlock *types.Block

		if shadowForkBlock != "" {
			block, err2 := eth1.LoadBlockFromFile(shadowForkBlock)
			if err2 != nil {
				return fmt.Errorf("failed to load shadow fork block from file: %w", err2)
			}

			logrus.Infof("loaded shadow fork block from file. hash: %s", block.Hash().String())

			gensisBlock = block
		} else {
			block, err2 := eth1.GetBlockFromRPC(ctx, shadowForkRPC)
			if err2 != nil {
				return fmt.Errorf("failed to get shadow fork block: %w", err2)
			}

			logrus.Infof("loaded shadow fork block from RPC. hash: %s", block.Hash().String())

			gensisBlock = block
		}

		builder.SetShadowForkBlock(gensisBlock)
	}

	genesisState, err := builder.BuildState()
	if err != nil {
		return fmt.Errorf("failed to build genesis: %w", err)
	}

	logrus.Infof("successfully built genesis state.")

	if stateOutputFile != "" {
		sszData, err := builder.Serialize(genesisState, http.ContentTypeSSZ)
		if err != nil {
			return fmt.Errorf("failed to serialize genesis state: %w", err)
		}

		if err := os.WriteFile(stateOutputFile, sszData, 0o644); err != nil { //nolint:gosec // no strict permissions needed
			return fmt.Errorf("failed to write genesis state to SSZ file: %w", err)
		}

		logrus.Infof("serialized genesis state to SSZ file: %s", stateOutputFile)
	}

	if jsonOutputFile != "" {
		jsonData, err := builder.Serialize(genesisState, http.ContentTypeJSON)
		if err != nil {
			return fmt.Errorf("failed to serialize genesis state: %w", err)
		}

		if err := os.WriteFile(jsonOutputFile, jsonData, 0o644); err != nil { //nolint:gosec // no strict permissions needed
			return fmt.Errorf("failed to write genesis state to JSON file: %w", err)
		}

		if !quiet {
			fmt.Printf("serialized genesis state to JSON file: %s\n", jsonOutputFile)
		}
	}

	if stateOutputFile == "" && jsonOutputFile == "" {
		jsonData, err := builder.Serialize(genesisState, http.ContentTypeJSON)
		if err != nil {
			return fmt.Errorf("failed to serialize genesis state: %w", err)
		}

		fmt.Println(string(jsonData))
	}

	return nil
}

// parsePQRangeFlag parses a range flag, nil if it is not set.
func parsePQRangeFlag(cmd *cli.Command, name string) (*validators.PQRange, error) {
	if !cmd.IsSet(name) {
		return nil, nil
	}

	r, err := validators.ParsePQRange(cmd.String(name))
	if err != nil {
		return nil, fmt.Errorf("bad --%s: %w", name, err)
	}

	return &r, nil
}
