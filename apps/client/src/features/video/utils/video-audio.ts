type AudioElement = Pick<HTMLMediaElement, 'muted' | 'volume'>;

export function audioPreservingRef<T extends AudioElement>(reference: { current: T | null }) {
  let muted: boolean | undefined;
  let volume = 1;
  return (element: T | null) => {
    const previous = reference.current;
    if (previous) {
      muted = previous.muted;
      volume = previous.volume;
    }
    if (element && muted !== undefined) {
      element.muted = muted;
      element.volume = volume;
    }
    reference.current = element;
  };
}
