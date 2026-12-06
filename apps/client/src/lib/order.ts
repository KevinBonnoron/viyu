/** The positions to write so that the items read in `orderedIds` order: only those whose position differs. */
export function orderChanges(items: readonly { id: string; position?: number }[], orderedIds: readonly string[]): { id: string; position: number }[] {
  const current = new Map(items.map((item) => [item.id, item.position]));
  return orderedIds.flatMap((id, position) => (current.get(id) === position ? [] : [{ id, position }]));
}

/** `ids` with the item at `from` moved to `to`. */
export function moveId(ids: readonly string[], from: number, to: number): string[] {
  const next = [...ids];
  const [moved] = next.splice(from, 1);
  next.splice(to, 0, moved);
  return next;
}
