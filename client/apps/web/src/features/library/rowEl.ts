/** The element in a list that stands for one row. */
export function rowEl(list: HTMLElement | null, id: string | undefined): HTMLElement | null {
  return id ? (list?.querySelector<HTMLElement>(`[data-row="${CSS.escape(id)}"]`) ?? null) : null;
}
