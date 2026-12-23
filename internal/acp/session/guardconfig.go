package session

import (
	"time"

	"github.com/wmentor/go-magnetar/internal/config"
)

// sessionGuardConfig is a minimal plugin.Config used to construct the
// per-session security.FileGuard. It enables the guard with a single rule:
// the session cwd (resolved from "." by NewFileGuard) with "rw" access.
// Since FileGuard denies every path that matches no rule, this confines all
// agent filesystem access for the session to the cwd.
//
// It intentionally mirrors acp.sessionGuardConfig (internal/acp/guardconfig.go),
// which builds the protocol-layer fs/* guard for the same cwd: both guards
// must enforce identical rules. The types cannot be shared directly because
// the session package imports acp; keep the two definitions in sync.
type sessionGuardConfig struct{}

func (sessionGuardConfig) Bool(key string) bool { return key == "guard.enable" }

func (sessionGuardConfig) Map(key string) map[string]string {
	if key == "guard.directories" {
		// "." is resolved to the guard's workDir (the session cwd).
		return map[string]string{".": "rw"}
	}

	return nil
}

func (sessionGuardConfig) Copy() *config.Config                      { return nil }
func (sessionGuardConfig) Float64(string) float64                    { return 0 }
func (sessionGuardConfig) Int(string) int                            { return 0 }
func (sessionGuardConfig) Duration(string) time.Duration             { return 0 }
func (sessionGuardConfig) Profile() string                           { return "" }
func (sessionGuardConfig) ProfileParamBool(string) bool              { return false }
func (sessionGuardConfig) ProfileParamFloat64(string) float64        { return 0 }
func (sessionGuardConfig) ProfileParamInt(string) int                { return 0 }
func (sessionGuardConfig) ProfileParamString(string) string          { return "" }
func (sessionGuardConfig) ProfileParamDuration(string) time.Duration { return 0 }
func (sessionGuardConfig) Profiles() []string                        { return nil }
func (sessionGuardConfig) SetProfile(string) error                   { return nil }
func (sessionGuardConfig) String(string) string                      { return "" }
func (sessionGuardConfig) Strings(string) []string                   { return nil }
