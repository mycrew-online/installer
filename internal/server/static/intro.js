'use strict';
// The intro: a short film the first time the installer is opened, and once more
// whenever it is a new one: give INTRO a new name then. A scene is a picture or
// a clip (video: 'name.mp4' in /static/promo/) with words over it, for ms.
const INTRO = '2027-01-clips';
const scenes = [
  { ms: 4000, video: 'innsbruck-takeoff.mp4', title: 'Welcome to DreamBuiltSim', text: 'Add-ons for your simulator, from a flight-sim studio near Prague.' },
  { ms: 4200, look: 'fleet', front: ['/static/liveries/wanted-a320-ok-wse-2.webp', '/static/liveries/mycrew-livery-c172-1.webp', '/static/liveries/czech-air-force-a319-1.webp'], title: 'New paint for your aircraft', text: 'Liveries for the Cessna 172, the Fenix family and the FlyByWire A32NX.', mac: false },
  { ms: 5000, video: 'innsbruck-valley.mp4', title: 'Free tools', text: 'A live map of your airport, and more for builders.' },
  { ms: 4200, look: 'duo', front: ['/static/crew/hale.webp', '/static/crew/berg.webp'], title: 'Fly with a crew', text: 'MyCrew, coming in 2027.' },
  { ms: 4200, look: 'games', front: ['/static/promo/teaser-vector.webp', '/static/promo/teaser-vector-pro.webp', '/static/promo/teaser-airport-manager.webp'], title: 'And games of our own', text: 'Vector, Vector.pro and Airport Manager, coming in 2027.' },
];
const calm = matchMedia('(prefers-reduced-motion: reduce)');
let film = null; // what plays: its scenes, the one shown, its time so far
let introSeen = false, afterIntro = null;

function playIntro(then) {
  const list = scenes.filter((s) => !mac || s.mac !== false);
  afterIntro = then || null;
  $('intro-marks').replaceChildren(...list.map(() => { const m = el('span'); m.append(el('i')); return m; }));
  $('intro').showModal();
  film = { list, at: -1, t: 0, last: 0 };
  scene(0);
  requestAnimationFrame(roll);
}

function scene(n) {
  if (!film.list[n]) { endIntro(); return; }
  const s = film.list[n], box = el('div', '', 'scene ' + (s.video ? 'clip' : s.look || '')), stage = $('intro-stage');
  film.at = n;
  film.t = 0;
  if (s.video) {
    const v = el('video');
    Object.assign(v, { src: '/static/promo/' + s.video, muted: true, playsInline: true, autoplay: !calm.matches });
    v.className = 'back';
    box.append(v);
  } else if (s.back) {
    const i = el('img', '', 'back');
    i.src = '/static/promo/' + s.back;
    i.alt = '';
    box.append(i);
  }
  for (const f of s.front || []) { const i = el('img', '', 'front'); i.src = f; i.alt = ''; box.append(i); }
  // The scene before stays below until this one has faded in.
  while (stage.children.length > 1) stage.firstChild.remove();
  stage.append(box);
  const words = $('intro-words');
  words.replaceChildren(el('h2', s.title), el('p', s.text));
  words.classList.remove('in');
  void words.offsetWidth; // so that the words come in again
  words.classList.add('in');
}

// roll moves the marks on, and the film to its next scene. It waits while the
// window is hidden, and for a click when motion is not wanted.
function roll(now) {
  if (!film) return;
  const step = film.last ? Math.min(now - film.last, 100) : 0;
  film.last = now;
  if (!document.hidden && !calm.matches) film.t += step;
  const ms = film.list[film.at].ms, bars = $('intro-marks').children;
  for (let i = 0; i < bars.length; i++) bars[i].firstChild.style.transform = 'scaleX(' + (i < film.at || calm.matches && i === film.at ? 1 : i > film.at ? 0 : Math.min(1, film.t / ms)) + ')';
  if (film.t >= ms) scene(film.at + 1);
  requestAnimationFrame(roll);
}

function endIntro() {
  if (!film) return;
  film = null;
  if ($('intro').open) $('intro').close();
  $('intro-stage').replaceChildren();
  call('POST', '/api/settings', { intro: INTRO }).catch(() => {}); // it then plays again
  const then = afterIntro;
  afterIntro = null;
  if (then) then();
}

$('intro-skip').onclick = endIntro;
$('intro-stage').onclick = () => film && scene(film.at + 1);
$('intro').oncancel = (e) => { e.preventDefault(); endIntro(); };
$('intro').onclose = endIntro;
$('intro').onkeydown = (e) => { if (film && e.key === 'ArrowRight') scene(film.at + 1); if (film && e.key === 'ArrowLeft') scene(Math.max(0, film.at - 1)); };
$('intro-again').onclick = () => playIntro();

// offerIntro plays it by itself when this one has not been seen; then goes on.
function offerIntro(seen, then) {
  if (film) return;
  if (introSeen || seen === INTRO) { introSeen = true; then(); return; }
  introSeen = true;
  playIntro(then);
}
