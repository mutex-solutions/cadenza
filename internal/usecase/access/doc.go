// Package access is who may do what: the owner's login, paired machines,
// pairing codes and per-agent-session keys (plan §7, D13, D16, D17).
//
// Keys:
//   - a browser's session token (cz_ws_…) or an app's access token (cz_at_…)
//     is a signed-in device of an account (see device.go);
//   - a machine key (cz_mk_…) can only mint session keys for its machine;
//   - a session key (cz_sk_…) can show, ask and read replies for threads on
//     its machine.
//
// Keys are random and shown once; only their SHA-256 is stored.
package access
