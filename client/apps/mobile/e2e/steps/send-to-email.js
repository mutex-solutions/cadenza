// The owner of the people server sends the canvas TITLE to the account with the address EMAIL.
// Runs on the host: PEOPLE_API is the server as the host reaches it, PEOPLE_TOKEN its owner's session.
const post = (path, body) => {
  const res = http.post(`${PEOPLE_API}/api/v1/${path}`, {
    headers: { Authorization: `Bearer ${PEOPLE_TOKEN}`, "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (res.status < 200 || res.status > 299) throw new Error(`${path}: HTTP ${res.status}`);
  return json(res.body);
};
const draft = post("drafts", { title: TITLE, body: `# ${TITLE}\n\nRead this first.` });
const made = post(`drafts/${draft.id}/publish`, {});
post(`artifacts/${made.artifact_id}/send`, { to: EMAIL, as: PEOPLE_OWNER });
