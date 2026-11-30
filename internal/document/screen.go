package document

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/ovander/tenure-api/internal/invariant"
)

// Screened is an upload that went through quarantine and the antivirus: its
// bytes, their hash and size, and what its first bytes say it is. Infected
// names the antivirus signature of a refused file.
type Screened struct {
	Data        []byte
	SHA256      string
	Size        int64
	ContentType string
	Ext         string
	Infected    string
}

// Screen runs the first steps of the upload pipeline (RENT-BE-001 §8b) on a
// file: it streams to qkey under the quarantine prefix, capped at
// MaxUploadBytes and hashed while it streams; the antivirus scans it,
// failing closed (TypeScanUnavailable); an infected file returns
// TypeInfected with Infected set, for the caller to log and record; the type
// is then sniffed from the first bytes (TypeTypeNotAllowed for none of
// PDF, JPEG, PNG, CSV or OFX, or an empty file), and the clean file is read
// back and checked against its hash. The quarantined object is always
// deleted. What is done with the clean file is the caller's.
func Screen(ctx context.Context, store Store, scanner Scanner, qkey, name string, file io.Reader) (Screened, error) {
	if scanner == nil {
		return Screened{}, invariant.New(TypeScanUnavailable, "no scanner configured")
	}
	h := sha256.New()
	c := &counter{r: io.LimitReader(file, MaxUploadBytes+1), h: h}
	qversion, err := store.PutQuarantine(ctx, qkey, c)
	defer func() {
		// Deleting the quarantined object is best effort: the prefix holds no
		// lock, and a leftover is never referenced.
		if qversion != "" {
			if err := store.Delete(context.WithoutCancel(ctx), qkey, qversion); err != nil {
				slog.WarnContext(ctx, "quarantine delete failed", "key", qkey, "error", err)
			}
		}
	}()
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return Screened{}, invariant.New(TypeUploadTooLarge, "")
		}
		return Screened{}, err
	}
	if c.n > MaxUploadBytes {
		return Screened{}, invariant.New(TypeUploadTooLarge, fmt.Sprintf("more than %d bytes", MaxUploadBytes))
	}
	out := Screened{SHA256: hex.EncodeToString(h.Sum(nil)), Size: c.n}
	verdict, err := scanObject(ctx, store, scanner, qkey, qversion)
	if err != nil {
		slog.ErrorContext(ctx, "upload scan failed", "error", err)
		return out, invariant.New(TypeScanUnavailable, "")
	}
	if !verdict.Clean {
		out.Infected = verdict.Signature
		return out, invariant.New(TypeInfected, verdict.Signature)
	}
	// The type is checked after the scan, so that every infected file is
	// logged, whatever it claims to be.
	contentType, ext, ok := sniff(c.head, name)
	if !ok || c.n == 0 {
		return out, invariant.New(TypeTypeNotAllowed, http.DetectContentType(c.head))
	}
	out.ContentType, out.Ext = contentType, ext
	out.Data, err = readQuarantined(ctx, store, qkey, qversion, out.SHA256)
	return out, err
}

func scanObject(ctx context.Context, store Store, scanner Scanner, key, version string) (Verdict, error) {
	obj, err := store.Open(ctx, key, version)
	if err != nil {
		return Verdict{}, err
	}
	defer func() { _ = obj.Close() }()
	return scanner.Scan(ctx, obj)
}

// readQuarantined reads a scanned upload back from quarantine and checks it
// is the file that was hashed on the way in.
func readQuarantined(ctx context.Context, store Store, key, version, sum string) ([]byte, error) {
	obj, err := store.Open(ctx, key, version)
	if err != nil {
		return nil, err
	}
	defer func() { _ = obj.Close() }()
	data, err := io.ReadAll(io.LimitReader(obj, MaxUploadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("document: read %s: %w", key, err)
	}
	if SHA256(data) != sum {
		return nil, fmt.Errorf("%w: %s", ErrChecksum, key)
	}
	return data, nil
}
