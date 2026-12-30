package usecase

import (
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// Settings are the parts of the server's configuration the use cases need;
// the composition root fills them from the environment.
type Settings struct {
	HomePassword        *bool
	HomePasswordBlocked bool
	Account             account.Config
	// PublicURL is how phones and agents reach the API (sign-in links, SSO).
	PublicURL string
	// WebURL is where people open the web app (links in artifacts).
	WebURL string
	// PublicHost is the API's host name, for reading pasted links.
	PublicHost string
	// Hosts are every host name the server answers on (reports).
	Hosts        []string
	TermsVersion string
	// Contact is where people reach the operator (CADENZA_SUPPORT_URL).
	Contact string
	// InviteDomains, when set, are the only email domains share invites
	// go to.
	InviteDomains []string
	// ReservedNames are handles nobody can choose, on top of ours
	// (CADENZA_RESERVED_NAMES).
	ReservedNames []string
	// OffersEverybody lets the people field offer everyone here, not only
	// people its owner knows (CADENZA_PEOPLE_FIELD).
	OffersEverybody bool
	SSOAllowHTTP    bool
	// OwnerEmail locks first-run setup to this address, proven by an emailed
	// link (CADENZA_OWNER_EMAIL); empty keeps the setup token.
	OwnerEmail string
	// OpenSignup lets anyone make an account by proving an address with an
	// emailed code (CADENZA_SIGNUP=open, Public mode only).
	OpenSignup bool
	// ShareHostsLoopback lets share hosts be on this computer with plain
	// http, for tests and trials; never in production.
	ShareHostsLoopback bool
	// HostedOff (CADENZA_HOSTED=off) keeps this server away from Cadenza
	// Hosted: it won't connect, publish, send or sync there.
	HostedOff bool
}

// ConsoleKey is the local server console's key, or empty outside Local mode.
type ConsoleKey string

// ServerID is the server's own id, which a server set up anew doesn't have. It
// is no secret, and only who is signed in hears it from the API.
type ServerID string

// Push are the push providers and what the apps need to register: the Web
// Push public key, and the push relay's address and this server's id there.
type Push struct {
	Senders        []notify.Sender
	VAPIDPublicKey string
	RelayURL       string
	RelayServer    string
}
