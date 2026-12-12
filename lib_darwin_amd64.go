//go:build darwin && amd64

package hdiff

import _ "embed"

//go:embed lib/libhdiff_shim_darwin_amd64.dylib
var embeddedLib []byte

const embeddedLibName = "libhdiff_shim_darwin_amd64.dylib"
