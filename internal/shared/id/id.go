// Package id defines typed integer IDs used across modules.
// Using named types catches accidental cross-domain assignment at compile time.
package id

type PartnerID int64
type UserID int64
type GroupID int64
type SessionID []byte // opaque 32 random bytes
