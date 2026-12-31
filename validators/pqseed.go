package validators

import (
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"fmt"
)

const (
	pqMasterKeyDomain = "Ethereum PQ seed"
	pqPurpose         = 5326
	// Genesis validators have their first keys.
	pqGeneration     = 0
	pqCoinType       = 3600
	pqHardenedOffset = uint64(1) << 31
	pqXMSSSeedInfo   = "leanXMSS key"
	pqVRFSeedInfo    = "VRF key"

	BuilderWithdrawalPrefix = 0xB0
)

type PQRole uint64

const (
	PQRoleValidator PQRole = 0
	PQRoleBuilder   PQRole = 1
)

func (r PQRole) String() string {
	if r == PQRoleBuilder {
		return "builder"
	}

	return "validator"
}

type pqNode struct {
	key       [32]byte
	chainCode [32]byte
}

func newPQNode(key, data []byte) (node pqNode) {
	h := hmac.New(sha512.New, key)
	h.Write(data)
	i := h.Sum(nil)

	copy(node.key[:], i[:32])
	copy(node.chainCode[:], i[32:])

	return node
}

func (n pqNode) child(index uint64) (pqNode, error) {
	if index >= pqHardenedOffset {
		return pqNode{}, fmt.Errorf("index %d out of range [0, %d)", index, pqHardenedOffset)
	}

	data := make([]byte, 0, 37)
	data = append(data, 0x00)
	data = append(data, n.key[:]...)
	data = binary.BigEndian.AppendUint32(data, uint32(index+pqHardenedOffset))

	return newPQNode(n.chainCode[:], data), nil
}

func PQAccountPath(chainID uint64, role PQRole, account uint64) string {
	return fmt.Sprintf("m/%d/%d/%d/%d/%d/%d", pqPurpose, pqCoinType, chainID, uint64(role), account, pqGeneration)
}

func checkPQChainID(chainID uint64) error {
	if chainID < 1 || chainID >= pqHardenedOffset {
		return fmt.Errorf("chain id %d out of range [1, %d)", chainID, pqHardenedOffset)
	}

	return nil
}

func PQAccountSeed(seed []byte, chainID uint64, role PQRole, account uint64) ([32]byte, error) {
	if len(seed) < 16 || len(seed) > 64 {
		return [32]byte{}, fmt.Errorf("seed must be 16 to 64 bytes, got %d", len(seed))
	}

	if err := checkPQChainID(chainID); err != nil {
		return [32]byte{}, err
	}

	if role != PQRoleValidator && role != PQRoleBuilder {
		return [32]byte{}, fmt.Errorf("unsupported role %d", role)
	}

	node := newPQNode([]byte(pqMasterKeyDomain), seed)

	for _, index := range []uint64{pqPurpose, pqCoinType, chainID, uint64(role), account, pqGeneration} {
		var err error

		node, err = node.child(index)
		if err != nil {
			return [32]byte{}, err
		}
	}

	return node.key, nil
}

func expandPQSeed(accountSeed [32]byte, info string) (out [32]byte, err error) {
	b, err := hkdf.Expand(sha256.New, accountSeed[:], info, 32)
	if err != nil {
		return out, err
	}

	copy(out[:], b)

	return out, nil
}

func PQXMSSSeed(accountSeed [32]byte) ([32]byte, error) {
	return expandPQSeed(accountSeed, pqXMSSSeedInfo)
}

func PQVRFSeed(accountSeed [32]byte) ([32]byte, error) {
	return expandPQSeed(accountSeed, pqVRFSeedInfo)
}
