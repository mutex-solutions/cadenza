// Command rehearsal upgrades a filled server of an earlier release to the
// code of a commit and says what changed for the people and agents on it.
// scripts/upgrade-rehearsal.sh fetches and builds what it needs and runs it;
// README.md says what is tried.
//
// It is a test program: it uses the test stand-ins for the push relay and
// for passkeys, and reads and changes the database behind the server's back.
package main
