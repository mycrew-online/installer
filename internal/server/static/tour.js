'use strict';
// The tour: Captain Hale and First Officer Berg show the installer on the real
// page. Where they ask for a click, the tour goes on when it is made.
const steps = [
  { who: 'hale', face: 'smile', text: 'Welcome aboard. I’m Captain Hale, and this is my first officer, Berg. Shall we show you around? It takes a minute.', next: 'Show me around', end: 'Not now' },
  { who: 'berg', view: 'tools', at: '#tools > li', text: 'These are free tools. Install puts one on this computer. After that, you open and remove it right here.' },
  { who: 'hale', at: '[data-view=liveries]', skip: () => mac, ask: true, text: 'Liveries have a page of their own. Go ahead, open it.', done: () => view === 'liveries' },
  { who: 'berg', view: 'liveries', at: '#sets .pick', skip: () => mac || !document.querySelector('#sets .pick'), ask: true, text: 'You pick liveries one at a time. Open Choose liveries and have a look at the list.', done: () => !!document.querySelector('#sets .pick[open]') },
  { who: 'berg', view: 'liveries', at: '#liveries', skip: () => mac || document.querySelector('#sets .pick'), text: 'Your liveries go straight into the simulator’s Community folder.' },
  { who: 'hale', view: 'liveries', skip: () => mac, text: 'One rule from me: close the simulator first. It holds its liveries open while it runs, so nothing can be changed until then.' },
  { who: 'berg', at: '[data-view=mycrew]', ask: true, text: 'And this page is where the two of us come in. Open MyCrew.', done: () => view === 'mycrew' },
  { who: 'hale', view: 'mycrew', at: '#account-button', skip: () => $('account-button').hidden, face: 'smile', text: 'With a MyCrew account you sign in here, and we join you in the cockpit. The tools and liveries never need one.' },
  { who: 'hale', view: 'mycrew', skip: () => !$('account-button').hidden, face: 'smile', text: 'Soon you’ll sign in here with a MyCrew account, and we’ll join you in the cockpit. The tools and liveries never need one.' },
  { who: 'berg', at: '#to-settings', ask: true, text: 'Last stop: updates. Open Settings.', done: () => view === 'settings' },
  { who: 'berg', view: 'settings', at: '#updateTools', box: '.set', text: 'Once it’s installed, the installer keeps itself up to date. Tick the second box, and your tools and liveries follow.' },
  { who: 'hale', at: '#self', skip: () => $('self').hidden, text: 'If you want to keep the installer, this button does it.' },
  { who: 'hale', face: 'smile', text: 'That’s all of it. If you want to go round again, the tour is in Settings. Have a good flight!', next: 'Finish' },
];
const names = { hale: 'Captain Hale', berg: 'First Officer Berg' };
let step = -1, met = false, from = null;

const target = (s) => {
  const e = s.at && document.querySelector(s.at), t = e && s.box ? e.closest(s.box) : e;
  return t && t.offsetParent !== null ? t : null;
};

function startTour() {
  from = document.activeElement;
  $('tour').hidden = false;
  stepTo(0, 1);
  requestAnimationFrame(follow);
}

function stepTo(n, way) {
  while (steps[n] && steps[n].skip && steps[n].skip()) n += way;
  if (!steps[n]) { endTour(); return; }
  step = n;
  const s = steps[n];
  if (s.view) turnTo(s.view);
  met = !!(s.done && s.done()); // done before it was asked for
  $('tour-face').src = '/static/crew/' + s.who + '-' + (s.face || 'neutral') + '.webp';
  $('tour-name').textContent = names[s.who];
  $('tour-text').textContent = s.text;
  $('tour-back').hidden = n === 0;
  $('tour-next').textContent = s.next || 'Next';
  $('tour-end').textContent = s.end || 'End tour';
  $('tour-end').hidden = n === steps.length - 1;
  const shown = steps.filter((x, i) => i === n || !x.skip || !x.skip());
  $('tour-count').textContent = shown.indexOf(s) + 1 + ' of ' + shown.length;
  const t = target(s);
  if (t && !t.closest('.top')) t.scrollIntoView({ block: t.offsetHeight > innerHeight / 3 ? 'start' : 'center' });
  $('tour').focus({ preventScroll: true });
}

// follow keeps the frame on its target, and goes on when what was asked is done.
function follow() {
  if (step < 0) return;
  const s = steps[step], t = target(s), f = $('tour-frame');
  f.hidden = !t;
  if (t) {
    const r = t.getBoundingClientRect();
    f.style.transform = 'translate(' + (r.left - 6) + 'px,' + (r.top - 6) + 'px)';
    f.style.width = r.width + 12 + 'px';
    f.style.height = r.height + 12 + 'px';
  }
  if (s.done && !met && s.done()) stepTo(step + 1, 1);
  requestAnimationFrame(follow);
}

function endTour() {
  step = -1;
  $('tour').hidden = $('tour-frame').hidden = true;
  turnTo('tools');
  call('POST', '/api/settings', { toured: true }).catch(() => {}); // it is then offered again
  if (from && from !== document.body && from.offsetParent) from.focus({ preventScroll: true });
}

$('tour-next').onclick = () => {
  const s = steps[step];
  // Next does what was asked, for those who would rather watch.
  if (s.ask && !s.done()) { const t = target(s); if (t) { t.tagName === 'DETAILS' ? (t.open = true) : t.click(); if (s.done()) met = true; } }
  stepTo(step + 1, 1);
};
$('tour-back').onclick = () => stepTo(step - 1, -1);
$('tour-end').onclick = endTour;
$('tour-start').onclick = startTour;
addEventListener('keydown', (e) => { if (e.key === 'Escape' && step >= 0) endTour(); });

// offerTour starts it by itself, the first time the installer is used.
let offered = false;
function offerTour(toured) {
  if (offered) return;
  offered = true;
  if (!toured) startTour();
}
