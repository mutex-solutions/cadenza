// The sign-in code last emailed to EMAIL, as output.code. Runs on the host: MAIL_URL is scripts/modes/mail-codes.py.
// The server sends from an outbox, so the code may take a moment.
let answer = { status: 0 };
const until = Date.now() + 15000;
while (answer.status !== 200 && Date.now() < until) answer = http.get(`${MAIL_URL}/code?to=${encodeURIComponent(EMAIL)}`);
if (answer.status !== 200) throw new Error(`no code was emailed to ${EMAIL}`);
output.code = json(answer.body).code;
