package validators

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/sirupsen/logrus"
	"golang.org/x/sync/errgroup"
)

const (
	xmssRecordSize    = XMSSPubkeySize + VRFRootSize
	xmssKeyFileDomain = "leanxmss-erc8517-keys"
	xmssKeyFileExt    = ".bin"
	xmssParamsFileExt = ".json"

	// PQKeyLeanVM is the leanVM release of the keys this tool reads and derives.
	PQKeyLeanVM = "0.27"
)

// XMSSPubkeySource provides the leanXMSS public keys and VRF roots of the ERC-8517
// accounts of a mnemonic from the key files of eth2-val-tools pq-keys in a cache
// directory or at a URL, and derives the missing ones.
type XMSSPubkeySource struct {
	CacheDir string
	URL      string
	ChainID  uint64

	XMSSLeaves *PQRange
	VRFSlots   *PQRange

	// DeriveBLSKeys makes mnemonic validators carry their BLS public keys next to the
	// PQ keys, for a genesis before Izar that registers PQ keys for the upgrade.
	DeriveBLSKeys bool
}

type pqKeyParams struct {
	LeanVM     string `json:"leanvm"`
	XMSSLeaves string `json:"xmss_leaves"`
	VRFSlots   string `json:"vrf_slots,omitempty"`
}

type pqKeyRanges struct {
	leaves *PQRange
	slots  *PQRange
}

func mnemonicFingerprint(seed []byte) string {
	hash := sha256.Sum256(append([]byte(xmssKeyFileDomain), seed...))
	return hex.EncodeToString(hash[:8])
}

func (s *XMSSPubkeySource) fileBase(seed []byte, role PQRole) string {
	return fmt.Sprintf("%s-%d-%s-g%d", mnemonicFingerprint(seed), s.ChainID, role, pqGeneration)
}

func (s *XMSSPubkeySource) fileName(seed []byte, role PQRole) string {
	return s.fileBase(seed, role) + xmssKeyFileExt
}

// merge checks the parameters of a key file of role against the known ranges and takes
// over the ranges that are not known yet. A file must name the ranges of its keys.
func (r *pqKeyRanges) merge(params *pqKeyParams, role PQRole, origin string) error {
	if params.LeanVM != PQKeyLeanVM {
		release := params.LeanVM
		if release == "" {
			release = "unnamed (0.23 or older)"
		}

		return fmt.Errorf("%s holds keys of leanVM %s, expected %s", origin, release, PQKeyLeanVM)
	}

	for _, entry := range []struct {
		name  string
		value string
		known **PQRange
	}{
		{"leanXMSS leaves", params.XMSSLeaves, &r.leaves},
		{"VRF slots", params.VRFSlots, &r.slots},
	} {
		if entry.value == "" {
			// Builders have no VRF key.
			if entry.known == &r.slots && role == PQRoleBuilder {
				continue
			}

			return fmt.Errorf("%s does not name the %s of its keys", origin, entry.name)
		}

		parsed, err := ParsePQRange(entry.value)
		if err != nil {
			return fmt.Errorf("%s: %w", origin, err)
		}

		if *entry.known == nil {
			*entry.known = &parsed
		} else if **entry.known != parsed {
			return fmt.Errorf("%s holds keys over %s %s, expected %s: keys over other ranges are other keys",
				origin, entry.name, parsed, **entry.known)
		}
	}

	return nil
}

func (r *pqKeyRanges) params(role PQRole) *pqKeyParams {
	if r.leaves == nil || (role == PQRoleValidator && r.slots == nil) {
		return nil
	}

	params := &pqKeyParams{LeanVM: PQKeyLeanVM, XMSSLeaves: r.leaves.String()}
	if role == PQRoleValidator {
		params.VRFSlots = r.slots.String()
	}

	return params
}

func (s *XMSSPubkeySource) paramsPath(seed []byte, role PQRole) string {
	return filepath.Join(s.CacheDir, s.fileBase(seed, role)+xmssParamsFileExt)
}

func (s *XMSSPubkeySource) readCacheParams(seed []byte, role PQRole) (*pqKeyParams, error) {
	data, err := os.ReadFile(s.paramsPath(seed, role))
	if os.IsNotExist(err) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	params := &pqKeyParams{}
	if err := json.Unmarshal(data, params); err != nil {
		return nil, fmt.Errorf("failed to decode %s: %w", s.paramsPath(seed, role), err)
	}

	return params, nil
}

func (s *XMSSPubkeySource) fetchParams(seed []byte, role PQRole) (*pqKeyParams, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	url := strings.TrimSuffix(s.URL, "/") + "/" + s.fileBase(seed, role) + xmssParamsFileExt

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s for %s", resp.Status, url)
	}

	params := &pqKeyParams{}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(params); err != nil {
		return nil, fmt.Errorf("failed to decode %s: %w", url, err)
	}

	return params, nil
}

func (s *XMSSPubkeySource) keys(seed []byte, role PQRole, start, count uint64) ([]PQKeyMaterial, error) {
	if err := checkPQChainID(s.ChainID); err != nil {
		return nil, err
	}

	keys := make([]PQKeyMaterial, count)
	ranges := &pqKeyRanges{leaves: s.XMSSLeaves, slots: s.VRFSlots}

	var cacheParams *pqKeyParams

	if s.CacheDir != "" {
		var err error

		if cacheParams, err = s.readCacheParams(seed, role); err != nil {
			return nil, fmt.Errorf("failed to read xmss key cache: %w", err)
		}

		if cacheParams != nil {
			if err := ranges.merge(cacheParams, role, s.paramsPath(seed, role)); err != nil {
				return nil, err
			}

			if err := s.readCache(seed, role, start, keys); err != nil {
				return nil, fmt.Errorf("failed to read xmss key cache: %w", err)
			}
		} else if _, err := os.Stat(filepath.Join(s.CacheDir, s.fileName(seed, role))); err == nil {
			// Without the parameters the leanVM release and the ranges of the keys are unknown.
			return nil, fmt.Errorf("the xmss key file %s has no parameters file %s", s.fileName(seed, role), s.paramsPath(seed, role))
		}
	}

	missing := countMissing(keys, role)
	cached := int(count) - missing //nolint:gosec // validator counts fit in int

	if missing > 0 && s.URL != "" {
		if err := s.fetchChecked(seed, role, start, keys, ranges); err != nil {
			return nil, err
		}
	}

	fetched := missing - countMissing(keys, role)
	derived := missing - fetched

	if derived > 0 {
		if err := s.deriveMissing(seed, role, start, keys, ranges); err != nil {
			return nil, err
		}
	}

	logrus.Infof("leanXMSS keys: %d from cache, %d fetched, %d derived", cached, fetched, derived)

	if s.CacheDir != "" && fetched+derived > 0 {
		if err := s.writeCache(seed, role, start, keys); err != nil {
			return nil, fmt.Errorf("failed to write xmss key cache: %w", err)
		}

		if params := ranges.params(role); params != nil && cacheParams == nil {
			if err := s.writeCacheParams(seed, role, params); err != nil {
				return nil, fmt.Errorf("failed to write xmss key cache: %w", err)
			}
		}
	}

	return keys, nil
}

func (s *XMSSPubkeySource) fetchChecked(seed []byte, role PQRole, start uint64, keys []PQKeyMaterial, ranges *pqKeyRanges) error {
	params, err := s.fetchParams(seed, role)
	if err != nil {
		logrus.Warnf("failed to fetch xmss key parameters, deriving the keys instead: %v", err)

		return nil
	}

	if params == nil {
		logrus.Warnf("no xmss key parameters at %s: the leanVM release and the ranges of its keys are unknown, deriving the keys instead", s.URL)

		return nil
	}

	if err := ranges.merge(params, role, s.URL); err != nil {
		return err
	}

	if err := s.fetch(seed, role, start, keys); err != nil {
		logrus.Warnf("failed to fetch xmss keys, deriving them instead: %v", err)
	}

	return nil
}

func (s *XMSSPubkeySource) deriveMissing(seed []byte, role PQRole, start uint64, keys []PQKeyMaterial, ranges *pqKeyRanges) error {
	total := countMissing(keys, role)

	if ranges.leaves == nil {
		return fmt.Errorf("%d leanXMSS keys of %ss are not precomputed and the range of leaves to derive them over is not set (--xmss-leaves)", total, role)
	}

	if role == PQRoleValidator && ranges.slots == nil {
		return fmt.Errorf("%d VRF roots of validators are not precomputed and the range of slots to derive them over is not set (--vrf-slots)", total)
	}

	if ranges.leaves.Full() {
		logrus.Warnf("deriving %d leanXMSS keys over all 2^32 leaves: this takes more than a day of cpu time per key, precompute them with eth2-val-tools pq-keys instead", total)
	}

	var (
		g       errgroup.Group
		derived atomic.Int32
	)

	g.SetLimit(runtime.NumCPU())

	for i := range keys {
		if !keys[i].missing(role) {
			continue
		}

		accountSeed, err := PQAccountSeed(seed, s.ChainID, role, start+uint64(i))
		if err != nil {
			return err
		}

		g.Go(func() error {
			if role == PQRoleValidator && keys[i].VRFRoot == [VRFRootSize]byte{} {
				vrfSeed, err := PQVRFSeed(accountSeed)
				if err != nil {
					return err
				}

				if keys[i].VRFRoot, err = VRFRoot(vrfSeed, *ranges.slots); err != nil {
					return err
				}
			}

			if keys[i].XMSSPublicKey == [XMSSPubkeySize]byte{} {
				xmssSeed, err := PQXMSSSeed(accountSeed)
				if err != nil {
					return err
				}

				if keys[i].XMSSPublicKey, err = XMSSPublicKey(xmssSeed, *ranges.leaves); err != nil {
					return err
				}
			}

			if done := derived.Add(1); done%10 == 0 {
				logrus.Infof("...derived leanXMSS key %d/%d", done, total)
			}

			return nil
		})
	}

	return g.Wait()
}

func (k *PQKeyMaterial) missing(role PQRole) bool {
	return k.XMSSPublicKey == [XMSSPubkeySize]byte{} || (role == PQRoleValidator && k.VRFRoot == [VRFRootSize]byte{})
}

func countMissing(keys []PQKeyMaterial, role PQRole) int {
	missing := 0

	for i := range keys {
		if keys[i].missing(role) {
			missing++
		}
	}

	return missing
}

func fillMissing(keys []PQKeyMaterial, role PQRole, data []byte) {
	for i := range keys {
		if !keys[i].missing(role) || len(data) < (i+1)*xmssRecordSize {
			continue
		}

		var record PQKeyMaterial

		copy(record.XMSSPublicKey[:], data[i*xmssRecordSize:])
		copy(record.VRFRoot[:], data[i*xmssRecordSize+XMSSPubkeySize:])

		if record.XMSSPublicKey == [XMSSPubkeySize]byte{} {
			continue
		}

		if keys[i].XMSSPublicKey == [XMSSPubkeySize]byte{} {
			keys[i].XMSSPublicKey = record.XMSSPublicKey
		} else if keys[i].XMSSPublicKey != record.XMSSPublicKey {
			continue
		}

		if role == PQRoleValidator {
			keys[i].VRFRoot = record.VRFRoot
		}
	}
}

func (s *XMSSPubkeySource) readCache(seed []byte, role PQRole, start uint64, keys []PQKeyMaterial) error {
	file, err := os.Open(filepath.Join(s.CacheDir, s.fileName(seed, role)))
	if os.IsNotExist(err) {
		return nil
	}

	if err != nil {
		return err
	}

	defer file.Close()

	data := make([]byte, len(keys)*xmssRecordSize)

	n, err := file.ReadAt(data, int64(start)*xmssRecordSize) //nolint:gosec // key indexes fit in int64
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}

	fillMissing(keys, role, data[:n])

	return nil
}

func (s *XMSSPubkeySource) writeCache(seed []byte, role PQRole, start uint64, keys []PQKeyMaterial) error {
	if err := os.MkdirAll(s.CacheDir, 0o755); err != nil {
		return err
	}

	file, err := os.OpenFile(filepath.Join(s.CacheDir, s.fileName(seed, role)), os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}

	defer file.Close()

	data := make([]byte, 0, len(keys)*xmssRecordSize)
	for i := range keys {
		data = append(data, keys[i].XMSSPublicKey[:]...)
		data = append(data, keys[i].VRFRoot[:]...)
	}

	_, err = file.WriteAt(data, int64(start)*xmssRecordSize) //nolint:gosec // key indexes fit in int64

	return err
}

func (s *XMSSPubkeySource) writeCacheParams(seed []byte, role PQRole, params *pqKeyParams) error {
	data, err := json.Marshal(params)
	if err != nil {
		return err
	}

	return os.WriteFile(s.paramsPath(seed, role), append(data, '\n'), 0o644) //nolint:gosec // not secret
}

func (s *XMSSPubkeySource) fetch(seed []byte, role PQRole, start uint64, keys []PQKeyMaterial) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(s.URL, "/")+"/"+s.fileName(seed, role), http.NoBody)
	if err != nil {
		return err
	}

	first := start * xmssRecordSize
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", first, first+uint64(len(keys))*xmssRecordSize-1))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}

	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	switch resp.StatusCode {
	case http.StatusPartialContent:
	case http.StatusOK:
		if uint64(len(data)) < first {
			return nil
		}

		data = data[first:]
	case http.StatusRequestedRangeNotSatisfiable:
		return nil
	default:
		return fmt.Errorf("unexpected status %s for %s", resp.Status, req.URL)
	}

	fillMissing(keys, role, data)

	return nil
}
