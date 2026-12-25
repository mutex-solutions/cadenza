// The approved phone collects its sign-in, as its app does every 2 s. The
// server lists the phone only from then on.
const poll = http.post(`${API_URL}/api/v1/trusted-devices/requests/${output.request}/poll`, {
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ secret: output.secret }),
});
const signIn = json(poll.body);
if (poll.status !== 200 || !signIn.token) throw new Error(`collect the sign-in: HTTP ${poll.status}, ${signIn.status}`);
output.token = signIn.token;
const res = http.get(`${API_URL}/api/v1/trusted-devices`, { headers: { Authorization: `Bearer ${output.token}` } });
if (res.status !== 200) throw new Error(`the approved phone is not signed in: HTTP ${res.status}`);
