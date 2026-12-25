export function tablePage(params: Readonly<Record<string, string>>, prefix: string, defaultSize = 20, maxSize = 200) {
  const key = prefix ? prefix + '_' : '';
  const page = Number(params[key + 'page']);
  const size = Number(params[key + 'page_size']);
  return {
    page: Number.isSafeInteger(page) && page > 0 ? page : 1,
    pageSize: Number.isSafeInteger(size) && size > 0 ? Math.min(size, maxSize) : defaultSize,
  };
}

export function applyFilters(current: Record<string, string>, prefix: string, values: Record<string, string>) {
  const key = prefix ? prefix + '_' : '';
  const next = { ...current, [key + 'page']: '1' };
  for (const [name, value] of Object.entries(values)) {
    const text = value.trim();
    if (text) next[key + name] = text;
    else delete next[key + name];
  }
  return next;
}
