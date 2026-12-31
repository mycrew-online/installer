'use strict';
const key = document.querySelector('meta[name=installer-key]').content;
const $ = (id) => document.getElementById(id);
let timer, last = '', stopped = false, updating = false;

async function call(method, path, body) {
  const res = await fetch(path, { method, headers: { 'X-Installer-Key': key }, body: body && JSON.stringify(body) });
  if (!res.ok) throw new Error((await res.text()).trim());
  return res;
}

// say shows a message above the page, wherever it is scrolled to.
let lost = false;
function say(text, good) {
  $('message-text').textContent = text;
  $('message').className = good ? 'good' : '';
  $('message').hidden = !text;
  lost = false;
}

// put sets parent's children, but leaves them alone when they are the same: a
// button that is replaced while it is pressed loses the click.
function put(parent, els) {
  if (els.length !== parent.children.length || els.some((e, i) => e !== parent.children[i])) parent.replaceChildren(...els);
}

// kept is the element made for id, made again only when what it shows changed.
// The bytes downloaded are not part of that; progress() shows them.
const made = {};
function kept(id, what, make) {
  const now = JSON.stringify(what, (k, v) => (k === 'done' ? undefined : v));
  if (!made[id] || made[id].now !== now) made[id] = { now, e: make() };
  return made[id].e;
}

function bar(id, label) {
  const p = el('progress');
  p.setAttribute('aria-label', label);
  p.dataset.progress = id;
  return p;
}

function progress(id, done, total) {
  const p = [...document.querySelectorAll('progress')].find((e) => e.dataset.progress === id);
  if (!p) return;
  // Full, it is being unpacked: that has no measure.
  if (total && done && done < total) { p.max = total; p.value = done; } else p.removeAttribute('value');
  const t = p.nextElementSibling;
  if (t) t.textContent = total && done < total ? mb(done) + ' of ' + mb(total) : 'Working…';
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
    await refresh();
    b.disabled = false; // it stays on the page when nothing changed
  };
  return b;
}

// copySettings puts the MCP server's entry on the clipboard.
function copySettings(it) {
  const b = el('button', 'Copy settings', 'main');
  b.onclick = async () => {
    const entry = { command: it.path + (mac ? '/' : '\\') + it.exe, env: it.mcp.env };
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

// opened are the lists and details that are open: drawing again must not
// close them.
const opened = new Set();
function folds(id, label, cls) {
  const d = el('details', '', cls), sum = el('summary', label);
  sum.dataset.key = 'open/' + id;
  d.open = opened.has(id);
  d.ontoggle = () => { d.open ? opened.add(id) : opened.delete(id); };
  d.append(sum);
  return d;
}

// card is one application's row: what it is, how it stands, what can be done.
function card(it) {
  const li = el('li'), what = el('div', '', 'what'), acts = el('div', '', 'actions');
  what.append(el('h3', it.name), el('p', it.summary));
  const v = [];
  if (it.installed) v.push(it.installed === 'added by hand' ? 'Added by you' : 'Installed ' + plain(it.installed));
  if (it.latest && !(it.installed && it.selfUpdates)) v.push(it.installed === it.latest ? 'up to date' : 'Latest ' + plain(it.latest) + (it.size ? ' (' + mb(it.size) + ')' : ''));
  if (it.soon) v.push('Coming soon');
  if (it.checking) v.push('Looking for the latest version…');
  if (v.length) what.append(el('p', v.join(' · '), 'version'));
  if (it.elsewhere) what.append(el('p', 'You already have this ' + it.elsewhere + '. Installing it here adds a second copy.', 'note'));
  if (it.problem) what.append(el('p', it.problem, 'err'));
  if (it.blocked) what.append(el('p', it.blocked, 'note'));
  if (it.job && it.job.error) what.append(el('p', it.job.error, 'err'));
  if (it.files && it.installed && !(it.job && it.job.busy)) {
    what.append(el('p', 'Open the one for you. ' + it.opensWith + ' then asks you to confirm.', 'note'));
    const groups = new Map();
    it.files.forEach((f, n) => { if (!groups.has(f.group)) groups.set(f.group, []); groups.get(f.group).push(button(f.label, '/api/items/' + it.id + '/open?file=' + n)); });
    for (const [name, all] of groups) { const row = el('p', '', 'files'); if (name) row.append(el('span', name)); row.append(...all); what.append(row); }
  }
  const more = folds('item/' + it.id, 'Details', 'more-info');
  if (it.requires) more.append(el('p', 'Needs ' + it.requires + '.'));
  more.append(el('p', 'Licence: ' + it.licence + '.'));
  if (it.path) more.append(el('p', it.path + (it.exe ? (mac ? '/' : '\\') + it.exe : ''), 'path'));
  const links = el('p', '', 'links');
  if (it.docs) links.append(link('Documentation', it.docs));
  if (it.licenceUrl) links.append(link('Licence', it.licenceUrl));
  if (links.children.length) more.append(links);

  const at = '/api/items/' + it.id + '/';
  if (it.job && it.job.busy) {
    what.append(bar(it.id, 'Installing ' + it.name), el('p', 'Working…', 'small'));
    if (it.job.cancel) acts.append(button('Cancel', at + 'cancel'));
  } else if (it.byHand) {
    acts.append(button('Manage it here', at + 'adopt', '', 'Let the installer manage ' + it.name + '? Its files stay as they are. From then on you can update and remove it here.'));
  } else if (!it.blocked) {
    if (!it.locked && it.latest) {
      if (!it.installed) acts.append(button('Install', at + 'install', 'main'));
      else if (!it.selfUpdates && it.installed !== it.latest) acts.append(button(it.back ? 'Go back to ' + plain(it.latest) : 'Update', at + 'install', 'main', it.installed === 'added by hand' ? 'Replace the ' + it.name + ' you added with version ' + plain(it.latest) + '? Changes you made in its folder are lost.' : ''));
    }
    if (it.installed) {
      if (it.mcp) acts.append(copySettings(it));
      if (it.exe && !it.startedByOthers) acts.append(button('Open', at + 'open', it.latest && it.installed !== it.latest && !it.selfUpdates ? '' : 'main'));
      acts.append(button('Remove', at + 'remove', '', it.files ? 'Remove the files of ' + it.name + '? What you already added to ' + it.opensWith + ' stays there.' : 'Remove ' + it.name + ' from this computer?'));
    }
  }
  what.append(more);
  li.append(what, acts);
  return li;
}

function setCard(p, blocked) {
  const li = el('li');
  const have = p.items.filter((i) => i.installed).length;
  li.append(el('h3', p.title));
  li.append(el('p', p.items.length + (p.items.length === 1 ? ' package' : ' liveries') + (have ? ', ' + have + ' installed' : ''), 'version'));
  if (p.missing) li.append(el('p', 'Needs ' + p.missing.join(' and ') + ', which was not found in your simulator.', 'note'));
  if (p.blocked) {
    li.append(el('p', p.blocked, 'note'));
    if (p.byHand && !blocked) {
      const acts = el('div', '', 'actions');
      acts.append(button('Manage it here', '/api/sets/' + p.folder + '/adopt', '', 'Let the installer manage ' + p.title + '? The files stay as they are. From then on you can install, update and remove its liveries here.'));
      li.append(acts);
    }
    return li;
  }
  if (p.missing && !have) return li; // nothing to choose
  const d = folds(p.folder, 'Choose liveries', 'pick'), ul = el('ul');
  for (const i of p.items) {
    const row = el('li'), name = el('span', i.title), at = '/api/sets/' + p.folder + '/' + i.id + '/';
    name.append(el('small', [i.type, i.size ? mb(i.size) : i.id === 'added-by-hand' ? '' : 'No longer listed', i.busy ? '' : i.waiting ? 'Waiting' : i.outdated ? 'Update available' : i.installed ? 'Installed' : ''].filter(Boolean).join(' · ')));
    row.append(name);
    const say = (b, what) => { b.setAttribute('aria-label', what + ' ' + i.title); return b; };
    if (i.cancel) row.append(say(button('Cancel', at + 'cancel'), 'Cancel'));
    if (!blocked && !i.busy && !i.waiting) {
      if ((!i.installed || i.outdated) && !p.missing) row.append(say(button(i.outdated ? 'Update' : 'Install', at + 'install', 'main'), i.outdated ? 'Update' : 'Install'));
      if (i.installed) row.append(say(button('Remove', at + 'remove', '', 'Remove ' + i.title + ' from the simulator?'), 'Remove'));
    }
    if (i.busy) {
      row.append(bar(p.folder + '/' + i.id, 'Working on ' + i.title), el('small', 'Working…'));
    }
    if (i.error) row.append(el('p', i.error, 'err'));
    ul.append(row);
  }
  d.append(ul);
  li.append(d);
  return li;
}

// onMac takes out what is about Windows: the simulators and their liveries.
let mac = false;
function onMac() {
  mac = true;
  document.querySelector('[data-view=liveries]').hidden = true;
  for (const id of ['sims', 'sims-row', 'sims-list', 'sims-note', 'community-label', 'community-dir']) $(id).hidden = true;
  $('updateTools-note').textContent = 'When you open the installer.';
}

function drawSims(sims) {
  const name = (f) => f.name + (f.running ? ' (running)' : '');
  $('sims').textContent = sims.length ? sims.map(name).join(', ') : 'No simulator found';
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

const branchNames = { stable: 'Stable', experimental: 'Experimental', development: 'Development' };

// drawBranches is a choice for everything, and one for each that may differ.
function drawBranches(s) {
  const all = s.settings.branch, own = s.settings.branches || {};
  const row = (id, name, value, note, first) => kept('branch/' + id, [value, note, all], () => {
    const li = el('li'), label = el('label', name), pick = el('select');
    pick.id = 'branch-' + id;
    label.htmlFor = pick.id;
    if (note) label.append(el('small', note));
    if (first) pick.append(new Option(first, ''));
    for (const b in branchNames) pick.append(new Option(branchNames[b], b));
    pick.value = value;
    pick.onchange = async () => {
      say('');
      const v = pick.value;
      try { await call('POST', '/api/settings', id === 'all' ? { branch: v } : { branches: { [id]: v } }); } catch (e) { say(e.message); }
      last = '';
      await refresh();
      $('branch-' + id).focus({ preventScroll: true });
    };
    li.append(label, pick);
    return li;
  });
  const same = 'Same as above (' + branchNames[all] + ')';
  const latest = (i) => (i.checking ? 'Checking…' : i.latest ? 'Latest ' + plain(i.latest) : i.soon ? 'No version yet' : '');
  put($('branches'), [row('all', 'Everything', all), row('installer', 'This installer', own.installer || '', s.update ? 'Latest ' + plain(s.update) : '', same),
    ...s.items.filter((i) => i.branched).map((i) => row(i.id, i.name, own[i.id] || '', latest(i), same))]);
}

let toAccount = () => {};
$('to-account').onclick = () => toAccount();

// drawUpdates offers every update that can be made now in one click.
function drawUpdates(s) {
  const todo = { tools: [], liveries: [] };
  let waits = 0;
  for (const i of s.items) {
    if (!i.installed || !i.latest || i.installed === i.latest || i.selfUpdates || i.locked || (i.job && i.job.busy)) continue;
    if (i.blocked) waits++; else if (i.access === 'guest') todo[i.community ? 'liveries' : 'tools'].push([i.name, '/api/items/' + i.id + '/install']);
  }
  for (const p of s.sets.sets || []) for (const i of p.items) {
    if (!i.outdated || i.busy || i.waiting || p.missing || p.blocked) continue;
    if (s.sets.blocked) waits++; else todo.liveries.push([i.title, '/api/sets/' + p.folder + '/' + i.id + '/install']);
  }
  for (const k in todo) { $('n-' + k).textContent = todo[k].length; $('n-' + k).hidden = !todo[k].length; $('n-' + k).title = 'Updates'; }
  const all = [...todo.tools, ...todo.liveries], n = (x) => x + (x === 1 ? ' update' : ' updates');
  // What is being downloaded comes before what could be.
  let done = 0, total = 0, busy = '';
  for (const i of s.items) if (i.job && i.job.busy) { busy = i.name; done += i.job.done; total += i.job.total; }
  for (const p of s.sets.sets || []) for (const i of p.items) if (i.busy) { busy = i.title; done += i.done || 0; total += i.size; }
  $('work').hidden = !busy;
  if (total && done < total) { $('work').max = total; $('work').value = done; } else $('work').removeAttribute('value');
  $('updates-button').hidden = !all.length || !!busy;
  const looking = s.items.some((i) => i.checking) || s.sets.checking;
  $('updates-text').textContent = busy ? busy : [all.length ? n(all.length) + ': ' + all.slice(0, 3).map((x) => x[0]).join(', ') + (all.length > 3 ? ' and ' + (all.length - 3) + ' more' : '') + '' : looking ? 'Checking for updates…' : waits ? '' : s.items.some((i) => i.problem) ? 'Not every version could be checked' : 'Everything is up to date', waits ? n(waits) + ' for liveries, once the simulator is closed' : ''].filter(Boolean).join(' · ');
  $('updates-button').onclick = async () => {
    say('');
    const bad = [];
    for (const [name, path] of all) { try { await call('POST', path); } catch (e) { bad.push(name + ': ' + e.message); } }
    if (bad.length) say(bad.join(' '));
    last = '';
    refresh();
  };
}

function draw(s) {
  if (s.platform === 'darwin' && !mac) onMac();
  const focus = document.activeElement && document.activeElement.dataset.key;
  const show = (want) => s.items.filter(want).map((i) => kept(i.id, i, () => card(i)));
  put($('tools'), show((i) => i.access === 'guest' && !i.community && !i.game));
  const games = show((i) => i.game);
  put($('games'), games);
  document.querySelector('[data-view=games]').hidden = !games.length;
  put($('liveries'), show((i) => i.access === 'guest' && i.community));
  // Nothing to install there until sign-in exists.
  put($('account'), s.account.available ? show((i) => i.access === 'account' && !i.game) : []);
  const sets = s.sets, note = sets.problem || sets.blocked || (sets.checking ? 'Looking for liveries…' : '');
  $('sets-note').textContent = note;
  $('sets-note').hidden = !note;
  put($('sets'), (sets.sets || []).map((p) => kept('set/' + p.folder, [p, sets.blocked], () => setCard(p, sets.blocked))));
  for (const i of s.items) if (i.job && i.job.busy) progress(i.id, i.job.done, i.job.total);
  for (const p of sets.sets || []) for (const i of p.items) if (i.busy) progress(p.folder + '/' + i.id, i.done || 0, i.size);
  drawUpdates(s);
  drawBranches(s);
  if (focus && document.activeElement === document.body) { const f = [...document.querySelectorAll('[data-key]')].find((e) => e.dataset.key === focus); if (f) f.focus({ preventScroll: true }); }
  $('update').hidden = !s.update;
  $('update-version').textContent = plain(s.update);
  const me = s.self, job = me.job || {};
  updating = !!job.busy;
  $('update-text').textContent = job.busy ? 'Updating…' + (job.total ? ' ' + mb(job.done) + ' of ' + mb(job.total) : '') :
    job.error ? job.error : mac ? 'The installer restarts; what you installed stays.' : 'The installer restarts; your tools and liveries stay.' + (me.state === 'none' ? ' It is then also in the Start menu.' : '');
  $('update-button').hidden = !me.state || !!job.busy;
  for (const k of ['updateSelf', 'updateTools']) $(k).checked = s.settings[k];
  $('self-state').textContent = (mac ? { here: 'Installed in Applications. Move it to the Bin to remove it.', same: 'Installed. Open it from Applications; this is the copy you downloaded.', other: 'Another version is installed.', none: 'Not installed; this is the copy you downloaded.' } : { here: 'Installed. Remove it in Windows Settings, under Apps.', same: 'Installed. Open it from the Start menu; this is the file you downloaded.', other: 'Another version is installed.', none: 'Not installed; this is the file you downloaded.' })[me.state] || 'Unknown';
  $('tools-dir').textContent = s.folders.tools;
  $('community-dir').textContent = s.folders.community || 'Microsoft Flight Simulator 2024 was not found';
  drawSims(s.sims || []);
  drawAddons(s.addons);
  // An outdated copy is updated, not installed.
  const offer = !s.update && (me.state === 'none' || me.state === 'other');
  $('self').hidden = !offer;
  $('self-text').textContent = me.state === 'other' ? 'Another version of this installer is installed on this PC.' : mac ? 'Keep this installer: put it into your Applications folder.' : 'Keep this installer: add it to the Start menu.';
  $('self-button').textContent = me.state === 'other' ? 'Replace it with this one' : 'Install the installer';
  const a = s.account, b = $('account-button');
  if (!s.sets.checking && s.items.every((i) => !i.checking)) offerTour(s.settings.toured);
  $('account-text').textContent =
    !a.available ? 'Sign-in for MyCrew comes in a later version. The tools and liveries need no account.' :
    a.signedIn ? 'You are signed in.' :
    a.waiting ? 'Finish signing in on the page that opened in your browser.' :
    a.error ? 'Sign-in failed: ' + a.error :
    mac ? 'MyCrew itself needs Windows and the simulator.' : 'Sign in to install MyCrew.';
  b.hidden = !a.available;
  $('to-account').hidden = !a.available;
  $('to-account').textContent = a.signedIn ? 'Account' : a.waiting ? 'Signing in…' : 'Sign in';
  $('to-account').className = a.signedIn ? '' : 'main';
  toAccount = () => { turnTo('mycrew'); if (!a.signedIn && !a.waiting) b.click(); };
  b.textContent = a.signedIn ? 'Sign out' : a.waiting ? 'Start again' : 'Sign in';
  b.onclick = () => call('POST', a.signedIn ? '/api/signout' : '/api/signin').catch((e) => say(e.message)).then(refresh);
}

function end(text) {
  stopped = true;
  clearTimeout(timer);
  const s = el('section');
  s.append(el('p', text));
  document.querySelector('main').replaceChildren(s);
  document.querySelector('aside').remove();
  document.querySelector('footer').remove();
  step = -1;
  $('tour').remove();
  $('tour-frame').remove();
  say('');
  window.close(); // works in the installer's own window; a browser tab may stay
}

async function refresh() {
  clearTimeout(timer);
  if (stopped) return;
  let wait = updating ? 500 : 5000;
  try {
    const s = await (await call('GET', '/api/state')).json();
    if (lost) say('');
    const now = JSON.stringify(s);
    // Drawn only on a change, so the keyboard focus stays where it is.
    if (now !== last) { last = now; draw(s); }
    if (s.account.waiting || s.sets.checking || (s.addons && s.addons.checking) || (s.self.job && s.self.job.busy) || (s.sets.sets || []).some((p) => p.items.some((i) => i.busy)) || s.items.some((i) => i.checking || (i.job && i.job.busy))) wait = 500;
  } catch (e) {
    if (updating && e instanceof TypeError) { end('The new version is starting. You can close this window.'); return; }
    const off = e instanceof TypeError;
    say(off ? 'The installer is not running. Start it again.' : e.message);
    lost = off;
  }
  clearTimeout(timer);
  timer = setTimeout(refresh, wait);
}

$('quit').onclick = async () => {
  try { await call('POST', '/api/quit'); } catch (e) { say(e.message); return; }
  end('The installer has closed. You can close this window.');
};

$('message-close').onclick = () => say('');

// turnTo changes the page, each keeping its place.
const views = ['tools', 'liveries', 'games', 'mycrew', 'settings'], places = {}, pane = $('pane');
let view = 'tools';
function turnTo(next) {
  if (next === view) return;
  places[view] = pane.scrollTop;
  view = next;
  for (const v of views) $(v === 'settings' ? v : 'view-' + v).hidden = v !== view;
  mark();
  pane.scrollTop = places[view] || 0;
}
const mark = () => { for (const b of document.querySelectorAll('nav button')) b.dataset.view === view ? b.setAttribute('aria-current', 'page') : b.removeAttribute('aria-current'); };
for (const b of document.querySelectorAll('nav button')) b.onclick = () => turnTo(b.dataset.view);
mark();

// A window of an app: no page menu, except where text can be copied.
addEventListener('contextmenu', (e) => { if (!e.target.closest('.path, .err, #message')) e.preventDefault(); });
addEventListener('dragstart', (e) => e.preventDefault());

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
  try { await call('POST', '/api/self/install'); say('Installed. You find DreamBuiltSim.com Installer in ' + (mac ? 'your Applications folder.' : 'the Start menu.'), true); } catch (e) { say(e.message); }
  b.disabled = false;
  last = '';
  refresh();
};

// Closing the window ends the installer; a reload comes back in time.
addEventListener('pagehide', () => {
  if (!stopped) fetch('/api/closing', { method: 'POST', headers: { 'X-Installer-Key': key }, keepalive: true });
});
refresh();
