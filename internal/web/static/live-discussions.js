// Discussion-list entry point for the shared live-list client.
import { startLiveList } from "./live-list.js";

const root = document.querySelector("[data-live-discussions]");
if (root && typeof EventSource === "function") {
  startLiveList(root, "discussion-list", ["new", "delete", "edit", "answer", "resync"]);
}
