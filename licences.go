package main

import _ "embed"

//go:embed LICENSE
var ownLicence string

//go:embed assets/GO-LICENSE.txt
var goLicence string

//go:embed assets/MAKERS-LICENSE.txt
var makersLicence string

//go:embed assets/B612-LICENSE.txt
var fontLicence string

type licence struct {
	Name string `json:"name"`
	What string `json:"what"`
	Text string `json:"text"`
}

const notice = `LookyLook, a flight recorder for a Windows PC
Copyright (C) 2026 kaloboli

This program is free software: you can redistribute it and/or modify it under
the terms of the GNU General Public License as published by the Free Software
Foundation, either version 3 of the License, or (at your option) any later
version.

This program is distributed in the hope that it will be useful, but WITHOUT ANY
WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A
PARTICULAR PURPOSE. See the GNU General Public License for more details.

The source code is at https://github.com/kaloboli/lookylook

`

// licences are the terms of LookyLook and of everything inside the program file.
// Most of them ask to be shown wherever the program goes.
func licences() []licence {
	return []licence{
		{"LookyLook", "GNU General Public License, version 3 or later", notice + ownLicence},
		{"Go", "The language's own library, BSD", goLicence},
		{"Makers of devices", "The oui-data list, BSD", makersLicence},
		{"B612", "The typeface, SIL Open Font License", fontLicence},
	}
}
