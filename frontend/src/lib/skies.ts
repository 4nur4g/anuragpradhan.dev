// The covers' gradients (components/CoverArt.astro), top to foot: soft
// mixes of the bookshelf's own light colours. Series and topics take them
// by their place on their index page (Covers.astro: series in the owner's
// order, topics most written about first), and keep that one on their own
// page.
export const SKIES = [
  "#aec2fe 22%, #d7c8ff 52%, #ffb7d3 78%, #ffc292",
  "#e2f0ff 18%, #ffedea 46%, #ffc292 74%, #ffa9b0",
  "#8cd6d2 24%, #b5ffff 54%, #d9fdd9 74%, #f9f989",
  "#cbb7fe 20%, #ffc3ff 50%, #ffa9b0 76%, #ffad8e",
  "#f9f989 16%, #d3f673 44%, #7edcab 76%, #8cccff",
];

/** The gradient of the cover at `index` on its index page. In turn, so on a
 *  grid of one, two or three columns no cover has its neighbour's, across
 *  or down: those are 1, 2 or 3 places on, and there are five. */
export function skyFor(index: number): string {
  return SKIES[((index % SKIES.length) + SKIES.length) % SKIES.length];
}
