package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

const (
	launchctl = "/bin/launchctl"
	stopLooks = 50 // times launchd is asked whether a service is gone
	stopPause = 200 * time.Millisecond
	maxPlist  = 64 << 10
)

// launchd reads one file for each service from dir. The service's own file
// also describes the socket.
type launchd struct {
	places  keyhelper.Places
	dir     string
	program string // the helper
	run     runner
}

func (l launchd) file(service string) string { return path.Join(l.dir, service+".plist") }

func (l launchd) stop(ctx context.Context, all bool) error {
	services := []string{l.places.Service}
	if all {
		services = append(services, l.places.RecheckUnit)
	}
	for _, service := range services {
		if err := l.unload(ctx, service); err != nil {
			return err
		}
	}
	return nil
}

func (l launchd) unload(ctx context.Context, service string) error {
	_, failed := l.run(ctx, launchctl, "bootout", "system/"+service)
	// It fails for a service launchd doesn't know, too.
	if err := l.gone(ctx, service); err != nil {
		return errors.Join(failed, err)
	}
	return nil
}

// gone waits until launchd says that it doesn't know the service: it may
// answer before the program ended. Any other answer is no proof.
func (l launchd) gone(ctx context.Context, service string) error {
	for range stopLooks {
		said, err := l.run(ctx, launchctl, "print", "system/"+service)
		if err != nil && strings.Contains(said, "Could not find service") {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(stopPause):
		}
	}
	return fmt.Errorf("%s still runs, so nothing was changed", service)
}

func (l launchd) letIn(uid uint32) error {
	file := l.file(l.places.Service)
	about, err := os.Lstat(file)
	if err != nil {
		return err
	}
	if !about.Mode().IsRegular() || about.Size() > maxPlist {
		return fmt.Errorf("%s isn't the helper's", file)
	}
	body, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	changed, err := setSocketOwner(string(body), uid)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return put(file, changed)
}

var (
	socketOwner = regexp.MustCompile(`<key>SockPathOwner</key>\s*<integer>[0-9]*</integer>`)
	comment     = regexp.MustCompile(`(?s)<!--.*?-->`)
	socketMode  = regexp.MustCompile(`<key>SockPathMode</key>\s*<integer>384</integer>`) // 0600
)

// setSocketOwner writes the user's number into the one socket of a service
// file, beside its mode.
func setSocketOwner(plist string, uid uint32) (string, error) {
	plist = comment.ReplaceAllString(plist, "") // one may name the same keys
	if strings.Contains(plist, "<!--") {
		return "", errors.New("it has a malformed comment")
	}
	mode := socketMode.FindAllString(plist, 2)
	if len(mode) != 1 || strings.Count(plist, "SockPathMode") != 1 {
		return "", errors.New("it has to describe one socket, for its owner only")
	}
	is := "<key>SockPathOwner</key>\n<integer>" + strconv.FormatUint(uint64(uid), 10) + "</integer>"
	switch found := socketOwner.FindAllStringIndex(plist, 2); {
	case len(found) == 1 && strings.Count(plist, "SockPathOwner") == 1:
		return plist[:found[0][0]] + is + plist[found[0][1]:], nil
	case !strings.Contains(plist, "SockPathOwner"):
		return strings.Replace(plist, mode[0], is+"\n"+mode[0], 1), nil
	}
	return "", errors.New("it names the socket's owner more than once")
}

func (l launchd) start(ctx context.Context) error {
	// It makes the folders of the socket and of the questions. launchd makes
	// neither, and wouldn't wait for root's job before it opens the socket.
	if _, err := l.run(ctx, l.program, keyhelper.CommandRecheck); err != nil {
		return err
	}
	for _, service := range []string{l.places.RecheckUnit, l.places.Service} {
		if _, err := l.run(ctx, launchctl, "enable", "system/"+service); err != nil {
			return err
		}
		// Root's job may be known since before its folder was there.
		if err := l.unload(ctx, service); err != nil {
			return err
		}
		if _, err := l.run(ctx, launchctl, "bootstrap", "system", l.file(service)); err != nil {
			return err
		}
	}
	_, err := l.run(ctx, launchctl, "kickstart", "system/"+l.places.Service)
	return err
}

func (l launchd) forget(context.Context) error {
	var failed error
	for _, service := range []string{l.places.Service, l.places.RecheckUnit} {
		for _, file := range []string{l.file(service), l.file(service) + ".new"} {
			if err := os.Remove(file); !errors.Is(err, fs.ErrNotExist) {
				failed = errors.Join(failed, err)
			}
		}
	}
	return failed
}
