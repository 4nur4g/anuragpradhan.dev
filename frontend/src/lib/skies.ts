// The series covers' gradients (components/SeriesCovers.astro), top to
// foot: soft mixes of the bookshelf's own light colours. One each, in
// homepage order; a sixth series starts again. A series keeps its gradient
// on every page by its place in that order (skyFor).
export const SKIES = [
  "#aec2fe 22%, #d7c8ff 52%, #ffb7d3 78%, #ffc292",
  "#e2f0ff 18%, #ffedea 46%, #ffc292 74%, #ffa9b0",
  "#8cd6d2 24%, #b5ffff 54%, #d9fdd9 74%, #f9f989",
  "#cbb7fe 20%, #ffc3ff 50%, #ffa9b0 76%, #ffad8e",
  "#f9f989 16%, #d3f673 44%, #7edcab 76%, #8cccff",
];

/** The gradient of the series at `index` in homepage order. */
export function skyFor(index: number): string {
  return SKIES[((index % SKIES.length) + SKIES.length) % SKIES.length];
}
