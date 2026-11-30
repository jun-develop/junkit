package migrate

import (
	"time"
)

// Record represents the status of a migration file.
type Record struct {
	// Version is the numeric sequence prefix of the migration (e.g. 1 for 000001).
	Version int64 `json:"version"`

	// Name is the base migration name without extension (e.g. "000001_access").
	Name string `json:"name"`

	// Batch is the batch run number this migration was executed in (0 if pending).
	Batch int `json:"batch"`

	// AppliedAt is when this migration was executed (nil if pending).
	AppliedAt *time.Time `json:"applied_at,omitempty"`

	// Status indicates whether this migration has been applied ("Applied" or "Pending").
	Status string `json:"status"`
}

// migrationFile describes a discovered migration pair on the filesystem.
type migrationFile struct {
	version  int64
	name     string
	upPath   string
	downPath string
}
