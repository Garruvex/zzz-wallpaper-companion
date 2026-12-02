// Windows resources (icon, manifest, version info) from winres/winres.json. build.ps1 runs this
// with the app's version stamped in.
//go:generate go run github.com/tc-hib/go-winres@v0.3.3 make --in ../../winres/winres.json --out rsrc --arch amd64,arm64

package main

import "github.com/Garruvex/zzz-wallpaper-companion/internal/companion"

func main() {
	companion.Run()
}
