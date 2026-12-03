# Minecraft Server in Go

A Minecraft: Java Edition server for **Minecraft 26.3**, written from scratch in Go. Connect with the normal, unmodified Minecraft launcher. No mods or special client needed.

> [!NOTE]
> This project was written entirely by AI as a proof of concept. It isn't a complete replacement for the official server, but everything it does is built to match vanilla Minecraft and to work with the vanilla client.

## What You Can Do

- **Join with your Minecraft account.** Accounts are verified with Mojang like on any official server, and everyone sees each other's skins.
- **Explore a generated world** with oceans, beaches, hills, mountains, forests, deserts and snowy biomes across 20 biome types. A classic superflat world is also available.
- **Play with friends.** Chat with each other, see other players walk, turn, sneak, sprint, swing their arms and eat, see what they hold and wear, and find them in the tab list.
- **Build.** Place and break blocks. Stairs, logs, doors, beds, torches, signs and other blocks face the way you'd expect. Everyone nearby sees your changes, with the particles and sound of each block you break. In survival, a block takes as long to break as in vanilla, depending on your tool, and everyone nearby watches the cracks spread and hears you dig. Like vanilla, swords, tridents and maces don't break blocks in creative.
- **Write on signs.** Placing a sign opens its editor, and right-clicking either side of a sign lets you change it. Dye the text, make it glow with a glow ink sac (an ink sac undoes that) or wax the sign with honeycomb so nobody can change it.
- **Watch blocks react.** Torches, flowers, signs, ladders and other blocks only go where something holds them, and drop when it's broken. Fences, walls, panes and redstone dust connect to what's around them, stairs turn corners and chests pair up. Slabs combine, and snow, candles, sea pickles, turtle eggs and petals stack. Sand, gravel, concrete powder and anvils fall, concrete powder hardens in water, and scaffolding only reaches so far. Cut down a tree and its leaves decay, dropping saplings, sticks and apples; leaves you place stay.
- **Use blocks.** Right-click to open doors, trapdoors and gates, flip levers, press buttons, adjust repeaters and comparators, eat cake, put out candles, pick berries and pot plants.
- **Use the creative inventory.** Your inventory, including enchanted and renamed items, is saved between sessions, along with your selected hotbar slot.
- **Middle-click to pick blocks**, just like vanilla.
- **Drop and pick up items.** Broken blocks drop what they would in vanilla, so stone needs a pickaxe and silk touch and fortune work. Dropped items fall, slide, merge and despawn after five minutes. Swap items to your off hand with the swap key.
- **Survive.** In survival mode, blocks you place are used up, long falls hurt (less onto hay or a bed, not at all into water or onto slime), and the void kills. Sprinting, jumping, swimming and mining make you hungry; you heal while well fed and starve when your food runs out, more harshly the higher the difficulty, and on peaceful you heal and fill up by yourself. Hold right-click to eat and drink. When you die, your items scatter and you respawn near the world spawn. In a hardcore world you get one life, then watch as a spectator.
- **Gain experience.** Coal, diamond, emerald, lapis, redstone and nether ores, sculk, and sculk sensors, shriekers and catalysts drop experience orbs unless you mine them with Silk Touch, and spawners always do. The orbs float to you, fill your experience bar and level you up, and Mending uses them to repair your gear first. When you die, you drop some of your experience and lose the rest.
- **Fight.** Hit other players with vanilla's attack cooldown, critical hits while falling, sword sweeps and knockback, which sprinting strengthens. Put on armor from your inventory or by right-clicking with it; it softens hits and shows above your hotbar. Weapons, tools and armor wear out and break. Enchantments that change damage, knockback, protection, durability, mining or movement work, like Sharpness, Knockback, Protection, Feather Falling, Unbreaking, Sweeping Edge and Efficiency. Death messages name whoever killed you.
- **Come back later.** The world with the text on its signs and its game rules, your position, game mode, inventory, health, hunger and experience are saved automatically every five minutes and when the server stops.

### For Server Owners

- **Operators with permission levels.** Give each operator a level from 1 to 4 to decide which commands they get. Operators of level 2 and up can also use the game mode switcher (F3+F4) and change the difficulty and game rules from their menus, and any operator can watch the server's tick times in their debug screen. Operators see what other operators, the console and remote consoles did.
- **Every game rule.** Change any of vanilla's game rules with `/gamerule` or the game rule screen, and they're saved with the world. Rules for things the server does work like in vanilla, such as `keep_inventory`, `natural_health_regeneration`, `pvp`, `fall_damage`, `show_death_messages`, `block_drops`, `random_tick_speed`, `advance_time`, `immediate_respawn`, `respawn_radius` and `send_command_feedback`.
- **Control the game's pace.** Freeze the game, step it forward a tick at a time, slow it down, speed it up or sprint through time with `/tick`, and check how well the server keeps up with `/tick query`. Like vanilla, only the area within the simulation distance of players moves and grows, and the log warns when the server can't keep up.
- **Manage it from anywhere.** Type commands into the server console, or connect with any RCON tool. Server list sites and tools can query the server's status and players over the GameSpy4 query protocol, and players on versions older than 1.7 still see the server in their server list.
- **Decide who gets in.** Ban players with `/ban` and addresses with `/ban-ip`, with a reason they see when they try to join again. Lift bans with `/pardon` and `/pardon-ip` and list them with `/banlist`. Turn on the whitelist to let in only operators and the players you add with `/whitelist`, and kick anyone with `/kick`. Bans and the whitelist are kept in the same files as on a vanilla server, so you can bring yours along.
- **Run more than one server.** Send players to another server with `/transfer`, and let other servers send players to yours with `accepts_transfers`. The server can also run behind a Velocity proxy, which tells it each player's account and address.
- **Keep things tidy.** Kick players who stay idle too long or whose game floods the server with packets, keep everyone but operators from building near spawn, and let the watchdog stop the server with a crash report if it ever hangs. Like vanilla, players are disconnected if the key their game signs chat with wasn't issued to them by Mojang.

## What Doesn't Work Yet

This is an early proof of concept, so much of Minecraft is still missing:

- No mobs, animals or villagers.
- No status effects, so foods like golden apples only fill you up.
- Shields don't block, spears can't stab and maces don't smash. Enchantments that act after a hit, like Thorns and Fire Aspect, do nothing yet.
- Beds don't work, so you always respawn near the world spawn.
- Chat messages aren't signed, so players see each other's messages marked as not secure.
- Water and lava don't flow, plants don't grow, and redstone carries no power, so levers and buttons only click.
- Game rules for things the server doesn't do yet, like `mob_griefing` or `raids`, are saved but have nothing to change.
- Dropped items and experience orbs disappear when the server restarts.
- No crafting, furnaces or chest storage.
- Only the overworld exists. There's no Nether or End.
- No caves, ores or villages in the generated world.

The full checklist of what is and isn't done is in [TODO.md](TODO.md).

## Hosting a Server

You'll need [Go 1.27](https://go.dev/dl/) and players on Minecraft Java Edition **26.3**.

```sh
cp config.example.yml config.yml
make run
```

Players can then join at `localhost:25565`, or at your computer's address from other machines. Stop the server with `Ctrl+C` or `/stop` so it saves the world before closing. While it runs, you can type commands into it, like `list` or `gamerule keep_inventory true`, and see their replies.

### Settings

Edit `config.yml` to change how the server works:

| Setting | Default | What it does |
| --- | --- | --- |
| `host` | `0.0.0.0` | Network address to listen on |
| `port` | `25565` | Port players connect to |
| `motd` | | Message shown in the server list |
| `max_players` | `20` | How many players can be online at once |
| `online_mode` | `true` | Check accounts with Mojang. Turn it off only for offline LAN play |
| `prevent_proxy_connections` | `false` | Refuse players who don't connect from the address they signed in to Minecraft from, which keeps out most proxies and VPNs. Needs `online_mode` |
| `accepts_transfers` | `false` | Let other servers send players here with `/transfer` |
| `compression_threshold` | `256` | Compress network traffic above this size; `-1` turns compression off |
| `rate_limit` | `0` | Kick players whose game sends more than this many packets a second, on average; `0` allows any number |
| `view_distance` | `10` | How many chunks players can see (2–32) |
| `simulation_distance` | `10` | How many chunks around players things move and grow in (2–32) |
| `game_mode` | `creative` | The game mode new players start in: `survival`, `creative`, `adventure` or `spectator` |
| `force_game_mode` | `false` | Put every player in `game_mode` when they join, rather than the game mode they left in |
| `difficulty` | `easy` | `peaceful`, `easy`, `normal` or `hard`. `/difficulty` changes it until the server restarts |
| `hardcore` | `false` | Make a new world hardcore: always hard, and players who die become spectators |
| `player_idle_timeout` | `0` | Kick players who stay idle this many minutes; `0` never does. `/setidletimeout` changes and saves it |
| `spawn_protection` | `16` | How many blocks around the world spawn only operators can build in; `0` turns it off. It only applies while there are operators |
| `max_tick_time` | `60000` | Milliseconds a single tick may take before the watchdog considers the server hung and stops it; `0` turns the watchdog off |
| `white_list` | `false` | Only let in operators and the players on the whitelist. `/whitelist on` and `/whitelist off` change and save it |
| `enforce_whitelist` | `false` | Kick players who aren't on the whitelist when it's turned on, reloaded or someone is removed from it |
| `operators` | none | Players who can use operator commands (see below) |
| `op_permission_level` | `4` | Permission level of operators listed without one (1–4) |
| `broadcast_console_to_ops` | `true` | Show operators what commands typed into the console did |
| `server_links` | none | Links in the pause menu, each with a `label` and a `url` (see below) |
| `report_details` | none | Details added to the crash report of a player whose game crashes on the server, such as how to reach you (see below) |
| `query.enabled` | `false` | Answer status queries from server list tools (GameSpy4, over UDP) |
| `query.port` | `25565` | Port queries are answered on |
| `rcon.enabled` | `false` | Accept remote console connections. Needs a password |
| `rcon.port` | `25575` | Port remote consoles connect to |
| `rcon.password` | | Password remote consoles log in with |
| `rcon.broadcast_to_ops` | `true` | Show operators what commands from remote consoles did |
| `velocity.enabled` | `false` | Only let players in through a Velocity proxy, which tells the server who they are (see below) |
| `velocity.secret` | | The forwarding secret the server shares with the Velocity proxy |
| `world.directory` | `world` | Folder the world is saved in |
| `world.seed` | `0` | World seed; `0` picks a random one |
| `world.generator` | `terrain` | `terrain` for normal worlds or `flat` for superflat |

The seed, generator and `hardcore` only apply when a world is first created. To change them, use a new `world.directory` or delete the old world folder.

Any setting can also be set with an environment variable of the same name in capitals, such as `PORT=25566`. For nested settings, join the parts with `_`, as in `WORLD_SEED` or `RCON_PASSWORD`. List operators separated by commas, with `=level` after those who get their own level: `OPERATORS=Alice,Bob=2`. Server links are `label=url` pairs separated by commas: `SERVER_LINKS=website=https://example.com,report_bug=https://example.com/issues`, and so are report details: `REPORT_DETAILS=Contact=admin@example.com`.

### Operators

Operators get commands up to their permission level, like on a vanilla server: level 1 gets no extra commands, level 2 can change game modes, difficulty and game rules, level 3 can also ban, whitelist, kick and transfer players and control ticking and the idle timeout, and level 4 can do everything, including stopping the server. List an operator by name to give them `op_permission_level`, or with a `level` of their own:

```yaml
operators:
  - Alice
  - name: Bob
    level: 2
```

### Server Links

Server links appear under **Server Links** in the pause menu. A link's label can be one of Minecraft's built-in names, which players see translated into their own language: `report_bug`, `community_guidelines`, `support`, `status`, `feedback`, `community`, `website`, `forums`, `news` or `announcements`. Any other label is shown as written. Links must start with `http://` or `https://`.

```yaml
server_links:
  - label: website
    url: https://example.com
  - label: Live map
    url: https://example.com/map
```

### Bans and the Whitelist

Bans are kept in `banned-players.json` and `banned-ips.json`, and the whitelist in `whitelist.json`, next to `config.yml`. They use the same format as a vanilla server's, so you can copy them over from one. If you edit `whitelist.json` while the server runs, `/whitelist reload` picks up your changes. Operators can always join, even when they're not on the whitelist.

Commands like `/ban` and `/whitelist add` also work for players who aren't online. The server looks their names up with Mojang, or makes up the same offline accounts as when they join with `online_mode` off, and remembers the names of everyone who joins in `usercache.json`.

### Crash Report Details

If a player's game crashes while they're on the server, its crash report includes the details you set, such as where to report the crash:

```yaml
report_details:
  Contact: admin@example.com
  Server: Survival
```

There can be up to 32 details, with names of up to 128 characters.

### Velocity

To run the server behind a [Velocity](https://papermc.io/software/velocity) proxy, set `player-info-forwarding-mode = "modern"` in Velocity's `velocity.toml`, then turn on `velocity.enabled` and set `velocity.secret` to the contents of Velocity's `forwarding.secret` file. The proxy checks accounts with Mojang and tells the server each player's account, skin and address, so bans see players' real addresses. Players who try to join the server without going through the proxy are refused. `online_mode` and `prevent_proxy_connections` don't apply, as the proxy checks accounts in their place.

### Server Icon

To show an icon in the server list, put a 64×64 PNG named `server-icon.png` next to `config.yml`. Without one, the server uses the world's `icon.png` if it has one.

> [!WARNING]
> With `online_mode` off, anyone can join under any name, including an operator's.

### Commands

Commands tab-complete in the chat box like vanilla commands.

| Command | Who can use it | What it does |
| --- | --- | --- |
| `/ban <player> [<reason>]` | Level 3 | Bans a player, online or not, and kicks them |
| `/ban-ip <address or player> [<reason>]` | Level 3 | Bans an address, or the address an online player joined from, and kicks everyone using it |
| `/banlist [ips\|players]` | Level 3 | Lists bans, with who made them and why |
| `/debugconfig config <player>` | Level 3 | Sends a player's game back to the configuration step of joining, where it waits. Vanilla only has this in development builds |
| `/debugconfig unconfig <uuid>` | Level 3 | Lets a player waiting in the configuration step join again |
| `/difficulty [<difficulty>]` | Level 2 | Shows or changes the difficulty |
| `/gamemode <mode>` | Level 2 | Switches you to survival, creative, adventure or spectator |
| `/gamemode <mode> <player>` | Level 2 | Switches another player's game mode |
| `/gamerule <rule> [<value>]` | Level 2 | Shows or changes a game rule |
| `/kick <player> [<reason>]` | Level 3 | Disconnects a player |
| `/list` | Everyone | Shows who is online |
| `/list uuids` | Everyone | Shows who is online, with each player's UUID |
| `/pardon <player>` | Level 3 | Lifts a player's ban |
| `/pardon-ip <address>` | Level 3 | Lifts an address's ban |
| `/pregen <radius>` | Level 4 | Generates the world ahead of time for `radius` chunks around you, so exploring it later is faster |
| `/pregen cancel` | Level 4 | Stops a running pre-generation |
| `/setidletimeout <minutes>` | Level 3 | Changes the idle timeout and saves it to `config.yml`; `0` turns it off |
| `/stop` | Level 4 | Saves the world and stops the server |
| `/tick query` | Level 3 | Shows whether the server keeps up and how long its ticks take |
| `/tick rate <rate>` | Level 3 | Runs the game at `rate` ticks a second instead of 20 |
| `/tick freeze`, `/tick unfreeze` | Level 3 | Stops and restarts everything but players |
| `/tick step [<time>]` | Level 3 | Runs a frozen game for a tick, or for `time` like `20`, `5s` or `1d`; `/tick step stop` ends it |
| `/tick sprint <time>` | Level 3 | Runs the game as fast as it can for `time`, then reports how fast that was; `/tick sprint stop` ends it |
| `/transfer <host> [<port>] [<player>]` | Level 3 | Sends you, or another player, to another server |
| `/whitelist on`, `/whitelist off` | Level 3 | Turns the whitelist on or off and saves the setting to `config.yml` |
| `/whitelist add <player>`, `/whitelist remove <player>` | Level 3 | Adds a player to the whitelist or removes them |
| `/whitelist list` | Level 3 | Shows who is on the whitelist |
| `/whitelist reload` | Level 3 | Reads `whitelist.json` again after you edited it |

The console and remote consoles can use every command. Players keep their game mode when they leave, unless `force_game_mode` is on.

Pre-generation runs in the background and shows its progress above your hotbar.
