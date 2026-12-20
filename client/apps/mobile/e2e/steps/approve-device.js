// Approves the code the phone shows (maestro.copiedText), as the owner would
// from a trusted device. Runs on the host: API_URL is the server as the host
// reaches it, OWNER_TOKEN the owner's session.
const res = http.post(`${API_URL}/api/v1/trusted-devices/approve`, {
  headers: { Authorization: `Bearer ${OWNER_TOKEN}`, "Content-Type": "application/json" },
  body: JSON.stringify({ code: maestro.copiedText.replace(/\s+/g, "") }),
});
if (res.status !== 200) throw new Error(`approve: HTTP ${res.status}`);
