// The removed phone's sign-in no longer works.
const res = http.get(`${API_URL}/api/v1/trusted-devices`, { headers: { Authorization: `Bearer ${output.token}` } });
if (res.status !== 401) throw new Error(`the removed phone is still signed in: HTTP ${res.status}`);
