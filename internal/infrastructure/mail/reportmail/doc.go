// Package reportmail emails the owner and admins when someone sends a report
// through the public form, or blocks and reports a person. It implements
// legal.Notifier over the account context's mailer.
//
// The email carries only what the server checked: the reason (one of a
// fixed list), the reported path on this server and the report's id. The
// reporter's name, address and details stay in Settings, so nobody can put
// their own words in an email the server sends.
package reportmail
