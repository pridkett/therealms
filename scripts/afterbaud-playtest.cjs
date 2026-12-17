/* Replay against a disposable instance of Afterbaud's normal play launcher. */
const assert = require('node:assert/strict');
const { randomBytes } = require('node:crypto');
const { performance } = require('node:perf_hooks');
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');

function boardURL(address = process.argv[2] || process.env.AFTERBAUD_WEB_TEST_URL || process.env.RG_WEB_TEST_URL) {
  assert.ok(address, 'Supply the URL of a disposable local Afterbaud board');
  const url = new URL(address);
  assert.ok(['localhost', '127.0.0.1', '[::1]'].includes(url.hostname), 'Use a disposable local board');
  return url;
}

function launchBrowser() {
  return chromium.launch({ channel: process.env.PLAYTEST_CHROMIUM_CHANNEL || 'chrome', headless: true, chromiumSandbox: true });
}

const measured = [];

function kittyFrame(traffic) {
  let encoded = '';
  let bytes = 0;
  for (const match of traffic.matchAll(/\x1b_G([^;\x1b]*);([A-Za-z0-9+/=]+)\x1b\\/g)) {
    const [, header, payload] = match;
    if (/^a=[tT],/.test(header) && header.includes('f=100')) {
      encoded = '';
      bytes = 0;
    } else if (!encoded || !/^m=[01]$/.test(header)) {
      continue;
    }
    encoded += payload;
    bytes += match[0].length;
    if (header.includes('m=0')) {
      const png = Buffer.from(encoded, 'base64');
      if (png.length >= 24 && png.readUInt32BE(0) === 0x89504e47) {
        return { width: png.readUInt32BE(16), height: png.readUInt32BE(20), pngBytes: png.length, kittyBytes: bytes };
      }
      encoded = '';
    }
  }
  return undefined;
}

async function callBoard(browser, { rows, width, audio, url = boardURL() }) {
  const page = await browser.newPage({ viewport: { width, height: 1080 } });
  let traffic = '';
  page.on('websocket', socket => socket.on('framereceived', ({ payload }) => {
    if (Buffer.isBuffer(payload)) traffic += payload.toString('latin1');
  }));
  await page.addInitScript(() => {
    let TerminalClass;
    let terminal;
    window.soundCues = 0;
    window.imageDraws = 0;
    const originalDraw = CanvasRenderingContext2D.prototype.drawImage;
    CanvasRenderingContext2D.prototype.drawImage = function (...args) {
      if (this.canvas.matches('.xterm-image-layer-top, .xterm-image-layer-bottom')) window.imageDraws++;
      return originalDraw.apply(this, args);
    };
    const originalStart = AudioBufferSourceNode.prototype.start;
    AudioBufferSourceNode.prototype.start = function (...args) {
      window.soundCues++;
      return originalStart.apply(this, args);
    };
    Object.defineProperty(window, 'Terminal', {
      get: () => TerminalClass,
      set: Origin => {
        TerminalClass = class extends Origin {
          constructor(...args) {
            super(...args);
            terminal = this;
          }
        };
      },
    });
    window.readScreen = () => {
      const buffer = terminal.buffer.active;
      return Array.from({ length: terminal.rows }, (_, y) =>
        buffer.getLine(buffer.baseY + y)?.translateToString(true) || '').join('\n');
    };
    window.visibleImage = () => [...document.querySelectorAll('.xterm-image-layer-top, .xterm-image-layer-bottom')].some(canvas => {
      if (canvas.width === 0 || canvas.height === 0 || getComputedStyle(canvas).visibility !== 'visible') return false;
      return canvas.getContext('2d').getImageData(0, Math.floor(canvas.height / 3), canvas.width, 1).data.some((sample, i) => i % 4 === 3 && sample > 0);
    });
  });
  await page.goto(url.href);
  await page.locator('#rows').selectOption(String(rows));
  if (audio) await page.getByRole('button', { name: 'Sound' }).click();
  const read = () => page.evaluate(() => window.readScreen());
  const key = name => page.keyboard.press(name);
  const line = async value => { await page.keyboard.type(value); await key('Enter'); };
  const wait = async needle => {
    try {
      await page.waitForFunction(needle => window.readScreen().includes(needle), needle, { timeout: 10000 });
    } catch (err) {
      throw new Error(`Terminal did not display ${needle}`, { cause: err });
    }
  };
  const login = async () => {
    await page.locator('#connect').click();
    await page.waitForFunction(() => /Alias \(or NEW|\] Login:/i.test(window.readScreen()));
  };
  const atMenu = async () => {
    for (let i = 0; i < 60; i++) {
      const screen = await read();
      if (/our choice:|Account Settings Menu/i.test(screen)) return;
      if (/Would you like to add a Quote|Read your private messages/.test(screen)) await key('n');
      else if (/PAUSE|Press Enter|Press any key|= MORE =/i.test(screen)) await key('Enter');
      await page.waitForTimeout(100);
    }
    throw new Error('Login did not reach the main menu');
  };
  const alias = 'Playtest' + randomBytes(4).toString('hex');
  const password = randomBytes(12).toString('hex');
  await login();
  await line('NEW');
  await line(alias);
  await line(password);
  await line(password);
  await atMenu();
  const games = async () => { await key('o'); await wait('Games Menu'); await wait('The Realms'); };
  const graphics = page.getByRole('button', { name: 'Graphics' });
  const enterDoor = async () => {
    await key('r');
    await wait('Connected world');
    await key('p');
    await wait('Your rulers');
  };
  const measure = async (label, action, marker) => {
    const start = traffic.length;
    const draws = await page.evaluate(() => window.imageDraws);
    const sent = performance.now();
    await action();
    await wait(marker);
    let frame;
    for (let i = 0; i < 100 && !frame; i++) {
      frame = kittyFrame(traffic.slice(start));
      if (!frame) await page.waitForTimeout(16);
    }
    assert.ok(frame, `${label} did not upload a new Kitty PNG`);
    await page.waitForFunction(previousDraws => window.imageDraws > previousDraws && window.visibleImage(), draws, { timeout: 10000 });
    measured.push({ cols: 80, rows, audio, label, ...frame, observedMs: Math.round(performance.now() - sent) });
    return frame;
  };
  return { page, trafficSince: i => traffic.slice(i), offset: () => traffic.length,
    alias, password, audio, games, enterDoor, graphics, measure, login, atMenu, read, key, line, wait };
}

async function foundRuler(board, name) {
  await board.key('c');
  await board.wait('Ruler name:');
  await board.line(name);
  await board.wait('Continue with Afterbaud mailbox copies');
  await board.key('n');
  await board.wait('Choose your town');
  await board.key('b');
  await board.wait('Movement remaining:');
}

async function openWestgate(board, approach) {
  await board.key('w');
  await board.wait('Loading doors');
  return board.measure('first encounter frame', () => board.key(approach), 'E End turn');
}

async function reconnectBoard(board) {
  await board.page.reload();
  await board.login();
  await board.line(board.alias);
  await board.line(board.password);
  await board.atMenu();
}

async function credential(board) {
  await board.key('p');
  await board.wait('MCP credentials');
  await board.key('5');
  await board.wait('Create a game credential');
  await board.key('a');
  await board.wait('Choose a game');
  const game = (await board.read()).match(/\[?([1-9])(?:\]|\)|\.)\s+The Realms/);
  assert.ok(game, 'The Realms was missing from the game credential selector');
  await board.key(game[1]);
  await board.wait('Read and play');
  await board.key('p');
  await board.wait('Credential name');
  await board.line('Isolated release playtest');
  await board.line(board.password);
  await board.key('Enter');
  await board.wait('Bearer token');
  const token = (await board.read()).match(/rgm_[0-9]+\.[A-Za-z0-9_-]{43}/)?.[0];
  assert.ok(token, 'Credential reveal did not include a complete token');
  await board.key('d');
  return token;
}

async function toolResponse(token, name, args = {}, url = boardURL()) {
  const response = await fetch(new URL('/mcp/games/the-realms', url), {
    method: 'POST', headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json',
      Accept: 'application/json, text/event-stream', 'MCP-Protocol-Version': '2025-11-25' },
    body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name, arguments: args } }),
  });
  assert.equal(response.status, 200, `${name} HTTP response`);
  return response;
}

async function toolResult(response) {
  const body = await response.text();
  const json = JSON.parse(body.startsWith('event:') ? body.split('\n').find(line => line.startsWith('data: ')).slice(6) : body);
  return json.result ?? { isError: true, content: [{ text: json.error?.message }] };
}

async function tool(token, name, args = {}) {
  const result = await toolResult(await toolResponse(token, name, args));
  assert.ok(!result.isError, `MCP tool ${name} failed: ${result.content?.[0]?.text ?? ''}`);
  return result.structuredContent;
}

async function warmCursor(board) {
  for (let i = 0; i < 6; i++) {
    const direction = i % 2 === 0 ? 'ArrowRight' : 'ArrowLeft';
    await board.measure('warm cursor', () => board.key(direction), 'E End turn');
  }
}

async function keyboardTurnChecks(board) {
  await openWestgate(board, 'l');
  await warmCursor(board);
  const before = board.offset();
  await board.key('r');
  await board.wait('Field party');
  assert.equal(((await board.read()).match(/HP/g) || []).length, 4);
  await board.key('b');
  await board.wait('E End turn');
  assert.doesNotMatch(board.trafficSince(before), /\x1b_Aa=p,/);
}

async function soundChecks(board) {
  await openWestgate(board, 'g');
  await warmCursor(board);
  await board.key('ArrowLeft');
  await board.key('ArrowDown');
  await board.wait('Wedge chain');
  await board.key('Enter');
  await board.wait('Westgate actions');
  await board.key('1');
  await board.wait('The wedge holds');
  const start = board.offset();
  await board.key('Enter');
  await board.wait('The bent locking pin');
  if (board.audio) {
    await board.page.waitForFunction(() => window.soundCues > 0);
    assert.match(board.trafficSince(start), /\x1b_Aa=p,/);
    await board.key('s');
    await board.wait('Sound off.');
  } else {
    assert.doesNotMatch(board.trafficSince(start), /\x1b_Aa=p,/);
  }
  await board.key('e');
  const muted = board.offset();
  await board.key('ArrowRight');
  await board.wait('Turn winch');
  await board.key('Enter');
  await board.wait('The winch turns');
  assert.doesNotMatch(board.trafficSince(muted), /\x1b_Aa=p,/);
}

async function main() {
  const browser = await launchBrowser();
  try {
    const compact = await callBoard(browser, { rows: 25, width: 760, audio: false });
    await compact.games();
    await compact.key('r');
    await compact.wait('The Realms requires Kitty graphics');
    await compact.key('Enter');
    await compact.wait('Games Menu');
    await compact.graphics.click();
    await compact.page.locator('.xterm-helper-textarea').focus();
    await compact.enterDoor();
    await foundRuler(compact, 'Compact Company');
    await keyboardTurnChecks(compact);
    await compact.page.close();

    const expanded = await callBoard(browser, { rows: 43, width: 1240, audio: true });
    await expanded.graphics.click();
    await expanded.page.locator('.xterm-helper-textarea').focus();
    await expanded.games();
    await expanded.enterDoor();
    await foundRuler(expanded, 'Expanded Company');
    await soundChecks(expanded);
    await reconnectBoard(expanded);

    const token = await credential(expanded);
    const owned = await tool(token, 'list_players');
    const ruler = owned.rulers.find(ruler => ruler.name === 'Expanded Company');
    assert.ok(ruler, 'The MCP login did not see the browser ruler');
    const { session_id: session } = await tool(token, 'start_session', { ruler_id: ruler.id });
    const scene = await tool(token, 'get_scene', { session_id: session });
    assert.ok(scene.crossing_open && scene.pin_freed && scene.remaining_movement === 59);
    const history = await tool(token, 'read_events', { session_id: session, after_cursor: 1 });
    assert.ok(history.batches.flatMap(batch => batch.events).some(event => event.kind === 'crossing_opened'));
    await tool(token, 'end_session', { session_id: session });
    await expanded.page.close();

    process.stdout.write(JSON.stringify({ chromium: browser.version(), measurements: measured, checks: ['graphics required', 'silent and audible routes', 'mute before winch', 'browser to authenticated MCP reconnect'] }, null, 2) + '\n');
  } finally {
    await browser.close();
  }
}

module.exports = { boardURL, launchBrowser, callBoard, reconnectBoard, credential, tool, toolResponse, toolResult };

if (require.main === module) main().catch(err => { console.error(err); process.exitCode = 1; });
