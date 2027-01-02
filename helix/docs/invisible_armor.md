# Invisible armor (Bedrock 1.26.70)

`invisibleArmor` is a boolean game rule available without cheats. New worlds start with it on;
`level.dat` stores it as `invisiblearmor`. Joining clients receive the rules in `StartGame` and in
the full `GameRulesChanged` packet sent during session setup; changes are broadcast.

Turning the rule on does **not** hide anyone's armor by itself. It enables the eye button in the
inventory UI. Pressing that button sends `PlayerToggleArmorVisibilityRequest{HideArmor}`:

- `true` asks the server to hide the player's armor; `false` asks to show it again.
- The server records the request and its player tick applies it. Changes are throttled to at most
  once per second (20 ticks).
- The server exposes the state as actor flag 132 (`HIDE_ARMOR`, bit `1 << 4`) in entity data key 139
  (`FLAGS_3`, an int64), alongside off-hand-use flag 131. Every change sends `SetActorData` for
  key 139 to the player and to everyone who sees the player.
- Hidden armor stays hidden across sessions: the preference is saved as the player's `HideArmor`
  NBT tag and applied on the next tick after joining when the rule is on.
- Taking damage while armor is hidden shows the armor for 5 seconds (100 ticks), then hides it
  again if hiding is still requested. Another hurt during those 5 seconds restarts the timer.
- Turning the rule off drops any pending request, clears the hidden state, and immediately sends
  the cleared flag. A later request while the rule is off is ignored.
- Elytra, mob heads and carved pumpkins remain visible even while the hide-armor flag is set;
  that rendering exception is client-side.

To try it in game: run `/gamerule invisibleArmor true` (or enable Invisible Armor in the world
settings), open the inventory, and press the eye button. The button controls only the player who
pressed it.
