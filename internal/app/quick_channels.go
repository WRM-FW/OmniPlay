package app

import (
	"cmp"
	"slices"
)

// quick_channels.go lists the modes that open in one step: OmniPlay's three —
// the aggregate home and the two platforms — by the keys of
// 快捷键 → 快速打开分区 / 模式, and in the panel a right click on + opens
// (browser_tabs_quick.go).

// quickChannels are the modes switched on in 频道与账号, in their order
// there; the aggregate home is always among them.
func (a *app) quickChannels() []appMode {
	return a.modes.shown()
}

// countChannelUse counts m opened, not in 无痕模式.
func (a *app) countChannelUse(m appMode) {
	if !m.valid() {
		return
	}
	if m != modeHome && a.incognitoFor(a.modeHubSource(m)) {
		return
	}
	if a.browser.channelUses == nil {
		a.browser.channelUses = map[string]int{}
	}
	a.browser.channelUses[m.String()]++
}

// quickChannelsByUse are quickChannels, the most used first: by what 历史 has
// of each and the times it was opened. History from the ten-mode original's
// removed sources counts for nobody. Those used alike keep their order.
func (a *app) quickChannelsByUse() []appMode {
	uses := map[appMode]int{}
	if a.hub != nil {
		for _, it := range a.hub.Recent(0) {
			if m := a.browserHubItemMode(it); m != modeHome {
				uses[m]++
			}
		}
	}
	ms := a.quickChannels()
	for _, m := range ms {
		uses[m] += a.browser.channelUses[m.String()]
	}
	slices.SortStableFunc(ms, func(x, y appMode) int { return cmp.Compare(uses[y], uses[x]) })
	return ms
}

// quickPluginPrefix starts a plugin's 快速打开 action in settings.KeyBindings,
// in the ten-mode original. OmniPlay has no plugins; the prefix stays so a
// saved binding still parses and lands on an inert action (keyActionOf)
// instead of breaking the settings load.
const quickPluginPrefix = "quickPlugin:"

// quickPluginAction is the action id a saved plugin quick-open binding
// parses to: past keyActions', where keyActionOf answers the inert action.
func quickPluginAction(m appMode) keyActionID { return actCount + keyActionID(m) }

// keyActionOf is action id: one of keyActions, or the inert action a saved
// plugin quick-open binding lands on.
func keyActionOf(id keyActionID) keyAction {
	if id < actCount {
		return keyActions[id]
	}
	return keyAction{id: quickPluginPrefix, scope: scopeWindow, what: "快速打开（已移除）"}
}

// quickModeGroup is 快捷键's list of quickModeActions.
const quickModeGroup = "快速打开分区 / 模式"

// quickModeActions are quickModeGroup's actions: the three modes'.
func (a *app) quickModeActions() []keyActionID {
	return slices.Clone(quickModeActionIDs[:])
}

// keyOwnerName names action id where a key it has is wanted elsewhere.
func (a *app) keyOwnerName(id keyActionID) string {
	return keyActionOf(id).what
}
