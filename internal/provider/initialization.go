package provider

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

var loginName = regexp.MustCompile("^[a-z][a-z0-9_-]{0,30}$")
var packageName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9.+_-]{0,127}$")

type guestLogin struct {
	Name   string   `json:"name"`
	Locked bool     `json:"lock_passwd"`
	Keys   []string `json:"ssh_authorized_keys"`
}

type cloudConfig struct {
	DisableRoot  bool         `json:"disable_root"`
	PasswordAuth bool         `json:"ssh_pwauth"`
	Keys         []string     `json:"ssh_authorized_keys,omitempty"`
	Users        []guestLogin `json:"users,omitempty"`
	Packages     []string     `json:"packages,omitempty"`
	Commands     [][]string   `json:"runcmd,omitempty"`
}

func (s seed) validate() error {
	if !s.User.IsNull() && (!loginName.MatchString(s.User.ValueString()) || s.User.ValueString() == "root" || s.User.ValueString() == "default") {
		return errors.New("use a non-root Linux login name or omit username")
	}
	if s.Packages != nil && (len(s.Packages) == 0 || len(s.Packages) > 64) {
		return errors.New("provide 1 to 64 package names or omit packages")
	}
	seen := map[string]bool{}
	for _, pkg := range s.Packages {
		if !packageName.MatchString(pkg) || seen[pkg] {
			return errors.New("provide unique package names without options, paths or URLs")
		}
		seen[pkg] = true
	}
	script := s.Script.ValueString()
	if !s.Script.IsNull() && (strings.TrimSpace(script) == "" || len(script) > 16384 || strings.ContainsAny(script, "\x00\r") || !utf8.ValidString(script)) {
		return errors.New("startup_script must be nonempty UTF-8 shell text with LF endings up to 16 KiB")
	}
	return nil
}

func (s seed) userData() (string, error) {
	// Preserve the exact alpha.1 document for ownership checks and imports.
	if s.User.IsNull() && s.Packages == nil && s.Script.IsNull() {
		return keyPrefix + s.Key + "\n", nil
	}
	c := cloudConfig{DisableRoot: true, Packages: s.Packages}
	if s.User.IsNull() {
		c.Keys = []string{s.Key}
	} else {
		c.Users = []guestLogin{{Name: s.User.ValueString(), Locked: true, Keys: []string{s.Key}}}
	}
	if !s.Script.IsNull() {
		c.Commands = [][]string{{"/bin/sh", "-c", s.Script.ValueString()}}
	}
	// JSON is a YAML subset. Keep scripts as data inside one argv element.
	data, err := json.Marshal(c)
	if err != nil {
		return "", errors.New("cannot encode guest initialization")
	}
	return "#cloud-config\n" + string(data) + "\n", nil
}

// recover verifies the complete regenerated Talos document before adopting this seed.
func decodeSeed(data string) (seed, error) {
	if strings.HasPrefix(data, keyPrefix) {
		return seed{Key: strings.TrimSuffix(strings.TrimPrefix(data, keyPrefix), "\n")}, nil
	}
	var c cloudConfig
	if len(data) > 128*1024 || json.Unmarshal([]byte(strings.TrimPrefix(data, "#cloud-config\n")), &c) != nil {
		return seed{}, errOwnership
	}
	s := seed{Packages: c.Packages}
	switch {
	case len(c.Keys) == 1 && len(c.Users) == 0:
		s.Key = c.Keys[0]
	case len(c.Users) == 1 && len(c.Keys) == 0 && len(c.Users[0].Keys) == 1:
		s.Key = c.Users[0].Keys[0]
		s.User = types.StringValue(c.Users[0].Name)
	default:
		return seed{}, errOwnership
	}
	if len(c.Commands) > 0 {
		if len(c.Commands) != 1 || len(c.Commands[0]) != 3 {
			return seed{}, errOwnership
		}
		s.Script = types.StringValue(c.Commands[0][2])
	}
	return s, nil
}
