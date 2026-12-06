import { closestCenter, DndContext, KeyboardSensor, PointerSensor, TouchSensor, useSensor, useSensors } from '@dnd-kit/core';
import { restrictToParentElement, restrictToVerticalAxis } from '@dnd-kit/modifiers';
import { SortableContext, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import { GripVertical } from 'lucide-react';
import type { ReactNode } from 'react';
import { moveId } from '@/lib/profile-order';
import { useI18n } from '@/providers/i18n-provider';

/** A vertical list of `SortableRow`s that reports the new order of `ids` after a drop, with the `<scope>.reorder.*` screen reader texts. */
export function SortableList({
  ids,
  scope,
  nameOf,
  onReorder,
  children,
}: {
  ids: string[];
  scope: 'profiles' | 'collections';
  nameOf: (id: string) => string;
  onReorder: (orderedIds: string[]) => void;
  children: ReactNode;
}) {
  const { t } = useI18n();
  // A press on the handle starts a drag only once the pointer moves (touch: after a short hold, so the page still scrolls).
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 200, tolerance: 6 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );
  const position = (id: string | number) => ids.indexOf(String(id)) + 1;
  const name = (id: string | number) => nameOf(String(id));
  return (
    <DndContext
      sensors={sensors}
      collisionDetection={closestCenter}
      modifiers={[restrictToVerticalAxis, restrictToParentElement]}
      onDragEnd={({ active, over }) => {
        if (over && active.id !== over.id) {
          onReorder(moveId(ids, ids.indexOf(String(active.id)), ids.indexOf(String(over.id))));
        }
      }}
      accessibility={{
        screenReaderInstructions: { draggable: t(`${scope}.reorder.instructions`) },
        announcements: {
          onDragStart: ({ active }) => t(`${scope}.reorder.picked`, { name: name(active.id) }),
          onDragOver: ({ active, over }) =>
            over ? t(`${scope}.reorder.over`, { name: name(active.id), position: position(over.id), count: ids.length }) : undefined,
          onDragEnd: ({ active, over }) =>
            over ? t(`${scope}.reorder.dropped`, { name: name(active.id), position: position(over.id), count: ids.length }) : undefined,
          onDragCancel: ({ active }) => t(`${scope}.reorder.cancelled`, { name: name(active.id) }),
        },
      }}
    >
      <SortableContext items={ids} strategy={verticalListSortingStrategy}>
        <div className="divide-y">{children}</div>
      </SortableContext>
    </DndContext>
  );
}

/** A row dragged by its handle, or moved with Space then the arrow keys on the focused handle. */
export function SortableRow({
  id,
  handle,
  handleLabel,
  className,
  children,
}: {
  id: string;
  handle: boolean;
  handleLabel?: string;
  className: string;
  children: ReactNode;
}) {
  const { attributes, listeners, setNodeRef, setActivatorNodeRef, transform, transition, isDragging } = useSortable({ id, disabled: !handle });
  return (
    <div
      ref={setNodeRef}
      style={{ transform: CSS.Translate.toString(transform), transition }}
      className={`${className} relative bg-card ${isDragging ? 'z-10 shadow-lg ring-1 ring-border' : ''}`}
    >
      {handleLabel !== undefined && (
        <button
          ref={setActivatorNodeRef}
          type="button"
          disabled={!handle}
          aria-label={handleLabel}
          title={handleLabel}
          {...attributes}
          {...listeners}
          className="flex size-8 shrink-0 touch-none cursor-grab items-center justify-center rounded-md text-muted-foreground outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring active:cursor-grabbing disabled:invisible"
        >
          <GripVertical aria-hidden="true" className="size-4" />
        </button>
      )}
      {children}
    </div>
  );
}
