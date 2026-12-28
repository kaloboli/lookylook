//go:build !windows

package claude

// KeySealer is missing here: the demo keeps a key in memory only.
var KeySealer Sealer
