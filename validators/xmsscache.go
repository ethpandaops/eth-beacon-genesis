package validators

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	leanxmss "github.com/nalepae/go-leanxmss"
	"github.com/sirupsen/logrus"
	"golang.org/x/sync/errgroup"
)

const (
	xmssRecordSize    = 64
	xmssKeyFileDomain = "leanxmss-erc8517-keys"
)

type XMSSPubkeySource struct {
	CacheDir string
	URL      string
	ChainID  uint64
}

func mnemonicFingerprint(seed []byte) string {
	hash := sha256.Sum256(append([]byte(xmssKeyFileDomain), seed...))
	return hex.EncodeToString(hash[:8])
}

func (s *XMSSPubkeySource) fileName(seed []byte, role PQRole) string {
	return fmt.Sprintf("%s-%d-%s.bin", mnemonicFingerprint(seed), s.ChainID, role)
}

func (s *XMSSPubkeySource) keys(seed []byte, role PQRole, start, count uint64) ([]PQKeyMaterial, error) {
	if err := checkPQChainID(s.ChainID); err != nil {
		return nil, err
	}

	keys := make([]PQKeyMaterial, count)

	if s.CacheDir != "" {
		if err := s.readCache(seed, role, start, keys); err != nil {
			return nil, fmt.Errorf("failed to read xmss key cache: %w", err)
		}
	}

	missing := countMissing(keys)
	cached := int(count) - missing //nolint:gosec // validator counts fit in int

	if missing > 0 && s.URL != "" {
		if err := s.fetch(seed, role, start, keys); err != nil {
			logrus.Warnf("failed to fetch xmss keys, deriving them instead: %v", err)
		}
	}

	fetched := missing - countMissing(keys)
	derived := missing - fetched

	if derived > 0 {
		if err := s.deriveMissing(seed, role, start, keys); err != nil {
			return nil, err
		}
	}

	logrus.Infof("leanXMSS keys: %d from cache, %d fetched, %d derived", cached, fetched, derived)

	if s.CacheDir != "" && fetched+derived > 0 {
		if err := s.writeCache(seed, role, start, keys); err != nil {
			return nil, fmt.Errorf("failed to write xmss key cache: %w", err)
		}
	}

	return keys, nil
}

func (s *XMSSPubkeySource) deriveMissing(seed []byte, role PQRole, start uint64, keys []PQKeyMaterial) error {
	var g errgroup.Group

	g.SetLimit(runtime.NumCPU())

	total := countMissing(keys)
	derived := 0

	for i := range keys {
		if keys[i].XMSSPublicKey != [32]byte{} {
			continue
		}

		accountSeed, err := PQAccountSeed(seed, s.ChainID, role, start+uint64(i))
		if err != nil {
			return err
		}

		if role == PQRoleValidator {
			vrfSeed, err := PQVRFSeed(accountSeed)
			if err != nil {
				return err
			}

			g.Go(func() error {
				keys[i].VRFRoot = VRFRoot(vrfSeed)

				return nil
			})
		}

		xmssSeed, err := PQXMSSSeed(accountSeed)
		if err != nil {
			return err
		}

		var pubkey [32]byte

		copy(pubkey[:], leanxmss.NewKeyFromSeed(xmssSeed).PublicKey().Bytes())

		keys[i].XMSSPublicKey = pubkey
		derived++

		if derived%10 == 0 {
			logrus.Infof("...derived leanXMSS key %d/%d", derived, total)
		}
	}

	return g.Wait()
}

func countMissing(keys []PQKeyMaterial) int {
	missing := 0

	for i := range keys {
		if keys[i].XMSSPublicKey == [32]byte{} {
			missing++
		}
	}

	return missing
}

func fillMissing(keys []PQKeyMaterial, data []byte) {
	for i := range keys {
		if keys[i].XMSSPublicKey == [32]byte{} && len(data) >= (i+1)*xmssRecordSize {
			copy(keys[i].XMSSPublicKey[:], data[i*xmssRecordSize:])
			copy(keys[i].VRFRoot[:], data[i*xmssRecordSize+32:])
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

	fillMissing(keys, data[:n])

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

	fillMissing(keys, data)

	return nil
}
