package debuglog

import "os"

// EnvVar is the environment variable which turns the hot-path logging on.
const EnvVar = "SDMM_DEBUG_LOG"

var Enabled = envEnabled()

func envEnabled() bool {
	switch os.Getenv(EnvVar) {
	case "", "0", "false", "off":
		return false
	default:
		return true
	}
}
