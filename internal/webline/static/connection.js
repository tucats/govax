// @ts-check
//
// connection.js: the page's WebSocket to govax.
//
// One WebSocket is one terminal (internal/webline's doc.go has the whole
// exchange). Binary messages carry the terminal's bytes both ways: keys
// up, the session's output down. Text messages carry control, as small
// JSON objects: the page sends its size ({"size":[columns,rows]}) when
// the socket opens and when the window's size changes; the server sends
// the session's state ({"state":"loggedout"} after LOGOUT,
// {"state":"refused"} for a login refused, {"state":"shutdown"} when
// govax is shutting down).
//
// A Connection is one WebSocket, used once: when it is over, the page
// makes a new one for the next session (main.js, on Return). The close
// code tells the ends apart where no state came first: 1001 is the
// server going away, anything else a connection lost.

/**
 * Where the connection is: connecting, connected, loggedout (the
 * session logged out), refused (the login was refused), shutdown (govax
 * shut down), or closed (the socket ended otherwise: the network lost,
 * the server gone without a word, or never reached).
 *
 * @typedef {"connecting" | "connected" | "loggedout" | "refused" | "shutdown" | "closed"} ConnectionState
 */

/** The states that end a connection, which a server's message names. */
const ENDS = ["loggedout", "refused", "shutdown"];

/** RFC 6455's close code for an endpoint going away (a server's shutdown). */
const GOING_AWAY = 1001;

/**
 * What a Connection tells the page.
 *
 * @typedef {object} ConnectionEvents
 * @property {(bytes: Uint8Array) => void} data the session's output
 * @property {() => void} open the socket opened: send the size
 * @property {(state: ConnectionState) => void} state the state changed
 */

/** The page's WebSocket. */
export class Connection {
  /**
   * Opens a WebSocket to url.
   *
   * @param {string} url
   * @param {ConnectionEvents} on
   */
  constructor(url, on) {
    /** @type {ConnectionState} */
    this.state = "connecting";
    /** @private */
    this.on = on;
    /** @private */
    this.ws = new WebSocket(url);
    this.ws.binaryType = "arraybuffer";

    this.ws.addEventListener("open", () => {
      this.setState("connected");
      this.on.open();
    });

    this.ws.addEventListener("message", (ev) => {
      if (ev.data instanceof ArrayBuffer) {
        this.on.data(new Uint8Array(ev.data));
        return;
      }
      // A text message is the server's word on the session.
      try {
        const m = JSON.parse(ev.data);
        if (ENDS.includes(m.state)) {
          this.setState(m.state);
        }
      } catch {
        // Not JSON: nothing the page knows.
      }
    });

    this.ws.addEventListener("close", (ev) => {
      // A logout, a refusal, or a shutdown is followed by the socket's
      // close, which says nothing more.
      if (!ENDS.includes(this.state)) {
        this.setState(ev.code === GOING_AWAY ? "shutdown" : "closed");
      }
    });
  }

  /** @returns {boolean} whether the connection is over, and a new one is needed */
  isOver() {
    return this.state !== "connecting" && this.state !== "connected";
  }

  /**
   * @private
   * @param {ConnectionState} s
   */
  setState(s) {
    this.state = s;
    this.on.state(s);
  }

  /**
   * Sends the terminal's bytes (keys, and the terminal's answers to the
   * host's questions), if the socket is open.
   *
   * @param {ArrayLike<number>} bytes
   */
  send(bytes) {
    if (bytes.length > 0 && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(Uint8Array.from(bytes));
    }
  }

  /**
   * Closes the connection from the page's end, as a terminal switched
   * off drops its line: govax hangs the line up, and the session on it
   * ends. The socket's close then makes the state "closed".
   */
  close() {
    if (this.ws.readyState === WebSocket.CONNECTING || this.ws.readyState === WebSocket.OPEN) {
      this.ws.close(1000);
    }
  }

  /**
   * Sends a control message, if the socket is open.
   *
   * @param {object} message
   */
  control(message) {
    if (this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify(message));
    }
  }
}
