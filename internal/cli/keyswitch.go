package cli

import (
	"context"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// keySwitch is the unfinished `cadenza key`, which lets a program use a key
// the agent never gets. It is a command only while this computer and the
// server both have it on.
type keySwitch struct {
	// on is set once both said yes; calls about keys are found only then.
	on bool
	// run is the command; nil refuses.
	run func(ctx context.Context, args []string) error
}

// keyCommand runs `cadenza key`, or says done is false: args is something
// else, or key is as unknown here as any other word.
func (a *App) keyCommand(ctx context.Context, args []string) (code int, done bool) {
	help := args[0] == "help"
	if help {
		args = globalsLast(args[1:])
	}
	if len(args) == 0 || args[0] != "key" || !a.agentKeysOn(ctx, args[1:]) {
		return 0, false
	}
	args, asked := takeJSONFlag(args)
	a.JSON = a.JSON || asked || a.wantsJSON("key")
	run := a.keys.run
	if run == nil {
		run = func(context.Context, []string) error { return kernel.Unavailable("cadenza key is not finished yet") }
	}
	if args = args[1:]; help {
		args = []string{"--help"} // whatever follows, it is not to be done
	}
	return a.exitCode(run(ctx, args)), true
}

// agentKeysOn reports whether this computer and the server the arguments mean
// both have keys for agents on. It asks the server afresh, and only when it is
// on here and the server is reached over HTTPS.
func (a *App) agentKeysOn(ctx context.Context, args []string) bool {
	a.keys.on = false // an earlier yes was for another command, and maybe another server
	if a.Getenv("CADENZA_AGENT_KEYS") != "on" {
		return false
	}
	cfg, _, err := a.loadConfig(serverFlag(args))
	if err != nil || !keywire.CanonicalHTTPS(cfg.Server) {
		return false
	}
	var v spec.Version
	if a.do(ctx, cfg.Server, "version", nil, nil, "", nil, &v) != nil {
		return false
	}
	a.keys.on = slices.Contains(v.Features, spec.FeatureAgentKeys)
	return a.keys.on
}

// serverFlag is the value of --server in args, before any "--".
func serverFlag(args []string) string {
	for i, arg := range args {
		if arg == "--" {
			break
		}
		name, value, hasValue := splitFlag(arg)
		if !strings.HasPrefix(arg, "--") || name != "server" {
			continue
		}
		if !hasValue && i+1 < len(args) {
			value = args[i+1]
		}
		return value
	}
	return ""
}

// endpoint finds a call by name; one about keys only once they are on.
func (a *App) endpoint(name string) (spec.Endpoint, bool) {
	if e, ok := spec.Lookup(name); ok || !a.keys.on {
		return e, ok
	}
	return spec.LookupKey(name)
}
