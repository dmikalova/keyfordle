import { type FormEvent, useEffect, useRef, useState } from "react";
import { MessageSquare, X } from "lucide-react";
import { isAxiosError } from "axios";
import api from "../utils/api";

// MAX_MESSAGE is the server's feedback.MaxMessage.
const MAX_MESSAGE = 1500;

// errorOf returns the message of a failed post: the API's JSON error, or the
// request error.
const errorOf = (err: unknown) => {
  if (isAxiosError<{ error?: string }>(err)) {
    return err.response?.data?.error || err.message;
  }
  return err instanceof Error ? err.message : String(err);
};

// Feedback is the feedback button and its form, as on gallery.keyforge.cards.
// The server posts the message to the maintainer's Discord channel
// (internal/feedback), with the page URL and the day. The button shows only if
// the server has a webhook.
const Feedback = () => {
  const [enabled, setEnabled] = useState(false);
  const [open, setOpen] = useState(false);
  const [message, setMessage] = useState("");
  const [status, setStatus] = useState("");
  const [sending, setSending] = useState(false);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const textRef = useRef<HTMLTextAreaElement>(null);
  const closeTimer = useRef<number | undefined>(undefined);

  useEffect(() => {
    api
      .get<{ enabled?: boolean }>("/api/feedback")
      .then((r) => setEnabled(r.data.enabled === true))
      .catch(() => setEnabled(false));
    return () => window.clearTimeout(closeTimer.current);
  }, []);

  const close = () => {
    window.clearTimeout(closeTimer.current);
    setOpen(false);
    buttonRef.current?.focus({ preventScroll: true });
  };

  // Escape closes the form.
  useEffect(() => {
    if (!open) return;
    textRef.current?.focus({ preventScroll: true });
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        window.clearTimeout(closeTimer.current);
        setOpen(false);
        buttonRef.current?.focus({ preventScroll: true });
      }
    };
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [open]);

  const show = () => {
    setStatus("");
    setOpen(true);
  };

  const send = async (e: FormEvent) => {
    e.preventDefault();
    const text = message.trim();
    if (!text) return;
    setSending(true);
    setStatus("Sending…");
    try {
      await api.post("/api/feedback", {
        message: text,
        page: window.location.href,
        date: new URLSearchParams(window.location.search).get("date") || "",
      });
      setMessage("");
      setStatus("Thank you! The feedback is sent.");
      closeTimer.current = window.setTimeout(close, 1500);
    } catch (err) {
      setStatus(`Not sent: ${errorOf(err)}`);
    } finally {
      setSending(false);
    }
  };

  if (!enabled) return null;

  return (
    <>
      <button
        ref={buttonRef}
        type="button"
        onClick={show}
        title="Send feedback"
        aria-label="Send feedback"
        className="flex items-center gap-1.5 rounded-full border border-gray-600 bg-gray-800 px-3 py-1 text-sm text-white hover:bg-gray-700"
      >
        <MessageSquare className="h-4 w-4 text-primary" aria-hidden="true" />
        <span>Feedback</span>
      </button>

      {open && (
        <div
          className="fixed inset-0 z-[60] flex items-center justify-center bg-black/60 p-4"
          onClick={close}
        >
          <form
            role="dialog"
            aria-modal="true"
            aria-labelledby="feedback-title"
            onSubmit={(e) => void send(e)}
            onClick={(e) => e.stopPropagation()}
            className="relative w-full max-w-md rounded-lg border border-gray-600 bg-gray-800 p-5 text-white shadow-xl"
          >
            <button
              type="button"
              onClick={close}
              aria-label="Close"
              className="absolute right-3 top-3 rounded p-1 text-gray-400 hover:bg-gray-700 hover:text-white"
            >
              <X className="h-4 w-4" />
            </button>
            <h3 id="feedback-title" className="mb-2 text-lg font-bold">
              Feedback
            </h3>
            <p className="mb-3 text-sm text-gray-400">
              Report a wrong card, a bug, or an idea. The message goes to the site's maintainer with
              the address of this page and the day.
            </p>
            <textarea
              ref={textRef}
              value={message}
              onChange={(e) => setMessage(e.target.value)}
              rows={6}
              maxLength={MAX_MESSAGE}
              required
              aria-label="Feedback"
              className="w-full rounded border border-gray-600 bg-gray-900 p-2 text-sm text-white focus:border-primary focus:outline-none"
            />
            <div className="mt-3 flex items-center justify-between gap-3">
              <span role="status" className="text-sm text-gray-400">
                {status}
              </span>
              <button
                type="submit"
                disabled={sending}
                className="rounded bg-primary px-4 py-1.5 font-semibold text-gray-900 hover:bg-primary-dark disabled:opacity-50"
              >
                Send
              </button>
            </div>
          </form>
        </div>
      )}
    </>
  );
};

export default Feedback;
