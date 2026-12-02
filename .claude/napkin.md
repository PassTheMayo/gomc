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
   Do instead: extend the `testClient` helpers (`waitFor`, `joinLoaded`, `watch`, `placeOnGround`, `arm`, `waitTicks`, `stepEast`) and run `go test ./...`, `go test -race ./src/server/`, `go vet ./...` and `gofmt -l src` before reporting done.
3. **[2026-12-02] `waitFor` discards every packet before its match**
   Do instead: wait in the order the server sends (a landing sound comes before the damage event), and let observers join with `watch` rather than `joinLoaded`, whose chunk wait can swallow spawns.
4. **[2026-12-02] Entity tracking ticks lag while chunks generate, so a spawn can already contain a move**
   Do instead: when a test needs a move applied before acting, poll `srv.playerByName(name).snapshot()` instead of waiting for another client to see a move packet.
5. **[2026-12-02] A hanging test is a missing packet**
   Do instead: run it alone with `-timeout 40s` and read the stack for the `waitFor` line; trace server logic with temporary `println`s and remove them.
6. **[2026-12-02] Feature registration order is the tick and join order**
   Do instead: add each feature's `register…` to `registerFeatures` in `server.go`, before `registerEntityTracking` when its tick changes entity state (equipment, then attributes, then velocity).
7. **[2026-12-02] The test client only decodes server-sent stacks with simple components**
   Do instead: add VarInt or empty component types to `simpleComponents` in `packet/item_stack.go` before asserting on stacks that carry them.

## Shell & Command Reliability
1. **[2026-12-02] The shell's `grep` wrapper silently skips binary files and some regexes**
   Do instead: use `/usr/bin/grep -a` on class files and `/usr/bin/grep -E` in pipelines over disassembly.
2. **[2026-12-02] Rebuild the class-file disassembler instead of hunting for a JDK**
   Do instead: copy the built `javap` from an old scratchpad (or `go build` its `main.go`) and wrap it in `dm.sh <class> <method>` that drops the header and `bsm#` lines, so one method fits in a read.

## Domain Behavior Guardrails
1. **[2026-12-02] Player state is shared between the session and tick goroutines, and attacks touch two players**
   Do instead: mutate under `p.mu`, collect packets, unlock, then send; never hold one player's lock while taking another's, and never call `p.snapshot()` while holding `p.mu`.
2. **[2026-12-02] Data files are generated, not hand-edited**
   Do instead: regenerate them with the scratchpad scripts (`gen_combat.py` for item combat fields, enchantments, attributes and built-in registries; `block_props.py` for `correct_tool.json` and `destroy_time.json`); keep them minified with sorted keys, no trailing newline, and only fields the code reads.
3. **[2026-12-02] Package `init` runs after package variables, so `var x = load()` can't use decoders registered in `init`**
   Do instead: load data tables lazily with `sync.OnceValue`, like `loot.blockTables` and `enchantment.byID`.
4. **[2026-12-02] Vanilla plays a player's own hurt, fall and chewing sounds client-side**
   Do instead: send those sounds to nearby players except the source player; eat sounds, burps, attack sounds and equip sounds go to everyone.
5. **[2026-12-02] Hits reset a player's motion in vanilla**
   Do instead: route damage through `s.hurt`, which marks `syncVelocity`; melee restores the target's velocity after sending it (`extraKnockback`), other hits are sent with the decayed velocity by `registerVelocity`.

## User Directives
1. **[2026-12-02] Build core mechanics as reusable, registered engine pieces**
   Do instead: plug features in through `on`, `onJoin`, `onMove`, `s.ticks.every`, `s.addItemUse` and block behaviour hooks rather than editing central switches.
