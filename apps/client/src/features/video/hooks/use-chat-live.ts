import { useState } from 'react';
import { useAbortableEffect } from '@/hooks/useAbortableEffect';
import { api, responseError } from '@/lib/api';
import { ApiError, Patience } from '@/lib/api-error';
import { appendMessages, parseChatMessage } from '@/lib/chat-messages';
import { pb } from '@/lib/pocketbase';
import { delay, readSse, reconnectDelay, type SseEvent } from '@/lib/sse';
import type { ChatMessage } from '@/types';

export type ChatLiveStatus = 'connecting' | 'ready' | 'unavailable';

/** Messages are shown in groups this often, so a busy chat renders a few times a second rather than once per message. */
const FLUSH_MS = 150;

/**
 * Opens the chat stream once and reads it to its end. The request is a plain `fetch` with the session's bearer token (the browser's built-in
 * SSE client cannot send one). A 401 also ends the session. Rejects when the server refuses the chat or says it cannot reach it.
 */
async function connect(login: string, signal: AbortSignal, onEvent: (event: SseEvent) => void): Promise<void> {
  const response = await fetch(api.chat.live(login), {
    headers: { Authorization: `Bearer ${pb.authStore.token}`, Accept: 'text/event-stream' },
    cache: 'no-store',
    credentials: 'omit',
    signal,
  });
  if (!response.ok) {
    throw await responseError(response);
  }
  if (!response.body) {
    throw new Error('The chat stream has no body');
  }
  let unavailable = false;
  await readSse(response.body, signal, (event) => {
    unavailable ||= event.event === 'unavailable';
    onEvent(event);
  });
  if (unavailable) {
    throw new ApiError('CHAT_UNAVAILABLE', 503);
  }
}

/**
 * The chat of a stream in progress, over Server-Sent Events; the connection exists only while `enabled`, and is re-opened with
 * a growing delay when it drops or when the server could not reach the chat. It is `unavailable` once the server refused it, or
 * kept failing to reach it.
 */
export function useChatLive(login: string, enabled: boolean) {
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [status, setStatus] = useState<ChatLiveStatus>('connecting');

  useAbortableEffect(
    async (signal) => {
      if (!enabled) {
        return;
      }
      setMessages((current) => (current.length > 0 ? [] : current));
      setStatus('connecting');
      let pending: ChatMessage[] = [];
      let flush: number | undefined;
      let attempt = 0;
      const patience = new Patience();
      signal.addEventListener(
        'abort',
        () => {
          if (flush !== undefined) {
            window.clearTimeout(flush);
          }
        },
        { once: true },
      );
      const handle = (event: SseEvent) => {
        if (event.event === 'ready') {
          attempt = 0;
          patience.reset();
          setStatus('ready');
        } else if (event.event === 'message') {
          const message = parseChatMessage(event.data);
          if (!message) {
            return;
          }
          pending.push(message);
          flush ??= window.setTimeout(() => {
            flush = undefined;
            const batch = pending;
            pending = [];
            setMessages((current) => appendMessages(current, batch));
          }, FLUSH_MS);
        }
      };
      while (!signal.aborted) {
        try {
          await connect(login, signal, handle);
        } catch (failure) {
          if (!signal.aborted && !patience.allows(failure)) {
            setStatus('unavailable');
            return;
          }
        }
        if (signal.aborted) {
          return;
        }
        setStatus('connecting');
        await delay(reconnectDelay(attempt++, Math.random()), signal);
      }
    },
    [login, enabled],
  );

  return { messages, status };
}
