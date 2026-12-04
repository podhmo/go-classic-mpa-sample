// Shared list live-update client for the Laravel Go migration slices. SSE
// events are invalidation hints only; every hint debounces into one fetch of
// the server-rendered list fragment, which replaces the current list
// wholesale. Hidden tabs disconnect and take the same resync path when they
// become visible again, so missed hints never need replaying.
import { announce } from "./announcer.js";
import { t } from "./i18n.js";
import { parseFragment, runScopedTransition } from "./fragments.js";

export function startLiveList(root, targetID, kinds) {
  const eventsURL = root.dataset.liveEvents;
  const fragmentURL = root.dataset.liveFragment;
  let es = null;
  let lost = false;
  let timer = 0;
  let refreshing = false;
  let queued = false;
  let queuedAnnounce = false;

  function connect() {
    if (es) return;
    es = new EventSource(eventsURL);
    for (const kind of kinds) {
      es.addEventListener(kind, () => schedule(true));
    }
    es.onerror = () => {
      lost = true;
    };
    es.onopen = () => {
      // A change can fall between the initial HTML render and the stream
      // subscription. Refresh once after every open; on a reconnect this is
      // also the resync path for hints missed while disconnected.
      schedule(lost);
      lost = false;
    };
  }

  function disconnect() {
    const current = es;
    es = null;
    current?.close();
  }

  function schedule(announceChange) {
    queuedAnnounce ||= announceChange;
    clearTimeout(timer);
    timer = setTimeout(() => void refresh(), 150);
  }

  async function refresh() {
    if (refreshing) {
      queued = true;
      return;
    }
    refreshing = true;
    const announceChange = queuedAnnounce;
    queuedAnnounce = false;
    try {
      const res = await fetch(fragmentURL);
      if (!res.ok) return;
      const replacement = parseFragment(await res.text()).find(
        (node) => node.nodeType === Node.ELEMENT_NODE && node.id === targetID,
      );
      const current = document.getElementById(targetID);
      if (!replacement || !current) return;
      // Every stream open schedules a resync even when nothing changed.
      // Leave an identical DOM in place: replacing it would needlessly
      // restart element-scoped transitions and erase transient focus.
      if (replacement.outerHTML === current.outerHTML) return;
      await runScopedTransition(current.parentElement, () => {
        current.replaceWith(replacement);
      });
      if (announceChange) announce(t("updated"));
    } catch {
      // EventSource retries the stream; the next open schedules a resync.
    } finally {
      refreshing = false;
      if (queued) {
        queued = false;
        schedule(queuedAnnounce);
      }
    }
  }

  if (document.visibilityState !== "hidden") connect();
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "hidden") {
      disconnect();
      return;
    }
    connect();
  });
}
