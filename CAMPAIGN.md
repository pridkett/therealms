# Running the persistent campaign

These first-playtest rules connect the party’s expedition to the rest of the world. They fill in the period between a ruler issuing an order and another player discovering its result. The worked ledgers use small quantities so a sysop can reconcile them by hand.

## Generation and the first neighbors

Use axial hex coordinates. The founding valley and its neighbors are drawn by hand in the [region map](art/region-map/README.md), so every world shares the same fells, rivers, lakes and forests. Past the map's edge, derive terrain from the world seed and global coordinates with smooth noise that carries on from the edge, and generate regions in 16-by-16 coordinate blocks. Derive each shared border crossing from its canonical edge, so generating the north bank first yields the same ford as generating the south bank first. Store the world-generation version with each generated region. Migration may add content to an unexplored region. A discovered road, named town or occupied hex keeps its saved position and identity.

When a ruler needs a founding offer, look for viable farmland and water, an accessible local output, a passable route to a market and space around existing towns. Trial a four-hex minimum *travel distance* between town sites and at most eight ordinary moves to the first market. Include eligible interior ruins as well as unoccupied frontier land. If fewer than two sites qualify, grow the nearest eligible frontier and try again. A continued lack of candidates is a world-generation defect the sysop can inspect. Show site traits and routes the founding survey knows. Other rulers’ private discoveries remain private.

A founding offer is a dated survey. Reserve the selected site only at confirmation. If the offered site has since been occupied, preserve the other valid choice and replace the occupied one. An arriving settler caravan can claim an eligible open site according to the existing timestamp rules. Region generation, claim eligibility and discovery are separate records. Discovering a site through the graphical door or MCP gives knowledge without reserving the hex.

| Board population | What should be there to play |
| --- | --- |
| One active ruler | A neutral market with finite stock, two viable region needs, one nearby expedition, a second more distant, and standing NPC buyers for one local output. |
| Two allied rulers | Two towns with complementary outputs, a junction at which they can meet on individual budgets, an expedition with two credible entrances and a route they might protect together. |
| An established region | Occupied and abandoned sites, recurring shortages, remembered deeds and room to explore outward. Generate a new threat or opportunity from local conditions before adding another empty settlement. |

## Generating the next mission

A rumor reveals an existing event. An offer describes an objective, its prerequisites, what counts as success, who can pay and how long the terms remain available. Generate public opportunities from the region first. Use the ruler’s recent verbs, enemies and sites only to rank which opportunities their board highlights. Two rulers discovering the same affected orchard get the same physical orchard. Each still has their own participation and BBS-day eligibility.

| World fact | Candidate mission | Other workable approach | Result that can be observed |
| --- | --- | --- | --- |
| Timber shipment stuck and river crew missing | Get the crew out and repair the pump in Westgate. | Enter at the gallery or guard the loading doors. A party can secure the crew while its ally drains the channel. | The freight ledger shows six timber in transit when there is a crew, usable crossing and available stock. |
| Orchard dyke breached and households stranded | Open the orchard’s spillway and escort the pruners to high ground. | Negotiate with toll collectors for the upper path, or clear debris from the maintenance stair. | The next harvest can resume. Give the relief crew an actual follow-up task for later arrivals. |
| A train of grain wagons missed its delivery | Find the caravan by following tracks or questioning the keeper of the last ford. | Escort it the rest of the way, or arrange replacement grain from a known town. | The actual cargo arrives or the shortage is filled by a named replacement shipment. The lost caravan retains its own fate. |
| A library’s water-damaged ledger identifies an interior ruin | Retrieve the surviving survey and locate the old milestone. | Scout a shelf passage or hold the apparition’s attention while the archivist retrieves the book. | The participating ruler learns a route to survey. The document alone cannot reserve the future town site. |

For the initial generator, select at most three highlighted offers, with at most one occurrence of the same primary verb if other valid needs exist. Prefer a different enemy family and landmark from the last three completed offers. With a single valid event, show it once with its distinct approaches. Reseeding on every board view would change actual contracts while rulers are comparing them. Keep each published offer and its stakes stable. Fill an empty board with an authored exploration lead to an existing site within travel range.

The current Mission board draws from Westgate’s actual site cycle. A trapped crew starts the rescue offer. When a company has brought both engineers out and opened the crossing, new arrivals see the relief inspection. A company already inside keeps its original assignment. A sealed tool locker offers a separate recovery objective until someone claims its contents. Accepting the rescue or relief offer records pursuit for rollover mail. Entering the encounter still records pursuit automatically.

When the company has no available event within a full day’s reach, the board points to one reachable market, temple or Stoneford Rise. A physical visit records the discovery even if the ruler has never read the board. Town shortages and interrupted shipments can supply new candidates when their production and transport rules can support the stated outcomes.

Validate the layout against each approach. Test both the world’s initial feature states and the states after a different party’s success. For an alternate that promises full mission credit after the floodgate opens, specify the remaining work, reachable targets and reward explicitly in the template. Emit civic credit for what happened. Persist a key for each world consequence. Same-day completions, simultaneous repairs, an older session finishing after midnight and a service restart all converge on one changed crossing and one original shipment. Personal XP awards remain separate.

### Authoring a second site

The [drowned orchard](examples/orchard.json) specifies a 13 by 9 layout, two separately gated crossings, inhabitants, named parley options, three complications and a same-day relief variant. This is machine-readable design data for the proposed pack format. The eastern bank contains the spillway, and the western bank contains the shelter. Opening either crossing makes both pruners reachable. Losing the toll negotiation can start a watch encounter; it leaves the maintenance stair available. A failed rescue records losses and can generate a relief job. A successful later inspection records its own deed and never issues the original harvest effect twice.

An author can name either an encounter action cost or an exploration movement cost on the same verb. Charge the cost for the mode in which the action commits. A complication adds actors or visible cues at the specified approach. Validate both routes with all three complications. The contract must be completable by a party with neither grain to bargain nor a thief to open a lock. The asset brief is a production requirement before enabling this site in a graphical release.

### A mission that plays differently from the rescue

At the Hall of Measures, the patron wants the original flood survey. Use a loop of reading rooms around a locked archive. The survey is on the archive desk. The regular entrance is in the reading room. The other approach requires discovering a service stair from the courtyard. Players can search the registrar’s office for the seal that opens the desk or negotiate with the former registrar for it. A bookcase can block one sightline while exposing another. An apparition retraces its rounds and winds up a level-draining touch where the page finishes turning. Telegraph the danger by animation and an observable scene event. Start this encounter in a veteran region and disclose reports of drain before entry. A novice valley can generate a human custodian from a different encounter definition.

Recovering the survey, escaping with it, and following it to an interior ruin are three separate conditions. Carry the quest record with the retrieving party until at least one adventurer reaches the exit. Killing the apparition alone never delivers the survey. A later party on the same BBS day can recover the companion boundary register and earn the same survey-mission XP. Its receipt names the volume actually returned. A player who already visited the ruin can recognize its old markings and fulfill the survey step out of order. Actual outpost founding still requires settlers to reach the eligible site. This gives the world generator an investigative mission alongside the pump-house rescue, tariff negotiation and wagon interception.

### Choosing the opposition

Give each template a regional threat band, a fixed signature creature where appropriate, a finite set of guards, and optional objectives sorted by difficulty. For the first playtest tag eligible parties as novice (median attained level 1–4), established (5–10) or veteran (11+). Count conscious field members for the action budget. For a site at its intended tier, provide a viable small-party approach for one or two entrants, try the base roster at three or four, add one authored support unit at five to eight, and use the full published support roster at nine to twelve. Treat a mixed-level company with one veteran as mixed for objectives even when the median is low. Preview sightings and evidence at the approach. Keep hidden numbers and unobserved abilities private.

A site below the expedition’s tier retains its established foes. A dragon above the company’s tier stays dangerous. A broader objective such as taking one relic, securing a gate, or escaping with a prisoner can make that site worth visiting before slaying the dragon is feasible. Bind all participants, optional tasks and opponent IDs at the encounter trigger. If a ruler disconnects, changing opponents in response would invalidate tactics and observed wounds. Apply the established fallback and leave the roster locked.

Westgate always uses its authored mooring drake and reed slinger. A novice company with five to eight conscious adventurers encounters a second slinger. Nine to twelve also face the two silt runners. Established, mixed and veteran companies keep the base opposition on this novice site. A veteran among the conscious roster triggers the mixed rule even when most of its adventurers are novices.

For ordinary enemies choose among legal, perceivable actions with a short authored priority list, then resolve ties with the encounter's stored random stream. An archer seeks a visible shot and then useful cover. A pack hunter prefers a reachable isolated figure. A guard stays near the door it was ordered to hold. Avoid treating the least-armored hidden caster as globally known. Most enemies fight on. A rare ordinary flight removes that enemy. A named foe can use an authored escape condition with a visible tell and a recorded consequence.

## Paying for an empire

Use grain for subsistence and marching, timber and stone for civic work, and gold for labor, services and exchange. Try a small self-sustaining citizen town of 12 households as the recurring income fixture. At normal stability each six citizen-equivalents contribute 4 gold per campaign day through ordinary taxes. Domestic harvest yields 3 grain per day, and each six resident households consume 1. A local industry such as quarrying supplies 2 stone per day at this starting workforce. A mill settlement yields timber instead. Keep fractional production and credit whole goods to storage. Display estimated daily surplus in Town before asking the player to set a reserve.

Calculate worker equivalents from household count and citizenship. A town with six citizens and six newly conquered households has nine worker equivalents under the trial half-productivity rule. Subsistence still covers all twelve. Naturalization eventually restores the missing capacity on its own. Keep the trial domestic harvest at the starting rate in the worked ledger and scale taxes, local industry and project labor by the productive workforce. If reserves cannot cover subsistence, suspend exports and display a shortage that can generate a world event. The first trial holds population steady during a shortage and suspends civic work after available provisions run out. A ruler can direct supplies or seek aid while the governor continues to reserve incoming food.

A standing sale needs an eligible destination, passable known route, goods above the ruler’s reserve, a distinct available caravan and matching funded purchase terms. A caravan carries one manifest for this test. Give the initial merchant caravan a cargo capacity of 12 goods and a base road speed of two hexes per campaign day. A settled delivery places the physical caravan at its destination. Its orders can return empty, carry a paid backhaul or continue wandering. Every leg takes travel time. The next export waits until a vehicle is actually available. Settlers occupy a dedicated voyage. Caravans receive a visible ID so the governor cannot dispatch the same wagon train twice.

**A six-day trade ledger.** Take a two-hex road, speed two, a reserve of six timber, and a seller starting with 12 timber and zero gold. Give the buyer 40 gold and no timber. Isolate this example from other production and taxes. At day zero send six timber at 2 gold each. The seller has six left. Buyer cash is 28 available plus 12 reserved. On day one unload six and settle 12 to the seller. Day two is the earliest the caravan is back at the mill. Production adds exactly six timber in this fixture before a second dispatch on day two. Raiders intercept that shipment halfway, 12 hours later. Release 12 to the buyer, who still has six delivered timber and 28 gold. The seller has six timber and 12 gold. Raiders have six timber and the seized caravan. At day six the route still owns no vehicle. Show both missing prerequisites if the mill also lacks goods above its reserve. Supplying fresh timber alone cannot send another shipment.

Keep public town money, contract escrow, merchant cargo, army stores and the party purse separate. Apply booked costs once. Surviving friendly goods return home through actual travel. When a town changes hands, subsequent deposits and purchase orders require the new owner’s authority. A funded purchase already in transit settles under its recorded parties and terms. If its destination falls before delivery, halt at the last reachable friendly stop and ask for a permitted diversion. On a return, release payment and restore unsold cargo only when it physically reaches its seller. If goods are seized en route, settle as an interception. Price quotes disclose this risk.

For a defeated settler caravan, close its pending site order. Move captured trade goods and the wagon train to the victor. For the initial campaign rule, surviving settlers become displaced households seeking a reachable town, using the established refugee process. Record each household once and notify the dispatching ruler. A later relief expedition could recover them before admission elsewhere. A cargo receipt must never also leave those settlers en route to found a second town.

At full stores the town ledger explains each refused job. An active stock reservation wins over a later unfunded plan. If a temple and a caravan both need the last eight timber, the first committed order takes them and the second receives an updated quote. Funding a civic project still works while the acting party is in a dungeon. Training, temple treatment and physical transfers between pack and town require the party to be there. Construction completion before a conquest unlocks the service for its then-owner. Capture at a later timestamp transfers that completed building. Resolve simultaneous administrative events using the stored event order and record the owner in the completion receipt.

## Raising and commanding troops

Recruit at an owned town with a barracks. For the prototype a barracks costs 40 gold, 8 timber and one campaign day of work. A company of spears costs 20 gold and 2 grain and takes one day of local mustering. A bow company costs 30 gold, 2 timber and 2 grain over two days. Mounted scouts cost 35 gold and 3 grain over two days at a town with pasture. A muster uses the town’s work queue and produces one unit with a persistent ID. Default its first order to garrison at home. The ruler can then order it to a fort, assign it as a caravan escort, or send it toward a siege.

Pay 1 gold per formation per day in garrison in the trial. A campaigning unit also draws 1 grain per day from its train. A siege supply bundle for one formation-day is that 1 grain. This is the campaigning ration, charged once. Compute elapsed consumption across speed changes, delivery and capture. Insufficient funds or supplies mark the unit short and prevent new marches until resupplied. An army already in the field can withdraw toward a supplied friendly hex. Its current garrison remains capable of defense. Accrue upkeep to the time ownership changes before charging the next ruler.

An army moves along its plotted route on campaign time. Try speed two road hexes per day for ordinary formations. A mixed force and an attached caravan travel at the slower participant’s speed. Commit joint crossings at the same instant while the escort order remains active. An adventuring party can guard a hex it reached on its own moves. For the first trial, adventurers cover a route by spending ordinary party moves to reach the next hex or waiting at a ford. Show the caravan’s next crossing and projected arrival when issuing the guard assignment. A party can spend its final move reaching a ford and defend there at zero turns. Neither arrangement turns campaign time into free party movement. The expedition Follow rule for two adventuring parties continues to use the initiator’s movement.

Set standing army choices in plain language. **Garrison** holds a hex and responds to attacks on protected assets there. **Escort** travels with one caravan and automatically contests an interception. **Besiege** camps outside a named town and attempts the published assault only after enough supplied time and the ruler’s chosen order. Offline troops act through the same battle commands and consume the same resources. Casual adventurers passing through a dangerous hex join an offensive action only by choosing it. Offer rulers an explicit commitment to defend a shipment or muster for a field battle before combat locks. For the trial, an explicitly assigned party can defend offline under its published fallback orders, including a retreat threshold. Show the risk to named heroes when the ruler confirms. A party simply passing through has no offline defense assignment.

| Trial unit | Full strength | What changes on the tactical board |
| --- | --- | --- |
| Spears | Six figures, 4 HP each, three movement points | Move one square for one point, strike for two. Each surviving figure contributes one attack die. |
| Bows | Four figures, 3 HP each, three movement points | Spend two points to shoot along clear sight up to six squares. Identical allied formations still need distinct visible heraldry. |
| Scouts | Three figures, 5 HP each, five movement points | Reach unguarded archers or maneuver around a blocked road. A hero can target any one figure with a single-target spell. |

For a table trial, roll each attacking figure’s die uniformly from 1 to 6 and count 4–6 as one hit. Apply the unit’s experience multiplier to hits, retaining fractions until the end of its attack, then round down. A basic formation hit deals 2 HP to the target after any declared terrain reduction. Apply damage to the currently wounded figure and then through successive figures in that formation. Heroes retain their normal HP and can benefit from cover. Against a formation a hero uses its listed defense, trial 12 for spears and 11 for bows or scouts. The powerful hero cleave and area rules still apply. These provisional cross-scale numbers need a live comparison between four novice heroes, a trained company and one high-level fighter.

After a contested battle award one participation mark to surviving units that fought or held an objective. Try seasoned at three marks and veteran at eight. A surviving unit recovers a quarter of nominal full HP per elapsed campaign day, capped at full strength, with its name and grade intact. A unit reduced to zero in battle is lost. Example: two spearmen survive with 8/24 HP. After two quiet days their unit reaches 20/24. This abstracts regrouping without orders to replace individual soldiers.

## A siege with a broken supply line

On day zero at noon a ruler declares at Westgate with two formations, four grain in the train and seven supplied days required. Two days later the stores run dry with 48 supplied hours recorded. A delivery of twelve grain reaches the besiegers on day three at noon. Five more supplied days bring the army to its 168th supplied hour on day eight at noon, leaving two grain for the storming force. Alert the defender to the revised earliest assault time. If a relief army drives the siege off during the interruption, the later delivery cannot reopen that siege. A fresh declaration earns its own clock.

At muster, name the town, the participating formations and heroes, entry points, victory condition and deadline. A garrison can act under its published default while its owner is offline. When the decisive assault ends, transfer the town once, settle the forces, invalidate obsolete route permissions, evacuate reserves and, if it was the last town, start the exile clock. A tactical tie at the assault deadline leaves the town with the defender. A control change during razing carries forward the outstanding damage and remaining demolition time so the new owner can stop or continue. Replaying a saved battle result must not restart evacuation, grant another founding offer or move the same households twice.

## Which facts reach which ruler?

Record addressed notices on the recipient’s private Realms Messages board. BBS deliveries in this table are copies governed by the recipient account’s mailbox preference. A siege declaration is immediate; each subsequent board rollover also produces an update while the town remains under siege.

| Event | Who learns what, and when |
| --- | --- |
| A caravan finds a town | Its owner immediately learns the site, observed owner and available contact. Allies retain their own maps. |
| Cargo is intercepted | Send a strategic notice to the involved owners. Identify the last observed hex, manifest at risk and final losses once resolved. A distant observer can learn a rumor by visiting later. |
| A follow invitation arrives | The specific ruler sees it immediately via the door or MCP inbox. A subscriber with no turns can still answer. Use the configured optional personal-mail copy. |
| A town is besieged, conquered or burning | Send BBS personal mail and in-game notice to the affected rulers with the original timestamp, local place name and next actionable deadline. An absent owner receives one durable notice per event. |
| Someone else completes a mission | Only rulers explicitly pursuing it receive the named completion notice at board rollover. Grouping routine campaign reports must preserve this timing. |
| A ruler returns after an agent’s session | Summarize committed moves, wounds, inventory, diplomatic commitments and town expenses for the selected ruler. Show that player’s remaining movement and rerolls after the agent’s actions. |

## The valley’s neutral routes

Routes and caravans opens with one line on what it is for, then groups
everything under headings: **Your wagons**, **Markets**, **Road troubles**,
**Settlement sites**, **Offers and contacts** and **Convoy watches**. Each
row says in words what it is: a wagon has a name (Old Bramble, Swallowtail
and so on, chosen from its serial number so it never changes) and a status
such as “On the road to Old March Market to collect 3 timber. Arrives Fri
6 PM.” Places are named, not numbered: home, landmarks, markets, trading
partners, or “open country 3 hexes south-east of Westgate Ford.”

Old March Market is on the east road, eighteen hexes from Westgate Ford.
Maud Penhallow keeps its tally-board. Visiting or surveying the market
puts it in Routes, and a party standing there can **Visit Old March
Market** straight from the overland map. The stalls list each good with
its price, the stock in the yard and what the town wants it for, read from
the town’s real stores and the buildings it could fund next (“Temple
infirmary calls for 6 stone; your stores hold 2”).

Buying is one order. An empty wagon at home sets out, loads at the market
and hauls the goods home; a wagon already parked at the market loads at
once. The gold and the market’s stock are reserved when the order is
placed, so both are waiting when the wagon arrives. A wagon turned back or
seized before it loads returns the gold to the buyer and the stock to the
market. Selling is also one trip: the wagon carries goods from home to a
standing bid and comes back empty. The confirmation shows the total gold
and the round-trip time before anything moves.

The March road grows another market every 48 hexes east: March Market
2 at 48,0, March Market 3 at 96,0 and so on, each with a temple six hexes
north at the end of a short spur. Each is a real neutral market
with its own factor, seeded stock and a specialty in turn (timber, stone,
grain). A hub sells its specialty a gold cheaper and will not buy it, and
pays a gold more for the good it wants, so hauling between hubs is a slow
but honest trade route. A hub appears in Routes once its hex is on the
ruler’s map.

### The drowned ford

Hesper Marl, a carter, reports that the stopped winch at the Westgate Pump
House has flooded the ford. Grain hauled home from the eastern markets
crosses there; timber and stone ride high enough to cross safely. An
unguarded grain wagon loses its load at the ford and the gold is refunded.
The quest shows in Road troubles and offers three ways to settle it:

- **Guard the ford.** A company standing on the pump house hex sets a
  watch for a grain wagon and escorts it across.
- **Mend the ford.** After two losses, a ruler at the crossing gives two
  timber and one stone from town stores to raise a causeway. Every
  ruler’s grain crosses safely after that.
- **Buy from Lantern Abbey.** The second loss opens Brother Anselm’s
  cellars on the south road, which never crosses the ford.

The repaired road stays part of the regional map and records the companies
that escorted or repaired it.

### Map labels

The overland map writes the names of markets, temples and the pump house
ford on plates beneath their hexes when the chart is zoomed in far enough
to read them. The legend calls these plates **Landmark**.

### The market pack

Every word of the Routes screens lives in the market pack
(`internal/marketpack/old-march.json`, schema `realms.market-pack.v1`):
the intro and section names, wagon names and status sentences, the market
factors and their greetings, what each good is for, the ford’s story and
the letters it sends. Install a revised pack with
`therealms content install --manifest PATH --socket PATH --world-id ID`.
A version names one set of words for good; raise the version to change
them. Prices, stock and rules stay in the program.

Portrait prompts for the market factors are in `art/market-factors.md`.
Until those portraits are painted, the screens use the market and abbey
hexes from the regional map.

## Check the joins

Play the same frontier seed with regions requested in opposite orders. Claim a site during a rival’s stale founding offer. Keep an exhausted invitee at the rendezvous during a caravan interception on a nearby hex. Capture the only allied guild while a specialist is traveling to it, then check the party’s next level option. Finally run the broken-supply siege while the world worker is down over one scheduled delivery. Each case should leave a concrete outcome in the map, town ledger or character sheet that is identical after reconnect.
