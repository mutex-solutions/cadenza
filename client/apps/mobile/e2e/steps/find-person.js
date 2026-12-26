// Who has the @name NAME for the owner of the people server: nobody (WANT "nobody") or somebody (WANT "somebody").
// Runs on the host: PEOPLE_API is the server as the host reaches it, PEOPLE_TOKEN its owner's session.
const res = http.get(`${PEOPLE_API}/api/v1/people/find?q=${encodeURIComponent(NAME)}`, {
  headers: { Authorization: `Bearer ${PEOPLE_TOKEN}` },
});
if (res.status !== 200) throw new Error(`find @${NAME}: HTTP ${res.status}`);
const found = json(res.body).people.some((p) => p.handle === NAME);
if (found !== (WANT === "somebody")) throw new Error(`@${NAME}: wanted ${WANT}, the server says otherwise`);
