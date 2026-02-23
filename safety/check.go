package safety

import (
	"regexp"
	"strings"
)

var dangerousPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\brm\s+(-[a-zA-Z]*f[a-zA-Z]*\s+|--force\s+)?((-[a-zA-Z]*r[a-zA-Z]*|--recursive)\s+)?/\s*$`),
	regexp.MustCompile(`\brm\s+(-[a-zA-Z]*r[a-zA-Z]*\s+|--recursive\s+)?((-[a-zA-Z]*f[a-zA-Z]*|--force)\s+)?/\s*$`),
	regexp.MustCompile(`\brm\s+-[a-zA-Z]*rf[a-zA-Z]*\s`),
	regexp.MustCompile(`\brm\s+-[a-zA-Z]*fr[a-zA-Z]*\s`),
	regexp.MustCompile(`\bmkfs\b`),
	regexp.MustCompile(`\bdd\b.*\bof=/dev/`),
	regexp.MustCompile(`\b:\(\)\{.*\};\s*:`),                      // fork bomb
	regexp.MustCompile(`>\s*/dev/sda`),                             // write to disk
	regexp.MustCompile(`\bchmod\s+(-[a-zA-Z]*\s+)*777\s+/`),      // chmod 777 /
	regexp.MustCompile(`\bchown\s+(-[a-zA-Z]*\s+)*root\b.*\s+/`), // chown root /
	regexp.MustCompile(`\bcurl\b.*\|\s*(sudo\s+)?(ba)?sh`),        // curl | sh
	regexp.MustCompile(`\bwget\b.*\|\s*(sudo\s+)?(ba)?sh`),        // wget | sh
}

var dangerousSubstrings = []string{
	"rm -rf /",
	"rm -fr /",
	"> /dev/sda",
	"> /dev/nvme",
	":(){ :|:& };:",
}

// Check returns a warning message if the command looks dangerous, or empty string if safe.
func Check(cmd string) string {
	cmd = strings.TrimSpace(cmd)

	for _, substr := range dangerousSubstrings {
		if strings.Contains(cmd, substr) {
			return "This command looks dangerous: " + substr
		}
	}

	for _, pat := range dangerousPatterns {
		if pat.MatchString(cmd) {
			return "This command matches a dangerous pattern and could cause damage"
		}
	}

	return ""
}
