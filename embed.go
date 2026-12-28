// Package lookylook holds the files that are built into the program.
package lookylook

import "embed"

//go:embed ui
var UI embed.FS

//go:embed assets/programs.txt
var Programs string

//go:embed assets/owners.txt
var Owners string

//go:embed assets/makers.gz
var Makers []byte

//go:embed assets/tray.png
var TrayPNG []byte

//go:embed LICENSE
var Licence string

//go:embed assets/GO-LICENSE.txt
var GoLicence string

//go:embed assets/MAKERS-LICENSE.txt
var MakersLicence string

//go:embed assets/B612-LICENSE.txt
var FontLicence string
