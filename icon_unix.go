//go:build !windows

package main

import _ "embed"

//go:embed ui/icon.png
var iconPNG []byte
