package hdiff

import (
	"crypto/rand"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDiffAndPatch(t *testing.T) {
	oldData := make([]byte, 64<<10) // 64 KB
	_, err := rand.Read(oldData)
	require.NoError(t, err)

	newData := append([]byte(nil), oldData...)
	copy(newData[10000:10128], make([]byte, 128))
	newData = append(newData, []byte("trailing bytes")...)

	for _, tc := range []struct {
		name     string
		compress CompressType
	}{
		{"none", CompressNone},
		{"zlib", CompressZlib},
		{"zstd", CompressZstd},
	} {
		t.Run(tc.name, func(t *testing.T) {
			diff, err := Diff(oldData, newData, tc.compress)
			require.NoError(t, err)
			require.Less(t, len(diff), len(newData)/10)

			patched, err := Patch(oldData, diff, tc.compress)
			require.NoError(t, err)
			require.Equal(t, newData, patched)
		})
	}
}
