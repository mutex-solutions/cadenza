package library

import "github.com/mutex-solutions/cadenza/internal/usecase/permission"

// MemberAccess names the people whose access changes with the artifact.
type MemberAccess = permission.MemberAccess

// MemberRequests closes requests in the same transaction as the change of access.
type MemberRequests = permission.MemberRequests

// MemberRequest identifies the waiting session to notify.
type MemberRequest = permission.MemberRequest
