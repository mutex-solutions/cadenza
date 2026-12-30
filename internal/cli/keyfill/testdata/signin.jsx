import React, {useState} from "react";
import {createRoot} from "react-dom/client";

function SignIn() {
  const [step, setStep] = useState(0);
  const [user, setUser] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  function submit(event) {
    event.preventDefault();
    if (step === 0 && user === "finch" && password === "made-up-λ") setStep(1);
    if (step === 1 && code === "004731") setStep(2);
  }
  if (step === 2) return <div id="done"/>;
  return <form method="post" key={step} onSubmit={submit}>
    {step === 0 ? <>
      <input id="username" autoComplete="username" value={user} onChange={e=>setUser(e.target.value)}/>
      <input id="password" type="password" value={password} onChange={e=>setPassword(e.target.value)}/>
    </> : <input id="otp" autoComplete="one-time-code" value={code} onChange={e=>setCode(e.target.value)}/>}
    <button id="next" type="submit">Continue</button>
  </form>;
}
createRoot(document.body).render(<SignIn/>);
