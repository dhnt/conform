### Resolution: UI-08 superseded by UI-10 and UI-11
- **Superseded:** UI-08 (whole).
- **By:** UI-10 (no per-circle bars; a ring on the active stage) and UI-11 (one common bar).
- **Ruling (owner, 2026-11-30):** "instead of the current swinging bar -- change it to: blinking outer circle on the active stage (circle with number) and a common bar with real eta, i.e percentage of overall progress and the percetage of the stage". Resolution approved: "yes resolve by hand".
- **Original sha256:** b565df19e6f751b2f6964f6fb7b84c877694ed4d11704d1d11e00cbcd757a071

> ### UI-08
> A circle shows a progress bar only for the active stage (running or paused) and an ETA only for the running stage. A pending stage's estimate stays in the header's finish line and in its details.
> ```console
> $ ui-probe active --json
> {"data":{"bar":true,"eta":true},"pretrain":{"bar":false,"eta":false},"tokenizer":{"bar":true,"eta":false}}
> ```
> exit: 0

### Resolution: UI-04 superseded in part by UI-10, restated as UI-14
- **Superseded:** UI-04, its `progress` field only: a bar on the running circle.
- **By:** UI-10.
- **Still valid:** every other field, restated word for word in UI-14, so no coverage is lost.
- **Ruling:** as for UI-08 above.
- **Original sha256:** 297956095ec0f9e854123c37ad65caa776c78829326d6617334555c591ec6284

> ### UI-04
> The page shows running, paused and stopped stages by colour, icon and text, a progress bar and ETA on the running circle, the state note and algorithm of the selected stage, its resume control as the CLI verb, and an honest unknown finish when some stage has no estimate.
> ```console
> $ ui-probe live --json
> {"algorithm":true,"basis":["measured","unknown","unknown"],"circles":["▶ running","⏸ paused","■ stopped"],"colours":["running","paused","stopped"],"controls":["nanopipe resume pretrain --profile tiny --json"],"eta":true,"finish":"finish unknown (no estimate for tokenizer, pretrain)","note":true,"progress":[3,8]}
> ```
> exit: 0
