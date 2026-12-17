/* Paired browser and MCP playtest against a fresh Afterbaud Play world. */
const assert = require('node:assert/strict');
const { performance } = require('node:perf_hooks');
const { setTimeout: delay } = require('node:timers/promises');
const { boardURL, launchBrowser, callBoard, reconnectBoard, credential, tool, toolResponse, toolResult } = require('./afterbaud-playtest.cjs');

const partySize = Number(process.argv[3]);
assert.ok([2, 6].includes(partySize), 'Supply 2 or 6 adventurers per company');
boardURL();
let orderNumber = 0;
const nextOrder = () => `pair-${++orderNumber}`;
const directions = [
  { x: 0, y: -1 }, { x: -1, y: 0 }, { x: 1, y: 0 }, { x: 0, y: 1 },
  { x: -1, y: -1 }, { x: 1, y: -1 }, { x: -1, y: 1 }, { x: 1, y: 1 },
];
const samePoint = (a, b) => a.x === b.x && a.y === b.y;
const distance = (a, b) => Math.max(Math.abs(a.x - b.x), Math.abs(a.y - b.y));
const partyActor = scene => scene.actors.find(actor => actor.id === scene.active);

async function until(read, accepts, description, timeout = 10000) {
  const end = performance.now() + timeout;
  do {
    const item = await read();
    if (accepts(item)) return item;
    await delay(50);
  } while (performance.now() < end);
  throw new Error(`Did not observe ${description}`);
}

async function createCaller(browser, name) {
  const board = await callBoard(browser, { rows: 43, width: 1240, audio: false });
  const token = await credential(board);
  const call = (name, args) => tool(token, name, args);
  const ruler = await call('create_player', { request_id: nextOrder(), name });
  let { session_id: session } = await call('start_session', { ruler_id: ruler.id, copy_to_bbs: false });
  return {
    board, ruler,
    call: (name, args) => call(name, { ...args, session_id: session }),
    send: (name, args) => toolResponse(token, name, { ...args, session_id: session }),
    resume: async () => {
      const { session_id } = await call('start_session', { ruler_id: ruler.id, copy_to_bbs: false });
      assert.notEqual(session_id, session);
      session = session_id;
    },
  };
}

async function found(caller, prefix) {
  const survey = await caller.call('survey_frontier');
  const site = survey.settlement_offers[0];
  assert.ok(site, 'The founder survey must offer a town');
  let state = await caller.call('get_founder');
  async function act(order) {
    const receipt = await caller.call('founder_act', { command_id: nextOrder(), expected_revision: state.revision, order });
    state = receipt.state;
  }
  await act({ kind: 'choose_town', town_id: site.id });
  for (let i = 0; i < partySize; i++) {
    await act({ kind: 'begin_hero', class: 'fighter' });
    await act({ kind: 'update_draft', draft: { ...state.pending, name: prefix + (i + 1) } });
    await act({ kind: 'save_hero' });
  }
  await act({ kind: 'confirm' });
  assert.equal(state.heroes.length, partySize);
}

async function meet(leader, guest) {
  const offer = (await leader.call('pact_order', {
    command_id: nextOrder(), action: 'offer', target_ruler_id: guest.ruler.id,
  })).pact;
  await guest.call('pact_order', {
    command_id: nextOrder(), action: 'accept', pact_id: offer.id, expected_revision: offer.revision,
  });
  await leader.call('set_relief_commander', { command_id: nextOrder(), relief_ruler_id: guest.ruler.id });
  const destination = (await leader.call('get_overland')).location.hex.at;
  let travel = await guest.call('get_overland');
  const hexDistance = ({ q, r }) => Math.max(Math.abs(q - destination.q), Math.abs(r - destination.r), Math.abs(q + r - destination.q - destination.r));
  for (let step = 0; hexDistance(travel.location.hex.at) && step < 8; step++) {
    const here = hexDistance(travel.location.hex.at);
    const next = travel.neighbors.find(hex => hexDistance(hex.at) < here);
    assert.ok(next, 'The guest must be able to reach the meeting on foot');
    travel = (await guest.call('move_overland', { command_id: nextOrder(), expected_revision: travel.location.revision, to: next.at })).view;
  }
  assert.deepEqual(travel.location.hex.at, destination);
  let invitation = (await leader.call('rendezvous_order', {
    command_id: nextOrder(), action: 'invite', target_ruler_id: guest.ruler.id,
    objective: 'Drain the Pump House crossing.', terms: 'Share entry and keep personal property.',
  })).state.invitations[0];
  for (const action of ['accept', 'follow']) {
    invitation = (await guest.call('rendezvous_order', {
      command_id: nextOrder(), action, invitation_id: invitation.id, expected_revision: invitation.revision,
    })).state.invitations[0];
  }
}

async function openDoor(board) {
  await reconnectBoard(board);
  if (await board.graphics.getAttribute('aria-pressed') !== 'true') await board.graphics.click();
  await board.page.locator('.xterm-helper-textarea').focus();
  await board.games();
  await board.enterDoor();
  await board.key('1');
  const state = await until(board.read, screen => /Take control\?|Movement remaining:/.test(screen), 'ruler entry');
  if (state.includes('Take control?')) {
    await board.key('y');
    await board.wait('Movement remaining:');
  }
}

async function enter(leader) {
  const board = leader.board;
  await openDoor(board);
  await board.key('w');
  try {
    await board.wait('Field both companies');
  } catch (err) {
    throw new Error(await board.read(), { cause: err });
  }
  await board.key('f');
  await board.wait("Choose your company's approach");
  await board.key('g');
  await board.wait('E End turn');
  await board.page.waitForFunction(() => window.visibleImage());
}

function request(scene, order) {
  return { command_id: nextOrder(), expected_revision: scene.revision, expected_site_revision: scene.site_revision, order };
}

async function journal(caller, after = 0) {
  const events = [];
  for (;;) {
    const page = await caller.call('read_events', { after_cursor: after, limit: 3 });
    events.push(...(page.batches || []).flatMap(batch => batch.events));
    if (!page.more) return { cursor: page.next_cursor, events };
    assert.ok(page.next_cursor > after, 'Journal cursor failed to advance');
    after = page.next_cursor;
  }
}

async function terminalPoint(board, target) {
  const readPoint = async () => {
    const match = (await board.read()).match(/^(\d+),(\d+)  /m);
    return match && { x: Number(match[1]), y: Number(match[2]) };
  };
  const from = await until(readPoint, Boolean, 'a terminal map cursor');
  const axes = [
    ['x', 'ArrowRight', 'ArrowLeft'],
    ['y', 'ArrowDown', 'ArrowUp'],
  ];
  for (const [axis, forward, backward] of axes) {
    const amount = target[axis] - from[axis];
    for (let i = 0; i < Math.abs(amount); i++) await board.key(amount > 0 ? forward : backward);
  }
  await until(readPoint, point => point && samePoint(point, target), 'terminal cursor on the selected square');
}

async function terminalMove(board, target) {
  await terminalPoint(board, target);
  await board.key('Enter');
}

async function nextScene(guest, scene) {
  return until(() => guest.call('get_scene'), next => next.revision > scene.revision, 'a committed scene revision');
}

async function waitTurn(board, scene, label = 'Your turn') {
  const actor = partyActor(scene);
  assert.ok(actor, 'The active adventurer must be visible');
  await until(board.read, screen => {
    const header = screen.split('\n')[0];
    return header.includes(label) && header.includes(actor.name + ' ');
  }, `browser ${label.toLowerCase()} for ${actor.name}`);
}

async function terminalAction(board, label) {
  await board.key('a');
  await board.wait('Westgate actions');
  const match = (await board.read()).split('\n').find(line => line.includes(label))?.match(/\[([1-9A-Z])\]/);
  assert.ok(match, `The browser did not offer ${label}`);
  await board.key(match[1]);
}

async function endTurn(leader, guest, scene, kind = 'end_turn') {
  if (scene.active_controller === leader.ruler.id) {
    await waitTurn(leader.board, scene);
    if (kind === 'end_turn') await leader.board.key('e');
    else await terminalAction(leader.board, kind === 'guard' ? 'Guard' : 'Defend');
    try {
      return await nextScene(guest, scene);
    } catch (err) {
      throw new Error(`Browser ${kind} at revision ${scene.revision}:\n${await leader.board.read()}`, { cause: err });
    }
  }
  assert.equal(scene.active_controller, guest.ruler.id);
  const order = scene.actions.find(action => action.kind === kind);
  assert.ok(order);
  return (await guest.call('act', request(scene, order))).scene;
}

async function timeTurns(leader, guest, scene) {
  const timings = {
    browser: { decisionMs: [], waitingMs: [], orders: {} },
    mcp: { decisionMs: [], waitingMs: [], orders: {} },
  };
  const lastEnded = {};
  for (let i = 0; i < partySize * 4; i++) {
    const browser = scene.active_controller === leader.ruler.id;
    const name = browser ? 'browser' : 'mcp';
    if (browser) await waitTurn(leader.board, scene);
    const ready = performance.now();
    if (lastEnded[name] !== undefined) timings[name].waitingMs.push(Math.round(ready - lastEnded[name]));
    const actor = partyActor(scene);
    const threatened = scene.actors.some(foe => foe.team === 'foes' && foe.hp > 0 && distance(actor.at, foe.at) <= 2);
    const kind = actor.hp < actor.max_hp ? 'defend' : threatened ? 'guard' : 'end_turn';
    scene = await endTurn(leader, guest, scene, kind);
    lastEnded[name] = performance.now();
    timings[name].decisionMs.push(Math.round(lastEnded[name] - ready));
    timings[name].orders[kind] = (timings[name].orders[kind] ?? 0) + 1;
  }
  assert.ok(timings.browser.waitingMs.length && timings.mcp.waitingMs.length);
  return { scene, timings };
}

// Pick a route using only the public tactical tiles and visible figures.
function routeChoice(scene, actor, goal) {
  const occupied = new Set(scene.actors.filter(other => other.id !== actor.id && !other.escaped &&
    !other.destroyed && (other.team === 'party' || other.hp > 0)).map(other => `${other.at.x},${other.at.y}`));
  function passable(point) { return scene.tiles[point.y - 1]?.[point.x - 1]?.passable; }
  const frontier = [{ point: goal, moves: 0 }];
  const goalDist = new Map([[goal.y * 100 + goal.x, 0]]);
  for (const { point, moves } of frontier) {
    for (const step of directions) {
      const next = { x: point.x + step.x, y: point.y + step.y };
      const key = next.y * 100 + next.x;
      if (goalDist.has(key) || !passable(next) || occupied.has(`${next.x},${next.y}`)) continue;
      if (!passable({ x: point.x, y: next.y }) && !passable({ x: next.x, y: point.y })) continue;
      goalDist.set(key, moves + 1);
      frontier.push({ point: next, moves: moves + 1 });
    }
  }
  function estimate(point) { return goalDist.get(point.y * 100 + point.x) ?? 1000; }
  function available(point) { return scene.actions?.some(action => action.kind === 'move' && samePoint(action.at, point)); }
  let best = estimate(actor.at);
  let choice;
  if (scene.actions?.length) {
    for (const { point } of frontier) {
      if (available(point)) return point;
    }
    return undefined;
  }
  const reachable = [{ point: actor.at, moves: 0 }];
  const seen = new Set();
  for (const { point, moves } of reachable) {
    if (moves >= actor.ap) continue;
    for (const step of directions) {
      const next = { x: point.x + step.x, y: point.y + step.y };
      const key = next.y * 100 + next.x;
      if (samePoint(next, actor.at) || seen.has(key) || !passable(next) || occupied.has(`${next.x},${next.y}`)) continue;
      if (!passable({ x: point.x, y: next.y }) && !passable({ x: next.x, y: point.y })) continue;
      seen.add(key);
      if (estimate(next) < best) {
        best = estimate(next);
        choice = next;
      }
      reachable.push({ point: next, moves: moves + 1 });
    }
  }
  return choice;
}

async function openCrossing(leader, guest, scene) {
  for (let turns = 0; turns < 12; turns++) {
    const actor = partyActor(scene);
    assert.ok(actor);
    if (scene.active_controller === guest.ruler.id) {
      if (!scene.pin_freed) {
        const pin = scene.actions.find(action => action.kind === 'free_pin');
        if (pin) scene = (await guest.call('act', request(scene, pin))).scene;
        else {
          const move = routeChoice(scene, actor, { x: 10, y: 3 });
          if (move) {
            const order = scene.actions.find(action => action.kind === 'move' && samePoint(action.at, move));
            scene = (await guest.call('act', request(scene, order))).scene;
            continue;
          }
        }
      }
      const winch = scene.actions.find(action => action.kind === 'turn_winch');
      if (winch) {
        assert.equal(scene.crossing_open, false);
        const order = request(scene, winch);
        const interrupted = await guest.send('act', order);
        await interrupted.body.cancel();
        const after = await nextScene(guest, scene);
        assert.ok(after.crossing_open);
        const first = await journal(guest, scene.revision);
        await guest.resume();
        await leader.board.wait("Ally's turn");
        const replay = await guest.call('act', order);
        assert.deepEqual(replay, await guest.call('act', order));
        assert.deepEqual(first, await journal(guest, scene.revision));
        assert.equal(replay.scene.revision, scene.revision + 1);
        assert.equal(first.events.filter(event => event.kind === 'crossing_opened').length, 1);
        assert.equal(replay.events.filter(event => event.kind === 'crossing_opened').length, 1);
        return { scene: after, crossing: { receiptRevision: replay.scene.revision, event: 'crossing_opened',
          count: 1, journalCursor: first.cursor, recoveredAfterNewSession: true } };
      }
      if (scene.pin_freed) {
        const move = routeChoice(scene, partyActor(scene), { x: 11, y: 3 });
        if (move) {
          const order = scene.actions.find(action => action.kind === 'move' && samePoint(action.at, move));
          scene = (await guest.call('act', request(scene, order))).scene;
          continue;
        }
      }
    } else if (actor.at.y < 5 && (actor.at.x === 11 || actor.at.x === 12) && actor.ap > 2) {
      const point = routeChoice(scene, actor, { x: 13, y: 4 });
      if (point) {
        await waitTurn(leader.board, scene);
        await terminalMove(leader.board, point);
        scene = await nextScene(guest, scene);
      }
    }
    scene = await endTurn(leader, guest, scene);
  }
  throw new Error(`No MCP winch receipt in ${scene.round} rounds`);
}

async function claimChest(leader, guest, scene) {
  const locker = { x: 14, y: 9 };
  const nearLocker = (actor, owner) => actor && actor.ruler_id === owner && actor.team === 'party' &&
    !actor.escaped && actor.hp > 0 && distance(actor.at, locker) === 1;
  for (let turns = 0; turns < 25; turns++) {
    const actor = partyActor(scene);
    assert.ok(actor);
    const browser = scene.active_controller === leader.ruler.id;
    const rival = scene.actors.find(other => nearLocker(other, guest.ruler.id));
    if (browser && actor.ap >= 3 && nearLocker(actor, leader.ruler.id) && rival) {
      await waitTurn(leader.board, scene);
      await terminalPoint(leader.board, locker);
      await leader.board.wait('Open locker');
      const contender = { kind: 'open_locker', actor: rival.id, target: 'tool-locker', at: locker };
      const [loser] = await Promise.all([
        guest.send('act', request(scene, contender)).then(toolResult),
        leader.board.key('Enter'),
      ]);
      assert.ok(loser.isError, 'The out-of-turn competing locker claim must be refused');
      assert.equal((scene.actions || []).length, 0, 'The observing client must have no legal actions');
      const claimed = await nextScene(guest, scene);
      assert.ok(claimed.locker_opened);
      const { events } = await journal(guest, scene.revision);
      const claims = events.filter(event => event.kind === 'locker_claimed');
      assert.equal(claims.length, 1);
      assert.equal(claims[0].actor, actor.id);
      const guestRecords = await guest.call('get_westgate_records');
      assert.equal(guestRecords.property.filter(item => item.item_definition === 'millwright-hook').length, 0);
      await leader.board.key('q');
      await leader.board.wait('Resume Westgate Pump House');
      await leader.board.key('c');
      await leader.board.wait("Millwright's hook");
      const records = await leader.board.read();
      assert.equal([...records.matchAll(/Claimed +Millwright's hook/g)].length, 1);
      await leader.board.key('b');
      await leader.board.wait('Resume Westgate Pump House');
      await leader.board.key('w');
      await leader.board.wait('E End turn');
      return { scene: claimed, chest: { receiptRevision: claimed.revision, event: 'locker_claimed', count: 1,
        otherAttempt: 'refused', holder: actor.name, owner: 'browser', guestHasProperty: false } };
    }
    const goal = browser ? { x: 14, y: 10 } : { x: 15, y: 8 };
    if (!samePoint(actor.at, goal) && actor.ap > 0 && !scene.actors.some(other => other.hp > 0 && samePoint(other.at, goal))) {
      const point = routeChoice(scene, actor, goal);
      if (point) {
        if (browser) {
          await waitTurn(leader.board, scene);
          await terminalPoint(leader.board, point);
          await leader.board.wait('Move ');
          await leader.board.key('Enter');
          scene = await nextScene(guest, scene);
        } else {
          const order = scene.actions.find(action => action.kind === 'move' && samePoint(action.at, point));
          scene = (await guest.call('act', request(scene, order))).scene;
        }
        continue;
      }
    }
    scene = await endTurn(leader, guest, scene);
  }
  throw new Error(`The parties did not reach the tool locker by round ${scene.round}`);
}

async function handoff(leader, guest, scene) {
  for (let turn = 0; scene.active_controller !== leader.ruler.id && turn < 12; turn++) {
    scene = await endTurn(leader, guest, scene);
  }
  assert.equal(scene.active_controller, leader.ruler.id);
  await waitTurn(leader.board, scene);
  await leader.board.key('q');
  await leader.board.wait('Resume Westgate Pump House');
  await leader.board.key('b');
  await leader.board.wait('Your rulers');
  const waiting = await guest.call('get_scene');
  assert.equal((waiting.actions || []).length, 0);
  assert.ok(waiting.battle_deadlines.reconnect.some(off => off.ruler_id === leader.ruler.id && off.seconds_remaining > 0));
  const since = performance.now();
  const readScene = () => guest.call('get_scene');
  const delegated = await until(readScene, next => next.battle_deadlines?.acting_for === leader.ruler.id,
    'the elected ally to take control after the browser departed', 130000);
  const waitMs = Math.round(performance.now() - since);
  assert.equal(delegated.revision, scene.revision);
  assert.equal(delegated.active, scene.active);
  const decision = delegated.actions.find(action => action.kind === 'move') ?? delegated.actions.find(action => action.kind === 'end_turn');
  assert.ok(decision);
  const ordered = await guest.call('act', request(delegated, decision));
  assert.equal(ordered.events.filter(event => event.kind === 'relief_order').length, 1);
  assert.equal((await journal(guest, delegated.revision)).events.filter(event => event.kind === 'relief_order').length, 1);
  await openDoor(leader.board);
  await leader.board.key('w');
  await leader.board.wait('E End turn');
  if (decision.kind === 'move') {
    const rejoined = await readScene();
    assert.equal(rejoined.active_controller, leader.ruler.id);
    await waitTurn(leader.board, rejoined);
  }
  return { waitMs, receiptRevision: ordered.scene.revision, event: 'relief_order',
    order: decision.kind, ownerResumed: true };
}

async function main() {
  const browser = await launchBrowser();
  try {
    const leader = await createCaller(browser, 'Browser Company');
    await found(leader, 'Bess');
    const guest = await createCaller(browser, 'MCP Company');
    await found(guest, 'Mark');
    await meet(leader, guest);
    await guest.board.page.close();
    await enter(leader);
    const scene = await guest.call('get_scene');
    assert.equal(scene.actors.filter(actor => actor.team === 'party').length, partySize * 2);
    assert.equal(scene.participants.length, 2);
    assert.equal(scene.participants.every(party => party.approach === 'gallery'), true);
    const { scene: timed, timings } = await timeTurns(leader, guest, scene);
    let mechanics;
    if (partySize === 2) {
      const { scene: crossed, crossing } = await openCrossing(leader, guest, timed);
      const { scene: claimed, chest } = await claimChest(leader, guest, crossed);
      const relief = await handoff(leader, guest, claimed);
      // Reopen the browser ruler's journal through its own authenticated grant
      // after the original terminal has verified the same save and resumed.
      await leader.resume();
      const ownerEvents = await journal(leader);
      const allyEvents = await journal(guest);
      for (const kind of ['crossing_opened', 'locker_claimed', 'relief_order']) {
        assert.equal(ownerEvents.events.filter(event => event.kind === kind).length, 1);
        assert.equal(allyEvents.events.filter(event => event.kind === kind).length, 1);
      }
      const ownerRecords = await leader.call('get_westgate_records');
      assert.equal(ownerRecords.property.filter(item => item.item_definition === 'millwright-hook').length, 1);
      mechanics = { crossing, chest, relief, cursors: { browserRuler: ownerEvents.cursor, mcpRuler: allyEvents.cursor } };
    }
    console.log(JSON.stringify({ chromium: browser.version(), adventurers: 2 * partySize, timings, mechanics }, null, 2));
  } finally {
    await browser.close();
  }
}

main().catch(err => { console.error(err); process.exitCode = 1; });
