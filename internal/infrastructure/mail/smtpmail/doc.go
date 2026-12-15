// Package smtpmail sends Cadenza's email (invites, sign-in links) through any
// SMTP server: a provider's relay (Postmark, SES, Mailgun, Resend all offer
// one) or your own. It implements account.Mailer.
package smtpmail
