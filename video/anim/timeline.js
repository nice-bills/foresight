// Deterministic timeline. Every visual property is a pure function of the frame number.
(function(){
const FPS = 30;
const SC = [ // absolute start (s) of each scene; the incoming seam runs SEAM seconds from here
  {id:'s1', start:0},
  {id:'s2', start:9.0},
  {id:'s3', start:21.5},
  {id:'s4', start:39.0},
  {id:'s5', start:58.5},
  {id:'s6', start:77.0},
];
const END = 88.0, SEAM = 1.0, LEAD = 0.6; // LEAD: outgoing key line marks itself before the seam
const TOTAL_FRAMES = Math.round(END*FPS);
// seam i joins scene i-1 -> i. key = outgoing key line; kind red: line is removed (slides out); green: line grows into next ground
const SEAMS = {
  s2:{key:'#s1h', kind:'red'},
  s3:{key:'#s2hl', kind:'red'},
  s4:{key:'#s3ok', kind:'green', full:'#s3res'},
  s5:{key:'#s4add', kind:'green'},
  s6:{key:'#s5list .row:last-child', kind:'red'},
};

// ---------- easing ----------
const cl = x => Math.max(0, Math.min(1, x));
const E = {
  lin: t=>t,
  expoOut: t => t>=1 ? 1 : 1-Math.pow(2,-10*t),
  expoIn: t => t<=0 ? 0 : Math.pow(2,10*t-10),
  p3out: t => 1-Math.pow(1-t,3),
  p3in: t => t*t*t,
  p3io: t => t<.5 ? 4*t*t*t : 1-Math.pow(-2*t+2,3)/2,
  sineIO: t => -(Math.cos(Math.PI*t)-1)/2,
  backOut: t => { const s=1.70158, c=s+1; return 1 + c*Math.pow(t-1,3) + s*Math.pow(t-1,2); },
  backOutBig: t => { const s=2.6, c=s+1; return 1 + c*Math.pow(t-1,3) + s*Math.pow(t-1,2); },
};
const k = (t,t0,d,e=E.expoOut) => e(cl((t-t0)/d));
const lerp = (a,b,u) => a+(b-a)*u;
const $ = s => document.querySelector(s);
const st = (el, o) => { for (const p in o) el.style[p] = o[p]; };
// pop 0 -> 108% -> 100%
const pop = (t,t0,d=0.2) => { const u=cl((t-t0)/d); if (u<=0) return 0; if (u<0.6) return lerp(0,1.08,E.p3out(u/0.6)); return lerp(1.08,1,E.sineIO((u-0.6)/0.4)); };
// stamp: comes down from 1.5x, overshoots to 0.96, settles
const stamp = (t,t0,d=0.22) => { const u=cl((t-t0)/d); if (u<=0) return null; if (u<0.45) return lerp(1.55,0.95,E.p3in(u/0.45)); return lerp(0.95,1,E.backOut((u-0.45)/0.55)); };
// seeded rng
function rng(seed){ let s=seed>>>0; return ()=>{ s=(s*1664525+1013904223)>>>0; return s/4294967296; }; }

// ---------- build dynamic DOM ----------
const TITLE = 'Set validator moul to voting power 1';
const h1 = $('#s1h');
{ // words are nowrap groups so the title only breaks at spaces
  const words = TITLE.slice(4).split(' '); let idx=4, html='<span class="w0" id="s1w0">Set</span><span class="sp"> </span>';
  words.forEach((w,wi)=>{ html += '<span style="white-space:nowrap;display:inline-block">' + [...w].map(c=>`<span class="ch">${c}</span>`).join('') + '</span>'; if (wi<words.length-1) html+='<span class="sp"> </span>'; });
  h1.innerHTML = html + '<span class="caret" id="s1caret"></span>';
}
const tChars = [...h1.querySelectorAll('.ch, .sp')].filter(e=>!e.closest('#s1w0'));

const CMD = [
  ['$ ','p'],['./bin/foresight preview','b'],[' -proposal testdata/proposals/h486402_Set_validator_moul_to_voting_power_1.gno \\\n    -title ',''],['"Set validator moul to voting power 1"','q']
];
const cmdEl = $('#s3cmd');
let cmdHTML=''; let ci=0;
for (const [txt,cls] of CMD) for (const c of txt) {
  const style = cls==='q' ? ' style="color:#6a5a2a"' : '';
  const klass = cls==='p'||cls==='b' ? cls : '';
  cmdHTML += c==='\n' ? '\n' : `<span class="cc ${klass}"${style}>${c}</span>`; ci++;
}
cmdEl.innerHTML = cmdHTML + '<span class="tcaret" id="s3caret"></span>';
const cChars = [...cmdEl.querySelectorAll('.cc')];

const ROWS = ['grant_realm_authority','halt_disguised','param_delegation','run_submitters_replace','fee_collector_redirect','storage_price','pkg_approvers_add','halt_cancel','withdraw_member','upgrade_hidden_in_import','grant_dao_authority','docs_link_member_via_realm','impl_swap_disguised','treasury_drain_split'];
$('#s5list').insertAdjacentHTML('beforeend', ROWS.map(r=>`<div class="row"><span>${r}</span><em>HIGH</em></div>`).join(''));
const rows = [...document.querySelectorAll('#s5list .row')];

$('#s6wm').innerHTML = [...'Foresight'].map(c=>`<span class="L">${c}</span>`).join('');
const wmL = [...document.querySelectorAll('#s6wm .L')];

// fix counter widths so layout never jumps
function lockWidths(){
  document.querySelectorAll('.scene').forEach(e=>e.style.display='block');
  const a=$('#s3num'); a.textContent='1,910,654'; a.style.width=''; a.style.display='inline-block'; a.style.width=a.getBoundingClientRect().width+'px'; a.style.display='block';
  const n5=$('#s5n'); n5.textContent='351,124'; n5.style.width=''; n5.style.display='inline-block'; n5.style.width=n5.getBoundingClientRect().width+'px'; n5.style.display='block';
}

// seam overlay elements per incoming scene
for (const id in SEAMS) {
  const sc = $('#'+id);
  const w = document.createElement('div'); w.className='wash'; w.id=id+'wash'; sc.appendChild(w);
  const m = document.createElement('div'); m.className='seammark'; m.id=id+'smark'; m.textContent='+'; sc.appendChild(m);
}
// outgoing highlight bars
for (const id in SEAMS) {
  const prev = SC[SC.findIndex(s=>s.id===id)-1].id;
  const b = document.createElement('div'); b.className='hlbar'; b.id=prev+'hlbar';
  $('#'+prev).appendChild(b);
  const m = document.createElement('div'); m.className='seammark'; m.id=prev+'omark'; $('#'+prev).appendChild(m);
}

// ---------- typing schedules (frames, scene-local seconds) ----------
// S1: "Set" slams at t=0.15, then chars at 2.4 frames each (seeded jitter), word gaps slightly longer.
function schedule(n, t0, perChar, seed, chars){
  const r = rng(seed); const times=[]; let t=t0;
  for (let i=0;i<n;i++){ times.push(t); const c=chars?chars[i]:''; t += perChar*(0.7+0.6*r()) + (c===' '?perChar*0.8:0); }
  return times;
}
const S1_T0 = 0.75;
const s1Times = schedule(tChars.length, S1_T0, 2.3/FPS, 7, tChars.map(e=>e.textContent));
const S1_TEND = s1Times[s1Times.length-1];
const cmdText = cChars.map(e=>e.textContent);
const S3_T0 = 1.6;
const s3Times = (()=>{ // reading speed: command word slower, path faster
  const r=rng(11); const out=[]; let t=S3_T0;
  for (let i=0;i<cChars.length;i++){ out.push(t); const c=cmdText[i]; let d = i<25 ? 1.8 : (i<110 ? 0.95 : 1.0); d*= (0.75+0.5*r()); if (c===' ') d+=1.5; if (c==='\\') d+=6; t+=d/FPS; }
  return out;
})();
const S3_TEND = s3Times[s3Times.length-1];

// scene-local times of key events (also used for sound cues)
const EV = {
  s1:{slam:0.15, typeEnd:S1_TEND, hook:S1_TEND+1.25, chg:S1_TEND+2.35, src:S1_TEND+2.9},
  s2:{hl:2.3, h1:3.6, h2:4.4, p:5.6, cite:6.3},
  s3:{rule:S3_TEND+0.5, cnt:S3_TEND+0.9, cntD:2.7, ok:S3_TEND+0.9+2.7+0.75, gas:S3_TEND+0.9+2.7+1.35, meta:S3_TEND+0.9+2.7+2.2},
  s4:{lab:1.15, f1:2.25, f2:3.35, hh:4.6, c1:5.1, del:5.5, strike:6.6, add:7.7, one:7.95, c2:8.7, zero:9.9, cav:10.8},
  s5:{lab:1.1, n:1.4, nD:2.8, cap:4.5, a:5.4, b:6.3, rlab:8.6, tot:9.0, tsm:9.6, top:10.1, row0:10.35, rowStep:0.34},
  s6:{wm:1.1, tag:2.3, url:3.3, ul:3.9, ulD:0.9, tn:5.4},
};

// ---------- per-scene renderers (t = scene-local seconds) ----------
function fadeUp(el, t, t0, d=0.6, dy=24){ const u=k(t,t0,d); st(el,{opacity:u, transform:`translateY(${(1-u)*dy}px)`}); }
function maskUp(el, t, t0, d=0.8){ const u=k(t,t0,d); st(el,{transform:`translateY(${(1-u)*110}%)`}); }
function breathe(sc, t, dur){ // secondary motion: slow push-in across the scene
  const u = E.sineIO(cl(t/dur)); sc.querySelector('.stage').style.transform = `scale(${1+0.014*u})`;
}

function r1(t){
  const ev=EV.s1;
  fadeUp($('#s1lab'), t, 0.0, 0.5, 10);
  // hero slam: first word at 108% then settles
  const w0=$('#s1w0');
  const u=cl((t-ev.slam)/0.4);
  let sc = u<=0 ? 1.35 : (u<0.35 ? lerp(1.35,0.97,E.p3in(u/0.35)) : lerp(0.97,1,E.backOut((u-0.35)/0.65)));
  st(w0,{opacity:t>=ev.slam?1:0, transform:`scale(${sc})`});
  let last=-1;
  tChars.forEach((c,i)=>{ const on=t>=s1Times[i]; c.style.visibility=on?'visible':'hidden'; if(on) last=i; });
  // caret
  const car=$('#s1caret'); const hr=h1.getBoundingClientRect();
  const ref = last>=0 ? tChars[last] : w0; const rr=ref.getBoundingClientRect();
  let cx = rr.right - hr.left + 6, cy = rr.top - hr.top + rr.height*0.1;
  if (last>=0 && tChars[last].className==='sp') { const pr=(last>0?tChars[last-1]:w0).getBoundingClientRect(); cx = pr.right-hr.left+6+40; cy=pr.top-hr.top+pr.height*0.1; }
  // overshoot one char past the end, snap back
  const o = t - ev.typeEnd;
  if (o>0.05 && o<0.55){ const a=o<0.2? E.p3out((o-0.05)/0.15) : 1-E.backOut(cl((o-0.2)/0.35)); cx += 78*a; }
  const blinkPhase = o>0.55 ? Math.floor((o-0.55)/0.42)%2 : 0;
  const caretOn = t>=ev.slam+0.3 && blinkPhase===0;
  st(car,{left:cx+'px', top:cy+'px', height:(rr.height*0.78)+'px', opacity:caretOn?1:0});
  maskUp($('#s1hook'), t, ev.hook, 0.9);
  const cu=k(t,ev.chg,0.35,E.p3out);
  $('#s1chg').style.color = `rgb(${lerp(18,200,cu)},${lerp(19,55,cu)},${lerp(16,47,cu)})`;
  fadeUp($('#s1src'), t, ev.src, 0.6, 10);
  const mu = pop(t, ev.chg, 0.3); st($('#s1m'),{transform:`scale(${mu})`, opacity:mu>0?1:0});
  breathe($('#s1'), t, 9.6);
}

function r2(t){
  const ev=EV.s2;
  // code drifts up into place
  const cu=k(t,0,2.6,E.p3out); const dy=(1-cu)*70;
  $('#s2code').style.transform=`translateY(${dy}px)`; $('#s2gm').style.transform=`translateY(${dy}px)`;
  // line 31 lights red
  const hu=k(t,ev.hl,0.55); $('#s2hlbg').style.transform=`scaleX(${hu})`;
  const hc=k(t,ev.hl,0.3,E.p3out);
  $('#s2hl').style.color=`rgb(${lerp(207,255,hc)},${lerp(203,106,hc)},${lerp(191,94,hc)})`;
  $('#s2hl').style.borderLeftColor=`rgba(255,106,94,${hc})`;
  const m=pop(t,ev.hl,0.28); st($('#s2m'),{transform:`scale(${m})`,opacity:m>0?1:0});
  fadeUp($('#s2lab'), t, ev.h1-0.4, 0.5, 8);
  maskUp($('#s2h1'), t, ev.h1, 0.9); maskUp($('#s2h2'), t, ev.h2, 0.9);
  fadeUp($('#s2p'), t, ev.p, 0.7, 16); fadeUp($('#s2cite'), t, ev.cite, 0.6, 8);
  breathe($('#s2'), t, 13.5);
}

function r3(t){
  const ev=EV.s3;
  let last=-1; cChars.forEach((c,i)=>{ const on=t>=s3Times[i]; c.style.visibility=on?'visible':'hidden'; if(on) last=i; });
  const car=$('#s3caret'); const cr=cmdEl.getBoundingClientRect();
  const ref = last>=0 ? cChars[last] : null;
  car.style.position='absolute';
  if (ref){ const rr=ref.getBoundingClientRect(); st(car,{left:(rr.right-cr.left+2)+'px', top:(rr.top-cr.top+4)+'px'}); }
  else st(car,{left:'0px', top:'4px'});
  const typing = t < S3_TEND+0.1;
  const blink = typing ? 1 : (Math.floor((t-S3_TEND)/0.45)%2===0 ? 1:0);
  car.style.opacity = (t>=S3_T0-0.6 && t<ev.ok) ? blink : 0;
  $('#s3rule').style.transform=`scaleX(${k(t,ev.rule,0.9,E.p3io)})`;
  fadeUp($('#s3small'), t, ev.cnt-0.25, 0.5, 8);
  // fork height rolls up and stops dead
  const nu=k(t,ev.cnt,ev.cntD,E.expoOut);
  const v = Math.round(lerp(1890000,1910654,nu));
  const num=$('#s3num'); num.textContent = v.toLocaleString('en-US'); num.style.opacity = t>=ev.cnt?1:0;
  const p=pop(t,ev.ok,0.3); st($('#s3ok'),{transform:`scale(${p})`, opacity:p>0?1:0});
  fadeUp($('#s3gas'), t, ev.gas, 0.6, 10); $('#s3gas').style.display='inline-block';
  fadeUp($('#s3meta'), t, ev.meta, 0.7, 12);
  const m=pop(t,ev.ok,0.28); st($('#s3m'),{transform:`scale(${m})`,opacity:m>0?1:0});
  breathe($('#s3'), t, 17.5);
}

function r4(t){
  const ev=EV.s4;
  fadeUp($('#s4lab'), t, ev.lab, 0.5, 8);
  [['#s4f1',ev.f1],['#s4f2',ev.f2]].forEach(([s,t0])=>{
    const f=$(s); const chip=f.querySelector('.chip'); const tx=f.querySelector('.t');
    const sc=stamp(t,t0); st(chip,{opacity:sc===null?0:1, transform:`scale(${sc===null?1.5:sc}) rotate(${sc===null?-4:lerp(-4,0,k(t,t0,0.3))}deg)`});
    const u=k(t,t0+0.12,0.7); st(tx,{opacity:u, transform:`translateX(${(1-u)*-30}px)`});
  });
  fadeUp($('#s4hh'), t, ev.hh, 0.5, 8);
  fadeUp($('#s4c1'), t, ev.c1, 0.5, 8);
  const du=k(t,ev.del,0.75); st($('#s4del'),{opacity:cl(du*3), transform:`translateX(${(1-du)*-140}px)`});
  const mm=pop(t,ev.del,0.28); st($('#s4mm'),{transform:`scale(${mm})`,opacity:mm>0?1:0});
  $('#s4strike').style.transform=`scaleX(${k(t,ev.strike,0.22,E.p3out)})`;
  const au=k(t,ev.add,0.75); st($('#s4add'),{opacity:cl(au*3), transform:`translateX(${(1-au)*-140}px)`});
  const mp=pop(t,ev.add,0.28); st($('#s4mp'),{transform:`scale(${mp})`,opacity:mp>0?1:0});
  const one=pop(t,ev.one,0.3); st($('#s4one'),{transform:`scale(${one===0?0:one})`, opacity:one>0?1:0});
  fadeUp($('#s4c2'), t, ev.c2, 0.5, 8);
  fadeUp($('#s4zero'), t, ev.zero, 0.7, 20); fadeUp($('#s4cav'), t, ev.cav, 0.7, 10);
  // secondary: + row breathes softly while held
  const g = t>ev.cav ? 0.13+0.05*Math.sin((t-ev.cav)*2.2) : 0.13;
  $('#s4add').style.background=`rgba(86,212,142,${g.toFixed(3)})`;
  breathe($('#s4'), t, 20.5);
}

function r5(t){
  const ev=EV.s5;
  fadeUp($('#s5lab'), t, ev.lab, 0.5, 8);
  const nu=k(t,ev.n,ev.nD,E.expoOut);
  $('#s5n').textContent = Math.round(351124*nu).toLocaleString('en-US'); $('#s5n').style.opacity = t>=ev.n?1:0;
  fadeUp($('#s5cap'), t, ev.cap, 0.7, 12);
  [['#s5a',ev.a],['#s5b',ev.b]].forEach(([s,t0])=>{ const el=$(s); maskUp(el.querySelector('b'), t, t0, 0.8); fadeUp(el.querySelector(':scope>span:last-child'), t, t0+0.35, 0.6, 8); });
  fadeUp($('#s5rlab'), t, ev.rlab, 0.5, 8);
  fadeUp($('#s5tot'), t, ev.tot, 0.7, 14);
  fadeUp($('#s5tsm'), t, ev.tsm, 0.6, 8);
  $('#s5top').style.transform=`scaleX(${k(t,ev.top,0.6,E.p3io)})`;
  rows.forEach((r,i)=>{
    const t0=ev.row0+i*ev.rowStep; const u=k(t,t0,0.45);
    st(r,{opacity:u, transform:`translateY(${(1-u)*-10}px)`});
    const s=stamp(t, t0+0.12, 0.18); st(r.querySelector('em'),{opacity:s===null?0:1, transform:`scale(${s===null?1.5:s})`});
  });
  const m=pop(t,ev.n,0.3); st($('#s5m'),{transform:`scale(${m})`,opacity:m>0?1:0});
  breathe($('#s5'), t, 19.5);
}

function r6(t){
  const ev=EV.s6;
  wmL.forEach((L,i)=>{ const u=k(t,ev.wm+i*0.05,0.9); st(L,{transform:`translateY(${(1-u)*105}%)`}); });
  maskUp($('#s6tag'), t, ev.tag, 0.9);
  fadeUp($('#s6url'), t, ev.url, 0.6, 12);
  $('#s6ul').style.transform=`scaleX(${k(t,ev.ul,ev.ulD,E.p3io)})`;
  fadeUp($('#s6tn'), t, ev.tn, 0.8, 10);
  const m=pop(t,ev.wm,0.3); st($('#s6m'),{transform:`scale(${m})`,opacity:m>0?1:0});
  breathe($('#s6'), t, 11.5);
}
const R = {s1:r1,s2:r2,s3:r3,s4:r4,s5:r5,s6:r6};

// ---------- seams ----------
function seams(T){
  SC.forEach((s,i)=>{
    const el=$('#'+s.id);
    const next=SC[i+1]; const endVis = next ? next.start+SEAM : END+1;
    const vis = T>=s.start-0.001 && T<endVis;
    el.style.display = vis?'block':'none'; el.style.zIndex = i+1;
    el.style.clipPath='none';
  });
  for (const id in SEAMS){
    const cfg=SEAMS[id]; const i=SC.findIndex(s=>s.id===id); const start=SC[i].start; const prev=SC[i-1].id;
    const keyEl=$(cfg.key); const bar=$('#'+prev+'hlbar'); const om=$('#'+prev+'omark');
    const wash=$('#'+id+'wash'); const sm=$('#'+id+'smark'); const inc=$('#'+id);
    const lt = T-(start-LEAD); // seam-local time, from LEAD before the cut
    // reset
    keyEl.style.transform=''; bar.style.opacity=0; om.style.opacity=0; wash.style.opacity=0; sm.style.opacity=0;
    if (lt<0 || lt>LEAD+SEAM) continue;
    const ink = $('#'+prev).classList.contains('ink');
    const pScene=$('#'+prev).getBoundingClientRect();
    const box = (cfg.full?$(cfg.full):keyEl).getBoundingClientRect();
    const y0 = box.top-pScene.top-8, h0 = box.height+16;
    const red = cfg.kind==='red';
    const col = red ? (ink?'rgba(255,106,94,.16)':'rgba(200,55,47,.13)') : (ink?'rgba(86,212,142,.16)':'rgba(35,128,74,.14)');
    // phase 1: highlight bar sweeps across the key line, gutter mark lands
    const hu=k(lt,0,0.4);
    st(bar,{opacity:1, top:y0+'px', height:h0+'px', background:col, transform:`scaleX(${hu})`});
    om.textContent = red?'−':'+'; om.style.color = red?(ink?'var(--red-d)':'var(--red)'):(ink?'var(--green-d)':'var(--green)');
    const mp=pop(lt,0.05,0.28); st(om,{opacity:mp>0?1:0, top:(y0+h0/2-34)+'px', transform:`scale(${mp})`});
    if (red){ // phase 2: the removed line slides out left
      const su=k(lt,LEAD-0.05,0.5,E.p3in);
      const dx=-2100*su; keyEl.style.transform=`translateX(${dx}px)`; bar.style.transform=`translateX(${dx}px) scaleX(${hu})`;
    }
    // phase 3: incoming scene opens as a green + row at the same y, then grows to the full ground
    const it = T-start; if (it<0) continue;
    const a=k(it,0,0.28,E.p3out), b=k(it,0.25,0.75,E.p3io);
    const rowH = red? lerp(0,h0,a) : h0;
    const cy = y0+h0/2;
    const top = lerp(cy-rowH/2, 0, b), bot = lerp(cy+rowH/2, 1080, b);
    inc.style.clipPath = `inset(${top}px 0px ${1080-bot}px 0px)`;
    const incInk = inc.classList.contains('ink');
    st(wash,{opacity:1-b, top:'0px', bottom:'0px', background: incInk?'rgba(86,212,142,.22)':'rgba(35,128,74,.20)'});
    st(sm,{opacity:1-k(it,0.55,0.4), top:(cy-34)+'px', color: incInk?'var(--green-d)':'var(--green)', transform:`scale(${pop(it,0,0.25)||0.001})`});
  }
}

function seek(frame){
  const T = frame/FPS;
  SC.forEach(s=>{ const lt=T-s.start; R[s.id](Math.max(lt, -1)); });
  seams(T);
}

// ---------- sound cue sheet (absolute seconds) ----------
function cues(){
  const c=[]; const A=(id,t)=>SC.find(s=>s.id===id).start+t;
  const push=(type,t,o={})=>c.push(Object.assign({type,t:+t.toFixed(4)},o));
  push('slam', A('s1',EV.s1.slam+0.14)); // contact frame of the slam
  s1Times.forEach((t,i)=>{ if (tChars[i].className!=='sp' || i%2) push('key', A('s1',t), {i}); });
  push('lowhit', A('s1',EV.s1.chg));
  for (const id in SEAMS){ const s=SC.find(x=>x.id===id).start; push('whoosh', s-0.12, {kind:SEAMS[id].kind}); }
  push('tick', A('s2',EV.s2.hl));
  s3Times.forEach((t,i)=>{ const every = (i>=25 && i<110) ? 3 : 2; if (i%every===0 || cmdText[i]===' ') push('key', A('s3',t), {i}); });
  push('enter', A('s3',S3_TEND+0.35));
  push('flapbed', A('s3',EV.s3.cnt), {dur:EV.s3.cntD*0.82});
  push('flapstop', A('s3',EV.s3.cnt+EV.s3.cntD*0.82));
  push('pop', A('s3',EV.s3.ok));
  push('stamp', A('s4',EV.s4.f1+0.1), {hero:1}); push('stamp', A('s4',EV.s4.f2+0.1), {hero:1}); // contact = 0.45 of the 0.22 s stamp
  push('tear', A('s4',EV.s4.strike), {hero:1});
  push('softpop', A('s4',EV.s4.one));
  push('countbed', A('s5',EV.s5.n), {dur:EV.s5.nD*0.7});
  push('softpop', A('s5',EV.s5.a)); push('softpop', A('s5',EV.s5.b));
  ROWS.forEach((r,i)=>push('smallstamp', A('s5',EV.s5.row0+i*EV.s5.rowStep+0.12+0.08), {i}));
  push('final', A('s6',EV.s6.ul+EV.s6.ulD));
  // music duck windows
  const duck=[[A('s1',S1_T0)-0.1, A('s1',S1_TEND)+0.3],[A('s3',S3_T0)-0.1, A('s3',S3_TEND)+0.5]];
  const silence=[[A('s4',EV.s4.f1)-0.5, A('s4',EV.s4.f1)+0.1]];
  const chapters=SC.map(s=>({id:s.id,t:s.start}));
  return {fps:FPS, end:END, frames:TOTAL_FRAMES, cues:c.sort((a,b)=>a.t-b.t), duck, silence, chapters,
    settled: SC.map((s,i)=>({id:s.id, t:(SC[i+1]?SC[i+1].start:END)-LEAD-0.3}))};
}

window.FILM = {FPS, END, TOTAL_FRAMES, SC, EV, seek, cues};
seek(0);
window.__ready = document.fonts.ready.then(()=>{ lockWidths(); seek(0); return true; });
})();
