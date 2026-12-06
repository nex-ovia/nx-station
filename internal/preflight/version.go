package preflight

import (
	"fmt"
	"regexp"
	"strconv"
)

// Version is a dotted numeric version such as 2.1.337.
type Version struct{ Major, Minor, Patch int }

// versionRE matches N.N or N.N.N anywhere in a string.
var versionRE = regexp.MustCompile(`(\d+)\.(\d+)(?:\.(\d+))?`)

// ParseVersion finds the first N.N or N.N.N number in s, so "2.1.337 (Claude Code)"
// and "tmux 3.6b" both parse. A trailing letter suffix is ignored. It returns an
// error when s holds no version number.
func ParseVersion(s string) (Version, error) {
	m := versionRE.FindStringSubmatch(s)
	if m == nil {
		return Version{}, fmt.Errorf("no version number in %q", s)
	}
	var nums [3]int
	for i := 1; i <= 3; i++ {
		if m[i] == "" {
			continue
		}
		n, err := strconv.Atoi(m[i])
		if err != nil {
			return Version{}, fmt.Errorf("version component %q out of range", m[i])
		}
		nums[i-1] = n
	}
	return Version{nums[0], nums[1], nums[2]}, nil
}

// Less reports whether v sorts before o, comparing major, then minor, then patch.
func (v Version) Less(o Version) bool {
	if v.Major != o.Major {
		return v.Major < o.Major
	}
	if v.Minor != o.Minor {
		return v.Minor < o.Minor
	}
	return v.Patch < o.Patch
}

// String formats v as major.minor.patch.
func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}
