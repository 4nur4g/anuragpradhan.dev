// How each cover drawing (DRAWINGS in bookshelf.ts) moves: the drawing's own
// geometry, redrawn at a moment `p` from 0 to 1. One entry per drawing, in the
// same order, each doing what its shape would do: the globe turns, the
// hourglass flips, the spiral winds. At 0 and at 1 every one is its still
// drawing, so nothing jumps, and they all share one length and one easing
// (play-art.ts), so together they read as one family.
import { arc, curve, ellipse, line, polar, range, rect, TAU, type Point } from "./bookshelf.ts";

const clamp = (v: number) => Math.min(1, Math.max(0, v));
/** 0 to 1, slow at both ends. */
const ease = (p: number) => { const t = clamp(p); return t < 0.5 ? 4 * t ** 3 : 1 - (-2 * t + 2) ** 3 / 2; };
/** 0 to 1 and back to 0. */
const swell = (p: number) => Math.sin(Math.PI * clamp(p)) ** 2;
/** The same, holding at 1 a while in the middle. */
const hold = (p: number) => ease(clamp(p) * 2.6) * (1 - ease((clamp(p) - 1) * 2.6 + 1));
/** `p` for one of several that take turns: `k` from 0, first, to 1, last;
 *  `s` is how far apart they are. */
const turn = (p: number, k: number, s = 0.6) => clamp(p * (1 + s) - k * s);
const mix = (a: number, b: number, t: number) => a + (b - a) * t;
const mod = (a: number, b: number) => ((a % b) + b) % b;
/** `count` places in a row and everyone moving up: where each stands, from -1
 *  (not there yet) to `count` (gone). `size` is 0 to 1, at the way in and out. */
const procession = (count: number, moved: number) => range(count + 1).map((i) => {
  const u = mod(i + moved, count + 1) - 1;
  return { u, size: clamp(Math.min(u + 1, count - u)) };
});
/** Wiped away along its length, then drawn again: the part showing. */
const wipe = (p: number): [number, number] => (p < 0.5 ? [ease(p * 2), 1] : [0, ease(p * 2 - 1)]);
const part = (x0: number, x1: number, y: number, [a, b]: [number, number]) => (b - a < 0.01 ? "" : line([[mix(x0, x1, a), y], [mix(x0, x1, b), y]]));

export const MOTIONS: ((p: number) => string[])[] = [
  // The stream flows, a wavelength along.
  (p) => range(9).map((i) => { const amp = 14 * Math.sin(((i + 1) / 10) * Math.PI); return curve((t) => [t * 168, 10 + i * 15 + amp * Math.sin(t * TAU * 2 + i * 0.35 - TAU * ease(p))]); }),
  // The signal goes out: waves leave the dot, and fade at the far end.
  (p) => [ellipse(7, 70, 6 + 2 * swell(p * 2)), ...procession(8, 3 * ease(p)).map(({ u, size }) => (size < 0.02 ? "" : arc(7, 70, 20 + u * 13, -0.095 * size, 0.095 * size)))],
  // The bars drop, one after the next, and come back.
  (p) => range(9).map((i) => { const h = (128 * Math.exp(-i * 0.32) + 5) * (1 - 0.82 * swell(turn(p, i / 8))); return rect(1 + i * 17, 136 - h, 10, h); }),
  // Frame after frame goes inside the last.
  (p) => [rect(1, 4, 132, 132), ...range(8).map((i) => { const u = mod(i + 3 * ease(p), 8), w = u > 7 ? 20 * (8 - u) : 132 - u * 16; return w < 0.5 ? "" : rect(67 - w / 2, 70 - w / 2, w, w); })],
  // The plugs pull out, move round one socket, and plug in.
  (p) => { const out = 11 * hold(p), by = ease((p - 0.2) / 0.6) / 8; return [ellipse(69, 70, 27), ellipse(69, 70, 11), ...range(8).flatMap((i) => { const a = i / 8 + by, u = Math.cos(a * TAU), v = Math.sin(a * TAU); const at = (d: number, w: number): Point => [69 + u * (d + out) - v * w, 70 + v * (d + out) + u * w]; return [line([at(41, -9), at(56, -9), at(56, 9), at(41, 9)], true), line([at(30, -4), at(41, -4)]), line([at(30, 4), at(41, 4)]), line([at(56, 0), at(67, 0)])]; })]; },
  // The filters close until they don't overlap, corner to corner, and open.
  (p) => range(3).flatMap((row) => range(3).map((col) => ellipse(30 + col * 38, 32 + row * 38, 29 - 14 * swell(turn(p, (row + col) / 4, 0.5))))),
  // The doors sink into the ground and rise, first one, then the other, each
  // arch inside further than the one around it.
  (p) => [39, 119].flatMap((cx, s) => range(5).map((i) => { const d = 38 - i * 6.6, y = mix(s ? 46 : 78, 134, (0.45 + i * 0.12) * swell(turn(p, s, 0.35))); return `M${cx - d} 134V${y}A${d} ${d} 0 0 1 ${cx + d} ${y}V134`; })),
  // The two systems pass through each other and change places.
  (p) => [-34, 34].flatMap((x) => range(5).map((i) => ellipse(82 + x * Math.cos(Math.PI * ease(p)), 70, 47 - i * 9))),
  // The nodes drift, each its own way, and the links hold.
  (p) => { const s = 9 * swell(p), pts = ([[14, 30], [62, 12], [112, 34], [146, 84], [98, 80], [46, 74], [18, 118], [78, 126], [132, 128]] as Point[]).map(([x, y], i): Point => { const a = i * 0.38 + ease(p) * (i % 2 ? 1 : -1); return [x + s * Math.cos(a * TAU), y + s * Math.sin(a * TAU)]; }); const e = [[0, 1], [1, 2], [2, 3], [2, 4], [1, 5], [0, 5], [4, 5], [5, 6], [6, 7], [4, 7], [7, 8], [3, 8], [4, 3]]; return [...pts.map(([x, y]) => ellipse(x, y, 8)), ...e.map(([a, b]) => { const [x, y] = pts[a], [u, v] = pts[b], k = 8 / Math.hypot(u - x, v - y); return line([[x + (u - x) * k, y + (v - y) * k], [u - (u - x) * k, v - (v - y) * k]]); })]; },
  // The drum empties to its floor, and fills.
  (p) => [...range(7).map((i) => ellipse(57, mix(20 + i * 16.7, 120.2, i ? hold(turn(p, (6 - i) / 6, 0.3)) : 0), 56, 17)), line([[1, 20], [1, 120]]), line([[113, 20], [113, 120]])],
  // The layers lift apart and settle, the bottom one first.
  (p) => range(7).map((i) => { const y = 31 + i * 13 + (i - 3) * 9 * swell(turn(p, (6 - i) / 6, 0.25)); return line([[67, y - 27], [133, y], [67, y + 27], [1, y]], true); }),
  // The globe turns: its meridians cross from one edge to the other.
  (p) => { const lon = [-90, -48.27, -23.76, 0, 23.76, 48.27, 90]; return [ellipse(69, 70, 67), ...range(6).map((i) => { const u = mod(i + 3 * ease(p), 6), k = Math.floor(u), w = 67 * Math.sin((mix(lon[k], lon[k + 1], u - k) / 360) * TAU); return Math.abs(w) < 0.05 ? line([[69, 3], [69, 137]]) : `M69 3A${Math.abs(w)} 67 0 0 ${w > 0 ? 1 : 0} 69 137`; }), ...[-45, -23, 0, 23, 45].map((y) => { const w = Math.sqrt(67 ** 2 - y ** 2); return line([[69 - w, 70 + y], [69 + w, 70 + y]]); })]; },
  // The thin slice goes once round the dial, the marks rising as it passes.
  (p) => { const at = -0.25 + ease(p), up = 9 * Math.min(1, 6 * swell(p)); return [ellipse(69, 70, 44), ...range(50).map((i) => { const far = Math.abs(mod(i / 50 - at - 0.015 + 0.5, 1) - 0.5); return line([polar(69, 70, 52, i / 50), polar(69, 70, (i % 5 ? 59 : 67) + up * Math.max(0, 1 - far / 0.09), i / 50)]); }), line([[69, 70], polar(69, 70, 44, at)]), line([[69, 70], polar(69, 70, 44, at + 0.03)])]; },
  // The three badges trade places, a third of the way round.
  (p) => ([[69, 38], [38, 92], [100, 92]] as Point[]).flatMap(([x, y], k, all) => { const [cx, cy] = [69, 74], [u, v] = all[[2, 0, 1][k]], from = Math.atan2(y - cy, x - cx), to = Math.atan2(v - cy, u - cx), e = ease(p), a = from + mod(to - from, TAU) * e, d = mix(Math.hypot(x - cx, y - cy), Math.hypot(u - cx, v - cy), e); return range(4).map((i) => ellipse(cx + d * Math.cos(a), cy + d * Math.sin(a), 36 - i * 9)); }),
  // The slipped band slides across, line by line, and slips again.
  (p) => range(11).map((i) => { const x = 11 + i * 13, o = x - 10 + 20 * swell(turn(p, i / 10, 0.5)); return line([[x, 4], [x, 44], [o, 51], [o, 84], [x, 91], [x, 136]]); }),
  // The two copies come into line for a moment, then part.
  (p) => [-1, 1].flatMap((s) => range(4).map((i) => { const c = s * Math.cos(Math.PI * ease(p)), x = 71 + 15 * c, y = 70 + 12 * c, d = 54 - i * 14; return line([[x, y - d], [x + d, y], [x, y + d], [x - d, y]], true); })),
  // The spiral winds in, one whole turn.
  (p) => [curve((t) => polar(69, 70, 68 * t, t * 6 + ease(p)), 360)],
  // Each screen moves into the next, away to the corner.
  (p) => { const at = (k: number) => rect(1 + 150 * (1 - k), 14 + 24 * (1 - k), 164 * k, 112 * k); return [at(1), ...range(8).map((i) => { const u = mod(i + 3 * ease(p), 8), k = u > 7 ? 0.78 ** 7 * (8 - u) : 0.78 ** u; return k < 0.004 ? "" : at(k); })]; },
  // The sweep: every arc brushed down to the floor, then drawn over again.
  (p) => [...range(9).map((i) => { const [a, b] = wipe(turn(p, i / 8, 0.3)); return b - a < 0.01 ? "" : arc(1, 136, 28 + i * 13, -0.25 + a * 0.25, -0.25 + b * 0.25); }), line([[1, 4], [1, 136], [133, 136]])],
  // The squares turn a quarter, the outer one leading.
  (p) => range(9).map((i) => { const d = 70 * 0.84 ** i, a = ease(turn(p, i / 8, 0.35)) / 4; return line(range(4).map((k) => polar(51, 70, d, 0.125 + i * 0.028 + a + k / 4)), true); }),
  // The boxes turn on the spot, one after another.
  (p) => ([[63, 38], [32.7, 90.5], [93.3, 90.5]] as Point[]).flatMap(([x, y], b) => {
    const a = 35, by = ease(turn(p, b / 2, 0.35)) / 4;
    const top = range(4).map((k): Point => { const t = (k / 4 + by) * TAU; return [x + a * 0.866 * Math.cos(t), y - a / 2 + (a / 2) * Math.sin(t)]; });
    const down = ([u, v]: Point): Point => [u, v + a];
    // The sides facing us: at most two of the four.
    return [line(top, true), ...range(4).filter((k) => Math.sin((k / 4 + 0.125 + by) * TAU) > 0.001).map((k) => { const s = top[k], t = top[(k + 1) % 4]; return line([s, down(s), down(t), t]); })];
  }),
  // The queue moves up: one leaves at the front, one joins at the back.
  (p) => procession(9, 3 * ease(p)).map(({ u, size }) => { const w = 33 * size, x = u < 0 ? 1 + w : u > 8 ? 163 - w : 34 + u * 12; return w < 0.3 ? "" : ellipse(x, 70, w, 62); }),
  // The maze's rings turn against each other, like a lock's.
  (p) => { const by = (i: number) => (i % 2 ? -1 : 1) * ease(p); return range(6).map((i) => arc(69, 70, 67 - i * 11, 0.05 + i * 0.37 + by(i), 0.95 + i * 0.37 + by(i))).concat(range(5).map((i) => line([polar(69, 70, 67 - i * 11, 0.62 + i * 0.29 + by(i)), polar(69, 70, 56 - i * 11, 0.62 + i * 0.29 + by(i))]))); },
  // The trail catches up with the pointer, then it moves off again.
  (p) => range(5).map((k) => { const i = mix(k, 4, swell(turn(p, k / 4, 0.3))), x = 1 + i * 22, y = 4 + i * 13; return line([[x, y], [x, y + 72], [x + 19, y + 55], [x + 46, y + 55]], true); }),
  // Each cell turns to its next side, across the comb.
  (p) => range(3).flatMap((row) => range(row % 2 ? 3 : 4).map((col) => { const x = 21 + col * 36 + (row % 2) * 18, y = 36 + row * 33, q = turn(p, (x + y - 57) / 174); return line(range(6).map((k) => polar(x, y, 20 * (1 - 0.35 * swell(q)), (k + ease(q)) / 6 + 1 / 12)), true); })),
  // The five paths draw back into one, and fan out.
  (p) => range(5).flatMap((k) => range(3).map((i) => curve((t) => { const e = t * t * (3 - 2 * t); return [1 + t * 160, 70 + (i - 1) * 4 + (k - 2) * 28 * e * (1 - swell(turn(p, Math.abs(k - 2) / 2, 0.25)))]; }))),
  // The entries clear and are written again, a line at a time.
  (p) => range(12).flatMap((i) => { const a = [34, 58, 22, 46, 70, 30, 52, 26, 64, 40, 20, 56][i], b = [70, 32, 96, 54, 40, 84, 28, 92, 44, 62, 100, 36][i], y = 6 + i * 11.6, [s, e] = wipe(turn(p, i / 11)), all = a + b, k = a / all; return [part(1, 1 + a, y, [clamp(s / k), clamp(e / k)]), part(13 + a, 13 + a + b, y, [clamp((s - k) / (1 - k)), clamp((e - k) / (1 - k))])]; }),
  // Each server lights up, sends, and its line arrives in the browser.
  (p) => { const own = (i: number) => turn(p, i / 2, 0.5); return [...[14, 53, 92].flatMap((y, i) => [rect(1, y, 58, 32), ellipse(12, y + 16, 3.5 + 3 * swell(own(i) * 2.2)), line([[24, y + 16], [49, y + 16]])]), ...[30, 69, 108].flatMap((y, i) => { const q = own(i), x = 7 * Math.sin(TAU * 2 * q) * swell(q); return [line([[66 + Math.max(0, x), y], [88 + x, y]]), line([[82 + x, y - 5], [88 + x, y], [82 + x, y + 5]])]; }), rect(96, 14, 71, 110), line([[96, 32], [167, 32]]), ...[104, 113, 122].map((x) => ellipse(x, 23, 2.6)), rect(106, 42, 51, 28), ...[82, 93, 104].map((y, i) => part(106, 157 - i * 12, y, wipe(own(i))))]; },
  // The page opens to its full width, and is squeezed to nothing again.
  (p) => range(15).map((i) => { const u = (i - 7) / 7, w = 0.92 * swell(p); return curve((t) => [76 + u * 74 * mix(Math.abs(2 * t - 1) ** 1.6, 1, w), 4 + t * 132]); }),
  // The ring closes in on the nothing, turning, and opens.
  (p) => range(14).map((i) => { const [x, y] = polar(69, 70, 53 - 24 * swell(p), (i + 3 * ease(p)) / 14); return ellipse(x, y, 14 - 4 * swell(p)); }),
  // The hourglass is turned over.
  (p) => { const a = Math.PI * ease(p), c = Math.cos(a), s = Math.sin(a), at = (x: number, y: number): Point => [57 + (x - 57) * c - (y - 70) * s, 70 + (x - 57) * s + (y - 70) * c]; const bar = (w: number, y: number) => line([at(57 - w, y), at(57 + w, y)]); return [...range(8).map((i) => bar(56 * (1 - i / 8), 4 + i * 8)), ...range(8).map((i) => bar(56 * (1 - i / 8), 136 - i * 8)), line([at(1, 4), at(113, 136)]), line([at(113, 4), at(1, 136)])]; },
  // The comments go back to their lines, then pop up, one after the other.
  (p) => [line([[1, 4], [66, 4], [86, 24], [86, 136], [1, 136]], true), line([[66, 4], [66, 24], [86, 24]]), ...range(9).map((i) => line([[13, 36 + i * 11], [[74, 66, 74, 52, 74, 70, 74, 60, 40][i], 36 + i * 11]])), ...[[36, 24], [91, 80]].flatMap(([from, y], c) => { const k = 1 - hold(turn(p, c, 0.4)), at = (u: number, v: number): Point => [80 + (u - 80) * k, y + (v - y) * k]; return k < 0.02 ? ["", "", "", ""] : [line([[80, from], [mix(80, 100, k), from]]), line([at(100, y), at(160, y), at(160, y + 34), at(118, y + 34), at(109, y + 44), at(109, y + 34), at(100, y + 34)], true), line([at(110, y + 12), at(150, y + 12)]), line([at(110, y + 22), at(136, y + 22)])]; })],
  // Each corner gives up its share of the box, then fills it again.
  (p) => [rect(1, 4, 132, 132), ...[[1, 4, 0], [133, 4, 0.25], [133, 136, 0.5], [1, 136, 0.75]].flatMap(([x, y, a]) => range(5).map((i) => arc(x, y, (13 + i * 13) * (1 - 0.72 * swell(turn(p, i / 4, 0.3))), a, a + 0.25)))],
  // The loop rolls over on itself and comes round.
  (p) => range(6).map((i) => { const by = TAU * ease(turn(p, i / 5, 0.15)); return curve((t) => { const a = t * TAU, k = 1 - i * 0.15; return [81 + 80 * k * Math.sin(a), 70 + 62 * k * Math.sin(a * 2 + by) * 0.9]; }, 90, true); }),
  // Both sides reach in towards the agent, which hears it.
  (p) => [ellipse(84, 70, 5 + 3.5 * swell((p - 0.45) / 0.5)), ...range(6).flatMap((i) => { const h = 62 - i * 3, x = 70 - i * 9 + (5 + i * 1.5) * swell(turn(p, (5 - i) / 5)); return [line([[x - 24, 70 - h], [x, 70], [x - 24, 70 + h]]), line([[168 - x + 24, 70 - h], [168 - x, 70], [168 - x + 24, 70 + h]])]; })],
  // The rays shine, long ones and short ones changing over.
  (p) => [...range(17).map((i) => line([polar(83, 116, 34, -0.5 + i / 32), polar(83, 116, (i % 2 ? 66 : 82) + (i % 2 ? 16 : -16) * swell(turn(p, i / 16, 0.4)), -0.5 + i / 32)])), arc(83, 116, 26, -0.5, 0)],
  // The star turns, point to point.
  (p) => [curve((t) => polar(69, 70, 68, (Math.round(t * 17) * 7 + 5 * ease(p)) / 17), 17)],
];
