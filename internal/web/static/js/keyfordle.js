// Helpers for the Datastar expressions on the game page. It loads with defer. A day's game lives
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
      // The calendar shows the new status of the day.
      globalThis.mklvCalendar?.refresh?.();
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
        const next =
          evt.key === "ArrowDown" ? Math.min(at + 1, items.length - 1) : Math.max(at - 1, 0);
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

  // The calendar of the header colors each day from the saved game.
  globalThis.mklvCalendar = globalThis.mklvCalendar || {};
  globalThis.mklvCalendar.status = keyfordle.status;

  // The rest is for the game page only, not the 404 page.
  const play = document.getElementById("play");
  if (!play) {
    return;
  }

  // The mouse marks the result under it, as the arrow keys do.
  document.addEventListener("mouseover", (e) => {
    const item = e.target.closest?.("#results .result");
    if (item) {
      item.parentElement
        .querySelectorAll(".result")
        .forEach((b) => b.classList.toggle("active", b === item));
    }
  });

  // A card whose image is not uploaded yet shows the placeholder. The check
  // stops a loop if the placeholder fails too.
  const placeholder = (img) => {
    if (
      img instanceof HTMLImageElement &&
      img.classList.contains("card-img") &&
      !img.src.endsWith(missing)
    ) {
      img.src = missing;
    }
  };
  document.addEventListener("error", (e) => placeholder(e.target), true);
  // An image can fail before this deferred script runs.
  for (const img of document.querySelectorAll("img.card-img")) {
    if (img.complete && img.naturalWidth === 0) {
      placeholder(img);
    }
  }

  // The card zoom shows a guessed card full size. A click anywhere on it
  // closes it.
  const zoom = document.getElementById("zoom");
  const openZoom = (thumb) => {
    let img = zoom.querySelector("img");
    if (!img) {
      img = document.createElement("img");
      zoom.append(img);
    }
    img.src = thumb.querySelector("img")?.currentSrc || thumb.dataset.zoom;
    img.alt = thumb.dataset.name;
    zoom.setAttribute("aria-label", thumb.dataset.name);
    zoom.showModal();
  };

  document.addEventListener("click", (e) => {
    if (e.target.closest?.("#zoom")) {
      zoom.close();
      return;
    }
    const thumb = e.target.closest?.(".thumb[data-zoom]");
    if (thumb) {
      openZoom(thumb);
    }
  });

  // A dialog of the frame closes the card zoom and the search results.
  document.addEventListener("mklv:open", () => {
    if (zoom.open) {
      zoom.close();
    }
    document.getElementById("results")?.style.setProperty("display", "none");
  });

  // A first visit has no tz cookie, so the server made today's page for UTC.
  // A player who moved to another zone has the old zone in the cookie. If
  // tz.js just wrote the cookie and the local day is another day, the home
  // page loads again, one time each day. A page of a given day never
  // reloads.
  const tz = globalThis.mklvTZ;
  const served = play.dataset.today;
  if (
    tz?.changed &&
    location.pathname === "/" &&
    !location.search &&
    served &&
    served !== tz.localDay()
  ) {
    tz.reloadOnce("keyfordle-tz-reload");
  }
})();
