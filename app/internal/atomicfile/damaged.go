package atomicfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

// PreserveDamaged copies the exact bytes of a file that could not be
// parsed to a sibling backup named "<path>.damaged-<yyyymmdd-hhmmss>"
// (with a numeric suffix if that name is taken), so that starting from
// defaults and later saving over the original cannot silently destroy
// whatever was still recoverable in it. The backup is created with
// O_EXCL and mode 0600: it never overwrites an earlier backup, and a
// settings file may hold private values such as a proxy URL or email
// terms. It returns the backup path.
func PreserveDamaged(path string, data []byte) (string, error) {
	base := path + ".damaged-" + time.Now().Format("20060102-150405")
	for i := 1; ; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if _, err := f.Write(data); err != nil {
			f.Close()
			os.Remove(name)
			return "", err
		}
		if err := f.Sync(); err != nil {
			f.Close()
			os.Remove(name)
			return "", err
		}
		if err := f.Close(); err != nil {
			os.Remove(name)
			return "", err
		}
		return name, nil
	}
}
