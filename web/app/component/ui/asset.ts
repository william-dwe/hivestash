// An asset's colour only helps the eye: its name is always written out. General is green; every
// other asset keeps the colour its name gives it.
const colours = 4;

export function tone(asset: string): string {
  if (asset === "general") return "good";
  // Numbered names, the usual case, get neighbouring colours.
  const number = /(\d+)$/.exec(asset)?.[1];
  const n = number ? Number(number) - 1 : [...asset].reduce((sum, c) => sum + c.codePointAt(0)!, 0);
  return `asset-${Math.max(0, n) % colours}`;
}

// What the arrow keys and typing do to the list: the place in the list that is active, or -1.
export function move(active: number, step: 1 | -1, count: number, open: boolean): number {
  if (count === 0) return -1;
  if (!open || active < 0) return step > 0 ? 0 : count - 1;
  return Math.max(0, Math.min(count - 1, active + step));
}

export const matching = (assets: string[], typed: string) => assets.filter((a) => a.toLowerCase().includes(typed.trim().toLowerCase()));

export const toggled = (chosen: string[], asset: string) => (chosen.includes(asset) ? chosen.filter((a) => a !== asset) : [...chosen, asset]);

// The same where there can be only one.
export const only = (chosen: string[], asset: string) => (chosen.includes(asset) ? [] : [asset]);
