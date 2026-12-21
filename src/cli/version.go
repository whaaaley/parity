package cli

import (
	"cmp"
	"runtime/debug"
)

func version() string {
	var main debug.Module
	if info, ok := debug.ReadBuildInfo(); ok {
		main = info.Main
	}
	return cmp.Or(main.Version, "(devel)")
}
