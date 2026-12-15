package spec

// Endpoints is the whole API. Order is the order in generated docs.
var Endpoints = []Endpoint{
	// Agent calls (CLI and MCP).
	{Name: "post", Method: "POST", Path: "/v1/posts", Auth: AuthSession, Guard: GuardArtifact, Agent: true,
		Summary: "Post your work: a filled template or files. Starts or continues a thread. Safe to retry with the same retry_id.",
		Input:   ShowInput{}, Output: ShowOutput{}},
	{Name: "ask", Method: "POST", Path: "/v1/questions", Auth: AuthSession, Guard: GuardArtifact, Agent: true,
		Summary: "Ask the owner a question, optionally with choices. Returns the question id at once; use wait to get the answer.",
		Input:   AskInput{}, Output: AskOutput{}},
	{Name: "wait", Method: "GET", Path: "/v1/questions/{id}/wait", Auth: AuthSession, Guard: GuardArtifact, Agent: true,
		Summary: "Wait for an answer to a question. The server holds the request up to 30 s; call again to keep waiting.",
		Output:  WaitOutput{}},
	{Name: "inbox", Method: "GET", Path: "/v1/responses", Auth: AuthSession, Guard: GuardOwnSession, Agent: true,
		Summary: "Everything the owner sent since the last acknowledged check: what to do next, then each reply.",
		Output:  ResponsesOutput{}},
	{Name: "responses-ack", Method: "POST", Path: "/v1/responses/ack", Auth: AuthSession, Guard: GuardOwnSession, Agent: true,
		Summary: "Acknowledge responses up to a cursor, or specific replies, after their files are saved.",
		Input:   AckInput{}},
	{Name: "reply", Method: "POST", Path: "/v1/replies/{id}/agent-reply", Auth: AuthSession, Guard: GuardArtifact, Agent: true,
		Summary: "Answer one of the owner's comments, e.g. \"fixed in round 2\".",
		Input:   AgentReplyInput{}},
	{Name: "done", Method: "POST", Path: "/v1/threads/{id}/done", Auth: AuthSession, Guard: GuardArtifact, Agent: true,
		Summary: "Mark a thread ready for review: the work is finished.",
		Input:   DoneInput{}},
	{Name: "threads", Method: "GET", Path: "/v1/threads", Auth: AuthAny, Guard: GuardListed, Agent: true,
		Summary: "List threads. For an agent: open threads on its machine, which it may continue.",
		Output:  ThreadList{}},
	{Name: "templates", Method: "GET", Path: "/v1/templates", Auth: AuthAny, Guard: GuardCatalog, Agent: true,
		Summary: "List templates.", Output: TemplateList{}},
	{Name: "template", Method: "GET", Path: "/v1/templates/{name}", Auth: AuthAny, Guard: GuardCatalog, Agent: true,
		Summary: "Show one template: its slots, guide and example.", Output: TemplateInfo{}},
	{Name: "add-template", Method: "POST", Path: "/v1/templates", Auth: AuthAny, Guard: GuardCatalog, Agent: true,
		Summary: "Add a custom template made of blocks. Usable at once, no approval.",
		Input:   MakeTemplateInput{}, Output: MakeTemplateOutput{}},
	{Name: "upload", Method: "POST", Path: "/v1/uploads", Auth: AuthAny, Guard: GuardUpload,
		Summary: "Ask which files are new and get signed upload links for them.",
		Input:   UploadRequest{}, Output: UploadResponse{}},
	{Name: "file-url", Method: "GET", Path: "/v1/files/{sha256}", Auth: AuthAny, Guard: GuardFile,
		Summary: "Get a signed download link for a stored file. An agent gets one only for files of artifacts it can read.",
		Output:  FileURL{}},

	// Agents and the access level (ADR-0001): cadenza list and cadenza open.
	{Name: "artifacts", Method: "GET", Path: "/v1/artifacts", Auth: AuthSession, Guard: GuardListed, Agent: true,
		Summary: "List what exists: every listed artifact, marked read or ask. Never content.", Output: ArtifactList{}},
	{Name: "artifact", Method: "GET", Path: "/v1/artifacts/{id}", Auth: AuthSession, Guard: GuardArtifact, Agent: true,
		Summary: "Read an artifact's published content, if the access level or a grant allows it.", Output: ArtifactContent{}},
	{Name: "artifact-request", Method: "POST", Path: "/v1/artifacts/{id}/request", Auth: AuthSession, Guard: GuardArtifact, Agent: true,
		Summary: "Ask the owner to read an artifact. Readable ones need no request; repeats merge into one.",
		Input:   OpenRequestInput{}, Output: OpenRequestOutput{}},
	{Name: "access-request-wait", Method: "GET", Path: "/v1/access-requests/{id}/wait", Auth: AuthSession, Guard: GuardOwnSession,
		Agent: true, Summary: "Wait for the owner to answer your access request. The server holds the call up to 30 s.",
		Output: OpenRequestOutput{}},

	// Pairing and keys.
	{Name: "pair-start", Method: "POST", Path: "/v1/pair", Auth: AuthNone, Guard: GuardPublic,
		Summary: "Start pairing a machine; returns a code to type into the app.",
		Input:   PairStartInput{}, Output: PairStartOutput{}},
	{Name: "pair-poll", Method: "POST", Path: "/v1/pair/{id}/poll", Auth: AuthNone, Guard: GuardPublic,
		Summary: "Check whether the owner approved the pairing; returns the machine key once.",
		Input:   PairPollInput{}, Output: PairPollOutput{}},
	{Name: "pair-approve", Method: "POST", Path: "/v1/pair/approve", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Approve a pairing code and name the machine.",
		Input:   PairApproveInput{}, Output: PairApproveOutput{}},
	{Name: "session-key", Method: "POST", Path: "/v1/sessions", Auth: AuthMachine, Guard: GuardMachineKey,
		Summary: "Get a key for one agent session.",
		Input:   SessionKeyInput{}, Output: SessionKeyOutput{}},

	// Owner.
	{Name: "version", Method: "GET", Path: "/v1/version", Auth: AuthNone, Guard: GuardPublic,
		Summary: "Server and API version.", Output: Version{}},
	{Name: "setup", Method: "POST", Path: "/v1/auth/setup", Auth: AuthNone, Guard: GuardPublic,
		Summary: "Set the owner password on first run. Fails once a password exists.",
		Input:   SetupInput{}, Output: LoginOutput{}},
	{Name: "login", Method: "POST", Path: "/v1/auth/login", Auth: AuthNone, Guard: GuardPublic,
		Summary: "Log in with the owner password.", Input: LoginInput{}, Output: LoginOutput{}},
	{Name: "logout", Method: "POST", Path: "/v1/auth/logout", Auth: AuthOwner, Guard: GuardOwnerOnly, Summary: "Log out."},
	{Name: "me", Method: "GET", Path: "/v1/me", Auth: AuthOwner, Guard: GuardOwnerOnly, Summary: "The logged-in owner.", Output: Me{}},
	{Name: "thread-view", Method: "GET", Path: "/v1/threads/{id}", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "One thread with its posts, questions and replies.", Output: ThreadView{}},
	{Name: "library", Method: "GET", Path: "/v1/library", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "One page of the library, newest change first, with filters and search; the first page also has the counts.",
		Query:   LibraryQuery{}, Output: LibraryPage{}},
	{Name: "star", Method: "POST", Path: "/v1/artifacts/{id}/star", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Star an artifact to find it again. Starring it twice is the same as once."},
	{Name: "unstar", Method: "DELETE", Path: "/v1/artifacts/{id}/star", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Remove your star from an artifact."},
	{Name: "thread-read", Method: "POST", Path: "/v1/threads/{id}/read", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Mark a thread read: it stops showing as unread until it changes again."},
	{Name: "thread-status", Method: "POST", Path: "/v1/threads/{id}/status", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Approve, archive or reopen a thread.", Input: ThreadStatusInput{}},
	{Name: "answer", Method: "POST", Path: "/v1/questions/{id}/answer", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Answer a question.", Input: AnswerInput{}, Output: ReplyOutput{}},
	{Name: "dismiss", Method: "POST", Path: "/v1/questions/{id}/dismiss", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Dismiss a question without answering."},
	{Name: "add-reply", Method: "POST", Path: "/v1/replies", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Send a note, verdict, pinned comment or sketch on a post.",
		Input:   ReplyInput{}, Output: ReplyOutput{}},
	{Name: "reply-take-back", Method: "POST", Path: "/v1/replies/{id}/take-back", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Take back an answer, note or comment the agent has not picked up yet; an answered question opens again."},
	{Name: "events", Method: "GET", Path: "/v1/events", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Numbered changes after ?after=N, for catching up.", Output: EventList{}},
	{Name: "events-stream", Method: "GET", Path: "/v1/events/stream", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Server-sent events: each new change as it happens."},
	{Name: "machines", Method: "GET", Path: "/v1/machines", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Paired machines.", Output: MachineList{}},
	{Name: "machine-rename", Method: "POST", Path: "/v1/machines/{id}/rename", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Rename a machine.", Input: RenameMachineInput{}},
	{Name: "machine-remove", Method: "DELETE", Path: "/v1/machines/{id}", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Remove a machine; its keys stop working at once. What it showed stays."},
	{Name: "sessions", Method: "GET", Path: "/v1/sessions", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Live agent sessions on all machines.", Output: SessionList{}},
	{Name: "session-revoke", Method: "DELETE", Path: "/v1/sessions/{id}", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Revoke one agent session's key."},
	{Name: "push-config", Method: "GET", Path: "/v1/push/config", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Which push providers are enabled, and the Web Push public key.", Output: PushConfig{}},
	{Name: "devices", Method: "GET", Path: "/v1/devices", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Phones and browsers that receive notifications.", Output: DeviceList{}},
	{Name: "device-register", Method: "POST", Path: "/v1/devices", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Register this phone or browser for notifications.", Input: DeviceInput{}, Output: DeviceOutput{}},
	{Name: "device-remove", Method: "DELETE", Path: "/v1/devices/{id}", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Stop notifications to a device."},
	{Name: "notification-test", Method: "POST", Path: "/v1/notifications/test", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Send a test notification to every device."},
	{Name: "notifications", Method: "GET", Path: "/v1/notifications", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "The log of sent notifications.", Output: NotificationLog{}},

	// Reports and takedowns (H1): anyone may report or counter; the owner decides.
	{Name: "report", Method: "POST", Path: "/v1/reports", Auth: AuthNone, Guard: GuardPublic,
		Summary: "Report content on this server: a takedown notice or an abuse report.",
		Input:   ReportInput{}, Output: ReportOutput{}},
	{Name: "report-counter", Method: "POST", Path: "/v1/reports/{id}/counter", Auth: AuthNone, Guard: GuardPublic,
		Summary: "Send a counter-notice against content taken down by a report.",
		Input:   CounterInput{}, Output: CounterOutput{}},
	{Name: "reports", Method: "GET", Path: "/v1/reports", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Every report, newest first.", Output: ReportList{}},
	{Name: "report-decide", Method: "POST", Path: "/v1/reports/{id}/decide", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Decide a report: disable, reject, restore or uphold.", Input: DecideReportInput{}, Output: Report{}},

	// Who can read what (owner).
	{Name: "access", Method: "GET", Path: "/v1/access", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "The access level: what agents can read without asking.", Output: AccessSettings{}},
	{Name: "access-level", Method: "POST", Path: "/v1/access/level", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Set the access level. Explicit grants stay; the answer lists them.",
		Input:   AccessLevelInput{}, Output: AccessLevelOutput{}},
	{Name: "artifact-access", Method: "GET", Path: "/v1/artifacts/{id}/access", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Who can read one artifact, and whether agents see it listed.", Output: ArtifactAccess{}},
	{Name: "artifact-access-set", Method: "POST", Path: "/v1/artifacts/{id}/access", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Set who can read one artifact (follow the level, only you, one machine, all agents) and hide it.",
		Input:   ArtifactAccessInput{}},
	{Name: "grants", Method: "GET", Path: "/v1/grants", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Every permission given beyond the level.", Output: GrantList{}},
	{Name: "grant-add", Method: "POST", Path: "/v1/grants", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Let a session or a machine read an artifact.", Input: GrantInput{}, Output: GrantOutput{}},
	{Name: "grant-remove", Method: "DELETE", Path: "/v1/grants/{id}", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Remove a permission; the artifact follows the level again for that agent."},
	{Name: "access-requests", Method: "GET", Path: "/v1/access-requests", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Access requests waiting for an answer.", Output: AccessRequestList{}},
	{Name: "access-request-decide", Method: "POST", Path: "/v1/access-requests/{id}/decide", Auth: AuthOwner,
		Guard: GuardOwnerOnly, Summary: "Allow or deny an access request, optionally muting the session or machine.",
		Input: DecideInput{}},
	{Name: "mutes", Method: "GET", Path: "/v1/mutes", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Sessions and machines whose access requests are refused.", Output: MuteList{}},
	{Name: "mute-remove", Method: "DELETE", Path: "/v1/mutes/{id}", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Take requests from a muted session or machine again."},
}

// AgentReachable returns the endpoints an agent's session key can call.
func AgentReachable() []Endpoint {
	var out []Endpoint
	for _, e := range Endpoints {
		if e.Auth == AuthSession || e.Auth == AuthAny {
			out = append(out, e)
		}
	}
	return out
}

// Lookup returns the endpoint with this name.
func Lookup(name string) (Endpoint, bool) {
	for _, e := range Endpoints {
		if e.Name == name {
			return e, true
		}
	}
	return Endpoint{}, false
}
