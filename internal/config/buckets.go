package config

// Bucket types.
const (
	BucketTypeNote = "note" // default: plain notes
	BucketTypeTask = "task" // completable tasks
)

// Bucket represents a top-level note category with optional sub-buckets.
type Bucket struct {
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	Type        string      `json:"type,omitempty"` // "note" (default) or "task"
	Keywords    []string    `json:"keywords"`
	SubBuckets  []SubBucket `json:"sub_buckets,omitempty"`
}

// IsTask returns true if this bucket holds completable tasks.
func (b Bucket) IsTask() bool {
	return b.Type == BucketTypeTask
}

// SubBucket represents a subdivision within a bucket.
type SubBucket struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Keywords    []string `json:"keywords"`
}
