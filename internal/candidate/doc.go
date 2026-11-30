// Package candidate keeps the files of the candidates to let an asset
// (RENT-SPEC-023 slice 2, Q-145): each file's people (applicants and
// guarantors), their declared monthly income and the documents the owner
// files for them, under the categories décret 2015-1437 allows. A file
// shows its completeness and the ratio of income to rent, never a verdict.
// Its documents are stored outside the archive's locks, so a file's personal
// data can be erased at the owner's request and on time.
package candidate
