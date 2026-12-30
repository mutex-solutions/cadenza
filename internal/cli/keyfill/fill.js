function (site, fields, submit, values) {
  const here = () => {
    const url = new URL(location.href);
    return this === document && window === top && url.origin === site &&
      self.origin === site && !url.username && !url.password &&
      (url.protocol === 'https:' || url.protocol === 'http:');
  };
  let wrote = 0;
  const inputs = [];
  const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
  function fail(reason, fits = 0) {
    for (let i = 0; i < wrote; i++) {
      const x = inputs[i];
      if (here() && x.ownerDocument === document && x.value === values[i]) set.call(x, '');
    }
    return {reason, wrote, fits};
  }
  const visible = x => x && x.isConnected && !x.matches(':disabled') &&
    x.getClientRects().length && x.checkVisibility({checkOpacity:true,checkVisibilityCSS:true});
  const types = {username:['text','email'], password:['password'], otp:['text','tel','password'],
    token:['password'], other:['password']};
  const hints = {username:'username', password:'current-password', otp:'one-time-code'};
  const byID = id => [...document.querySelectorAll('[id]')].filter(x => x.id === id);
  const fits = (x,f) => x instanceof HTMLInputElement && types[f.kind].includes(x.type) &&
    !x.readOnly && visible(x);
  function find(f) {
    const all = [...document.querySelectorAll('input')];
    if (f.name.startsWith('name=')) return all.filter(x => x.name === f.name.slice(5));
    if (f.name) return byID(f.name);
    const choices = all.filter(x => fits(x,f));
    const best = choices.filter(x => x.autocomplete.split(' ').includes(hints[f.kind]));
    return best.length ? best : choices;
  }
  if (!here()) return fail('wrong_site');
  for (const f of fields) {
    const choices = find(f);
    if (choices.length !== 1) {
      const alternatives = choices.length ? choices : find({...f,name:''});
      return fail(choices.length ? 'field_ambiguous' : 'field_missing', values ? 0 : alternatives.filter(x => fits(x,f)).length);
    }
    const x = choices[0];
    if (!fits(x,f) || inputs.includes(x) || x.value !== '') return fail('field_blocked');
    inputs.push(x);
  }
  const form = inputs[0].form;
  const get = (obj, key) => Object.getOwnPropertyDescriptor(HTMLFormElement.prototype,key).get.call(obj);
  const post = () => form && get(form,'method') === 'post';
  const button = submit && post() ? byID(submit)[0] : null;
  function valid() {
    if (!here() || !inputs.every((x,i) => {
      const found = find(fields[i]);
      return x.ownerDocument === document && x.form === form && fits(x,fields[i]) &&
        found.length === 1 && found[0] === x && x.value === (i < wrote ? values[i] : '');
    })) return false;
    return aimed();
  }
  const mine = () => {
    const action = new URL(get(form,'action'),document.baseURI);
    return action.origin === site && !action.username && !action.password;
  };
  // Whether what is sent now goes to the site that was approved, in this tab
  // and not in an address.
  const straight = () => button.form === form && inputs.every(x => x.form === form) && mine() && post() && ['', '_self'].includes(get(form,'target')) &&
    !document.querySelector('base[target]') && !button.matches('[formaction],[formmethod],[formtarget]');
  function aimed() {
    if (!form) return true;
    if (!mine()) return false;
    if (!submit || !post()) return !button;
    return (button instanceof HTMLButtonElement || button instanceof HTMLInputElement) &&
      byID(submit).length === 1 && button.id === submit && button.form === form &&
      button.type === 'submit' && visible(button) && straight();
  }
  try {
    if (!valid()) return fail('field_blocked');
    if (!values) return {checked:true};
    for (const [i,x] of inputs.entries()) {
      x.focus();
      if (!x.dispatchEvent(new InputEvent('beforeinput',{bubbles:true,cancelable:true,inputType:'insertText'})) ||
          document.activeElement !== x || !valid() || !here()) return fail('field_blocked');
      set.call(x,values[i]);
      wrote++;
      x.dispatchEvent(new InputEvent('input',{bubbles:true,inputType:'insertText',data:values[i]}));
      x.dispatchEvent(new Event('change',{bubbles:true}));
      x.blur();
    }
    if (!valid() || !here()) return fail('fill_failed');
    if (button && !press()) return fail('fill_failed');
    return {filled:true,pressed:!!button,wrote};
  } catch { return fail('fill_failed'); }
  // The page's own handlers run between the look above and the sending, and may
  // aim the form elsewhere. So it is looked at again: after them, and once more
  // when all of them are over, which is before the browser begins to send.
  function press() {
    let held = false;
    // A look that can't be finished is a no: a page may give its elements the
    // names of what is called here.
    const sure = () => { try { return straight(); } catch { return false; } };
    const look = e => {
      if (e.target !== form) return;
      // Another button has an address of its own. What the page only says it
      // sent isn't sent.
      if (!sure() || e.isTrusted && e.submitter !== button) { held = true; e.preventDefault(); }
    };
    // Not form.addEventListener: a field of that name stands in for it.
    const on = EventTarget.prototype.addEventListener, off = EventTarget.prototype.removeEventListener;
    // The page may have moved the button to another form: that one isn't sent.
    const first = e => {
      if (e.target === form) on.call(form, 'submit', look, {once:true});
      else if (e.isTrusted && e.submitter === button) { held = true; e.preventDefault(); }
    };
    on.call(window, 'submit', first, true);
    on.call(window, 'submit', look);
    try { button.click(); } finally {
      off.call(window, 'submit', first, true);
      off.call(window, 'submit', look);
      off.call(form, 'submit', look);
      if (!sure()) { held = true; window.stop(); }
    }
    return !held;
  }
}
