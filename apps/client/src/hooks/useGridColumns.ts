import { useCallback, useState } from 'react';

/** The column count of the element holding `ref`, undefined while it is not laid out as a grid. */
export function useGridColumns() {
  const [columns, setColumns] = useState<number>();
  const ref = useCallback((element: HTMLElement | null) => {
    if (!element) {
      return;
    }
    const update = () => {
      // The tracks of a grid inside a hidden tab are not resolved.
      if (element.getClientRects().length === 0) {
        return;
      }
      const style = getComputedStyle(element);
      setColumns(style.display === 'grid' ? style.gridTemplateColumns.split(' ').length : undefined);
    };
    update();
    const observer = new ResizeObserver(update);
    observer.observe(element);
    return () => observer.disconnect();
  }, []);
  return { ref, columns };
}
