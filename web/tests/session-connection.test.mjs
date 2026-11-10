import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { runInNewContext } from "node:vm";
import ts from "typescript";

const source = readFileSync(new URL("../src/services/session.ts", import.meta.url), "utf8");
const { outputText } = ts.transpileModule(source, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
});

function setup({ proof } = {}) {
  const sockets = [];
  const timers = new Map();
  let timerId = 0;
  class MockWebSocket {
    static CONNECTING = 0;
    static OPEN = 1;
    static CLOSING = 2;
    static CLOSED = 3;
    readyState = MockWebSocket.CONNECTING;
    constructor(url) {
      this.url = url;
      sockets.push(this);
    }
    open() {
      this.readyState = MockWebSocket.OPEN;
      this.onopen?.();
    }
    close() {
      this.readyState = MockWebSocket.CLOSED;
      this.onclose?.({ code: 1006, reason: "", wasClean: false });
    }
  }
  const exports = {};
  runInNewContext(outputText, {
    exports,
    require(name) {
      if (name === "./base") return { wsURL: () => "ws://localhost/ws" };
      if (name === "./api") return {};
      if (name === "./e2ee") return {
        e2eeService: {
          setClientId() {},
          isRequired: () => !!proof,
          wsProofParams: () => proof,
          hasSecret: () => false,
        },
      };
      throw new Error(`Unexpected import: ${name}`);
    },
    window: {
      addEventListener() {},
      setInterval() {},
      setTimeout(callback) {
        timers.set(++timerId, callback);
        return timerId;
      },
    },
    clearTimeout: (id) => timers.delete(id),
    WebSocket: MockWebSocket,
    URLSearchParams,
    console,
  });
  const service = exports.sessionService;
  const events = [];
  service.subscribeEvents((event) => events.push(event.type));
  return { service, sockets, timers, events };
}

test("connects and reconnects before any project has loaded, reusing the socket", async () => {
  const { service, sockets, timers, events } = setup();
  service.connect();
  assert.deepEqual(events, ["ws.connecting"]);
  await Promise.resolve();
  assert.equal(sockets.length, 1);
  sockets[0].open();
  assert.equal(events.at(-1), "ws.connected");

  service.connect();
  assert.equal(sockets.length, 1, "project selection must reuse the early socket");
  sockets[0].close();
  assert.equal(events.at(-1), "ws.closed");
  assert.equal(timers.size, 1);
  const [id, reconnect] = [...timers.entries()][0];
  timers.delete(id);
  reconnect();
  await Promise.resolve();
  assert.equal(sockets.length, 2);
  sockets[1].open();
  assert.equal(events.at(-1), "ws.reconnected");

  service.disconnect();
  assert.equal(sockets[1].readyState, 3);
  assert.equal(timers.size, 0, "disconnect must cancel reconnect and timeout timers");
});

test("disconnect while preparing encryption proof prevents opening a late socket", async () => {
  let finishProof;
  const proof = new Promise((resolve) => { finishProof = resolve; });
  const { service, sockets, timers } = setup({ proof });
  service.connect();
  service.disconnect();
  finishProof(new URLSearchParams());
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(sockets.length, 0);
  assert.equal(timers.size, 0);
});
