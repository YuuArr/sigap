// Package privacy removes what identifies a person from a heartbeat.
package privacy

import (
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/YuuArr/meja-bantu/agent/client"
)

const (
	userPlaceholder = "<user>"
	// Shorter names would match inside ordinary text.
	minUserLen = 3
)

// The folder below any of these is named after a person.
var profilePath = regexp.MustCompile(`(?i)([\\/](?:Users|home|Documents and Settings)[\\/]+)[^\\/"]+`)

// Scrub returns a copy of hb with the host name replaced by alias, and user
// names and profile folders replaced by a placeholder. The LAN address stays:
// it is needed for troubleshooting.
func Scrub(hb client.Heartbeat, alias string) client.Heartbeat {
	host := wordPattern(hb.Hostname, 2)
	user := wordPattern(currentUser(), minUserLen)
	clean := func(s string) string {
		s = profilePath.ReplaceAllString(s, "${1}"+userPlaceholder)
		if host != nil {
			s = host.ReplaceAllLiteralString(s, alias)
		}
		if user != nil {
			s = user.ReplaceAllLiteralString(s, userPlaceholder)
		}
		return s
	}

	out := hb
	out.Hostname = alias
	out.OSVersion = clean(hb.OSVersion)
	out.Disks = slices.Clone(hb.Disks)
	for i, d := range out.Disks {
		out.Disks[i].Mount = clean(d.Mount)
	}
	out.Services = maps.Clone(hb.Services)
	for name, state := range out.Services {
		out.Services[name] = clean(state)
	}
	return out
}

// currentUser is empty for service and system accounts, whose names identify
// nobody.
func currentUser() string {
	name := os.Getenv("USERNAME")
	if name == "" {
		name = os.Getenv("USER")
	}
	if strings.EqualFold(name, "system") || name == "root" || strings.HasSuffix(name, "$") {
		return ""
	}
	return name
}

func wordPattern(word string, minLen int) *regexp.Regexp {
	if len(word) < minLen {
		return nil
	}
	return regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(word) + `\b`)
}
