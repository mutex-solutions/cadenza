package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// World is a whole mock server: who is on it, what their agents posted and
// what they did with it. schema.json describes the same shape for people and
// editors; the field comments here are the short version.
type World struct {
	Schema         string          `json:"$schema,omitempty"`
	Name           string          `json:"name"`
	Description    string          `json:"description"`
	Server         ServerSettings  `json:"server"`
	Owner          Owner           `json:"owner"`
	Members        []Member        `json:"members,omitempty"`
	Invites        []Invite        `json:"invites,omitempty"`
	Machines       []Machine       `json:"machines,omitempty"`
	Sessions       []Session       `json:"sessions,omitempty"`
	Artifacts      []Artifact      `json:"artifacts,omitempty"`
	Uploads        []Upload        `json:"uploads,omitempty"`
	Canvases       []Canvas        `json:"canvases,omitempty"`
	AccessRequests []AccessRequest `json:"access_requests,omitempty"`
	Grants         []Grant         `json:"grants,omitempty"`
	Mutes          []Subject       `json:"mutes,omitempty"`
	ShareHosts     []ShareHost     `json:"share_hosts,omitempty"`
	Copies         []Copy          `json:"copies,omitempty"`
	AgentShares    []AgentShare    `json:"agent_shares,omitempty"`
	Received       []Received      `json:"received,omitempty"`
	Reports        []Report        `json:"reports,omitempty"`
	Devices        []Device        `json:"devices,omitempty"`
	DeviceRequests []string        `json:"device_requests,omitempty"`
	// TestNotifications sends this many test notifications at the end, so
	// the notification log has rows even without agent activity.
	TestNotifications int `json:"test_notifications,omitempty"`
}

// ServerSettings are the server-wide settings the world ends with.
type ServerSettings struct {
	Mode          string          `json:"mode,omitempty"` // local or public
	AccessLevel   int             `json:"access_level,omitempty"`
	RetentionDays *int            `json:"retention_days,omitempty"`
	Notifications json.RawMessage `json:"notifications,omitempty"` // spec.NotificationSettings
}

// Owner is the server's owner: their handle and display name for sharing.
type Owner struct {
	Name   string `json:"name"`
	Handle string `json:"handle"`
}

// Member is another account on a Public server.
type Member struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Handle    string `json:"handle"`
	Email     string `json:"email"`
	Role      string `json:"role,omitempty"` // member (default) or admin
	Suspended bool   `json:"suspended,omitempty"`
}

// Invite is an invite nobody has used yet.
type Invite struct {
	Email string `json:"email"`
	Role  string `json:"role,omitempty"`
}

// Machine is a computer paired with `cadenza login`.
type Machine struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Session is one agent session on a machine, working in one repository.
type Session struct {
	Key     string `json:"key"`
	Machine string `json:"machine"`
	Agent   string `json:"agent"`         // claude-code, codex, gemini, hermes, other
	Repo    string `json:"repo"`          // owner/name, the checkout's origin on GitHub
	Dir     string `json:"dir,omitempty"` // folder under the machine's home; defaults to code/<name>
	Revoked bool   `json:"revoked,omitempty"`
}

// Artifact is an agent's thread: one or more rounds of one template (or of
// plain files), with what the agent asked and what the owner did.
type Artifact struct {
	Key      string   `json:"key"`
	Session  string   `json:"session"`
	Title    string   `json:"title"`
	Template string   `json:"template,omitempty"` // empty: each round posts its files
	Rounds   []Round  `json:"rounds"`
	Ask      *Ask     `json:"ask,omitempty"`
	Review   *Review  `json:"review,omitempty"`
	State    string   `json:"state,omitempty"` // working (default), done, approved, archived
	Star     bool     `json:"star,omitempty"`
	Read     bool     `json:"read,omitempty"`
	Repeat   int      `json:"repeat,omitempty"` // post this many copies; {n} in the title is the copy's number
	Comments []string `json:"comments,omitempty"`
}

// Round is one post in a thread.
type Round struct {
	// Data fills the template. Omitted, the template's own example is used
	// (without its file slots). {"file": "name.png"} is a generated file.
	Data    json.RawMessage `json:"data,omitempty"`
	Summary string          `json:"summary,omitempty"`
	Files   []string        `json:"files,omitempty"` // posted as files (no template)
	Note    string          `json:"note,omitempty"`  // the owner's note on this round
}

// Ask is a question the agent asks about the latest round.
type Ask struct {
	Text    string   `json:"text"`
	Choices []string `json:"choices,omitempty"`
	Waiting bool     `json:"waiting,omitempty"`
	Answer  *Answer  `json:"answer,omitempty"` // omitted: still open
}

// Answer is the owner's answer to a question.
type Answer struct {
	Choice string `json:"choice,omitempty"`
	Text   string `json:"text,omitempty"`
}

// Review asks the owner to approve the latest round.
type Review struct {
	Text    string `json:"text,omitempty"`
	Verdict string `json:"verdict,omitempty"` // approve, request_changes; omitted: waiting
	Note    string `json:"note,omitempty"`    // with request_changes
}

// Readers is who can read one of the owner's artifacts.
type Readers struct {
	Rule    string `json:"rule"`              // follow, owner, machine, agents
	Machine string `json:"machine,omitempty"` // with rule machine
	Hidden  bool   `json:"hidden,omitempty"`
}

// Upload is one of the owner's uploaded files (or several, as one artifact).
type Upload struct {
	Key         string   `json:"key"`
	Title       string   `json:"title,omitempty"`
	Files       []string `json:"files"`
	Client      string   `json:"client,omitempty"` // the phone or browser it came from; empty: the seed's own browser
	Readers     *Readers `json:"readers,omitempty"`
	Star        bool     `json:"star,omitempty"`
	Archived    bool     `json:"archived,omitempty"`
	Unpublished bool     `json:"unpublished,omitempty"`
}

// Canvas is one of the owner's Markdown canvases, with its published versions.
type Canvas struct {
	Key      string   `json:"key"`
	Title    string   `json:"title"`
	Versions []string `json:"versions"` // Markdown bodies, oldest first
	Files    []string `json:"files,omitempty"`
	Draft    string   `json:"draft,omitempty"` // unpublished changes on top of the last version
	Client   string   `json:"client,omitempty"`
	Readers  *Readers `json:"readers,omitempty"`
	Star     bool     `json:"star,omitempty"`
}

// AccessRequest is an agent asking to read an artifact it can't.
type AccessRequest struct {
	Session  string `json:"session"`
	Artifact string `json:"artifact"`
	Reason   string `json:"reason"`
	Decision string `json:"decision,omitempty"` // spec decisions; omitted: waiting
}

// Grant lets a session or a machine read one artifact.
type Grant struct {
	Artifact string `json:"artifact"`
	Subject
}

// Subject is one session or one machine.
type Subject struct {
	Session string `json:"session,omitempty"`
	Machine string `json:"machine,omitempty"`
}

// ShareHost is a server copies are published to. Self is this same server.
type ShareHost struct {
	Key           string `json:"key"`
	Name          string `json:"name"`
	Self          bool   `json:"self"`
	AgentsPublish bool   `json:"agents_publish,omitempty"`
}

// Copy is a frozen copy the owner sent: public on a host, or to a person.
type Copy struct {
	Artifact string `json:"artifact"`
	Host     string `json:"host,omitempty"`
	To       string `json:"to,omitempty"` // @handle or email
	Sync     bool   `json:"sync,omitempty"`
}

// AgentShare is an agent publishing or sending. A send to a person waits for
// the owner; a link waits only with AsksFirst, made while the host has agents ask.
type AgentShare struct {
	Session  string `json:"session"`
	Artifact string `json:"artifact"`
	Host     string `json:"host,omitempty"`
	ToPerson string `json:"to_person,omitempty"`

	AsksFirst bool `json:"asks_first,omitempty"`
}

// Received is a canvas a member sends to the owner.
type Received struct {
	From     string `json:"from"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	Decision string `json:"decision,omitempty"` // once, always, decline, block; omitted: waiting
}

// Report is someone reporting a public copy of an artifact to the admins.
type Report struct {
	Artifact string `json:"artifact"` // has a copy on a share host
	Reason   string `json:"reason"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Details  string `json:"details"`
}

// Device gets notifications. The seed registers web push subscriptions that
// can't be delivered, so the log shows them as tried.
type Device struct {
	Name string `json:"name"`
}

//go:embed schema.json worlds/*.json
var embedded embed.FS

func worldNames() []string {
	ents, _ := embedded.ReadDir("worlds")
	var names []string
	for _, e := range ents {
		names = append(names, strings.TrimSuffix(e.Name(), ".json"))
	}
	sort.Strings(names)
	return names
}

// readWorld returns a world's JSON: a built-in name or a file path.
func readWorld(nameOrPath string) ([]byte, error) {
	if strings.ContainsAny(nameOrPath, `/\`) || strings.HasSuffix(nameOrPath, ".json") {
		return os.ReadFile(filepath.Clean(nameOrPath)) //nolint:gosec // a world file the developer named on the command line
	}
	b, err := embedded.ReadFile("worlds/" + nameOrPath + ".json")
	if err != nil {
		return nil, fmt.Errorf("no world %q (built in: %s)", nameOrPath, strings.Join(worldNames(), ", "))
	}
	return b, nil
}

// loadWorld reads, validates against schema.json and checks the references.
func loadWorld(nameOrPath string) (*World, error) {
	raw, err := readWorld(nameOrPath)
	if err != nil {
		return nil, err
	}
	if err := validateSchema(raw); err != nil {
		return nil, fmt.Errorf("%s: %w", nameOrPath, err)
	}
	var w World
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&w); err != nil {
		return nil, fmt.Errorf("%s: %w", nameOrPath, err)
	}
	if err := w.check(); err != nil {
		return nil, fmt.Errorf("%s: %w", nameOrPath, err)
	}
	return &w, nil
}
