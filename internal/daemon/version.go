package daemon

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"sync"
)

const (
	versionHeader  = "Stile-Version"
	versionLength  = 12
	unknownVersion = "unknown"
)

var (
	versionOnce  sync.Once
	versionValue string
)

func Version() string {
	versionOnce.Do(func() {
		versionValue = hashExecutable()
	})
	return versionValue
}

func hashExecutable() string {
	executable, err := os.Executable()
	if err != nil {
		return unknownVersion
	}
	file, err := os.Open(executable)
	if err != nil {
		return unknownVersion
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return unknownVersion
	}
	return hex.EncodeToString(hash.Sum(nil))[:versionLength]
}
