# Napkin Runbook

## Curation Rules
- Re-prioritize on every read.
- Keep recurring, high-value notes only.
- Max 10 items per category.
- Each item includes date + "Do instead".

## Execution & Validation (Highest Priority)
1. **[2026-12-02] Never guess 26.3 packet IDs, layouts or constants**
   Do instead: derive them from the server jar's classes (extracted under an old scratchpad `fe68e617…/scratchpad/jar/classes`); play packet order is the `getstatic …PacketTypes.X` sequence in `GameProtocols` lambdas, with the bundle at 0x00.
2. **[2026-12-02] Integration tests drive a real protocol client**
   Do instead: extend the `testClient` helpers (`waitFor`, `joinLoaded`, `watch`, `placeOnGround`, `arm`, `waitTicks`, `stepEast`, `isSystemChat`, `refusedLogin`, `startServerLogging`), run commands with `recordingSource.expect` and use `fileConfig` when lists must be saved, then run `go test ./...`, `go test -race ./src/server/`, `go vet ./...`, `gofmt -l src` and a current `staticcheck`/`deadcode` before reporting done.
3. **[2026-12-02] `waitFor` discards every packet before its match**
   Do instead: wait in the order the server sends (join steps follow `registerFeatures` order, so the teleport comes before the difficulty; a landing sound comes before the damage event), and let observers join with `watch` rather than `joinLoaded`, whose chunk wait can swallow spawns.
4. **[2026-12-02] Entity tracking ticks lag while chunks generate, so a spawn can already contain a move**
   Do instead: when a test needs a move applied before acting, poll `srv.playerByName(name).snapshot()` instead of waiting for another client to see a move packet.
5. **[2026-12-02] A hanging test is a missing packet**
   Do instead: run it alone with `-timeout 40s` and read the stack for the `waitFor` line; trace server logic with temporary `println`s and remove them.
6. **[2026-12-02] Feature registration order is the tick and join order**
   Do instead: add each feature's `register…` to `registerFeatures` in `server.go`, before `registerEntityTracking` when its tick changes entity state (equipment, then attributes, then velocity).
7. **[2026-12-02] New and respawning players are scattered within `respawn_radius` (at least one block), like vanilla**
   Do instead: rely on `startServer` setting `srv.spawnOffset` to try the world spawn first; a test that needs scattering builds its own server with `New`.
8. **[2026-12-02] Block rules are ported from the jar one vanilla class at a time**
   Do instead: summarise the class with the scratchpad's `db.sh <path under net/minecraft>` (one line per method) or `dc.sh` (compact bytecode), add hooks to a `behavior{class: ...}` in the family's `block/*.go` file, and test it with the `testWorld` helpers in `block/world_test.go`.
9. **[2026-12-02] Terrain test worlds can spawn beside trees, and survival digging is timed (five times slower off the ground)**
   Do instead: use `worldgen.NameFlat` (grass at `MinY+3`) or a block the test placed for support, call `c.standOnGround(srv, name)` before digging, and dig soft blocks (dirt, grass) rather than stone by hand, which takes 7.5 s.
10. **[2026-12-03] After `LoginCompression` the server reads frames compressed**
   Do instead: in login-phase tests read up to `LoginFinished` (calling `SetCompression`) before sending more packets, as `TestUnexpectedAnswers` does; earlier packets are misread and the connection just drops.

## Shell & Command Reliability
1. **[2026-12-03] The Write tool silently replaces an existing file of the same name**
   Do instead: run `git ls-files src/<pkg>/<name>.go` (or `ls`) before creating a file; names like `server/velocity.go` (knockback) are taken, so the Velocity proxy code lives in `velocity_forwarding.go`.
2. **[2026-12-02] The `~/go/bin` staticcheck and deadcode can't read Go 1.27, but current releases can**
   Do instead: install `honnef.co/go/tools/cmd/staticcheck@latest` and `golang.org/x/tools/cmd/deadcode@latest` with `GOBIN=<scratchpad>/gobin go install`, then run `staticcheck ./...` and `deadcode ./src/`; `DecodeContainer`/`DecodeSection` (test-only) and SA4000 in `play_particle.go` are known.
3. **[2026-12-02] The Write tool leaves Go files without the trailing newline gofmt wants**
   Do instead: run `gofmt -w` on every Go file you create, then `gofmt -l src` before reporting done.
4. **[2026-12-02] The shell's `grep` wrapper silently skips binary files and some regexes**
   Do instead: use `/usr/bin/grep -a` on class files and `/usr/bin/grep -E` in pipelines over disassembly.
5. **[2026-12-02] Rebuild the class-file disassembler instead of hunting for a JDK**
   Do instead: copy the built `javap` from an old scratchpad (or `go build` its `main.go`) and wrap it in `dm.sh <class> <method>` that drops the header and `bsm#` lines, so one method fits in a read; `tools/brief.py` and `tools/compact.py` behind `db.sh`/`dc.sh` shrink whole classes further.

## Domain Behavior Guardrails
1. **[2026-12-02] Player state is shared between the session and tick goroutines, and attacks touch two players**
   Do instead: mutate under `p.mu`, collect packets, unlock, then send; never hold one player's lock while taking another's, and never call `p.snapshot()` while holding `p.mu`.
2. **[2026-12-02] Every block change goes through `s.changeBlocks`, block entity data included**
   Do instead: change blocks through the `block.Level` it passes (vanilla's neighbour and shape updates), never `s.world.SetBlock`, without holding `p.mu` (lock order: blocks, chunk, player); use `block.World`'s `BlockEntity`/`SetBlockEntity` there, keeping server-only fields (a sign's `Editor`) out of `Save`/`UpdateTag`.
3. **[2026-12-03] A session's packets follow its state: sends encode and queue under `tableMu`'s read lock, and state switches take the write lock**
   Do instead: switch states only with `setState` or `switchToConfig`, and send through `Player.Send`/`SendBundle`, which drop packets for a player that left the world (reconfiguration); never write to the connection directly.
4. **[2026-12-02] Data files are generated, not hand-edited**
   Do instead: regenerate them with the scratchpad scripts (`gen_combat.py` for item combat fields, enchantments, attributes and built-in registries; `block_props.py` for `correct_tool.json` and `destroy_time.json`; `gen_block_properties.py` and `gen_shapes.py` for `block/properties.json` and `block/shapes.json`; `gen_lang.py` for `text/en_us.json`; `gen_gamerules.py` prints the table in `gamerule/rule.go`); keep them minified with sorted keys, no trailing newline, and only fields the code reads.
5. **[2026-12-02] Package `init` runs after package variables, so `var x = load()` can't use decoders registered in `init`**
   Do instead: load data tables lazily with `sync.OnceValue`, like `loot.blockTables` and `enchantment.byID`.
6. **[2026-12-02] Vanilla plays a player's own hurt, fall and chewing sounds client-side**
   Do instead: send those sounds to nearby players except the source player; eat sounds, burps, attack sounds and equip sounds go to everyone.
7. **[2026-12-02] An entity added and removed in the same tick is never shown, because entity tracking runs after the feature ticks**
   Do instead: add new entities after the tick's pickups and removals, as `registerExperienceOrbs` does with pending awards, or give them a delay before they can go.
8. **[2026-12-02] Hits reset a player's motion in vanilla**
   Do instead: route damage through `s.hurt`, which marks `syncVelocity` and applies the damage and `pvp` game rules (`canHurt`); melee restores the target's velocity after sending it (`extraKnockback`), other hits are sent with the decayed velocity by `registerVelocity`.
9. **[2026-12-02] `/tick freeze` and simulation distance stop the world but not players**
   Do instead: register world simulation with `s.ticks.simulate`; in tasks that mix both (item pickup, orb collection), move entities only when `s.simulates(t, pos)` and keep the player part unconditional; block work uses `t.simulatesBlocksIn`.
10. **[2026-12-02] Commands run for players, the console and RCON alike, and clients send commands with message arguments as `ChatCommandSigned`**
   Do instead: report with `ctx.Success(msg, inform)`/`ctx.Fail` (or `s.commands.Report`), register at a `command.Level…`, fail with `permissions.requires.player` before using `ctx.Source.(*Player)`, change game rules through `s.setGameRule`, resolve offline players' names with `s.resolveProfile`, and test message-argument commands with `ChatCommandSigned`.

## User Directives
1. **[2026-12-02] Build core mechanics as reusable, registered engine pieces**
   Do instead: plug features in through `on`, `onJoin`, `onMove`, `s.ticks.every`, `s.addItemUse` and block behaviour hooks rather than editing central switches.
