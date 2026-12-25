// Another phone asks to connect, as its app does. Runs on the host: API_URL is
// the server as the host reaches it. The code the phone would show is output.code.
const name = `Spare phone ${Date.now() % 100000}`;
const res = http.post(`${API_URL}/api/v1/trusted-devices/requests`, {
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ name, kind: "phone" }),
});
if (res.status < 200 || res.status > 299) throw new Error(`ask to connect: HTTP ${res.status}`);
const asked = json(res.body);
output.name = name;
output.code = asked.code;
output.request = asked.request_id;
output.secret = asked.secret;
