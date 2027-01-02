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

const listed = (l) => new Intl.ListFormat('en').format(l);

// needs says why an entry is suggested, or what else has to be there for it.
function needs(it) {
  const out = [], lacks = it.lacks || [];
  if (!it.community && !it.installed && !it.elsewhere && !it.blocked && !it.soon && it.has && !lacks.some((n) => !n.for)) out.push(el('p', 'Suggested for you: you have ' + listed(it.has) + '.', 'suggested'));
  for (const n of lacks) {
    const p = el('p', 'You also need ' + n.name + (n.for ? ' for ' + n.for : '') + '. It was not found on this ' + (mac ? 'Mac' : 'PC') + '. ', 'note');
    if (n.url) p.append(link('How to get it', n.url));
    out.push(p);
  }
  return out;
}

// pics are the pictures of liveries, by the id of an entry: file and title.
let pics = {};
fetch('/static/liveries/index.json').then((r) => r.json()).then((p) => {
  pics = p;
  for (const k in made) delete made[k];
  last = '';
  refresh();
}).catch(() => {}); // the lists work without them

const shots = (id, title) => (pics[id] || []).map(([file, name]) => ({ src: '/static/liveries/' + file, title: name ? title + ', ' + name : title }));

// picture is a small one that opens the viewer on all of them.
function picture(all, n, key) {
  const b = el('button', '', 'pic'), i = el('img');
  b.dataset.key = key + '/pic' + n;
  b.setAttribute('aria-label', 'Show ' + all[n].title);
  i.src = all[n].src;
  i.alt = '';
  i.loading = 'lazy';
  b.append(i);
  b.onclick = () => look(all, n);
  return b;
}

// strip is a row of pictures, one for each livery.
function strip(all, at, key) {
  const d = el('div', '', 'strip');
  d.append(...at.map((n) => picture(all, n, key)));
  return d;
}

let shown = [], shownAt = 0;
function look(all, n) {
  shown = all;
  shownAt = (n + all.length) % all.length;
  $('viewer-img').src = all[shownAt].src;
  $('viewer-img').alt = all[shownAt].title;
  $('viewer-title').textContent = all[shownAt].title;
  $('viewer-count').textContent = shownAt + 1 + ' of ' + all.length;
  $('viewer-prev').hidden = $('viewer-next').hidden = all.length < 2;
  if (!$('viewer').open) $('viewer').showModal();
}
$('viewer-prev').onclick = () => look(shown, shownAt - 1);
$('viewer-next').onclick = () => look(shown, shownAt + 1);
$('viewer-close').onclick = () => $('viewer').close();
$('viewer').onclick = (e) => { if (e.target === $('viewer')) $('viewer').close(); };
$('viewer').onkeydown = (e) => { if (e.key === 'ArrowLeft') look(shown, shownAt - 1); else if (e.key === 'ArrowRight') look(shown, shownAt + 1); };

// card is one application's row: what it is, how it stands, what can be done.
function card(it) {
  const li = el('li'), what = el('div', '', 'what'), acts = el('div', '', 'actions');
  li.dataset.type = it.type || '';
  what.append(el('h3', it.name), el('p', it.summary));
  const v = [];
  if (it.installed) v.push(it.installed === 'added by hand' ? 'Added by you' : 'Installed ' + plain(it.installed));
  if (it.latest && !(it.installed && it.selfUpdates)) v.push(it.installed === it.latest ? 'up to date' : 'Latest ' + plain(it.latest) + (it.size ? ' (' + mb(it.size) + ')' : ''));
  if (it.soon) v.push('Coming soon');
  if (it.checking) v.push('Looking for the latest version…');
  if (v.length) what.append(el('p', v.join(' · '), 'version'));
  if (it.elsewhere) what.append(el('p', 'You already have this ' + it.elsewhere + '. Installing it here adds a second copy.', 'note'));
  what.append(...needs(it));
  if (it.problem) what.append(el('p', it.problem, 'err'));
  if (it.blocked) what.append(el('p', it.blocked, 'note'));
  if (it.job && it.job.error) what.append(el('p', it.job.error, 'err'));
  if (it.files && it.installed && !(it.job && it.job.busy)) {
    what.append(el('p', (it.files.length > 1 ? 'Open the one for you. ' : '') + it.opensWith + (it.files.length > 1 ? ' then asks' : ' asks') + ' you to confirm.', 'note'));
    const groups = new Map();
    it.files.forEach((f, n) => { if (!groups.has(f.group)) groups.set(f.group, []); groups.get(f.group).push(button(f.label, '/api/items/' + it.id + '/open?file=' + n)); });
    for (const [name, all] of groups) { const row = el('p', '', 'files'); if (name) row.append(el('span', name)); row.append(...all); what.append(row); }
  }
  const more = folds('item/' + it.id, 'Details', 'more-info');
  if (it.requires) more.append(el('p', 'Needs ' + it.requires + '.'));
  more.append(el('p', 'Licence: ' + it.licence + '.'));
  if (it.path) more.append(el('p', it.path + (it.exe ? (mac ? '/' : '\\') + it.exe : ''), 'path'));
  const own = shots(it.id, it.name);
  if (own.length) what.append(strip(own, own.map((_, n) => n), it.id));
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

const homes = { fenix: 'https://fenixsim.com/', fbw: 'https://flybywiresim.com/', fsltl: 'https://www.fslivetrafficliveries.com/' };

// setCard is one airline's liveries for an aircraft, as a gallery.
function setCard(p, blocked) {
  const li = el('li'), head = el('div', '', 'set-head');
  const have = p.items.filter((i) => i.installed).length;
  head.append(el('h3', p.title), el('p', p.items.length + (p.items.length === 1 ? ' package' : ' liveries') + (have ? ', ' + have + ' installed' : ''), 'version'));
  li.append(head);
  if (p.blocked) {
    li.append(el('p', p.blocked, 'note'));
    if (p.byHand && !blocked) {
      const acts = el('div', '', 'actions');
      acts.append(button('Manage it here', '/api/sets/' + p.folder + '/adopt', '', 'Let the installer manage ' + p.title + '? The files stay as they are. From then on you can install, update and remove its liveries here.'));
      li.append(acts);
    }
  }
  // Every picture of the set, and where each livery's first one is in it.
  const all = [], first = {};
  for (const i of p.items) { const s = shots(i.id, i.title); if (s.length) first[i.id] = all.length; all.push(...s); }
  if (p.items.length === 1 && all.length > 1) li.append(strip(all, all.slice(0, 8).map((_, n) => n), p.folder));
  const ul = el('ul', '', p.items.length === 1 ? 'gallery single' : 'gallery');
  for (const i of p.items) {
    const row = el('li'), name = el('div', i.title, 'name'), acts = el('div', '', 'actions'), at = '/api/sets/' + p.folder + '/' + i.id + '/';
    row.dataset.type = i.type || '';
    if (i.installed) row.className = 'have';
    name.append(el('small', [i.type, i.size ? mb(i.size) : i.id === 'added-by-hand' ? '' : 'No longer listed', i.busy ? '' : i.waiting ? 'Waiting' : i.outdated ? 'Update available' : i.installed ? 'Installed' : ''].filter(Boolean).join(' · ')));
    if (i.id in first && p.items.length > 1) row.append(picture(all, first[i.id], p.folder + '/' + i.id));
    row.append(name);
    const say = (b, what) => { b.setAttribute('aria-label', what + ' ' + i.title); return b; };
    if (i.cancel) acts.append(say(button('Cancel', at + 'cancel'), 'Cancel'));
    if (!blocked && !p.blocked && !i.busy && !i.waiting) {
      if ((!i.installed || i.outdated) && !p.missing) acts.append(say(button(i.outdated ? 'Update' : 'Install', at + 'install', 'main'), i.outdated ? 'Update' : 'Install'));
      if (i.installed) acts.append(say(button('Remove', at + 'remove', '', 'Remove ' + i.title + ' from the simulator?'), 'Remove'));
    }
    if (i.busy) row.append(bar(p.folder + '/' + i.id, 'Working on ' + i.title), el('small', 'Working…'));
    if (i.error) row.append(el('p', i.error, 'err'));
    if (acts.children.length) row.append(acts);
    ul.append(row);
  }
  li.append(ul);
  return li;
}

// The aircraft there are liveries for. Each has a picture for its tile and one
// for its banner: an entry of the picture list and which of its pictures.
const planes = [
  { id: 'c172', name: 'Cessna 172', note: 'The one that comes with Microsoft Flight Simulator 2024, with the G1000 or classic gauges.', tile: ['mycrew-livery-c172', 1], big: ['mycrew-livery-c172', 1] },
  { id: 'fenix', name: 'Fenix A319, A320, A321', short: 'Fenix', note: 'For the Fenix add-on in Microsoft Flight Simulator 2024. Choose them one at a time.', tile: ['wanted-a320-ok-wse', 0], big: ['wanted-a320-ok-wse', 1] },
  { id: 'fbw', name: 'FlyByWire A32NX', short: 'A32NX', note: 'For the free FlyByWire add-on in Microsoft Flight Simulator 2024. Choose them one at a time.', tile: ['wtd_a32nx_ok-wna', 0], big: ['wtd_a32nx_ok-wna', 0] },
  { id: 'fsltl', name: 'AI traffic', note: 'Our airlines among the other traffic at your airport, for the FSLTL traffic models.', tile: ['wanted-fsltl-traffic', 2], big: ['wanted-a320-ok-wsg', 1] },
];
let plane = '', type = '';
const setsOf = (p, s) => (s.sets.sets || []).filter((x) => x.folder.includes(p.id));
const packsOf = (p, s) => s.items.filter((i) => i.plane === p.id && i.access === 'guest');

// about counts an aircraft's liveries. The packs for the Cessna have one picture for each.
function about(p, s) {
  const sets = setsOf(p, s), packs = packsOf(p, s), all = sets.flatMap((x) => x.items);
  const count = (i) => (pics[i.id] || [1]).length;
  return {
    total: packs.reduce((n, i) => n + count(i), 0) + all.length,
    have: packs.filter((i) => i.installed).reduce((n, i) => n + count(i), 0) + all.filter((i) => i.installed).length,
    missing: [...new Set(sets.flatMap((x) => x.missing || []))],
    there: p.id === 'c172' ? packs.some((i) => i.has) : sets.length > 0 && !sets.some((x) => x.missing),
  };
}

function setImg(id, [entry, n]) {
  const s = shots(entry, '')[n];
  $(id).hidden = !s;
  if (s && $(id).getAttribute('src') !== s.src) $(id).src = s.src;
}

function planeTile(p, a, where, go) {
  const what = a.missing.length ? 'Add-on not found' : a.total ? a.total + (p.id === 'fsltl' ? ' packages' : ' liveries') + (a.have ? ', ' + a.have + ' installed' : '') : '';
  const on = where === 'pick' && plane === p.id;
  return kept('plane/' + where + p.id, [what, on, a.there], () => {
    const b = el('button', '', 'plane'), s = shots(p.tile[0], '')[p.tile[1]], i = el('img');
    b.dataset.key = 'plane/' + where + p.id;
    if (s) { i.src = s.src; i.alt = ''; b.append(i); }
    const t = el('span', p.name);
    t.append(el('small', what));
    b.append(t);
    if (where === 'pick') b.setAttribute('aria-pressed', on);
    b.onclick = go;
    return b;
  });
}

function pick(id) { plane = id; type = ''; last = ''; refresh(); }

function drawLiveries(s) {
  const info = new Map(planes.map((p) => [p.id, about(p, s)]));
  // First the aircraft the player has; the Cessna comes with the simulator.
  const best = planes.find((p) => p.id !== 'c172' && p.id !== 'fsltl' && info.get(p.id).there) || planes[0];
  if (!plane && !s.sets.checking) plane = best.id;
  const now = planes.find((p) => p.id === (plane || best.id)), a = info.get(now.id);
  put($('planes'), planes.map((p) => planeTile(p, info.get(p.id), 'pick', () => pick(p.id))));
  put($('home-planes'), planes.map((p) => planeTile(p, info.get(p.id), 'home', () => { pick(p.id); turnTo('liveries'); })));
  $('plane-title').textContent = now.name;
  $('plane-text').textContent = now.note;
  setImg('plane-img', now.big);
  const need = $('plane-need'), words = a.missing.length ? 'You also need ' + listed(a.missing) + '. It was not found in your simulator. ' : '';
  if (need.dataset.words !== words) { need.dataset.words = words; need.replaceChildren(words); if (words && homes[now.id]) need.append(link('How to get it', homes[now.id])); }
  need.hidden = !words;
  put($('liveries'), packsOf(now, s).map((i) => kept(i.id, i, () => card(i))));
  const sets = setsOf(now, s), blocked = s.sets.blocked;
  put($('sets'), sets.map((p) => kept('set/' + p.folder, [p, blocked], () => setCard(p, blocked))));
  // Single types of an aircraft family.
  const types = [...new Set([...packsOf(now, s).map((i) => i.type), ...sets.flatMap((p) => p.items.map((i) => i.type))].filter(Boolean))].sort();
  $('types').hidden = types.length < 2;
  if (!types.includes(type)) type = '';
  put($('types'), types.length < 2 ? [] : ['', ...types].map((t) => kept('type/' + t, t === type, () => { const b = el('button', t || 'All'); b.dataset.key = 'type/' + t; if (t === type) b.setAttribute('aria-current', 'true'); b.onclick = () => { type = t; last = ''; refresh(); }; return b; })));
  for (const t of document.querySelectorAll('.gallery > li, #liveries > li')) t.hidden = !!type && t.dataset.type !== type;

  // The front page greets the player with what they have.
  const sim = (s.sims || []).find((f) => f.community), b = info.get(best.id), fits = planes.filter((p) => p.short && info.get(p.id).there).map((p) => (p.id === 'fenix' ? 'the Fenix A320 family' : 'the FlyByWire A32NX'));
  if (mac) {
    $('hero-title').textContent = 'Tools for your Mac';
    $('hero-text').textContent = 'The liveries and the simulator need Windows.';
  } else if (!s.sets.checking) {
    $('hero-title').textContent = !sim ? 'Liveries and tools for your simulator' : (b.total - b.have ? b.total - b.have + ' liveries for your ' + (best.short || 'Cessna') : 'All painted: your ' + (best.short || 'Cessna') + ' has every livery');
    $('hero-text').textContent = !sim ? 'Microsoft Flight Simulator was not found on this PC, so liveries cannot be installed yet.' : 'You have ' + sim.name + (fits.length ? ' with ' + listed(fits) : '') + '. Our liveries and tools are free for non-commercial use.';
  }
  setImg('hero-img', best.big);
  $('hero-button').onclick = () => { if (mac) { turnTo('tools'); return; } pick(best.id); turnTo('liveries'); };
  $('hero-button').textContent = mac ? 'See the tools' : 'Browse liveries';
}

// toolTile is a tool on the front page; its page has the rest.
function toolTile(i) {
  const b = el('button', '', 'plane'), t = el('span', i.name);
  b.dataset.key = 'home/' + i.id;
  t.append(el('small', i.summary.split(/[.:](?: |$)/)[0] + '.'), el('small', i.installed ? 'Installed' : i.soon ? 'Coming soon' : 'Free', 'state'));
  b.append(t);
  b.onclick = () => turnTo('tools');
  return b;
}

// drawDone says where to find what was just installed.
let working = new Map();
function drawDone(s) {
  const now = new Map();
  for (const i of s.items) if (i.job && i.job.busy) now.set(i.id, !i.installed); else if (working.get(i.id) && i.installed) say(i.name + ' is installed. ' + (i.community ? 'You find it in the simulator, among the liveries of the aircraft.' : i.startedByOthers ? 'Copy its settings into your assistant.' : 'Open it from Tools whenever you like.'), true);
  for (const p of s.sets.sets || []) for (const i of p.items) {
    const id = p.folder + '/' + i.id;
    if (i.busy || i.waiting) now.set(id, !i.installed); else if (working.get(id) && i.installed) say(i.title + ' is installed. ' + (p.folder.includes('fsltl') ? 'You see it among the AI traffic.' : 'You find it in the simulator, among the liveries of the aircraft.'), true);
  }
  working = now;
}

// onMac takes out what is about Windows: the simulators and their liveries.
let mac = false;
function onMac() {
  mac = true;
  document.querySelector('[data-view=liveries]').hidden = true;
  for (const id of ['home-liveries', 'tab-simulator', 'sims', 'sims-row', 'sims-list', 'sims-note', 'found', 'community-label', 'community-dir']) $(id).hidden = true;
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

// The details for support leave out folders: they hold the player's name.
$('copy-details').onclick = async () => {
  const b = $('copy-details');
  try {
    const s = await (await call('GET', '/api/state')).json();
    const lines = ['DreamBuiltSim.com Installer ' + document.querySelector('.foot .version').firstChild.textContent, navigator.userAgent, ...(s.sims || []).map((f) => f.name + (f.store ? ', ' + f.store : '')), ...s.items.filter((i) => i.installed).map((i) => i.name + ' ' + i.installed + (i.job && i.job.error ? ' (' + i.job.error + ')' : '')), ...((s.sets && s.sets.sets) || []).flatMap((p) => p.items.filter((i) => i.installed).map((i) => i.title))];
    await navigator.clipboard.writeText(lines.join('\n'));
    b.textContent = 'Copied';
    setTimeout(() => { b.textContent = 'Copy details'; }, 2000);
  } catch (e) { say('Could not copy the details: ' + e.message); }
};

// What is in the simulator, read each time the list is opened.
$('found').ontoggle = async () => {
  if (!$('found').open) return;
  try {
    const own = (await (await call('GET', '/api/addons')).json()).filter((a) => a.community);
    $('found-text').textContent = own.length ? own.length + ' in your Community folder.' : 'None in your Community folder.';
    $('found-list').replaceChildren(...own.map((a) => { const li = el('li'), n = el('span', a.title); if (a.creator) n.append(el('small', a.creator)); li.title = a.folder; li.append(n, el('span', (a.version || '').split('-')[0])); return li; }));
  } catch (e) { $('found-text').textContent = 'The add-ons could not be read: ' + e.message; }
};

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
// upToDate is the status line's word on what is installed.
function upToDate(mine) {
  if (mine.some((i) => i.problem)) return 'Updates can’t be checked right now';
  const then = mine.filter((i) => i.asOf).map((i) => i.asOf).sort()[0];
  if (!then) return 'Everything is up to date';
  const d = new Date(then), today = d.toDateString() === new Date().toDateString();
  return 'Up to date, last checked ' + (today ? 'at ' + d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : 'on ' + d.toLocaleDateString());
}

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
  $('updates-text').textContent = busy ? busy : [all.length ? n(all.length) + ': ' + all.slice(0, 3).map((x) => x[0]).join(', ') + (all.length > 3 ? ' and ' + (all.length - 3) + ' more' : '') + '' : looking ? 'Checking for updates…' : waits ? '' : upToDate(s.items.filter((i) => i.installed)), waits ? n(waits) + ' for liveries, once the simulator is closed' : ''].filter(Boolean).join(' · ');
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
  put($('home-tools'), s.items.filter((i) => i.access === 'guest' && !i.community && !i.game).map((i) => kept('home/' + i.id, [i.installed, i.soon], () => toolTile(i))));
  // Nothing to install there until sign-in exists.
  put($('account'), s.account.available ? show((i) => i.access === 'account' && !i.game) : []);
  const sets = s.sets, note = sets.problem || sets.blocked || (sets.checking ? 'Looking for liveries…' : '');
  $('sets-note').textContent = note;
  $('sets-note').hidden = !note;
  drawLiveries(s);
  drawDone(s);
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
    job.error ? job.error : mac ? 'The installer restarts; what you installed stays.' : 'The installer restarts; your add-ons stay.' + (me.state === 'none' ? ' It is then also in the Start menu.' : '');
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
  if (!s.sets.checking && s.items.every((i) => !i.checking)) offerIntro(s.settings.intro, () => offerTour(s.settings.toured));
  $('account-text').textContent =
    !a.available ? 'Sign-in for MyCrew comes in a later version. Liveries and tools need no account.' :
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
  say(''); // while its place is still there
  const s = el('section');
  s.append(el('p', text));
  document.querySelector('main').replaceChildren(s);
  document.querySelector('aside').remove();
  document.querySelector('footer').remove();
  step = -1;
  $('tour').remove();
  $('tour-frame').remove();
  window.close(); // works in the installer's own window; a browser tab may stay
}

async function refresh() {
  clearTimeout(timer);
  if (stopped) return;
  let wait = updating ? 500 : 5000;
  try {
    const s = await (await call('GET', '/api/state')).json();
    if (stopped) return;
    if (lost) say('');
    const now = JSON.stringify(s);
    // Drawn only on a change, so the keyboard focus stays where it is.
    if (now !== last) { last = now; draw(s); }
    if (s.account.waiting || s.sets.checking || (s.addons && s.addons.checking) || (s.self.job && s.self.job.busy) || (s.sets.sets || []).some((p) => p.items.some((i) => i.busy)) || s.items.some((i) => i.checking || (i.job && i.job.busy))) wait = 500;
  } catch (e) {
    if (stopped) return;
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
const views = ['home', 'liveries', 'mycrew', 'tools', 'games', 'settings', 'help'], places = {}, pane = $('pane');
let view = 'home';
function turnTo(next) {
  if (next === view) return;
  places[view] = pane.scrollTop;
  view = next;
  pane.dataset.view = view;
  for (const v of views) $(v === 'settings' ? v : 'view-' + v).hidden = v !== view;
  mark();
  pane.scrollTop = places[view] || 0;
}
const mark = () => { for (const b of document.querySelectorAll('nav button')) b.dataset.view === view ? b.setAttribute('aria-current', 'page') : b.removeAttribute('aria-current'); };
for (const b of document.querySelectorAll('nav button')) b.onclick = () => turnTo(b.dataset.view);
mark();

$('home-mycrew').onclick = () => turnTo('mycrew');

// The parts of the settings.
for (const b of $('settings-tabs').children) b.onclick = () => part(b.dataset.tab);
function part(name) {
  for (const b of $('settings-tabs').children) b.dataset.tab === name ? b.setAttribute('aria-current', 'true') : b.removeAttribute('aria-current');
  for (const p of document.querySelectorAll('[data-panel]')) p.hidden = p.dataset.panel !== name;
}
part('updates');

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
