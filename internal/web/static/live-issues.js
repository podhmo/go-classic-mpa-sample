// Issue-list entry point for the shared live-list client.
import { startLiveList } from "./live-list.js";

const root = document.querySelector("[data-live-issues]");
if (root && typeof EventSource === "function") {
  startLiveList(root, "issue-list", ["new", "delete", "edit", "status", "resync"]);
}
