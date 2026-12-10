package legacycontract

import "errors"

// ErrNotFound is returned when a requested row does not exist.
var ErrNotFound = errors.New("store: not found")

// ErrVersionConflict reports a conditional update whose expected version
// no longer matches the stored row.
var ErrVersionConflict = errors.New("store: version conflict")
