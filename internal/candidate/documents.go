package candidate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ovander/tenure-api/internal/audit"
	"github.com/ovander/tenure-api/internal/auth"
	"github.com/ovander/tenure-api/internal/document"
	"github.com/ovander/tenure-api/internal/invariant"
	"github.com/ovander/tenure-api/internal/inventory"
)

// Prefix is where a candidate's documents live in the bucket, under the
// owner's id: <owner>/candidates/<candidate>/<document>.<ext>. Nothing
// under it is ever locked, so every version can be deleted (Q-145).
const Prefix = "candidates/"

func objectKey(owner, candidate, doc uuid.UUID, ext string) string {
	return owner.String() + "/" + Prefix + candidate.String() + "/" + doc.String() + ext
}

// DocumentInput is a document filed for a person: its category among
// candidate.documents, and the file.
type DocumentInput struct {
	Category string
	Name     string
	File     io.Reader
}

// clean turns a screened upload into what is stored: a PDF as it is, an
// image decoded, turned upright, stripped of every metadata and re-encoded
// as JPEG (the inventory photo pipeline). Anything else is refused.
func clean(scr document.Screened) (data []byte, contentType, ext string, err error) {
	switch scr.ContentType {
	case "application/pdf":
		return scr.Data, scr.ContentType, ".pdf", nil
	case "image/jpeg", "image/png":
		out, _, _, err := inventory.CleanPhoto(scr.Data)
		if errors.Is(err, inventory.ErrNotPhoto) {
			return nil, "", "", invariant.New(TypeDocumentType, "image not decodable within the limits")
		}
		return out, "image/jpeg", ".jpg", err
	}
	return nil, "", "", invariant.New(TypeDocumentType, scr.ContentType)
}

// AddDocument files a document for a person of an open file (Q-145): the
// upload pipeline's quarantine and antivirus, failing closed, then a PDF,
// JPEG or PNG only, an image stripped of its metadata; it is stored under
// Prefix without any lock, outside the archive. An infected file is
// recorded as candidate.document.reject with ids and the signature only.
func (s Service) AddDocument(ctx context.Context, p *auth.Principal, requestID string, personID uuid.UUID, in DocumentInput) (View, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return View{}, err
	}
	in.Category = strings.TrimSpace(in.Category)
	// Fail fast, before the upload is streamed: the person, an open file
	// and a known category.
	var candidateID uuid.UUID
	if err := s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		person, err := s.Repo.Person(ctx, personID)
		if err != nil {
			return err
		}
		candidateID = person.CandidateID
		if _, err := s.openFile(ctx, candidateID); err != nil {
			return err
		}
		return s.checkCategory(ctx, in.Category)
	}); err != nil {
		return View{}, err
	}
	id := s.NewID()
	scr, err := document.Screen(ctx, s.Store, s.Scanner, document.QuarantinePrefix+sc.OwnerID.String()+"/"+id.String(), in.Name, in.File)
	if scr.Infected != "" {
		slog.WarnContext(ctx, "candidate document rejected by antivirus", "owner_id", sc.OwnerID, "sub", p.Sub,
			"signature", scr.Infected, "size", scr.Size, "request_id", requestID)
		if err := s.DB.InScope(ctx, sc, func(ctx context.Context) error {
			return audit.Record(ctx, "candidate.document.reject", audit.Entity{Type: "candidate", ID: candidateID.String()}, nil,
				map[string]any{"person_id": personID, "category": in.Category, "size_bytes": scr.Size, "signature": scr.Infected})
		}); err != nil {
			return View{}, err
		}
	}
	if err != nil {
		if e := (*invariant.Error)(nil); errors.As(err, &e) && e.Type == document.TypeTypeNotAllowed {
			return View{}, invariant.New(TypeDocumentType, e.Detail)
		}
		return View{}, err
	}
	data, contentType, ext, err := clean(scr)
	if err != nil {
		return View{}, err
	}
	key := objectKey(sc.OwnerID, candidateID, id, ext)
	version, err := s.Store.PutUnlocked(ctx, key, contentType, bytes.NewReader(data))
	if err != nil {
		return View{}, err
	}
	var out View
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		// The file may have been decided or erased, or the person removed,
		// while the upload streamed.
		person, err := s.Repo.Person(ctx, personID)
		if err != nil {
			return err
		}
		if _, err := s.openFile(ctx, person.CandidateID); err != nil {
			return err
		}
		now := s.now()
		r := documentRow{ID: id, OwnerID: sc.OwnerID, CandidateID: person.CandidateID, PersonID: personID, Category: in.Category,
			ObjectKey: key, ObjectVersion: version, SHA256: document.SHA256(data), SizeBytes: int64(len(data)),
			ContentType: contentType, CreatedAt: now, CreatedBy: p.Sub}
		if err := s.Repo.InsertDocument(ctx, r); err != nil {
			return err
		}
		if err := s.Repo.Touch(ctx, person.CandidateID, now, p.Sub); err != nil {
			return err
		}
		if out, err = s.file(ctx, person.CandidateID); err != nil {
			return err
		}
		return audit.Record(ctx, "candidate.document.add", audit.Entity{Type: "candidate", ID: person.CandidateID.String()}, nil,
			map[string]any{"document_id": id, "person_id": personID, "category": in.Category, "content_type": contentType, "size_bytes": r.SizeBytes})
	})
	if err != nil {
		// The stored object is referenced by nothing: delete it now.
		if derr := s.deleteObjects(context.WithoutCancel(ctx), []documentRow{{ObjectKey: key, ObjectVersion: version}}); derr != nil {
			slog.WarnContext(ctx, "candidate document left unreferenced", "key", key, "error", derr)
		}
		return View{}, err
	}
	return out, nil
}

func (s Service) checkCategory(ctx context.Context, code string) error {
	ps, err := s.Params.Load(ctx)
	if err != nil {
		return err
	}
	rules, err := ps.CandidateDocuments(s.today())
	if err != nil {
		return err
	}
	if _, ok := rules.Category(code); !ok {
		return invariant.New(TypeCategoryUnknown, code)
	}
	return nil
}

// deleteObjects deletes every version of the documents' objects, reporting
// the first failure; best effort when the caller ignores it.
func (s Service) deleteObjects(ctx context.Context, docs []documentRow) error {
	var first error
	for _, d := range docs {
		versions := map[string]bool{d.ObjectVersion: true}
		listed, err := s.Store.Versions(ctx, d.ObjectKey)
		if err != nil {
			first = errors.Join(first, err)
		}
		for _, v := range listed {
			if v.Key == d.ObjectKey {
				versions[v.VersionID] = true
			}
		}
		for v := range versions {
			if err := s.Store.Delete(ctx, d.ObjectKey, v); err != nil {
				slog.WarnContext(ctx, "candidate object delete failed", "key", d.ObjectKey, "error", err)
				first = errors.Join(first, fmt.Errorf("candidate: delete %s: %w", d.ObjectKey, err))
			}
		}
	}
	return first
}

// RemoveDocument deletes a document of an open file: its object, every
// version, then its row.
func (s Service) RemoveDocument(ctx context.Context, p *auth.Principal, requestID string, id uuid.UUID) (View, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return View{}, err
	}
	var out View
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		d, err := s.Repo.Document(ctx, id)
		if err != nil {
			return err
		}
		if _, err := s.openFile(ctx, d.CandidateID); err != nil {
			return err
		}
		// The object goes first: a failure leaves the row, and a retry
		// deletes what remains.
		if err := s.deleteObjects(ctx, []documentRow{d}); err != nil {
			return err
		}
		if err := s.Repo.DeleteDocuments(ctx, []uuid.UUID{id}); err != nil {
			return err
		}
		now := s.now()
		if err := s.Repo.Touch(ctx, d.CandidateID, now, p.Sub); err != nil {
			return err
		}
		if out, err = s.file(ctx, d.CandidateID); err != nil {
			return err
		}
		return audit.Record(ctx, "candidate.document.remove", audit.Entity{Type: "candidate", ID: d.CandidateID.String()},
			map[string]any{"document_id": id, "person_id": d.PersonID, "category": d.Category}, nil)
	})
	return out, err
}

// RemovePerson deletes a person of an open file with their documents.
func (s Service) RemovePerson(ctx context.Context, p *auth.Principal, requestID string, id uuid.UUID) (View, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return View{}, err
	}
	var out View
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		person, err := s.Repo.Person(ctx, id)
		if err != nil {
			return err
		}
		if _, err := s.openFile(ctx, person.CandidateID); err != nil {
			return err
		}
		docs, err := s.Repo.Documents(ctx, []uuid.UUID{person.CandidateID})
		if err != nil {
			return err
		}
		var mine []documentRow
		var ids []uuid.UUID
		for _, d := range docs {
			if d.PersonID == id {
				mine, ids = append(mine, d), append(ids, d.ID)
			}
		}
		if err := s.deleteObjects(ctx, mine); err != nil {
			return err
		}
		if err := s.Repo.DeleteDocuments(ctx, ids); err != nil {
			return err
		}
		if err := s.Repo.DeletePeople(ctx, person.CandidateID, &id); err != nil {
			return err
		}
		if err := s.Repo.Touch(ctx, person.CandidateID, s.now(), p.Sub); err != nil {
			return err
		}
		if out, err = s.file(ctx, person.CandidateID); err != nil {
			return err
		}
		return audit.Record(ctx, "candidate.person.remove", audit.Entity{Type: "candidate", ID: person.CandidateID.String()},
			map[string]any{"person_id": id, "role": person.Role, "documents": len(ids)}, nil)
	})
	return out, err
}

// Erase erases a file at once, at the owner's request (Q-145): its
// documents' objects, every version, then its documents, people and label;
// the row stays as a dated trace, state deleted. A file already erased is
// returned as it is.
func (s Service) Erase(ctx context.Context, p *auth.Principal, requestID string, id uuid.UUID) error {
	sc, err := scoped(p, requestID)
	if err != nil {
		return err
	}
	return s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		_, err := s.eraseInTx(ctx, id, p.Sub, "candidate.erase")
		return err
	})
}

// eraseInTx erases a file inside the caller's transaction, recording action
// (candidate.erase at the owner's request, candidate.purge on time): the
// objects of its documents first, every version, then its documents, people,
// label and rent. An open file becomes deleted; a decided one keeps its
// decision as its dated trace. It reports whether anything was erased.
func (s Service) eraseInTx(ctx context.Context, id uuid.UUID, by, action string) (bool, error) {
	before, err := s.Repo.File(ctx, id, true)
	if err != nil {
		return false, err
	}
	if before.PurgedAt != nil {
		return false, nil
	}
	docs, err := s.Repo.Documents(ctx, []uuid.UUID{id})
	if err != nil {
		return false, err
	}
	if err := s.deleteObjects(ctx, docs); err != nil {
		return false, err
	}
	ids := make([]uuid.UUID, 0, len(docs))
	for _, d := range docs {
		ids = append(ids, d.ID)
	}
	if err := s.Repo.DeleteDocuments(ctx, ids); err != nil {
		return false, err
	}
	if err := s.Repo.DeletePeople(ctx, id, nil); err != nil {
		return false, err
	}
	state := before.State
	if state == StateOpen {
		state = StateDeleted
	}
	if err := s.Repo.Erase(ctx, id, state, s.now(), by); err != nil {
		return false, err
	}
	after := before
	after.State, after.Version = state, before.Version+1
	return true, audit.Record(ctx, action, audit.Entity{Type: "candidate", ID: id.String()}, trace(before),
		map[string]any{"asset_id": after.AssetID, "listing_id": after.ListingID, "state": after.State, "version": after.Version,
			"documents": len(ids)})
}

// DocumentContent returns a 10-minute link to a document, as an attachment,
// and records the link as an audit event, as a document download is
// (RENT-BE-001 §8b).
func (s Service) DocumentContent(ctx context.Context, p *auth.Principal, requestID string, id uuid.UUID) (document.Link, error) {
	sc, err := scoped(p, requestID)
	if err != nil {
		return document.Link{}, err
	}
	var out document.Link
	err = s.DB.InScope(ctx, sc, func(ctx context.Context) error {
		d, err := s.Repo.Document(ctx, id)
		if err != nil {
			return err
		}
		u, err := s.Store.PresignGet(ctx, d.ObjectKey, d.ObjectVersion, document.SignedURLTTL, url.Values{
			"response-content-disposition": {"attachment"},
			"response-content-type":        {d.ContentType},
			"x-tenure-sub":                 {p.Sub},
			"x-tenure-candidate-document":  {d.ID.String()},
		})
		if err != nil {
			return err
		}
		out = document.Link{URL: u.String(), ExpiresAt: s.Now().UTC().Add(document.SignedURLTTL).Truncate(time.Second)}
		return audit.Record(ctx, "candidate.document.view", audit.Entity{Type: "candidate", ID: d.CandidateID.String()}, nil,
			map[string]any{"document_id": d.ID, "expires_at": out.ExpiresAt})
	})
	return out, err
}
