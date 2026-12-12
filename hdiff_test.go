package hdiff

import (
	"bytes"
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

func TestDiffStreamAndPatchStream(t *testing.T) {
	oldData := make([]byte, 256<<10) // 256 KB
	_, err := rand.Read(oldData)
	require.NoError(t, err)

	newData := append([]byte(nil), oldData...)
	copy(newData[50000:50256], make([]byte, 256))
	newData = append(newData, []byte("streamed trailing bytes")...)

	for _, tc := range []struct {
		name     string
		compress CompressType
	}{
		{"none", CompressNone},
		{"zlib", CompressZlib},
		{"zstd", CompressZstd},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var diffBuf bytes.Buffer
			err := DiffStream(
				bytes.NewReader(oldData), int64(len(oldData)),
				bytes.NewReader(newData), int64(len(newData)),
				&diffBuf, tc.compress,
			)
			require.NoError(t, err)
			require.Less(t, diffBuf.Len(), len(newData)/10)

			var patchedBuf bytes.Buffer
			err = PatchStream(
				bytes.NewReader(oldData), int64(len(oldData)),
				bytes.NewReader(diffBuf.Bytes()), int64(diffBuf.Len()),
				&patchedBuf, tc.compress,
			)
			require.NoError(t, err)
			require.Equal(t, newData, patchedBuf.Bytes())
		})
	}
}
