// Package permit asks the server, again and again, whether a key may still be
// used, and tells it when the use is over. The server's leave lasts for two
// seconds: when no new one comes in time, everything that uses the key is cut.
package permit
