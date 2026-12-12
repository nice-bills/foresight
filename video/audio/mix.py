# Builds the film mix from the cue sheet (anim/cues.json) and CC0 sources in audio/wav.
# Every effect is placed on the frame of its visible cause; nothing is synthesised.
import json, sys, numpy as np, soundfile as sf
from scipy.signal import butter, sosfilt, fftconvolve

HERE = sys.argv[1]  # video/ dir
SR = 48000
cue = json.load(open(f'{HERE}/anim/cues.json'))
END = cue['end'] + 1.5
N = int(END * SR)
rng = np.random.default_rng(42)

def load(name):
    x, sr = sf.read(f'{HERE}/audio/wav/{name}.wav', always_2d=True); assert sr == SR
    return x.astype(np.float64)
def db(g): return 10 ** (g / 20)
def cut(x, t, dur, fade_in=0.002, fade_out=0.04, pre=0.01):
    a = max(0, int((t - pre) * SR)); b = min(len(x), int((t + dur) * SR)); y = x[a:b].copy()
    fi = max(1, int(fade_in * SR)); fo = max(1, int(fade_out * SR))
    y[:fi] *= np.linspace(0, 1, fi)[:, None]; y[-fo:] *= np.linspace(1, 0, fo)[:, None]
    return y
def take(x, t, dur, search=0.12, pre=0.012, **kw):  # cut so the take's peak sits `pre` after its start
    a = int(max(0, t - 0.02) * SR); b = int((t + search) * SR)
    pk = (a + np.abs(x[a:b]).max(1).argmax()) / SR
    return cut(x, pk, dur, pre=pre, **kw)
def pitch(y, ratio):  # resample: ratio>1 raises pitch
    n = int(len(y) / ratio); idx = np.arange(n) * ratio
    return np.stack([np.interp(idx, np.arange(len(y)), y[:, c]) for c in range(2)], 1)
def filt(y, kind, f, order=4):
    sos = butter(order, f, btype=kind, fs=SR, output='sos'); return sosfilt(sos, y, axis=0)
def norm_peak(y, peak_db=-1):
    return y * db(peak_db) / (np.abs(y).max() + 1e-9)

sfx = np.zeros((N, 2)); sub = np.zeros((N, 2))
def put(buf, y, t, gain_db=0, pre=0.01):
    a = int((t - pre) * SR)
    if a < 0: y = y[-a:]; a = 0
    b = min(N, a + len(y)); buf[a:b] += y[:b - a] * db(gain_db)

# ---- sources (all CC0, Freesound) ----
KB = load('771251_3316599'); STAMP_A = load('448474_9090982'); STAMP_B = load('461875_9681967')
STAMP_S = load('461888_9681967'); TW = load('550340_9250976'); TRAD = load('470710_9906084')
TEAR = load('140461_2522406'); BOOM = load('255111_2472317'); WH = load('701104_13504080')
FLAP = load('261244_2736862'); ROOM = load('744447_14793871')
M1 = load('868505_19169935'); M2 = load('868509_19169935')

# key takes: strong single keystrokes from the mechanical-keyboard recording
def onsets(x, thr=12, floor=-32, gap=0.12):
    m = np.abs(x).mean(1); w = int(SR * 0.01); n = len(m) // w
    e = 20 * np.log10(m[:n * w].reshape(n, w).max(1) + 1e-9); out = []; last = -99
    for i in range(15, n):
        if e[i] - e[i - 15:i].mean() > thr and e[i] > floor and (i - last) * 0.01 > gap: out.append((i * 0.01, e[i])); last = i
    return out
kon = [t for t, e in onsets(KB) if -20 < e < -10]
key_takes = [norm_peak(take(KB, t, 0.11, fade_out=0.05, pre=0.008), -6) for t in kon[:60:2]][:12]
small_takes = [norm_peak(take(STAMP_S, t, 0.35), -3) for t in (0.16, 3.25, 6.18, 9.14, 12.05)]
hero_takes = [norm_peak(take(STAMP_A, 3.16, 0.2, search=0.03, fade_out=0.07), -1), norm_peak(take(STAMP_B, 4.71, 0.6, search=0.06), -1)]
boom = norm_peak(cut(BOOM, 0.0, 3.5, fade_out=1.2, pre=0.0), -1)
boom_on = np.argmax(np.abs(boom).mean(1) > 0.3 * np.abs(boom).max()) / SR  # align its attack
boom_lp = filt(boom, 'low', 120)
whoosh = norm_peak(cut(WH, 0.0, 2.3, fade_out=0.4, pre=0), -3); wh_peak = 0.42
tick = norm_peak(take(TW, 2.55, 0.18), -3)
enter = norm_peak(take(TW, 4.74, 0.45), -3)
pop = norm_peak(take(TRAD, 0.49, 0.45, search=0.05), -3)
tear = norm_peak(cut(TEAR, 0.0, 0.37, pre=0, fade_out=0.08), -1)
flap = norm_peak(cut(FLAP, 10.5, 3.2, fade_out=0.02, pre=0), -3)
timer = pitch(norm_peak(cut(FLAP, 20.0, 3.5, fade_out=0.3, pre=0), -3), 1.12)  # count-up ticks: split-flap, higher and quieter

hero_t = []
for c in cue['cues']:
    t, ty = c['t'], c['type']
    if ty == 'key':
        y = key_takes[rng.integers(len(key_takes))]
        put(sfx, pitch(y, 1 + rng.uniform(-0.06, 0.06)), t + rng.uniform(-0.006, 0.006), -15 + rng.uniform(-1.5, 1.5))
    elif ty == 'slam':
        put(sfx, hero_takes[0], t, -10); put(sub, boom_lp, t + 0.0 - boom_on, -10, pre=0)
    elif ty == 'lowhit':
        put(sub, boom_lp, t - boom_on, -9, pre=0); put(sfx, filt(boom, 'low', 900), t - boom_on, -16, pre=0)
    elif ty == 'whoosh':
        put(sfx, filt(whoosh, 'high', 150), t + 0.25 - wh_peak, -15, pre=0)
    elif ty == 'tick':
        put(sfx, tick, t, -10)
    elif ty == 'enter':
        put(sfx, enter, t, -9)
    elif ty == 'flapbed':
        n = int(c['dur'] * SR); y = flap[:n].copy(); fo = int(0.03 * SR); y[-fo:] *= np.linspace(1, 0, fo)[:, None]
        put(sfx, y, t, -20, pre=0)
    elif ty == 'flapstop':
        put(sfx, key_takes[0], t, -8)
    elif ty == 'pop':
        put(sfx, pop, t, -8)
    elif ty == 'stamp':
        k = len(hero_t) % 2; put(sfx, hero_takes[k], t, -5); put(sub, boom_lp, t - boom_on, -8 - 2 * k, pre=0)
        put(sfx, filt(boom, 'band', [200, 2000]), t - boom_on, -20, pre=0); hero_t.append(t)
    elif ty == 'tear':
        put(sfx, tear, t - 0.12, -5);  # its peak lands as the strike line finishes
        put(sub, boom_lp, t - boom_on, -11, pre=0); hero_t.append(t)
    elif ty == 'softpop':
        put(sfx, pitch(small_takes[rng.integers(5)], 1.05), t, -13)
    elif ty == 'countbed':
        n = int(c['dur'] * SR); y = timer[:n].copy(); fo = int(0.15 * SR); y[-fo:] *= np.linspace(1, 0, fo)[:, None]
        put(sfx, y, t, -24, pre=0)
    elif ty == 'smallstamp':
        y = small_takes[c['i'] % 5]
        put(sfx, pitch(y, 1 + rng.uniform(-0.05, 0.05)), t, -14 + rng.uniform(-1.5, 1.5))
    elif ty == 'final':
        put(sub, boom_lp, t - boom_on, -8, pre=0); put(sfx, filt(boom, 'low', 1500), t - boom_on, -15, pre=0)
        hero_t.append(t)

# shared room on the effects bus: short decaying-noise impulse response, -20 dB wet
ir_len = int(0.55 * SR); env = np.exp(-np.arange(ir_len) / (0.11 * SR))
ir = np.stack([rng.standard_normal(ir_len) * env, rng.standard_normal(ir_len) * env], 1); ir /= np.sqrt((ir ** 2).sum(0))
ir = filt(ir, 'low', 6000)
wet = np.stack([fftconvolve(sfx[:, ch], ir[:, ch])[:N] for ch in range(2)], 1)
fx = sfx + wet * db(-20) + sub

# ---- music: tense bed under the film, resolving into the felt-piano track on the CTA ----
t_ax = np.arange(N) / SR
def env_points(pts):  # pts: [(t, db)], linear in dB
    ts, ds = zip(*pts); return db(np.interp(t_ax, ts, ds))
s6 = [c for c in cue['chapters'] if c['id'] == 's6'][0]['t']
music = np.zeros((N, 2))
m1 = M1[:N]; music[:len(m1)] += m1 * env_points([(0, -60), (0.4, -18), (8.6, -16), (10.5, -4), (s6 - 1.0, -4), (s6 + 2.0, -60), (END, -60)])[:len(m1), None]
m2_off = 0.0
m2 = M2[int(m2_off * SR): int(m2_off * SR) + (N - int((s6 - 1.0) * SR))]
a = int((s6 - 1.0) * SR); seg = np.zeros((N, 2)); seg[a:a + len(m2)] = m2
music += seg * env_points([(0, -60), (s6 - 1.0, -60), (s6 + 1.5, 3), (END - 3.5, 3), (END, -60)])[:, None]
# ducking: under typing, around hero hits, and a real silence before the first HIGH stamp
duck = np.zeros(N)
for a0, b0 in cue['duck']:
    duck = np.maximum(duck, np.interp(t_ax, [a0 - 0.3, a0, b0, b0 + 0.5], [0, 5, 5, 0]))
for h in hero_t:
    duck = np.maximum(duck, np.interp(t_ax, [h - 0.15, h, h + 0.9, h + 1.6], [0, 5, 5, 0]))
for a0, b0 in cue['silence']:
    duck = np.maximum(duck, np.interp(t_ax, [a0 - 0.35, a0, b0 - 0.02, b0 + 0.25], [0, 30, 30, 0]))
music *= db(-duck)[:, None]
roomtone = np.zeros((N, 2)); r = ROOM[:N]; roomtone[:len(r)] = r
sil = np.zeros(N)
for a0, b0 in cue['silence']:
    sil = np.maximum(sil, np.interp(t_ax, [a0 - 0.2, a0, b0 - 0.02, b0 + 0.1], [0, 1, 1, 0]))
mix = music + fx + roomtone * db(6) * (1 - sil)[:, None]
fo = int(1.4 * SR); mix[-fo:] *= np.linspace(1, 0, fo)[:, None]
fxs = fx + roomtone * db(6) * (1 - sil)[:, None]; fxs[-fo:] *= np.linspace(1, 0, fo)[:, None]
mus = music.copy(); mus[-fo:] *= np.linspace(1, 0, fo)[:, None]
sf.write(f'{HERE}/audio/stem_music.wav', mus.astype(np.float32), SR, subtype='FLOAT')
sf.write(f'{HERE}/audio/stem_fx.wav', fxs.astype(np.float32), SR, subtype='FLOAT')
sf.write(f'{HERE}/audio/mix_raw.wav', mix.astype(np.float32), SR, subtype='FLOAT')
json.dump({'hero': hero_t, 'key_takes': len(key_takes), 'kon': len(kon)}, open(f'{HERE}/audio/mix_info.json', 'w'))
for nm,y in [('pop',pop),('tick',tick),('enter',enter),('tear',tear)]+[('hero%d'%i,h) for i,h in enumerate(hero_takes)]+[('small%d'%i,h) for i,h in enumerate(small_takes)]:
    print(nm, 'peak at +%dms' % (np.abs(y).max(1).argmax()/SR*1000))
print('ok', len(key_takes), 'key takes; peak', 20 * np.log10(np.abs(mix).max()))
