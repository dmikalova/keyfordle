// Helpers for the Datastar expressions on the game page. A day's game lives
// in localStorage under "keyfordle_<YYYY-MM-DD>", in the shape that the React
// page saved, so old games still load. "keyfordle_completed_<day>" marks a
// game that the day's totals already count. The server checks each guess, so
// this file never knows the day's card before the game ends.
(() => {
  const maxGuesses = 6;
  const gameKey = (date) => "keyfordle_" + date;
  const doneKey = (date) => "keyfordle_completed_" + date;
  const savedGame = /^keyfordle_(\d{4}-\d{2}-\d{2})$/;
  const missing = "/static/img/image-missing.svg";

  // read returns the saved game of a day, or null when there is none or
  // storage is blocked.
  const read = (date) => {
    try {
      const s = JSON.parse(localStorage.getItem(gameKey(date)));
      if (s && Array.isArray(s.guesses)) {
        return s;
      }
    } catch {
      // Private mode or bad JSON: start fresh.
    }
    return null;
  };

  const counted = (date) => {
    try {
      return localStorage.getItem(doneKey(date)) !== null;
    } catch {
      return false;
    }
  };

  // statusOf classifies a saved game. A card found after Continue? counts as
  // missed, as it does on the server.
  const statusOf = (s) => {
    const n = s && Array.isArray(s.guesses) ? s.guesses.length : 0;
    if (n === 0) {
      return "";
    }
    if (s.gameWon && n <= maxGuesses) {
      return "won";
    }
    return n >= maxGuesses ? "lost" : "playing";
  };

  const keyfordle = {
    // state returns the page's starting signals.
    state(date) {
      const s = read(date);
      const names = s ? s.guesses.map((g) => g && g.card && g.card.name).filter(Boolean) : [];
      return {
        date,
        guesses: names,
        pick: "",
        query: "",
        continued: s ? Boolean(s.continued) : false,
        revealed: s ? Boolean(s.revealed) : false,
        recorded: counted(date),
        rank: s && Number.isInteger(s.playerRank) ? s.playerRank : 0,
        played: [],
        _save: null,
        _finished: false,
        _open: false,
        _cal: false,
        _busy: false,
        _searching: false,
      };
    },

    // save keeps the game that the server sent, and marks a game that the
    // totals count.
    save(date, game, recorded) {
      try {
        if (game && (game.guesses.length > 0 || read(date))) {
          localStorage.setItem(gameKey(date), JSON.stringify(game));
        }
        if (recorded) {
          localStorage.setItem(doneKey(date), "true");
        }
      } catch {
        // Storage is full or blocked; the game still works for this visit.
      }
    },

    // status is "won", "lost" or "playing" for a saved game, or "".
    status(date) {
      return statusOf(read(date));
    },

    // played lists every saved game for Your stats and Random day.
    played() {
      const out = [];
      try {
        for (let i = 0; i < localStorage.length; i++) {
          const m = savedGame.exec(localStorage.key(i) || "");
          const s = m && read(m[1]);
          if (s && s.guesses.length > 0) {
            out.push({ date: m[1], guesses: s.guesses.length, won: Boolean(s.gameWon) });
          }
        }
      } catch {
        // Storage is blocked: no saved games.
      }
      return out;
    },

    // key moves through the search results with the arrow keys. Enter picks
    // the marked result, and a second Enter submits it.
    key(evt) {
      const list = document.getElementById("results");
      const items = list && list.offsetParent !== null ? [...list.querySelectorAll(".result")] : [];
      const at = items.findIndex((b) => b.classList.contains("active"));
      if ((evt.key === "ArrowDown" || evt.key === "ArrowUp") && items.length > 0) {
        evt.preventDefault();
        const next = evt.key === "ArrowDown" ? Math.min(at + 1, items.length - 1) : Math.max(at - 1, 0);
        items.forEach((b, i) => b.classList.toggle("active", i === next));
        items[next].scrollIntoView({ block: "nearest" });
      } else if (evt.key === "Enter") {
        evt.preventDefault();
        if (items.length > 0) {
          items[Math.max(at, 0)].click();
        } else {
          document.getElementById("submit")?.click();
        }
      }
    },

    async share(button) {
      const label = button.querySelector(".share-label");
      try {
        await navigator.clipboard.writeText(button.dataset.share);
        label.textContent = "Copied!";
      } catch {
        label.textContent = "Copy did not work";
      }
      setTimeout(() => (label.textContent = "Share Result"), 2000);
    },
  };

  window.keyfordle = keyfordle;

  // The mouse marks the result under it, as the arrow keys do.
  document.addEventListener("mouseover", (e) => {
    const item = e.target.closest?.("#results .result");
    if (item) {
      item.parentElement.querySelectorAll(".result").forEach((b) => b.classList.toggle("active", b === item));
    }
  });

  // A card whose image is not uploaded yet shows the placeholder. The check
  // stops a loop if the placeholder fails too.
  document.addEventListener(
    "error",
    (e) => {
      const img = e.target;
      if (img instanceof HTMLImageElement && img.classList.contains("card-img") && !img.src.endsWith(missing)) {
        img.src = missing;
      }
    },
    true,
  );

  document.addEventListener("click", (e) => {
    if (e.target.closest("[data-close]")) {
      e.target.closest("dialog")?.close();
      return;
    }
    // A click on the backdrop, or anywhere on the card zoom, closes it.
    if (e.target instanceof HTMLDialogElement || e.target.closest("#zoom")) {
      e.target.closest("dialog")?.close();
      return;
    }
    const thumb = e.target.closest(".thumb[data-zoom]");
    if (thumb) {
      const zoom = document.getElementById("zoom");
      const img = zoom.querySelector("img");
      img.src = thumb.querySelector("img")?.currentSrc || thumb.dataset.zoom;
      img.alt = thumb.dataset.name;
      zoom.setAttribute("aria-label", thumb.dataset.name);
      zoom.showModal();
      return;
    }
    if (e.target.closest("#feedback-open")) {
      document.getElementById("feedback-status").textContent = "";
      document.getElementById("feedback")?.showModal();
    }
  });

  // The feedback form posts the message, the page and the day.
  document.addEventListener("submit", async (e) => {
    if (e.target.id !== "feedback-form") {
      return;
    }
    e.preventDefault();
    const form = e.target;
    const text = document.getElementById("feedback-text");
    const status = document.getElementById("feedback-status");
    const send = form.querySelector("button[type=submit]");
    const message = text.value.trim();
    if (!message) {
      return;
    }
    send.disabled = true;
    status.textContent = "Sending…";
    try {
      const r = await fetch("/api/feedback", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ message, page: location.href, date: form.dataset.date }),
      });
      if (!r.ok) {
        let msg = r.statusText;
        try {
          msg = (await r.json()).error || msg;
        } catch {
          // Not JSON: keep the status text.
        }
        throw new Error(msg);
      }
      text.value = "";
      status.textContent = "Thank you! The feedback is sent.";
      setTimeout(() => form.closest("dialog")?.close(), 1500);
    } catch (err) {
      status.textContent = `Not sent: ${err.message}`;
    }
    send.disabled = false;
  });

  // The day changes at local midnight. localDay is the date here, as
  // YYYY-MM-DD.
  const localDay = (d = new Date()) => d.toLocaleDateString("en-CA");

  // The tz cookie tells every *.keyforge.cards site the player's IANA time
  // zone, so the server can pick the local day. The script writes it on each
  // page load when it changed. The value is the zone name as it is: IANA names
  // use only letters, digits, "/", "_", "+" and "-", which a cookie can hold.
  const zone = (() => {
    try {
      return Intl.DateTimeFormat().resolvedOptions().timeZone || "";
    } catch {
      return "";
    }
  })();
  const readZone = () => {
    const raw = (document.cookie.match(/(?:^|; )tz=([^;]*)/) || [])[1];
    if (raw === undefined) {
      return undefined;
    }
    // Another site may have escaped the name. Compare the name itself, so the
    // sites do not rewrite the cookie in turns.
    try {
      return decodeURIComponent(raw);
    } catch {
      return raw;
    }
  };
  const before = readZone();
  let zoneChanged = false;
  if (zone && zone.length <= 64 && before !== zone) {
    let c = "tz=" + zone + "; Path=/; Max-Age=31536000; SameSite=Lax";
    if (location.hostname === "keyforge.cards" || location.hostname.endsWith(".keyforge.cards")) {
      c += "; Domain=keyforge.cards; Secure";
    }
    document.cookie = c;
    zoneChanged = readZone() === zone;
  }

  // A first visit has no cookie, so the server made today's page for UTC. A
  // player who moved to another zone has the old zone in the cookie. When the
  // script just set the cookie and the local day is another day, today's page
  // loads again, one time. A page of a given day never reloads.
  document.addEventListener("DOMContentLoaded", () => {
    const served = document.getElementById("play")?.dataset.today;
    if (!zoneChanged || location.pathname !== "/" || location.search || !served || served === localDay()) {
      return;
    }
    try {
      if (sessionStorage.getItem("keyfordle-tz-reload") === localDay()) {
        return;
      }
      sessionStorage.setItem("keyfordle-tz-reload", localDay());
    } catch {
      return;
    }
    location.reload();
  });
})();
