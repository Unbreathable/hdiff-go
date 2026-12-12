//go:build windows && amd64

package hdiff

import _ "embed"

//go:embed lib/libhdiff_shim_windows_amd64.dll
var embeddedLib []byte

const embeddedLibName = "libhdiff_shim_windows_amd64.dll"
