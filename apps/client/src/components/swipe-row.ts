/** A phone row swiped from one screen edge to the other: the scroller cancels app-main's side padding. */
export const swipeRowClass =
  '-ml-[max(0.75rem,var(--safe-area-inset-left,env(safe-area-inset-left,0px)))] -mr-[max(0.75rem,var(--safe-area-inset-right,env(safe-area-inset-right,0px)))] scroll-px-3 overflow-x-auto overscroll-x-contain [scrollbar-width:none] desktop:mx-0 desktop:scroll-px-0 [&::-webkit-scrollbar]:hidden';

/** The row inside the scroller, which restores that padding; kept off the scroller so that the end padding stays scrollable. */
export const swipeRowContentClass =
  'w-max pl-[max(0.75rem,var(--safe-area-inset-left,env(safe-area-inset-left,0px)))] pr-[max(0.75rem,var(--safe-area-inset-right,env(safe-area-inset-right,0px)))] desktop:px-0';
