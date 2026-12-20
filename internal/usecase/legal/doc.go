// Package legal holds what a server open to the public owes the law and its
// users: the terms each person accepts before they get an account,
// and the takedown process for content someone reports.
//
// A report (a takedown notice or an abuse report) names an address on this
// server. The operator decides it: disabling the content makes the server
// answer 451 for that address and everything under it. The person who posted
// it may send a counter-notice; the content can then be restored once the
// waiting period (10 business days) has passed, unless the operator records
// that the reporter went to court (upheld).
package legal
