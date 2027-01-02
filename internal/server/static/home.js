'use strict';
// The front page below its banner: parts the player can hide, move and choose
// from in Settings > Home page.

// What is new, for the "From DreamBuiltSim" part: the first three that fit are
// shown. go is a page here; href is one of ours on the web.
const news = [
  { tag: 'New', title: 'Czech Air Force A319', text: 'The government’s two Airbuses, 2801 and 3085, for your Fenix.', img: '/static/liveries/czech-air-force-a319-1.webp', fit: 'contain', go: () => { pick('fenix'); turnTo('liveries'); }, mac: false },
  { tag: 'In Prague', title: 'Fly our simulator', text: 'A seat, a yoke, three screens. Come and fly it, or bring it to your event.', img: '/static/promo/simulator-prague.jpg', href: 'https://dreambuiltsim.com/#simulator' },
  { tag: 'Coming 2027', title: 'Games of our own', text: 'Work the tower, or build an airport and run its day.', img: '/static/promo/teaser-vector-pro.webp', over: 'Vector, Vector.pro, Airport Manager', go: () => turnTo('games') },
  { tag: 'Journal', title: '2027 in the hangar', text: 'What we are building this year, and why.', img: '/static/promo/mycrew-stand.webp', href: 'https://dreambuiltsim.com/journal/' },
];

const parts = [
  { id: 'quick', name: 'Quick access' },
  { id: 'news', name: 'From DreamBuiltSim' },
  { id: 'liveries', name: 'Liveries by aircraft', mac: false },
  { id: 'mycrew', name: 'MyCrew' },
  { id: 'tools', name: 'Tools' },
];

// The player's order; a hidden part has a "-" before it. Parts that came with
// a later version follow at the end.
function homeParts(saved) {
  const list = [];
  for (const k of saved || []) {
    const p = parts.find((x) => x.id === k.replace(/^-/, ''));
    if (p && !list.some((x) => x.id === p.id)) list.push({ ...p, on: k[0] !== '-' });
  }
  for (const p of parts) if (!list.some((x) => x.id === p.id)) list.push({ ...p, on: true });
  return list;
}

// What quick access can hold. Without a choice: what is installed, and the
// player's own aircraft.
function shortcuts(s) {
  const list = [];
  for (const i of s.items) {
    if (i.access !== 'guest' || i.community || i.game || i.soon) continue;
    const runs = i.installed && i.exe && !i.startedByOthers;
    list.push({ id: i.id, name: i.name, note: runs ? 'Open' : i.installed ? 'Installed' : 'Get it', open: runs, usual: runs, go: () => turnTo('tools') });
  }
  if (!mac) for (const p of planes) list.push({ id: 'plane-' + p.id, name: p.short || p.name, note: 'Liveries', usual: p.id === s.best, go: () => { pick(p.id); turnTo('liveries'); } });
  list.push({ id: 'updates', name: 'Updates', note: 'Check now', usual: true, go: () => { turnTo('settings'); part('updates'); $('check').click(); } });
  list.push({ id: 'help', name: 'Help', note: 'Write to us', go: () => turnTo('help') });
  return list;
}

function shortcut(q) {
  const b = q.open ? button('', '/api/items/' + q.id + '/open') : el('button');
  b.className = 'shortcut';
  b.dataset.key = 'quick/' + q.id;
  b.append(el('b', q.name), el('small', q.note));
  if (!q.open) b.onclick = q.go;
  return b;
}

function newsCard(n) {
  const e = n.href ? el('a', '', 'plane news') : el('button', '', 'plane news'), i = el('img'), t = el('span');
  if (n.href) Object.assign(e, { href: n.href, target: '_blank', rel: 'noreferrer' }); else e.onclick = n.go;
  i.src = n.img;
  i.alt = '';
  if (n.fit !== 'contain') i.className = 'photo';
  if (n.over) { e.append(el('strong', n.over)); e.classList.add('dim'); }
  t.append(el('em', n.tag), el('b', n.title), el('small', n.text));
  e.append(i, t);
  return e;
}

function drawHome(s) {
  const every = homeParts(s.settings.home), now = every.filter((p) => !mac || p.mac !== false);
  put($('home-parts'), every.map((p) => $('home-' + p.id)));
  for (const p of every) $('home-' + p.id).hidden = !p.on || !now.includes(p);

  const all = shortcuts(s), pins = s.settings.quick;
  const shown = pins ? pins.map((id) => all.find((q) => q.id === id)).filter(Boolean) : all.filter((q) => q.usual);
  put($('home-quick-list'), shown.map((q) => kept('quick/' + q.id, [q.note, q.open], () => shortcut(q))));
  if (!shown.length) $('home-quick').hidden = true;
  put($('home-news-list'), news.filter((n) => !mac || n.mac !== false).slice(0, 3).map((n) => kept('news/' + n.title, 0, () => newsCard(n))));

  // The same, to be chosen from in the settings.
  const save = async (change) => {
    try { await call('POST', '/api/settings', change); } catch (e) { say(e.message); }
    last = '';
    refresh();
  };
  const order = (list) => save({ home: list.map((p) => (p.on ? '' : '-') + p.id) });
  put($('home-order'), now.map((p, n) => kept('part/' + p.id, [n, now.length, now.map((x) => [x.id, x.on])], () => {
    const li = el('li'), l = el('label'), box = el('input'), acts = el('div', '', 'actions');
    box.type = 'checkbox';
    box.checked = p.on;
    box.dataset.key = 'part/' + p.id;
    box.onchange = () => order(now.map((x) => (x.id === p.id ? { ...x, on: box.checked } : x)));
    l.append(box, el('span', p.name));
    for (const [label, d] of [['Up', -1], ['Down', 1]]) {
      const b = el('button', label);
      b.dataset.key = 'part/' + p.id + label;
      b.setAttribute('aria-label', 'Move ' + p.name + ' ' + label.toLowerCase());
      b.disabled = !now[n + d];
      b.onclick = () => { const list = [...now]; [list[n], list[n + d]] = [list[n + d], list[n]]; order(list); };
      acts.append(b);
    }
    li.append(l, acts);
    return li;
  })));
  const on = shown.map((q) => q.id);
  put($('quick-choice'), all.map((q) => kept('choice/' + q.id, [q.note, on], () => {
    const l = el('label'), box = el('input');
    box.type = 'checkbox';
    box.checked = on.includes(q.id);
    box.dataset.key = 'choice/' + q.id;
    box.onchange = () => save({ quick: box.checked ? [...on, q.id] : on.filter((x) => x !== q.id) });
    l.append(box, el('span', q.id.startsWith('plane-') ? q.name + ' liveries' : q.name));
    return l;
  })));
  $('theme').value = s.settings.theme || '';
  document.documentElement.style.colorScheme = s.settings.theme || '';
  $('theme').onchange = () => save({ theme: $('theme').value });
  $('home-reset').onclick = () => save({ home: null, quick: null, theme: '' });
}

$('home-mycrew-go').onclick = () => turnTo('mycrew');
$('home-change').onclick = () => { turnTo('settings'); part('home'); };
