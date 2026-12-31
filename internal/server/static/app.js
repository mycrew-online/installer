'use strict';
const key = document.querySelector('meta[name=installer-key]').content;
const $ = (id) => document.getElementById(id);
let timer, last = '', stopped = false, updating = false;

async function call(method, path, body) {
  const res = await fetch(path, { method, headers: { 'X-Installer-Key': key }, body: body && JSON.stringify(body) });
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

function drawSims(sims) {
  const name = (f) => f.name + (f.running ? ' (running)' : '');
  $('sims').textContent = sims.length ? 'Found on this PC: ' + sims.map(name).join(', ') : 'No simulator was found on this PC.';
  $('sims-list').replaceChildren(...(sims.length ? sims.flatMap((f) => [el('dt', name(f)), el('dd', [f.store, f.community || f.dir].filter(Boolean).join(' · '), 'path')]) : [el('dt', 'None found')]));
}

// drawAddons lists the add-ons with a newer version, for those signed in.
function drawAddons(a) {
  $('addons').hidden = !a;
  if (!a) return;
  const items = a.items || [], old = items.filter((i) => i.outdated), odd = items.filter((i) => i.unknown);
  $('addons-text').textContent = a.problem || (a.checking ? 'Checking versions…' :
    !items.length ? 'None of your add-ons is on the MyCrew list.' :
    (old.length ? old.length + ' of ' + items.length + ' have a newer version. Update them with their own installer.' : 'No newer version known for the ' + items.length + ' on the MyCrew list.') +
    (odd.length ? ' ' + odd.length + ' could not be compared.' : ''));
  $('addons-list').replaceChildren(...old.map((i) => {
    const li = el('li');
    li.append(i.url ? link(i.addon, i.url) : el('span', i.addon), el('span', i.installed + ' → ' + i.latest));
    if (i.addon !== i.folder) li.title = i.folder;
    return li;
  }));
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
  const me = s.self, job = me.job || {};
  updating = !!job.busy;
  $('update-text').textContent = job.busy ? 'Updating…' + (job.total ? ' ' + mb(job.done) + ' of ' + mb(job.total) : '') :
    job.error ? job.error : 'The installer restarts; your tools and liveries stay.';
  $('update-button').hidden = !me.state || !!job.busy;
  for (const k of ['updateSelf', 'updateTools']) $(k).checked = s.settings[k];
  $('self-state').textContent = { here: 'Installed. Remove it in Windows Settings, under Apps.', same: 'Installed. Open it from the Start menu; this is the file you downloaded.', other: 'Another version is installed.', none: 'Not installed; this is the file you downloaded.' }[me.state] || 'Unknown';
  $('tools-dir').textContent = s.folders.tools;
  $('community-dir').textContent = s.folders.community || 'Microsoft Flight Simulator 2024 was not found';
  drawSims(s.sims || []);
  drawAddons(s.addons);
  // An outdated copy is updated, not installed.
  const offer = !s.update && (me.state === 'none' || me.state === 'other');
  $('self').hidden = !offer;
  $('self-text').textContent = me.state === 'other' ? 'Another version of this installer is installed on this PC.' : 'Keep this installer: add it to the Start menu. You can remove it in Windows Settings, under Apps.';
  $('self-button').textContent = me.state === 'other' ? 'Replace it with this one' : 'Install the installer';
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

function end(text) {
  stopped = true;
  clearTimeout(timer);
  const s = el('section');
  s.append(el('p', text));
  document.querySelector('main').replaceChildren(s);
  $('quit').remove();
  $('to-settings').remove();
  window.close(); // works in the installer's own window; a browser tab may stay
}

async function refresh() {
  clearTimeout(timer);
  if (stopped) return;
  let wait = updating ? 500 : 5000;
  try {
    const s = await (await call('GET', '/api/state')).json();
    const now = JSON.stringify(s);
    // Drawn only on a change, so the keyboard focus stays where it is.
    if (now !== last) { last = now; draw(s); }
    if (s.account.waiting || s.sets.checking || (s.addons && s.addons.checking) || (s.self.job && s.self.job.busy) || (s.sets.sets || []).some((p) => p.items.some((i) => i.busy)) || s.items.some((i) => i.checking || (i.job && i.job.busy))) wait = 500;
  } catch (e) {
    if (updating && e instanceof TypeError) { end('The new version is starting. You can close this window.'); return; }
    say(e instanceof TypeError ? 'The installer is not running. Start it again.' : e.message);
  }
  clearTimeout(timer);
  timer = setTimeout(refresh, wait);
}

$('quit').onclick = async () => {
  try { await call('POST', '/api/quit'); } catch (e) { say(e.message); return; }
  end('The installer has closed. You can close this window.');
};

$('to-settings').onclick = () => {
  const open = $('settings').hidden;
  $('settings').hidden = !open;
  $('home').hidden = open;
  $('to-settings').textContent = open ? 'Back' : 'Settings';
  $('to-settings').setAttribute('aria-expanded', open);
  scrollTo(0, 0);
  if (open) $('settings-title').focus();
};

for (const k of ['updateSelf', 'updateTools']) {
  $(k).onchange = async () => {
    say('');
    try { await call('POST', '/api/settings', { [k]: $(k).checked }); } catch (e) { say(e.message); }
    last = '';
    refresh();
  };
}

$('check').onclick = async () => {
  const b = $('check');
  b.disabled = true;
  b.textContent = 'Checking…';
  try { await call('POST', '/api/check'); } catch (e) { say(e.message); }
  last = '';
  await refresh();
  setTimeout(() => { b.disabled = false; b.textContent = 'Check for updates now'; }, 1500);
};

$('update-button').onclick = async () => {
  try { await call('POST', '/api/self/update'); updating = true; } catch (e) { say(e.message); }
  last = '';
  refresh();
};

$('self-button').onclick = async () => {
  const b = $('self-button');
  b.disabled = true;
  try { await call('POST', '/api/self/install'); say('Installed. You find MyCrew Installer in the Start menu.'); } catch (e) { say(e.message); }
  b.disabled = false;
  last = '';
  refresh();
};

// Closing the window ends the installer; a reload comes back in time.
addEventListener('pagehide', () => {
  if (!stopped) fetch('/api/closing', { method: 'POST', headers: { 'X-Installer-Key': key }, keepalive: true });
});
refresh();
