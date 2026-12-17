// merge3 combines two versions of a project that were both changed from base: the one in this browser (mine) and the one
// on the server (theirs). What only one side changed is kept. Lists of objects with ids, like slides and the blocks of the
// free canvas, are merged item by item, so a slide added on one side and another changed on the other side both stay.
// When both sides changed the same value differently, mine wins, and its path is added to clashes.

type Json = unknown;
type Item = { id: string };

const same = (a: Json, b: Json) => JSON.stringify(a) === JSON.stringify(b);
const isObject = (v: Json): v is Record<string, Json> => !!v && typeof v === "object" && !Array.isArray(v);
const hasIds = (v: Json): v is Item[] => Array.isArray(v) && v.every((item) => isObject(item) && typeof item.id === "string");

export function merge3<T>(base: T, mine: T, theirs: T, clashes: string[] = [], path = ""): T {
  if (same(mine, theirs)) return mine;
  if (same(base, mine)) return theirs;
  if (same(base, theirs)) return mine;
  if (isObject(base) && isObject(mine) && isObject(theirs)) {
    const out: Record<string, Json> = {};
    for (const key of new Set([...Object.keys(mine), ...Object.keys(theirs)])) {
      const value = merge3(base[key], mine[key], theirs[key], clashes, path ? `${path}.${key}` : key);
      if (value !== undefined) out[key] = value;
    }
    return out as T;
  }
  if (hasIds(mine) && hasIds(theirs) && (base === undefined || hasIds(base))) {
    return mergeLists((base ?? []) as Item[], mine, theirs, clashes, path) as T;
  }
  clashes.push(path);
  return mine;
}

function mergeLists(base: Item[], mine: Item[], theirs: Item[], clashes: string[], path: string): Item[] {
  const byId = (list: Item[]) => new Map(list.map((item) => [item.id, item]));
  const [b, m, t] = [byId(base), byId(mine), byId(theirs)];
  // A removal on either side wins. Ids both sides have stay, in the order of the side that changed it.
  const kept = (list: Item[]) => list.filter((item) => m.has(item.id) && t.has(item.id)).map((item) => item.id);
  const order = same(kept(mine), kept(base)) ? kept(theirs) : kept(mine);
  const out: Item[] = order.map((id) => merge3<Item>(b.get(id)!, m.get(id)!, t.get(id)!, clashes, `${path}[${id}]`));
  // New items go after the item they follow on their side, and those at the end of their side stay at the end.
  const has = (id: string) => out.some((o) => o.id === id);
  for (const [list, other] of [[theirs, m], [mine, t]] as const) {
    list.forEach((item, i) => {
      if (b.has(item.id) || (other.has(item.id) && has(item.id))) return;
      if (!list.slice(i + 1).some((next) => has(next.id))) {
        out.push(item);
        return;
      }
      const before = list.slice(0, i).reverse().find((prev) => has(prev.id));
      out.splice(before ? out.findIndex((o) => o.id === before.id) + 1 : 0, 0, item);
    });
  }
  return out;
}
