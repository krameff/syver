package syver

import (
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"github.com/hashicorp/logutils"
	"github.com/krameff/syver/util"
)

// logLevels are the levels --log-level accepts, lowest first. The flag's
// Validator and setLogLevelTo both read this list.
var logLevels = []logutils.LogLevel{"TRACE", "DEBUG", "INFO", "WARN", "ERROR"}

// ValidateLogLevel rejects a --log-level that is not one of logLevels. Case
// does not matter: setLogLevelTo upper-cases the value before matching it. It
// is the flag's Validator on the root command and on serve.
func ValidateLogLevel(level string) error {
	for _, lvl := range logLevels {
		if strings.EqualFold(string(lvl), level) {
			return nil
		}
	}
	names := make([]string, len(logLevels))
	for i, lvl := range logLevels {
		names[i] = string(lvl)
	}
	return fmt.Errorf("unsupported log level %q; valid levels, in any case: %s", level, strings.Join(names, ", "))
}

func setLogLevel(c *util.Config) error {
	return setLogLevelTo(c, os.Stderr)
}

// setLogLevelTo is setLogLevel with the destination exposed, so a test can put
// the real level filter between the logger and a buffer instead of bypassing
// it with log.SetOutput.
func setLogLevelTo(c *util.Config, w io.Writer) error {
	filter := &logutils.LevelFilter{
		Levels:   logLevels,
		MinLevel: logutils.LogLevel("INFO"),
		Writer:   w,
	}
	log.SetFlags(0) // Turn off standard timestamp flags
	log.SetOutput(&timestampedWriter{filter})
	for _, lvl := range filter.Levels {
		cLvl := strings.ToUpper(c.LogLevel)
		if string(lvl) == cLvl {
			filter.MinLevel = lvl
			log.Printf("[DEBUG] Setting log level to %v", cLvl)
			return nil
		}
	}
	return fmt.Errorf("unsupported log level: %s", c.LogLevel)
}

type timestampedWriter struct {
	wrappedWriter io.Writer
}

func (t *timestampedWriter) Write(b []byte) (int, error) {
	timestamp := time.Now().UTC().Format(time.RFC3339)
	return fmt.Fprintf(t.wrappedWriter, "%s %s", timestamp, b)
}
