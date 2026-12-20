package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// mailbox finds the sign-in codes the server emails.
type mailbox interface {
	codeFor(ctx context.Context, address string) (string, error)
}

// signUpMembers switches to Public mode and signs each member up with an
// emailed code, as a browser does.
func (s *seeder) signUpMembers(ctx context.Context) error {
	if len(s.world.Members) == 0 && len(s.world.Invites) == 0 {
		return nil
	}
	if err := s.owner.do(ctx, request{"POST", "/server/mode", spec.ServerModeInput{Mode: "public"}}, nil); err != nil {
		s.skip("members and invites: Public mode: %v", err)
		return nil
	}
	if s.mail == nil {
		s.skip("%d members: no mail sink (use mockdata serve, or --smtp-listen with the server's CADENZA_SMTP_URL pointing at it)", len(s.world.Members))
		return nil
	}
	var v spec.Version
	if err := newAPI(s.base, "").do(ctx, request{"GET", "/version", nil}, &v); err != nil {
		return err
	}
	for _, m := range s.world.Members {
		if v.Signup != "open" {
			if err := s.owner.do(ctx, request{"POST", "/invites", spec.InviteInput{Email: m.Email, Role: "member"}}, nil); err != nil {
				return err
			}
		}
		member, err := signUp(ctx, s.base, s.mail, m.Email, v.Legal.TermsVersion)
		if err != nil {
			return fmt.Errorf("member %s: %w", m.Key, err)
		}
		name, handle := m.Name, m.Handle
		if err := member.do(ctx, request{"POST", "/people", spec.PeopleInput{Name: &name, Handle: &handle}}, nil); err != nil {
			return err
		}
		s.members[m.Key] = member
	}
	return nil
}

// signUp signs in (or up) with an emailed code and returns the person's API.
func signUp(ctx context.Context, base string, mail mailbox, email, terms string) (*api, error) {
	jar, _ := cookiejar.New(nil)
	browser := newAPI(base, "")
	browser.http = &http.Client{Timeout: time.Minute, Jar: jar}
	var sent spec.EmailCodeSent
	if err := browser.do(ctx, request{"POST", "/auth/email", spec.EmailLinkInput{Email: email, AcceptTerms: terms}}, &sent); err != nil {
		return nil, err
	}
	code, err := mail.codeFor(ctx, email)
	if err != nil {
		return nil, err
	}
	var out spec.SigninOutput
	if err := browser.do(ctx, request{"POST", "/auth/email/code", spec.EmailCodeInput{Attempt: sent.Attempt, Code: code}}, &out); err != nil {
		return nil, err
	}
	return newAPI(base, out.Token), nil
}

// received: members write canvases and send them to the owner, who answers.
func (s *seeder) received(ctx context.Context) error {
	for _, r := range s.world.Received {
		member := s.members[r.From]
		if member == nil {
			s.skip("received %q: member %s was not signed up", r.Title, r.From)
			continue
		}
		var d spec.DraftOutput
		if err := member.do(ctx, request{"POST", "/drafts", spec.DraftInput{Title: r.Title, Body: r.Body}}, &d); err != nil {
			return err
		}
		var pub spec.PublishOutput
		if err := member.do(ctx, request{"POST", "/drafts/" + d.ID + "/publish", nil}, &pub); err != nil {
			return err
		}
		var sent spec.SentCopy
		if err := member.do(ctx, request{"POST", "/artifacts/" + pub.ArtifactID + "/send", spec.SendInput{To: "@" + s.world.Owner.Handle}}, &sent); err != nil {
			return err
		}
		if r.Decision != "" {
			if err := s.decideShare(ctx, r); err != nil {
				return err
			}
		}
	}
	return nil
}

// decideShare answers the newest share request from the member.
func (s *seeder) decideShare(ctx context.Context, r Received) error {
	var list spec.SharedList
	if err := s.owner.do(ctx, request{"GET", "/shared", nil}, &list); err != nil {
		return err
	}
	name := memberName(s.world, r.From)
	for _, it := range list.Items {
		if it.From.Name == name && it.State == spec.ShareRequest {
			return s.owner.do(ctx, request{"POST", "/shared/" + it.ID + "/decide", spec.ShareDecisionInput{Decision: r.Decision}}, nil)
		}
	}
	return nil // accepted already: the owner always accepts from them
}

func memberName(w *World, key string) string {
	for _, m := range w.Members {
		if m.Key == key {
			return m.Name
		}
	}
	return ""
}

// accounts: roles, suspensions, contacts, blocks and open invites.
func (s *seeder) accounts(ctx context.Context) error {
	for _, inv := range s.world.Invites {
		if err := s.owner.do(ctx, request{"POST", "/invites", spec.InviteInput{Email: inv.Email, Role: orDefault(inv.Role, "member")}}, nil); err != nil {
			s.skip("invite %s: %v", inv.Email, err)
		}
	}
	if len(s.members) == 0 {
		return nil
	}
	var list spec.AccountList
	if err := s.owner.do(ctx, request{"GET", "/accounts", nil}, &list); err != nil {
		return err
	}
	for _, m := range s.world.Members {
		for _, acc := range list.Accounts {
			if acc.Email != m.Email {
				continue
			}
			s.result.Members[m.Key] = acc.ID
			for _, r := range accountRequests(m, acc.ID) {
				if err := s.owner.do(ctx, r, nil); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// accountRequests are the admin calls for one member's role and suspension.
func accountRequests(m Member, id string) []request {
	var reqs []request
	if m.Role == "admin" {
		reqs = append(reqs, request{"POST", "/accounts/" + id + "/role", spec.AccountRoleInput{Role: "admin"}})
	}
	if m.Suspended {
		reqs = append(reqs, request{"POST", "/accounts/" + id + "/suspend", spec.AccountSuspendInput{Suspended: true}})
	}
	return reqs
}

func orDefault(v, def string) string {
	if v != "" {
		return v
	}
	return def
}
