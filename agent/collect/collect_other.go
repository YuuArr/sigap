//go:build !windows

package collect

// Services and startup programs are Windows concepts; other systems are only
// used for development.
func services() map[string]string { return map[string]string{} }

func startupCount() int { return 0 }
