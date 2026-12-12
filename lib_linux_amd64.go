//go:build linux && amd64

package hdiff

import _ "embed"

//go:embed lib/libhdiff_shim_linux_amd64.so
var embeddedLib []byte

const embeddedLibName = "libhdiff_shim_linux_amd64.so"
