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
   Do instead: extend the `testClient` helpers (`waitFor`, `joinLoaded`, `watch`, `placeOnGround`) and run `go test ./...`, `go test -race ./src/server/`, `go vet ./...` and `gofmt -l src` before reporting done.
3. **[2026-12-02] `waitFor` discards every packet before its match**
   Do instead: wait in the order the server sends (a landing sound comes before the damage event), and let observers join with `watch` rather than `joinLoaded`, whose chunk wait can swallow spawns.
4. **[2026-12-02] A hanging test is a missing packet**
   Do instead: run it alone with `-timeout 40s` and read the stack for the `waitFor` line; trace server logic with temporary `println`s and remove them.
5. **[2026-12-02] Feature registration order is the tick and join order**
   Do instead: add each feature's `register…` to `registerFeatures` in `server.go`, before `registerEntityTracking` when its tick changes entity metadata.

## Shell & Command Reliability
1. **[2026-12-02] The shell's `grep` wrapper silently skips binary files and some regexes**
   Do instead: use `/usr/bin/grep -a` on class files and `/usr/bin/grep -E` in pipelines over disassembly.
2. **[2026-12-02] Rebuild the class-file disassembler instead of hunting for a JDK**
   Do instead: copy `javap/main.go` from the old scratchpad into the session scratchpad and `go build` it; it prints bootstrap methods and field constants.

## Domain Behavior Guardrails
1. **[2026-12-02] Player state is shared between the session and tick goroutines**
   Do instead: mutate under `p.mu`, collect packets, unlock, then send; never call `p.snapshot()` or other players' locks while holding `p.mu`.
2. **[2026-12-02] Data files are generated, not hand-edited**
   Do instead: regenerate `src/item/properties.json` and `src/damage/types.json` with scripts that read the item components report and the jar's data pack; keep them minified with sorted keys and no trailing newline.
3. **[2026-12-02] Vanilla plays a player's own hurt, fall and chewing sounds client-side**
   Do instead: send those sounds to nearby players except the source player; eat sounds and burps go to everyone.

## User Directives
1. **[2026-12-02] Build core mechanics as reusable, registered engine pieces**
   Do instead: plug features in through `on`, `onJoin`, `onMove`, `s.ticks.every` and block behaviour hooks rather than editing central switches.
