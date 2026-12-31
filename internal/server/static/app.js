'use strict';
const key = document.querySelector('meta[name=installer-key]').content;
const $ = (id) => document.getElementById(id);
let timer, last = '', stopped = false;

async function call(method, path) {
  const res = await fetch(path, { method, headers: { 'X-Installer-Key': key } });
  if (!res.ok) throw new Error((await res.text()).trim());
  return res;
}

function say(text) {
  $('message').textContent = text;
  $('message').hidden = !text;
}

function el(tag, text, cls) {
  const e = document.createElement(tag);
  if (text) e.textContent = text;
  if (cls) e.className = cls;
  return e;
}

function button(label, path, cls, ask) {
  const b = el('button', label, cls);
  b.dataset.key = path.replace(/\/[a-z]+$/, '');
  b.onclick = async () => {
    if (ask && !confirm(ask)) return;
    b.disabled = true;
    say('');
    try { await call('POST', path); } catch (e) { say(e.message); }
    last = '';
    refresh();
  };
  return b;
}

// copySettings puts the MCP server's entry on the clipboard.
function copySettings(it) {
  const b = el('button', 'Copy settings', 'main');
  b.onclick = async () => {
    const entry = { command: it.path + '\\' + it.exe, env: it.mcp.env };
    try {
      await navigator.clipboard.writeText(JSON.stringify({ mcpServers: { [it.mcp.name]: entry } }, null, 2));
      b.textContent = 'Copied';
      setTimeout(() => { b.textContent = 'Copy settings'; }, 2000);
    } catch (e) { say('Could not copy the settings: ' + e.message); }
  };
  return b;
}

function link(label, url) {
  const a = el('a', label);
  a.href = url;
  a.target = '_blank';
  a.rel = 'noreferrer';
  return a;
}

const mb = (n) => (n / 1e6).toFixed(1) + ' MB';
const plain = (v) => v.replace(/^v/, '');

function card(it) {
  const li = el('li');
  li.append(el('p', it.kind, 'label'), el('h3', it.name), el('p', it.summary));
  if (it.requires) li.append(el('p', 'Needs ' + it.requires + '.', 'small'));
  li.append(el('p', 'Licence: ' + it.licence + '.', 'small'));
  const links = el('div', '', 'links');
  if (it.docs) links.append(link('Documentation', it.docs));
  if (it.licenceUrl) links.append(link('Licence', it.licenceUrl));
  if (links.children.length) li.append(links);

  const v = [];
  if (it.installed) v.push('Installed ' + plain(it.installed));
  if (it.latest && !(it.installed && it.selfUpdates)) v.push('Latest ' + plain(it.latest) + (it.size ? ' (' + mb(it.size) + ')' : ''));
  if (v.length) li.append(el('p', v.join(' · '), 'version'));
  if (it.startedByOthers && it.path) li.append(el('p', it.path + '\\' + it.exe, 'path'));
  if (it.checking) li.append(el('p', 'Looking for the latest version…', 'small'));
  if (it.problem) li.append(el('p', it.problem, 'err'));
  if (it.blocked) li.append(el('p', it.blocked, 'note'));
  if (it.job && it.job.error) li.append(el('p', it.job.error, 'err'));

  if (it.job && it.job.busy) {
    const p = el('progress');
    p.setAttribute('aria-label', 'Installing ' + it.name);
    if (it.job.total) { p.max = it.job.total; p.value = it.job.done; }
    li.append(p, el('p', it.job.total ? mb(it.job.done) + ' of ' + mb(it.job.total) : 'Working…', 'small'));
    return li;
  }
  const acts = el('div', '', 'actions');
  const at = '/api/items/' + it.id + '/';
  if (it.blocked) return li;
  if (!it.locked && it.latest) {
    if (!it.installed) acts.append(button('Install', at + 'install', 'main'));
    else if (!it.selfUpdates && it.installed !== it.latest) acts.append(button('Update', at + 'install', 'main'));
  }
  if (it.installed) {
    if (it.mcp) acts.append(copySettings(it));
    if (it.exe && !it.startedByOthers) acts.append(button('Open', at + 'open'));
    acts.append(button('Remove', at + 'remove', '', 'Remove ' + it.name + ' from this computer?'));
  }
  if (acts.children.length) li.append(acts);
  return li;
}

// opened are the sets whose list is open: drawing again must not close it.
const opened = new Set();

function setCard(p, blocked) {
  const li = el('li');
  const have = p.items.filter((i) => i.installed).length;
  li.append(el('p', 'Pick your liveries', 'label'), el('h3', p.title));
  li.append(el('p', p.items.length + (p.items.length === 1 ? ' package' : ' liveries') + (have ? ', ' + have + ' installed' : ''), 'version'));
  if (p.missing) li.append(el('p', 'Needs ' + p.missing.join(' and ') + ', which was not found in your simulator.', 'note'));
  if (p.blocked) { li.append(el('p', p.blocked, 'note')); return li; }
  if (p.missing && !have) return li; // nothing to choose
  const d = el('details', '', 'pick'), sum = el('summary', 'Choose'), ul = el('ul');
  sum.dataset.key = 'open/' + p.folder;
  d.open = opened.has(p.folder);
  d.ontoggle = () => { d.open ? opened.add(p.folder) : opened.delete(p.folder); };
  for (const i of p.items) {
    const row = el('li'), name = el('span', i.title), at = '/api/sets/' + p.folder + '/' + i.id + '/';
    name.append(el('small', [i.type, mb(i.size), i.busy ? (i.done ? mb(i.done) + ' done' : 'Working…') : i.waiting ? 'Waiting' : i.outdated ? 'Update available' : i.installed ? 'Installed' : ''].filter(Boolean).join(' · ')));
    row.append(name);
    if (!blocked && !i.busy && !i.waiting) {
      const say = (b, what) => { b.setAttribute('aria-label', what + ' ' + i.title); return b; };
      if ((!i.installed || i.outdated) && !p.missing) row.append(say(button(i.outdated ? 'Update' : 'Install', at + 'install', 'main'), i.outdated ? 'Update' : 'Install'));
      if (i.installed) row.append(say(button('Remove', at + 'remove', '', 'Remove ' + i.title + ' from the simulator?'), 'Remove'));
    }
    if (i.busy) {
      const bar = el('progress');
      bar.setAttribute('aria-label', 'Working on ' + i.title);
      if (i.done && i.done < i.size) { bar.max = i.size; bar.value = i.done; }
      row.append(bar);
    }
    if (i.error) row.append(el('p', i.error, 'err'));
    ul.append(row);
  }
  d.append(sum, ul);
  li.append(d);
  return li;
}

function draw(s) {
  const focus = document.activeElement && document.activeElement.dataset.key;
  const show = (want) => s.items.filter(want).map(card);
  $('tools').replaceChildren(...show((i) => i.access === 'guest' && !i.community));
  $('liveries').replaceChildren(...show((i) => i.access === 'guest' && i.community));
  // Nothing to install there until sign-in exists.
  $('account').replaceChildren(...(s.account.available ? show((i) => i.access === 'account') : []));
  const sets = s.sets, note = sets.problem || sets.blocked || (sets.checking ? 'Looking for liveries…' : '');
  $('sets-note').textContent = note;
  $('sets-note').hidden = !note;
  $('sets').replaceChildren(...(sets.sets || []).map((p) => setCard(p, sets.blocked)));
  if (focus) { const f = [...document.querySelectorAll('[data-key]')].find((e) => e.dataset.key === focus); if (f) f.focus({ preventScroll: true }); }
  $('update').hidden = !s.update;
  $('update-version').textContent = plain(s.update);
  const a = s.account, b = $('account-button');
  $('account-text').textContent =
    !a.available ? 'Sign-in for MyCrew comes in a later version. Everything above needs no account.' :
    a.signedIn ? 'You are signed in.' :
    a.waiting ? 'Finish signing in on the page that opened in your browser.' :
    a.error ? 'Sign-in failed: ' + a.error :
    'Sign in to install MyCrew.';
  b.hidden = !a.available;
  b.textContent = a.signedIn ? 'Sign out' : a.waiting ? 'Start again' : 'Sign in';
  b.onclick = () => call('POST', a.signedIn ? '/api/signout' : '/api/signin').catch((e) => say(e.message)).then(refresh);
}

async function refresh() {
  clearTimeout(timer);
  if (stopped) return;
  let wait = 5000;
  try {
    const s = await (await call('GET', '/api/state')).json();
    const now = JSON.stringify(s);
    // Drawn only on a change, so the keyboard focus stays where it is.
    if (now !== last) { last = now; draw(s); }
    if (s.account.waiting || s.sets.checking || (s.sets.sets || []).some((p) => p.items.some((i) => i.busy)) || s.items.some((i) => i.checking || (i.job && i.job.busy))) wait = 500;
  } catch (e) {
    say(e instanceof TypeError ? 'The installer is not running. Start it again.' : e.message);
  }
  clearTimeout(timer);
  timer = setTimeout(refresh, wait);
}

$('quit').onclick = async () => {
  try { await call('POST', '/api/quit'); } catch (e) { say(e.message); return; }
  stopped = true;
  clearTimeout(timer);
  const end = el('section');
  end.append(el('p', 'The installer has closed. You can close this window.'));
  document.querySelector('main').replaceChildren(end);
  $('quit').remove();
  window.close(); // works in the installer's own window; a browser tab may stay
};

// Closing the window ends the installer; a reload comes back in time.
addEventListener('pagehide', () => {
  if (!stopped) fetch('/api/closing', { method: 'POST', headers: { 'X-Installer-Key': key }, keepalive: true });
});
refresh();
