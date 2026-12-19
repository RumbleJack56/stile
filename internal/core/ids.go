package core

import (
	crand "crypto/rand"
	"fmt"
	"sync"
	"time"

	"github.com/oklog/ulid/v2"
)

var (
	idMu      sync.Mutex
	idEntropy = ulid.Monotonic(crand.Reader, 0)
)

var validPrefixes = map[string]bool{
	"s_":   true,
	"st_":  true,
	"rev_": true,
	"h_":   true,
	"th_":  true,
	"rv_":  true,
	"it_":  true,
	"dr_":  true,
	"cp_":  true,
	"rc_":  true,
	"ck_":  true,
}

// NewULID returns a bare monotonic ULID string.
func NewULID() string {
	idMu.Lock()
	defer idMu.Unlock()
	return ulid.MustNew(ulid.Timestamp(time.Now()), idEntropy).String()
}

// NewID returns a prefixed ULID string. Unknown prefixes panic.
func NewID(prefix string) string {
	if !validPrefixes[prefix] {
		panic(fmt.Sprintf("core.NewID: unknown prefix %q", prefix))
	}
	return prefix + NewULID()
}
