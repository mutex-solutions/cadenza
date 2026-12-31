package cli

import (
	"context"
	"crypto/tls"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/caller"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/memory"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// keySwitch is `cadenza key`, which lets a program use a key the agent is
// never given. It is a command only where the server has it on, and this
// computer doesn't have it off.
type keySwitch struct {
	// on is set once the server said yes; calls about keys are found only then.
	on bool
	// above is what stood above `key ask` when it began.
	above caller.Above
	// run stands in for cmdKey in tests.
	run func(ctx context.Context, args []string) error
}

// keyCommand runs `cadenza key`, or says done is false: args is something
// else, or key is as unknown here as any other word.
func (a *App) keyCommand(ctx context.Context, args []string) (code int, done bool) {
	if len(args) == 2 && args[0] == "key" && args[1] == launch.EnterArg {
		launch.Enter() // comes back only if no helper started this
	}
	help := args[0] == "help"
	if help {
		args = globalsLast(args[1:])
	}
	if len(args) == 0 || args[0] != "key" {
		return 0, false
	}
	defer func() { a.keys.above.Close(); a.keys.above = caller.Above{} }()
	on, err := a.agentKeysOn(ctx, args[1:])
	if err != nil {
		return a.exitCode(err), true
	}
	if !on {
		return 0, false
	}
	args, asked := takeJSONFlag(args)
	a.JSON = a.JSON || asked || a.wantsJSON("key")
	run := a.keys.run
	if run == nil {
		run = a.cmdKey
	}
	if args = args[1:]; help {
		args = []string{"--help"} // whatever follows, it is not to be done
	}
	return a.exitCode(run(ctx, args)), true
}

// keysOffHere reads this computer's switch. Unset it leaves the word to the
// server. A word that isn't known is an error: whoever wrote it may have meant off.
func keysOffHere(set string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(set)) {
	case "off", "0", "false", "no":
		return true, nil
	case "", "on", "1", "true", "yes":
		return false, nil
	}
	return false, kernel.Invalid("CADENZA_AGENT_KEYS is %q on this computer, which is neither on nor off", set).
		WithFix("set it to on or off, or leave it unset; until then no key is asked for here")
}

// agentKeysOn reports whether the server the arguments mean has keys for agents
// on. It asks the server afresh, and only when they aren't off here and the
// server is reached over HTTPS. A server that gives no answer,
// or whose certificate isn't trusted, is an error: nobody can say then.
func (a *App) agentKeysOn(ctx context.Context, args []string) (bool, error) {
	a.keys.on = false // an earlier yes was for another command, and maybe another server
	if off, err := keysOffHere(a.Getenv("CADENZA_AGENT_KEYS")); off || err != nil {
		return false, err
	}
	// Before anything secret is read, also in the helper, which starts here
	// too. Where it isn't possible, the command itself says so and refuses.
	_ = memory.Harden()
	if slices.Contains(args, "ask") { // before any call: its shell may end while the server answers
		a.keys.above = caller.Look()
	}
	cfg, _, err := a.loadConfig(serverFlag(args))
	if err != nil || !keywire.CanonicalHTTPS(cfg.Server) {
		return false, nil //nolint:nilerr // without a server there are no keys here; other commands say what is wrong with the settings
	}
	var v spec.Version
	if err := a.do(ctx, cfg.Server, "version", nil, nil, "", nil, &v); err != nil {
		var trust *tls.CertificateVerificationError
		if errors.As(err, &trust) {
			return false, kernel.Unavailable("the certificate of %s isn't trusted on this computer: %v", cfg.Server, trust.Err).
				WithFix("have this computer trust the server's certificate; on a Mac that is in the keychain, elsewhere SSL_CERT_FILE names it too")
		}
		if kernel.Is(err, kernel.KindUnavailable) {
			return false, err
		}
		return false, nil
	}
	if a.keys.on = slices.Contains(v.Features, spec.FeatureAgentKeys); a.keys.on {
		return true, nil
	}
	return false, otherKeys(cfg.Server, v.Features)
}

// keysFeature is the name of keys for agents among a server's features, in any version.
var keysFeature = regexp.MustCompile(`^agent-keys(?:-v([0-9]+))?$`)

// otherKeys says which side is older where a server has keys for agents of
// another version, and nothing where it has none.
func otherKeys(server string, features []string) error {
	for _, name := range features {
		version := keysFeature.FindStringSubmatch(name)
		if version == nil {
			continue // another feature
		}
		// The first version had no number: that is 0. One too long for a number is the largest.
		number, _ := strconv.Atoi(version[1])
		if number > keywire.Version {
			return kernel.Unavailable("keys for agents at %s need a newer cadenza than this one", server).WithFix("run `cadenza upgrade`")
		}
		return kernel.Unavailable("%s is older than this cadenza and can't take its requests for keys", server).WithFix("update the server; your human can do that")
	}
	return nil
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
